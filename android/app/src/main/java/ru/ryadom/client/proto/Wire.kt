package ru.ryadom.client.proto

import java.io.EOFException
import java.io.IOException
import java.io.InputStream
import java.io.OutputStream
import java.nio.ByteBuffer
import java.nio.ByteOrder

object Wire {
    const val MAX_PAYLOAD = 8_388_608
    const val CLIENT_HELLO: Int = 1
    const val SERVER_HELLO: Int = 2
    const val AUTH: Int = 3
    const val AUTH_OK: Int = 4
    const val AUTH_FAIL: Int = 5
    const val PING: Int = 6
    const val PONG: Int = 7
    const val POINTER: Int = 8
    const val KEY: Int = 9
    const val TEXT: Int = 10
    const val BYE: Int = 11
    const val REQUEST_KEYFRAME: Int = 12
    const val QUALITY: Int = 13
    const val GEOMETRY: Int = 14
    const val DISPLAYS: Int = 15
    const val SELECT_DISPLAY: Int = 16
    const val PAIR_GRANT: Int = 18
    const val PAIR_AUTH: Int = 19
    const val VIDEO_HELLO: Int = 20
    const val FRAME: Int = 21
    const val AUDIO: Int = 22
    const val LOG: Int = 23
    const val HOST_KEYBOARD: Int = 24

    fun encodeFrame(type: Int, body: ByteArray): ByteArray {
        val payloadLen = 1 + body.size
        val buf = ByteBuffer.allocate(4 + payloadLen).order(ByteOrder.LITTLE_ENDIAN)
        buf.putInt(payloadLen)
        buf.put(type.toByte())
        buf.put(body)
        return buf.array()
    }

    fun decodeFrame(bytes: ByteArray): Pair<Int, ByteArray> {
        if (bytes.size < 5) {
            throw IOException("frame too short")
        }
        val buf = ByteBuffer.wrap(bytes).order(ByteOrder.LITTLE_ENDIAN)
        val payloadLen = buf.int
        if (payloadLen < 1 || payloadLen > MAX_PAYLOAD) {
            throw IOException("bad payload_len $payloadLen")
        }
        if (bytes.size != 4 + payloadLen) {
            throw IOException("frame length mismatch")
        }
        val type = buf.get().toInt() and 0xFF
        val body = ByteArray(payloadLen - 1)
        buf.get(body)
        return type to body
    }

    fun writeFrame(out: OutputStream, type: Int, body: ByteArray) {
        out.write(encodeFrame(type, body))
        out.flush()
    }

    fun readFrame(inp: InputStream): Pair<Int, ByteArray> {
        val header = readFully(inp, 4)
        val payloadLen = ByteBuffer.wrap(header).order(ByteOrder.LITTLE_ENDIAN).int
        if (payloadLen < 1 || payloadLen > MAX_PAYLOAD) {
            throw IOException("bad payload_len $payloadLen")
        }
        val payload = readFully(inp, payloadLen)
        val type = payload[0].toInt() and 0xFF
        val body = payload.copyOfRange(1, payload.size)
        return type to body
    }

    private fun readFully(inp: InputStream, n: Int): ByteArray {
        val buf = ByteArray(n)
        var off = 0
        while (off < n) {
            val r = inp.read(buf, off, n - off)
            if (r < 0) {
                throw EOFException("eof at $off/$n")
            }
            off += r
        }
        return buf
    }

    fun hexToBytes(hex: String): ByteArray {
        val clean = hex.replace(" ", "").replace("\n", "")
        require(clean.length % 2 == 0)
        return ByteArray(clean.length / 2) { i ->
            clean.substring(i * 2, i * 2 + 2).toInt(16).toByte()
        }
    }

    fun bytesToHex(bytes: ByteArray): String {
        return bytes.joinToString(" ") { b ->
            (b.toInt() and 0xFF).toString(16).padStart(2, '0')
        }
    }
}
