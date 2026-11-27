package ru.ryadom.client.proto

object Avcc {
    fun nalType(nal: ByteArray): Int {
        if (nal.isEmpty()) return 0
        return nal[0].toInt() and 0x1F
    }

    fun splitAnnexB(data: ByteArray): List<ByteArray> {
        val starts = ArrayList<Int>()
        var i = 0
        while (i < data.size - 2) {
            if (data[i] == 0.toByte() && data[i + 1] == 0.toByte()) {
                when {
                    i + 3 < data.size && data[i + 2] == 0.toByte() && data[i + 3] == 1.toByte() -> {
                        starts.add(i)
                        i += 4
                        continue
                    }
                    data[i + 2] == 1.toByte() -> {
                        starts.add(i)
                        i += 3
                        continue
                    }
                }
            }
            i++
        }
        if (starts.isEmpty()) return emptyList()
        val nals = ArrayList<ByteArray>(starts.size)
        for (s in starts.indices) {
            val sc = starts[s]
            val nalStart = if (
                sc + 3 < data.size &&
                data[sc] == 0.toByte() &&
                data[sc + 1] == 0.toByte() &&
                data[sc + 2] == 0.toByte() &&
                data[sc + 3] == 1.toByte()
            ) {
                sc + 4
            } else {
                sc + 3
            }
            val end = if (s + 1 < starts.size) starts[s + 1] else data.size
            if (nalStart < end) {
                nals.add(data.copyOfRange(nalStart, end))
            }
        }
        return nals
    }

    fun buildAvcc(sps: ByteArray, pps: ByteArray): ByteArray {
        val out = ByteArray(11 + sps.size + pps.size)
        out[0] = 1
        out[1] = sps[1]
        out[2] = sps[2]
        out[3] = sps[3]
        out[4] = 0xFF.toByte()
        out[5] = 0xE1.toByte()
        out[6] = ((sps.size shr 8) and 0xFF).toByte()
        out[7] = (sps.size and 0xFF).toByte()
        System.arraycopy(sps, 0, out, 8, sps.size)
        var o = 8 + sps.size
        out[o] = 1
        o++
        out[o] = ((pps.size shr 8) and 0xFF).toByte()
        o++
        out[o] = (pps.size and 0xFF).toByte()
        o++
        System.arraycopy(pps, 0, out, o, pps.size)
        return out
    }

    fun lengthPrefixed(nals: List<ByteArray>): ByteArray {
        var size = 0
        for (n in nals) size += 4 + n.size
        val out = ByteArray(size)
        var o = 0
        for (n in nals) {
            val len = n.size
            out[o] = ((len shr 24) and 0xFF).toByte()
            out[o + 1] = ((len shr 16) and 0xFF).toByte()
            out[o + 2] = ((len shr 8) and 0xFF).toByte()
            out[o + 3] = (len and 0xFF).toByte()
            System.arraycopy(n, 0, out, o + 4, n.size)
            o += 4 + n.size
        }
        return out
    }

    fun annexBPrefixed(nals: List<ByteArray>): ByteArray {
        var size = 0
        for (n in nals) size += 4 + n.size
        val out = ByteArray(size)
        var o = 0
        for (n in nals) {
            out[o] = 0
            out[o + 1] = 0
            out[o + 2] = 0
            out[o + 3] = 1
            System.arraycopy(n, 0, out, o + 4, n.size)
            o += 4 + n.size
        }
        return out
    }

    fun spsDimensions(sps: ByteArray): Pair<Int, Int>? {
        if (sps.size < 4) return null
        return try {
            parseSpsSize(sps)
        } catch (_: Exception) {
            null
        }
    }

    private fun parseSpsSize(sps: ByteArray): Pair<Int, Int> {
        val rbsp = unescapeRbsp(sps)
        val r = BitReader(rbsp)
        r.u(8)
        r.u(8)
        r.u(8)
        r.u(8)
        r.ue()
        val profile = rbsp[1].toInt() and 0xFF
        if (profile in setOf(100, 110, 122, 244, 44, 83, 86, 118, 128, 138, 139, 134, 135)) {
            val chroma = r.ue()
            if (chroma == 3) r.u(1)
            r.ue()
            r.ue()
            r.u(1)
            if (r.u(1) == 1) {
                val lim = if (chroma != 3) 8 else 12
                for (i in 0 until lim) {
                    if (r.u(1) == 1) skipScaling(r, if (i < 6) 16 else 64)
                }
            }
        }
        r.ue()
        val picOrder = r.ue()
        if (picOrder == 0) {
            r.ue()
        } else if (picOrder == 1) {
            r.u(1)
            r.se()
            r.se()
            val n = r.ue()
            repeat(n) { r.se() }
        }
        r.ue()
        r.u(1)
        val wMbs = r.ue()
        val hMap = r.ue()
        val frameMbsOnly = r.u(1)
        if (frameMbsOnly == 0) r.u(1)
        r.u(1)
        var cropL = 0
        var cropR = 0
        var cropT = 0
        var cropB = 0
        if (r.u(1) == 1) {
            cropL = r.ue()
            cropR = r.ue()
            cropT = r.ue()
            cropB = r.ue()
        }
        val width = (wMbs + 1) * 16 - (cropL + cropR) * 2
        val height = (2 - frameMbsOnly) * (hMap + 1) * 16 - (cropT + cropB) * 2
        return width to height
    }

    private fun skipScaling(r: BitReader, size: Int) {
        var last = 8
        var next = 8
        for (j in 0 until size) {
            if (next != 0) {
                val delta = r.se()
                next = (last + delta + 256) % 256
            }
            last = if (next == 0) last else next
        }
    }

    private fun unescapeRbsp(nal: ByteArray): ByteArray {
        val out = ArrayList<Byte>(nal.size)
        var i = 0
        var zeros = 0
        while (i < nal.size) {
            val b = nal[i]
            if (zeros >= 2 && b == 0x03.toByte() && i + 1 < nal.size &&
                (nal[i + 1].toInt() and 0xFF) <= 3
            ) {
                i++
                zeros = 0
                continue
            }
            out.add(b)
            zeros = if (b == 0.toByte()) zeros + 1 else 0
            i++
        }
        return out.toByteArray()
    }

    private class BitReader(private val data: ByteArray) {
        private var bit = 0

        fun u(n: Int): Int {
            var v = 0
            repeat(n) {
                val byte = data[bit / 8].toInt() and 0xFF
                val b = (byte shr (7 - (bit % 8))) and 1
                v = (v shl 1) or b
                bit++
            }
            return v
        }

        fun ue(): Int {
            var zeros = 0
            while (u(1) == 0) zeros++
            if (zeros == 0) return 0
            return ((1 shl zeros) - 1) + u(zeros)
        }

        fun se(): Int {
            val k = ue()
            val v = (k + 1) / 2
            return if (k % 2 == 0) -v else v
        }
    }
}
