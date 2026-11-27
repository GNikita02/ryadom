package ru.ryadom.client.audio

import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Test

class PcmConvertTest {
    @Test
    fun shortAtSignedExtremes() {
        val min = byteArrayOf(0x00, 0x80.toByte())
        val max = byteArrayOf(0xFF.toByte(), 0x7F)
        assertEquals(-32768, PcmConvert.shortAt(min, 0))
        assertEquals(32767, PcmConvert.shortAt(max, 0))
        assertEquals(-1, PcmConvert.shortAt(byteArrayOf(0xFF.toByte(), 0xFF.toByte()), 0))
    }

    @Test
    fun downmixKeepsMinAndMax() {
        val minStereo = byteArrayOf(0x00, 0x80.toByte(), 0x00, 0x80.toByte())
        val maxStereo = byteArrayOf(0xFF.toByte(), 0x7F, 0xFF.toByte(), 0x7F)
        assertEquals(-32768, PcmConvert.shortAt(PcmConvert.downmix(minStereo), 0))
        assertEquals(32767, PcmConvert.shortAt(PcmConvert.downmix(maxStereo), 0))
    }

    @Test
    fun writeLerpKeepsMinAndMax() {
        val src = byteArrayOf(
            0x00, 0x80.toByte(), 0xFF.toByte(), 0x7F,
            0x00, 0x80.toByte(), 0xFF.toByte(), 0x7F
        )
        val out = ByteArray(4)
        PcmConvert.writeLerp(src, 0, 4, out, 0, 0f)
        PcmConvert.writeLerp(src, 2, 6, out, 2, 1f)
        assertEquals(-32768, PcmConvert.shortAt(out, 0))
        assertEquals(32767, PcmConvert.shortAt(out, 2))
    }

    @Test
    fun resampleSameRateIsIdentity() {
        val src = byteArrayOf(0x00, 0x80.toByte(), 0xFF.toByte(), 0x7F)
        assertArrayEquals(src, PcmConvert.resampleStereo(src, 48000, 48000))
    }
}
