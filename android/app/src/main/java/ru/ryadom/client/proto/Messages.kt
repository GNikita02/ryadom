package ru.ryadom.client.proto

import java.nio.ByteBuffer
import java.nio.ByteOrder
import java.nio.charset.StandardCharsets

sealed class Message {
    abstract val type: Int
    abstract fun body(): ByteArray

    fun encode(): ByteArray = Wire.encodeFrame(type, body())

    data class ClientHello(val version: Int, val name: String) : Message() {
        override val type: Int = Wire.CLIENT_HELLO
        override fun body(): ByteArray {
            val nameBytes = name.toByteArray(StandardCharsets.UTF_8)
            require(nameBytes.size <= 64)
            val buf = ByteBuffer.allocate(1 + 2 + nameBytes.size).order(ByteOrder.LITTLE_ENDIAN)
            buf.put(version.toByte())
            buf.putShort(nameBytes.size.toShort())
            buf.put(nameBytes)
            return buf.array()
        }
    }

    data class ServerHello(
        val version: Int,
        val screenW: Int,
        val screenH: Int,
        val videoPort: Int
    ) : Message() {
        override val type: Int = Wire.SERVER_HELLO
        override fun body(): ByteArray {
            val buf = ByteBuffer.allocate(7).order(ByteOrder.LITTLE_ENDIAN)
            buf.put(version.toByte())
            buf.putShort(screenW.toShort())
            buf.putShort(screenH.toShort())
            buf.putShort(videoPort.toShort())
            return buf.array()
        }
    }

    data class Auth(val pin: String) : Message() {
        override val type: Int = Wire.AUTH
        override fun body(): ByteArray {
            require(pin.length == 6)
            return pin.toByteArray(StandardCharsets.US_ASCII)
        }
    }

    data class AuthOk(val token: ByteArray) : Message() {
        override val type: Int = Wire.AUTH_OK
        override fun body(): ByteArray {
            require(token.size == 16)
            return token
        }

        override fun equals(other: Any?): Boolean {
            if (this === other) return true
            if (other !is AuthOk) return false
            return token.contentEquals(other.token)
        }

        override fun hashCode(): Int = token.contentHashCode()
    }

    data class AuthFail(val attemptsLeft: Int) : Message() {
        override val type: Int = Wire.AUTH_FAIL
        override fun body(): ByteArray = byteArrayOf(attemptsLeft.toByte())
    }

    data class Ping(val clientUnixNano: Long) : Message() {
        override val type: Int = Wire.PING
        override fun body(): ByteArray {
            val buf = ByteBuffer.allocate(8).order(ByteOrder.LITTLE_ENDIAN)
            buf.putLong(clientUnixNano)
            return buf.array()
        }
    }

    data class Pong(val clientUnixNano: Long, val hostUnixNano: Long) : Message() {
        override val type: Int = Wire.PONG
        override fun body(): ByteArray {
            val buf = ByteBuffer.allocate(16).order(ByteOrder.LITTLE_ENDIAN)
            buf.putLong(clientUnixNano)
            buf.putLong(hostUnixNano)
            return buf.array()
        }
    }

    data class Pointer(val x: Int, val y: Int, val buttons: Int, val wheel: Int) : Message() {
        override val type: Int = Wire.POINTER
        override fun body(): ByteArray {
            val buf = ByteBuffer.allocate(7).order(ByteOrder.LITTLE_ENDIAN)
            buf.putShort(x.toShort())
            buf.putShort(y.toShort())
            buf.put(buttons.toByte())
            buf.putShort(wheel.toShort())
            return buf.array()
        }
    }

    data class Key(val hid: Int, val action: Int, val mods: Int) : Message() {
        override val type: Int = Wire.KEY
        override fun body(): ByteArray {
            val buf = ByteBuffer.allocate(4).order(ByteOrder.LITTLE_ENDIAN)
            buf.putShort(hid.toShort())
            buf.put(action.toByte())
            buf.put(mods.toByte())
            return buf.array()
        }
    }

    data class Text(val utf8: String) : Message() {
        override val type: Int = Wire.TEXT
        override fun body(): ByteArray {
            val raw = utf8.toByteArray(StandardCharsets.UTF_8)
            require(raw.size <= 4096)
            val buf = ByteBuffer.allocate(4 + raw.size).order(ByteOrder.LITTLE_ENDIAN)
            buf.putInt(raw.size)
            buf.put(raw)
            return buf.array()
        }
    }

    data object Bye : Message() {
        override val type: Int = Wire.BYE
        override fun body(): ByteArray = ByteArray(0)
    }

    data object RequestKeyframe : Message() {
        override val type: Int = Wire.REQUEST_KEYFRAME
        override fun body(): ByteArray = ByteArray(0)
    }

    data class Quality(val maxW: Int, val fps: Int) : Message() {
        override val type: Int = Wire.QUALITY
        override fun body(): ByteArray {
            val buf = ByteBuffer.allocate(4).order(ByteOrder.LITTLE_ENDIAN)
            buf.put(0)
            buf.put(fps.coerceIn(0, 255).toByte())
            buf.putShort(maxW.coerceIn(0, 65535).toShort())
            return buf.array()
        }
    }

    data class Monitor(val index: Int, val x: Int, val y: Int, val w: Int, val h: Int)

    data class Displays(val current: Int, val monitors: List<Monitor>) : Message() {
        override val type: Int = Wire.DISPLAYS
        override fun body(): ByteArray {
            val buf = ByteBuffer.allocate(2 + monitors.size * 13).order(ByteOrder.LITTLE_ENDIAN)
            buf.put(current.toByte())
            buf.put(monitors.size.toByte())
            for (m in monitors) {
                buf.put(m.index.toByte())
                buf.putInt(m.x)
                buf.putInt(m.y)
                buf.putShort(m.w.toShort())
                buf.putShort(m.h.toShort())
            }
            return buf.array()
        }
    }

    data class SelectDisplay(val index: Int) : Message() {
        override val type: Int = Wire.SELECT_DISPLAY
        override fun body(): ByteArray = byteArrayOf(index.toByte())
    }

    data class PairGrant(val name: String, val hostId: ByteArray, val key: ByteArray) : Message() {
        override val type: Int = Wire.PAIR_GRANT
        override fun body(): ByteArray {
            val raw = name.toByteArray(StandardCharsets.UTF_8)
            val buf = ByteBuffer.allocate(2 + raw.size + 48).order(ByteOrder.LITTLE_ENDIAN)
            buf.putShort(raw.size.toShort())
            buf.put(raw)
            buf.put(hostId)
            buf.put(key)
            return buf.array()
        }

        override fun equals(other: Any?): Boolean {
            if (this === other) return true
            if (other !is PairGrant) return false
            return name == other.name && hostId.contentEquals(other.hostId) && key.contentEquals(other.key)
        }

        override fun hashCode(): Int = name.hashCode() xor hostId.contentHashCode() xor key.contentHashCode()
    }

    data class PairAuth(val hostId: ByteArray, val key: ByteArray) : Message() {
        override val type: Int = Wire.PAIR_AUTH
        override fun body(): ByteArray {
            val buf = ByteBuffer.allocate(48)
            buf.put(hostId)
            buf.put(key)
            return buf.array()
        }

        override fun equals(other: Any?): Boolean {
            if (this === other) return true
            if (other !is PairAuth) return false
            return hostId.contentEquals(other.hostId) && key.contentEquals(other.key)
        }

        override fun hashCode(): Int = hostId.contentHashCode() xor key.contentHashCode()
    }

    data class Geometry(val width: Int, val height: Int) : Message() {
        override val type: Int = Wire.GEOMETRY
        override fun body(): ByteArray {
            val buf = ByteBuffer.allocate(4).order(ByteOrder.LITTLE_ENDIAN)
            buf.putShort(width.toShort())
            buf.putShort(height.toShort())
            return buf.array()
        }
    }

    data class VideoHello(val token: ByteArray) : Message() {
        override val type: Int = Wire.VIDEO_HELLO
        override fun body(): ByteArray {
            require(token.size == 16)
            return token
        }

        override fun equals(other: Any?): Boolean {
            if (this === other) return true
            if (other !is VideoHello) return false
            return token.contentEquals(other.token)
        }

        override fun hashCode(): Int = token.contentHashCode()
    }

    data class Frame(
        val seq: Long,
        val captureUnixNano: Long,
        val flags: Int,
        val annexB: ByteArray
    ) : Message() {
        override val type: Int = Wire.FRAME
        override fun body(): ByteArray {
            val buf = ByteBuffer.allocate(4 + 8 + 1 + annexB.size).order(ByteOrder.LITTLE_ENDIAN)
            buf.putInt(seq.toInt())
            buf.putLong(captureUnixNano)
            buf.put(flags.toByte())
            buf.put(annexB)
            return buf.array()
        }

        val idr: Boolean get() = flags and 1 != 0

        override fun equals(other: Any?): Boolean {
            if (this === other) return true
            if (other !is Frame) return false
            return seq == other.seq &&
                captureUnixNano == other.captureUnixNano &&
                flags == other.flags &&
                annexB.contentEquals(other.annexB)
        }

        override fun hashCode(): Int {
            var r = seq.hashCode()
            r = 31 * r + captureUnixNano.hashCode()
            r = 31 * r + flags
            r = 31 * r + annexB.contentHashCode()
            return r
        }
    }

    data class LogLine(val text: String) : Message() {
        override val type: Int = Wire.LOG
        override fun body(): ByteArray {
            val raw = text.encodeToByteArray()
            val n = raw.size.coerceAtMost(1024)
            val buf = ByteBuffer.allocate(2 + n).order(ByteOrder.LITTLE_ENDIAN)
            buf.putShort(n.toShort())
            buf.put(raw, 0, n)
            return buf.array()
        }
    }

    data class HostKeyboard(val show: Boolean) : Message() {
        override val type: Int = Wire.HOST_KEYBOARD
        override fun body(): ByteArray = byteArrayOf(if (show) 1 else 0)
    }

    data class Audio(
        val seq: Long,
        val rate: Int,
        val channels: Int,
        val codec: Int,
        val pcm: ByteArray
    ) : Message() {
        override val type: Int = Wire.AUDIO
        override fun body(): ByteArray {
            val buf = ByteBuffer.allocate(10 + pcm.size).order(ByteOrder.LITTLE_ENDIAN)
            buf.putInt(seq.toInt())
            buf.putInt(rate)
            buf.put(channels.toByte())
            buf.put(codec.toByte())
            buf.put(pcm)
            return buf.array()
        }

        companion object {
            const val CODEC_PCM = 0
            const val CODEC_OPUS = 1
        }
    }

    companion object {
        fun parse(bytes: ByteArray): Message {
            val (type, body) = Wire.decodeFrame(bytes)
            return parse(type, body)
        }

        fun parse(type: Int, body: ByteArray): Message {
            val buf = ByteBuffer.wrap(body).order(ByteOrder.LITTLE_ENDIAN)
            return when (type) {
                Wire.CLIENT_HELLO -> {
                    val version = buf.get().toInt() and 0xFF
                    val nameLen = buf.short.toInt() and 0xFFFF
                    val nameBytes = ByteArray(nameLen)
                    buf.get(nameBytes)
                    ClientHello(version, String(nameBytes, StandardCharsets.UTF_8))
                }
                Wire.SERVER_HELLO -> {
                    val version = buf.get().toInt() and 0xFF
                    val w = buf.short.toInt() and 0xFFFF
                    val h = buf.short.toInt() and 0xFFFF
                    val port = buf.short.toInt() and 0xFFFF
                    ServerHello(version, w, h, port)
                }
                Wire.AUTH -> Auth(String(body, StandardCharsets.US_ASCII))
                Wire.AUTH_OK -> AuthOk(body.copyOf(16))
                Wire.AUTH_FAIL -> AuthFail(buf.get().toInt() and 0xFF)
                Wire.PING -> Ping(buf.long)
                Wire.PONG -> Pong(buf.long, buf.long)
                Wire.POINTER -> {
                    val x = buf.short.toInt() and 0xFFFF
                    val y = buf.short.toInt() and 0xFFFF
                    val buttons = buf.get().toInt() and 0xFF
                    val wheel = buf.short.toInt()
                    Pointer(x, y, buttons, wheel)
                }
                Wire.KEY -> {
                    val hid = buf.short.toInt() and 0xFFFF
                    val action = buf.get().toInt() and 0xFF
                    val mods = buf.get().toInt() and 0xFF
                    Key(hid, action, mods)
                }
                Wire.TEXT -> {
                    val n = buf.int
                    val raw = ByteArray(n)
                    buf.get(raw)
                    Text(String(raw, StandardCharsets.UTF_8))
                }
                Wire.BYE -> Bye
                Wire.REQUEST_KEYFRAME -> RequestKeyframe
                Wire.QUALITY -> {
                    val mode = buf.get().toInt() and 0xFF
                    if (buf.remaining() >= 3) {
                        val fps = buf.get().toInt() and 0xFF
                        val maxW = buf.short.toInt() and 0xFFFF
                        Quality(maxW, fps)
                    } else {
                        when (mode) {
                            0 -> Quality(960, 15)
                            2 -> Quality(960, 45)
                            else -> Quality(1280, 24)
                        }
                    }
                }
                Wire.GEOMETRY -> {
                    val w = buf.short.toInt() and 0xFFFF
                    val h = buf.short.toInt() and 0xFFFF
                    Geometry(w, h)
                }
                Wire.DISPLAYS -> {
                    val current = buf.get().toInt() and 0xFF
                    val n = buf.get().toInt() and 0xFF
                    val list = ArrayList<Monitor>(n)
                    repeat(n) {
                        val index = buf.get().toInt() and 0xFF
                        val x = buf.int
                        val y = buf.int
                        val w = buf.short.toInt() and 0xFFFF
                        val h = buf.short.toInt() and 0xFFFF
                        list.add(Monitor(index, x, y, w, h))
                    }
                    Displays(current, list)
                }
                Wire.SELECT_DISPLAY -> SelectDisplay(buf.get().toInt() and 0xFF)
                Wire.PAIR_GRANT -> {
                    val n = buf.short.toInt() and 0xFFFF
                    val raw = ByteArray(n)
                    buf.get(raw)
                    val hostId = ByteArray(16)
                    val key = ByteArray(32)
                    buf.get(hostId)
                    buf.get(key)
                    PairGrant(String(raw, StandardCharsets.UTF_8), hostId, key)
                }
                Wire.PAIR_AUTH -> {
                    val hostId = ByteArray(16)
                    val key = ByteArray(32)
                    buf.get(hostId)
                    buf.get(key)
                    PairAuth(hostId, key)
                }
                Wire.VIDEO_HELLO -> VideoHello(body.copyOf(16))
                Wire.FRAME -> {
                    val seq = buf.int.toLong() and 0xFFFF_FFFFL
                    val ts = buf.long
                    val flags = buf.get().toInt() and 0xFF
                    val annex = ByteArray(body.size - 13)
                    buf.get(annex)
                    Frame(seq, ts, flags, annex)
                }
                Wire.AUDIO -> {
                    val seq = buf.int.toLong() and 0xFFFF_FFFFL
                    val rate = buf.int
                    val channels = buf.get().toInt() and 0xFF
                    val codec = buf.get().toInt() and 0xFF
                    val pcm = ByteArray(body.size - 10)
                    buf.get(pcm)
                    Audio(seq, rate, channels, codec, pcm)
                }
                Wire.LOG -> {
                    val n = buf.short.toInt() and 0xFFFF
                    val raw = ByteArray(n)
                    buf.get(raw)
                    LogLine(String(raw, StandardCharsets.UTF_8))
                }
                Wire.HOST_KEYBOARD -> HostKeyboard(body.isNotEmpty() && body[0].toInt() != 0)
                else -> throw IllegalArgumentException("unknown type $type")
            }
        }
    }
}
