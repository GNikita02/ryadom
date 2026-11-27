package ru.ryadom.client.audio

object PcmConvert {
    fun shortAt(b: ByteArray, off: Int): Int {
        val u = (b[off].toInt() and 0xFF) or ((b[off + 1].toInt() and 0xFF) shl 8)
        return u.toShort().toInt()
    }

    fun writeSample(dst: ByteArray, off: Int, sample: Int) {
        val v = sample.coerceIn(Short.MIN_VALUE.toInt(), Short.MAX_VALUE.toInt())
        dst[off] = (v and 0xFF).toByte()
        dst[off + 1] = ((v ushr 8) and 0xFF).toByte()
    }

    fun writeLerp(src: ByteArray, a: Int, b: Int, dst: ByteArray, off: Int, frac: Float) {
        val sa = shortAt(src, a)
        val sb = shortAt(src, b)
        val v = (sa + (sb - sa) * frac).toInt()
        writeSample(dst, off, v)
    }

    fun downmix(stereo: ByteArray): ByteArray {
        val frames = stereo.size / 4
        val out = ByteArray(frames * 2)
        var i = 0
        while (i < frames) {
            val l = shortAt(stereo, i * 4)
            val r = shortAt(stereo, i * 4 + 2)
            writeSample(out, i * 2, (l + r) / 2)
            i++
        }
        return out
    }

    fun resampleStereo(src: ByteArray, fromRate: Int, toRate: Int): ByteArray {
        if (fromRate <= 0 || toRate <= 0 || fromRate == toRate) return src
        val frames = src.size / 4
        if (frames < 2) return src
        val outFrames = (frames.toLong() * toRate / fromRate).toInt().coerceAtLeast(1)
        val out = ByteArray(outFrames * 4)
        var i = 0
        while (i < outFrames) {
            val srcPos = i.toDouble() * fromRate / toRate
            val i0 = srcPos.toInt().coerceIn(0, frames - 2)
            val frac = (srcPos - i0).toFloat()
            val o = i * 4
            val b0 = i0 * 4
            writeLerp(src, b0, b0 + 4, out, o, frac)
            writeLerp(src, b0 + 2, b0 + 6, out, o + 2, frac)
            i++
        }
        return out
    }
}
