package ru.ryadom.client.audio

import android.media.AudioAttributes
import android.media.AudioFormat
import android.media.AudioManager
import android.media.AudioTrack
import ru.ryadom.client.log.AppLog
import java.util.concurrent.ArrayBlockingQueue
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean

class PcmPlayer {
    private val enabled = AtomicBoolean(true)
    private val running = AtomicBoolean(false)
    private val queue = ArrayBlockingQueue<ByteArray>(12)
    private var worker: Thread? = null

    fun setEnabled(on: Boolean) {
        enabled.set(on)
        if (!on) queue.clear()
    }

    fun start() {
        if (running.getAndSet(true)) return
        val thread = Thread({ playLoop() }, "ryadom-audio")
        thread.isDaemon = true
        worker = thread
        thread.start()
    }

    fun push(pcm: ByteArray) {
        if (!enabled.get() || !running.get() || pcm.isEmpty()) return
        if (!queue.offer(pcm)) {
            queue.poll()
            queue.offer(pcm)
        }
    }

    fun clear() {
        queue.clear()
    }

    fun stop() {
        running.set(false)
        queue.clear()
        worker?.interrupt()
        worker = null
    }

    private fun playLoop() {
        val opened = openTrack()
        if (opened == null) {
            AppLog.e("звук недоступен, видео продолжается")
            while (running.get()) {
                try {
                    queue.poll(200, TimeUnit.MILLISECONDS)
                } catch (_: InterruptedException) {
                    break
                }
            }
            return
        }
        val track = opened.track
        AppLog.i("звук ${opened.rate} Гц mask=${opened.mask} stereo=${opened.stereo} resample=${opened.resample}")
        try {
            val ahead = ArrayList<ByteArray>(4)
            val primeUntil = System.nanoTime() + 120_000_000L
            while (ahead.size < 4 && running.get() && System.nanoTime() < primeUntil) {
                val raw = queue.poll(20, TimeUnit.MILLISECONDS) ?: continue
                ahead.add(raw)
            }
            track.play()
            for (raw in ahead) {
                if (!writeChunk(track, convert(raw, opened))) break
            }
            while (running.get()) {
                val raw = queue.poll(200, TimeUnit.MILLISECONDS) ?: continue
                if (!writeChunk(track, convert(raw, opened))) break
            }
        } catch (_: InterruptedException) {
        } catch (e: Exception) {
            AppLog.e("запись звука", e)
        } finally {
            releaseQuiet(track)
        }
    }

    private fun writeChunk(track: AudioTrack, chunk: ByteArray): Boolean {
        var off = 0
        while (off < chunk.size && running.get()) {
            val n = track.write(chunk, off, chunk.size - off)
            if (n <= 0) return false
            off += n
        }
        return true
    }

    private data class Opened(
        val track: AudioTrack,
        val rate: Int,
        val mask: Int,
        val stereo: Boolean,
        val resample: Boolean
    )

    private fun openTrack(): Opened? {
        var lastFail = "нет"
        try {
            val first = buildTrack(RATE, CHANNELS)
            if (first != null) return Opened(first, RATE, CHANNELS, true, false)
            lastFail = "48000 stereo"
        } catch (e: Exception) {
            lastFail = "48000 stereo: ${e.message}"
            AppLog.w("звук 48000 стерео: $lastFail")
        }

        val native = try {
            AudioTrack.getNativeOutputSampleRate(AudioManager.STREAM_MUSIC)
        } catch (_: Exception) {
            RATE
        }
        var playRate = RATE
        var resample = false
        if (native > 0 && native != RATE) {
            AppLog.w("звук: $lastFail, пробуем native $native")
            playRate = native
            resample = true
            try {
                val t = buildTrack(playRate, CHANNELS)
                if (t != null) return Opened(t, playRate, CHANNELS, true, true)
                lastFail = "$native stereo"
            } catch (e: Exception) {
                lastFail = "$native stereo: ${e.message}"
                AppLog.w("звук native стерео: $lastFail")
            }
        } else if (lastFail != "нет") {
            AppLog.w("звук: $lastFail, native=$native")
        }

        try {
            val t = buildTrack(playRate, MONO)
            if (t != null) {
                AppLog.w("звук: $lastFail, берём моно $playRate")
                return Opened(t, playRate, MONO, false, resample)
            }
        } catch (e: Exception) {
            AppLog.w("звук моно: ${e.message}")
        }
        return null
    }

    private fun buildTrack(rate: Int, mask: Int): AudioTrack? {
        val min = AudioTrack.getMinBufferSize(rate, mask, ENCODING)
        if (min == AudioTrack.ERROR || min == AudioTrack.ERROR_BAD_VALUE || min <= 0) {
            throw IllegalStateException("getMinBufferSize=$min rate=$rate mask=$mask")
        }
        val buf = min.coerceAtLeast(FRAME * 10)
        var track: AudioTrack? = null
        try {
            track = AudioTrack.Builder()
                .setAudioAttributes(
                    AudioAttributes.Builder()
                        .setUsage(AudioAttributes.USAGE_MEDIA)
                        .setContentType(AudioAttributes.CONTENT_TYPE_MUSIC)
                        .build()
                )
                .setAudioFormat(
                    AudioFormat.Builder()
                        .setEncoding(ENCODING)
                        .setSampleRate(rate)
                        .setChannelMask(mask)
                        .build()
                )
                .setBufferSizeInBytes(buf)
                .setTransferMode(AudioTrack.MODE_STREAM)
                .build()
        } catch (e: Exception) {
            releaseQuiet(track)
            AppLog.w("AudioTrack.build бросил, повтор: ${e.message}")
            track = AudioTrack.Builder()
                .setAudioAttributes(
                    AudioAttributes.Builder()
                        .setUsage(AudioAttributes.USAGE_MEDIA)
                        .setContentType(AudioAttributes.CONTENT_TYPE_MUSIC)
                        .build()
                )
                .setAudioFormat(
                    AudioFormat.Builder()
                        .setEncoding(ENCODING)
                        .setSampleRate(rate)
                        .setChannelMask(mask)
                        .build()
                )
                .setBufferSizeInBytes(buf)
                .setTransferMode(AudioTrack.MODE_STREAM)
                .build()
        }
        val state = track.state
        if (state != AudioTrack.STATE_INITIALIZED) {
            releaseQuiet(track)
            throw IllegalStateException("state=$state")
        }
        return track
    }

    private fun convert(pcm: ByteArray, opened: Opened): ByteArray {
        var data = pcm
        if (opened.resample && opened.rate != RATE) {
            data = PcmConvert.resampleStereo(data, RATE, opened.rate)
        }
        if (!opened.stereo) {
            data = PcmConvert.downmix(data)
        }
        return data
    }

    companion object {
        const val RATE = 48000
        const val CHANNELS = AudioFormat.CHANNEL_OUT_STEREO
        const val MONO = AudioFormat.CHANNEL_OUT_MONO
        const val ENCODING = AudioFormat.ENCODING_PCM_16BIT
        const val FRAME = 960 * 2 * 2

        private fun releaseQuiet(track: AudioTrack?) {
            if (track == null) return
            try {
                track.pause()
            } catch (_: Exception) {
            }
            try {
                track.flush()
            } catch (_: Exception) {
            }
            try {
                track.release()
            } catch (_: Exception) {
            }
        }

    }
}
