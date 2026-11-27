package ru.ryadom.client.video

import android.media.MediaCodec
import android.media.MediaFormat
import android.os.Handler
import android.os.HandlerThread
import android.util.Log
import android.view.Surface
import ru.ryadom.client.proto.Avcc
import java.nio.ByteBuffer
import java.util.ArrayDeque
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit

class H264Decoder {
    var onConfigured: (() -> Unit)? = null
    var onError: ((String) -> Unit)? = null

    private val thread = HandlerThread("ryadom-dec").apply { start() }
    private val handler = Handler(thread.looper)
    private val lock = Any()
    private val freeInput = ArrayDeque<Int>()
    private val pending = ArrayDeque<ByteArray>()
    private val pendingFlags = ArrayDeque<Int>()

    private var codec: MediaCodec? = null
    private var surface: Surface? = null
    private var sps: ByteArray? = null
    private var pps: ByteArray? = null
    private var pendingIdr: ByteArray? = null
    private var useAnnexB = false
    private var configuredW = 0
    private var configuredH = 0
    private var geomW = 0
    private var geomH = 0
    private var rendered = 0
    private var queued = 0
    private var ptsUs = 0L

    @Synchronized
    fun setSurface(s: Surface?) {
        if (surface === s) return
        releaseCodec()
        surface = s
        val idr = pendingIdr
        if (idr != null) {
            onAnnexB(idr, true)
        }
    }

    @Synchronized
    fun setGeometry(w: Int, h: Int) {
        geomW = w
        geomH = h
    }

    @Synchronized
    fun onAnnexB(annexB: ByteArray, idr: Boolean) {
        val units = splitAccessUnits(annexB)
        for (i in units.indices) {
            feedUnit(units[i], idr && i == 0)
        }
    }

    private fun feedUnit(annexB: ByteArray, idr: Boolean) {
        val nals = Avcc.splitAnnexB(annexB)
        for (n in nals) {
            when (Avcc.nalType(n)) {
                7 -> sps = n
                8 -> pps = n
            }
        }
        val key = idr || nals.any { Avcc.nalType(it) == 5 }
        if (key) pendingIdr = annexB
        val s = surface
        if (s == null || !s.isValid) return
        val dim = Avcc.spsDimensions(sps ?: return)
        if (codec != null && dim != null && (dim.first != configuredW || dim.second != configuredH)) {
            releaseCodec()
        }
        if (codec == null) {
            maybeConfigure()
            if (codec == null) return
        }
        if (nals.none { Avcc.nalType(it) == 1 || Avcc.nalType(it) == 5 }) return
        val flags = if (key) MediaCodec.BUFFER_FLAG_KEY_FRAME else 0
        submit(annexB, flags)
    }

    private fun splitAccessUnits(buf: ByteArray): List<ByteArray> {
        val nals = Avcc.splitAnnexB(buf)
        if (nals.isEmpty()) return emptyList()
        val out = ArrayList<ByteArray>()
        var start = 0
        fun emit(from: Int, to: Int) {
            if (from >= to) return
            var n = 0
            for (i in from until to) n += 4 + nals[i].size
            val b = ByteArray(n)
            var o = 0
            val sc = byteArrayOf(0, 0, 0, 1)
            for (i in from until to) {
                sc.copyInto(b, o)
                o += 4
                nals[i].copyInto(b, o)
                o += nals[i].size
            }
            out.add(b)
        }
        for (i in nals.indices) {
            if (i > 0 && Avcc.nalType(nals[i]) == 9) {
                emit(start, i)
                start = i
            }
        }
        emit(start, nals.size)
        return out
    }

    fun release() {
        val done = CountDownLatch(1)
        handler.post {
            synchronized(this) {
                releaseCodec()
                sps = null
                pps = null
                pendingIdr = null
            }
            done.countDown()
        }
        try {
            done.await(1, TimeUnit.SECONDS)
        } catch (_: InterruptedException) {
            Thread.currentThread().interrupt()
        }
    }

    private fun maybeConfigure() {
        val s = surface ?: return
        if (!s.isValid) return
        val localSps = sps ?: return
        val localPps = pps ?: return
        if (codec != null) return
        val dim = Avcc.spsDimensions(localSps)
            ?: if (geomW > 0 && geomH > 0) geomW to geomH else 1280 to 720
        configuredW = dim.first
        configuredH = dim.second
        useAnnexB = true
        try {
            startCodec(s, annexFormat(localSps, localPps, dim.first, dim.second))
        } catch (e: Exception) {
            Log.e(TAG, "annexb configure", e)
            onError?.invoke("декодер annexb: ${e.message}")
            releaseCodec()
            useAnnexB = false
            try {
                startCodec(s, avccFormat(localSps, localPps, dim.first, dim.second))
            } catch (e2: Exception) {
                Log.e(TAG, "avcc configure", e2)
                onError?.invoke("декодер avcc: ${e2.message}")
                releaseCodec()
            }
        }
    }

    private fun avccFormat(sps: ByteArray, pps: ByteArray, w: Int, h: Int): MediaFormat {
        val format = MediaFormat.createVideoFormat(MediaFormat.MIMETYPE_VIDEO_AVC, w, h)
        format.setByteBuffer("csd-0", ByteBuffer.wrap(Avcc.buildAvcc(sps, pps)))
        applyCommon(format, w, h)
        return format
    }

    private fun annexFormat(sps: ByteArray, pps: ByteArray, w: Int, h: Int): MediaFormat {
        val format = MediaFormat.createVideoFormat(MediaFormat.MIMETYPE_VIDEO_AVC, w, h)
        val sc = byteArrayOf(0, 0, 0, 1)
        format.setByteBuffer("csd-0", ByteBuffer.wrap(sc + sps))
        format.setByteBuffer("csd-1", ByteBuffer.wrap(sc + pps))
        applyCommon(format, w, h)
        return format
    }

    private fun applyCommon(format: MediaFormat, w: Int, h: Int) {
        format.setInteger(MediaFormat.KEY_MAX_INPUT_SIZE, w * h)
        format.setInteger(MediaFormat.KEY_PRIORITY, 0)
        format.setInteger(MediaFormat.KEY_FRAME_RATE, 30)
    }

    private fun startCodec(s: Surface, format: MediaFormat) {
        val c = MediaCodec.createDecoderByType(MediaFormat.MIMETYPE_VIDEO_AVC)
        codec = c
        c.setCallback(object : MediaCodec.Callback() {
            override fun onInputBufferAvailable(mc: MediaCodec, index: Int) {
                val payload: ByteArray
                val flags: Int
                synchronized(lock) {
                    if (mc !== codec) return
                    val next = pending.pollFirst()
                    if (next == null) {
                        freeInput.addLast(index)
                        return
                    }
                    payload = next
                    flags = pendingFlags.pollFirst() ?: 0
                }
                queue(mc, index, payload, flags)
            }

            override fun onOutputBufferAvailable(mc: MediaCodec, index: Int, info: MediaCodec.BufferInfo) {
                val show = info.size > 0 &&
                    info.flags and MediaCodec.BUFFER_FLAG_CODEC_CONFIG == 0
                try {
                    mc.releaseOutputBuffer(index, show)
                } catch (e: Exception) {
                    Log.e(TAG, "release", e)
                    return
                }
                if (!show) {
                    Log.i(TAG, "output empty flags=${info.flags}")
                    return
                }
                rendered++
                if (rendered <= 3 || rendered % 60 == 0) {
                    Log.i(TAG, "rendered $rendered ${info.size} bytes")
                }
            }

            override fun onError(codec: MediaCodec, e: MediaCodec.CodecException) {
                Log.e(TAG, "codec", e)
                onError?.invoke("декодер: ${e.diagnosticInfo ?: e.message}")
            }

            override fun onOutputFormatChanged(codec: MediaCodec, format: MediaFormat) {
                Log.i(TAG, "format $format")
            }
        }, handler)
        c.configure(format, s, null, 0)
        c.start()
        Log.i(TAG, "started ${configuredW}x${configuredH} annexB=$useAnnexB")
        onConfigured?.invoke()
    }

    private fun submit(payload: ByteArray, flags: Int) {
        val c = codec ?: return
        val index = synchronized(lock) {
            val ix = freeInput.pollFirst()
            if (ix == null) {
                pending.addLast(payload)
                pendingFlags.addLast(flags)
                return
            }
            ix
        }
        queue(c, index, payload, flags)
    }

    private fun queue(c: MediaCodec, index: Int, payload: ByteArray, flags: Int = 0) {
        try {
            if (c !== codec) return
            val buf = c.getInputBuffer(index) ?: run {
                synchronized(lock) { freeInput.addLast(index) }
                return
            }
            buf.clear()
            if (payload.size > buf.capacity()) {
                synchronized(lock) { freeInput.addLast(index) }
                return
            }
            buf.put(payload)
            ptsUs += 16_667
            c.queueInputBuffer(index, 0, payload.size, ptsUs, flags)
            if (queued < 3) {
                val hex = payload.take(12).joinToString(" ") { "%02x".format(it) }
                Log.i(TAG, "queued ${payload.size} $hex flags=$flags")
            }
            queued++
        } catch (e: Exception) {
            Log.e(TAG, "queue", e)
        }
    }

    private fun releaseCodec() {
        val c = codec
        codec = null
        synchronized(lock) {
            freeInput.clear()
            pending.clear()
            pendingFlags.clear()
        }
        rendered = 0
        queued = 0
        ptsUs = 0
        if (c != null) {
            try {
                c.stop()
            } catch (_: Exception) {
            }
            try {
                c.release()
            } catch (_: Exception) {
            }
        }
    }

    companion object {
        private const val TAG = "RyadomDecoder"
    }
}
