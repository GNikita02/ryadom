package ru.ryadom.client.proto

import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class MessagesTest {
    @Test
    fun clientHelloPhone() {
        val hex = "09 00 00 00 01 01 05 00 70 68 6f 6e 65"
        val expected = Wire.hexToBytes(hex)
        val encoded = Message.ClientHello(1, "phone").encode()
        assertArrayEquals(expected, encoded)
        val parsed = Message.parse(expected) as Message.ClientHello
        assertEquals(1, parsed.version)
        assertEquals("phone", parsed.name)
    }

    @Test
    fun authPin() {
        val hex = "07 00 00 00 03 30 34 32 30 36 39"
        val expected = Wire.hexToBytes(hex)
        val encoded = Message.Auth("042069").encode()
        assertArrayEquals(expected, encoded)
        val parsed = Message.parse(expected) as Message.Auth
        assertEquals("042069", parsed.pin)
    }

    @Test
    fun pointerVector() {
        val hex = "08 00 00 00 08 00 00 ff ff 01 00 00"
        val expected = Wire.hexToBytes(hex)
        val encoded = Message.Pointer(0, 65535, 1, 0).encode()
        assertArrayEquals(expected, encoded)
        val parsed = Message.parse(expected) as Message.Pointer
        assertEquals(0, parsed.x)
        assertEquals(65535, parsed.y)
        assertEquals(1, parsed.buttons)
        assertEquals(0, parsed.wheel)
    }

    @Test
    fun frameVector() {
        val hex = "0e 00 00 00 15 01 00 00 00 00 00 00 00 00 00 00 00 01"
        val expected = Wire.hexToBytes(hex)
        val encoded = Message.Frame(1, 0, 1, ByteArray(0)).encode()
        assertArrayEquals(expected, encoded)
        val parsed = Message.parse(expected) as Message.Frame
        assertEquals(1L, parsed.seq)
        assertEquals(0L, parsed.captureUnixNano)
        assertEquals(1, parsed.flags)
        assertTrue(parsed.annexB.isEmpty())
    }

    @Test
    fun textPrivetRoundTrip() {
        val msg = Message.Text("привет")
        val parsed = Message.parse(msg.encode()) as Message.Text
        assertEquals("привет", parsed.utf8)
    }

    @Test
    fun audioOpusCodecByte() {
        val payload = byteArrayOf(0xFC.toByte(), 0xFF.toByte())
        val msg = Message.Audio(7, 48000, 2, Message.Audio.CODEC_OPUS, payload)
        val parsed = Message.parse(msg.encode()) as Message.Audio
        assertEquals(7L, parsed.seq)
        assertEquals(48000, parsed.rate)
        assertEquals(2, parsed.channels)
        assertEquals(Message.Audio.CODEC_OPUS, parsed.codec)
        assertArrayEquals(payload, parsed.pcm)
        val body = msg.body()
        assertEquals(1, body[9].toInt() and 0xFF)
    }

    @Test
    fun hidZeroIsModifierOnly() {
        val key = Message.Key(0, Hid.ACTION_DOWN, Hid.MOD_CTRL)
        assertEquals(0, key.hid)
        val parsed = Message.parse(key.encode()) as Message.Key
        assertEquals(0, parsed.hid)
        assertEquals(Hid.MOD_CTRL, parsed.mods)
    }

    @Test
    fun avccHeader() {
        val sps = byteArrayOf(0x67, 0x42, 0xC0.toByte(), 0x1E, 0x01, 0x02)
        val pps = byteArrayOf(0x68, 0xCE.toByte(), 0x06, 0xE2.toByte())
        val avcc = Avcc.buildAvcc(sps, pps)
        assertEquals(1, avcc[0].toInt() and 0xFF)
        assertEquals(0x42, avcc[1].toInt() and 0xFF)
        assertEquals(0xC0, avcc[2].toInt() and 0xFF)
        assertEquals(0x1E, avcc[3].toInt() and 0xFF)
        assertEquals(0xFF, avcc[4].toInt() and 0xFF)
        assertEquals(0xE1, avcc[5].toInt() and 0xFF)
        assertEquals(0, avcc[6].toInt() and 0xFF)
        assertEquals(sps.size, avcc[7].toInt() and 0xFF)
    }
}
