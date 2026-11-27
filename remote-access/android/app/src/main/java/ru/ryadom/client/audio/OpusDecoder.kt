package ru.ryadom.client.audio

import io.github.jaredmdobson.concentus.OpusDecoder as ConcentusDecoder
import ru.ryadom.client.log.AppLog

// Software Opus, the same path on every device. MediaCodec audio/opus is missing
// before Android 10 and stalls on some vendor decoders after a few packets.
object OpusDecoder {
    private const val RATE = 48000
    private const val MAX_FRAME = 5760

    private var dec: ConcentusDecoder? = null
    private var failed = false
    private var logged = false

    @Synchronized
    fun decode(packet: ByteArray): ByteArray? {
        if (packet.isEmpty() || failed) return null
        if (packet.size >= 8) {
            val magic = String(packet, 0, 8, Charsets.US_ASCII)
            if (magic == "OpusHead" || magic == "OpusTags") return null
        }
        val d = decoder() ?: return null
        val pcm = ShortArray(MAX_FRAME * 2)
        return try {
            val n = d.decode(packet, 0, packet.size, pcm, 0, MAX_FRAME, false)
            if (n <= 0) return null
            if (!logged) {
                logged = true
                AppLog.i("Opus: $n сэмплов, стерео")
            }
            val out = ByteArray(n * 2 * 2)
            var o = 0
            val samples = n * 2
            for (i in 0 until samples) {
                val s = pcm[i].toInt()
                out[o++] = (s and 0xff).toByte()
                out[o++] = (s shr 8 and 0xff).toByte()
            }
            out
        } catch (e: Exception) {
            AppLog.w("Opus: ${e.message}")
            dec = null
            null
        }
    }

    @Synchronized
    fun release() {
        dec = null
        failed = false
        logged = false
    }

    private fun decoder(): ConcentusDecoder? {
        dec?.let { return it }
        return try {
            ConcentusDecoder(RATE, 2).also { dec = it }
        } catch (e: Exception) {
            AppLog.w("Opus недоступен: ${e.message}")
            failed = true
            null
        }
    }
}
