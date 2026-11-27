package ru.ryadom.client.session

import ru.ryadom.client.audio.OpusDecoder
import ru.ryadom.client.proto.Message
import ru.ryadom.client.proto.Wire
import java.io.IOException
import java.net.InetSocketAddress
import java.net.Socket
import java.util.concurrent.ArrayBlockingQueue
import java.util.concurrent.LinkedBlockingQueue
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicLong
import java.util.concurrent.atomic.AtomicReference

class SessionClient(
    private val listener: Listener
) {
    interface Listener {
        fun onStatus(text: String)
        fun onAuthFail(attemptsLeft: Int)
        fun onAuthed(hello: Message.ServerHello)
        fun onGeometry(width: Int, height: Int)
        fun onDisplays(current: Int, monitors: List<Message.Monitor>)
        fun onPaired(name: String, hostId: ByteArray, key: ByteArray)
        fun onRtt(ms: Long)
        fun onFrame(frame: Message.Frame)
        fun onAudio(pcm: ByteArray)
        fun onLogLine(text: String)
        fun onClosed(reason: String, generation: Int)
    }

    private val running = AtomicBoolean(false)
    private val generation = AtomicInteger(0)
    private val gate = Any()
    private val writerQ = LinkedBlockingQueue<Message>(256)
    private val opusQ = ArrayBlockingQueue<ByteArray>(16)
    private val latestPointer = AtomicReference<Message.Pointer?>(null)
    private val lastRttMs = AtomicLong(-1)

    @Volatile private var control: Socket? = null
    @Volatile private var video: Socket? = null
    @Volatile private var threads: List<Thread> = emptyList()
    @Volatile var endpointHost: String = ""
        private set
    @Volatile var endpointPort: Int = 0
        private set

    fun generation(): Int = generation.get()

    fun connect(
        host: String,
        port: Int,
        pin: String,
        deviceName: String,
        pairHostId: ByteArray? = null,
        pairKey: ByteArray? = null
    ) {
        halt()
        val gen = generation.get()
        running.set(true)
        endpointHost = host
        endpointPort = port
        val t = Thread({
            try {
                handshake(gen, host, port, pin, deviceName, pairHostId, pairKey)
            } catch (e: Exception) {
                fail(gen, e)
            }
        }, "ryadom-connect")
        t.isDaemon = true
        t.start()
        threads = listOf(t)
    }

    fun send(msg: Message) {
        if (!running.get()) return
        if (msg is Message.Pointer && msg.wheel == 0) {
            latestPointer.set(msg)
            return
        }
        if (!writerQ.offer(msg)) {
            writerQ.poll()
            writerQ.offer(msg)
        }
    }

    fun sendPointerImmediate(msg: Message.Pointer) {
        latestPointer.set(null)
        if (!writerQ.offer(msg)) {
            writerQ.poll()
            writerQ.offer(msg)
        }
    }

    fun disconnect(reason: String = "disconnect") {
        val closedGen = halt(notify = true)
        if (closedGen >= 0) listener.onClosed(reason, closedGen)
    }

    private fun halt(notify: Boolean = false): Int {
        val closedGen = synchronized(gate) {
            val alive = running.get() || control != null || video != null
            val gen = generation.incrementAndGet()
            running.set(false)
            closeSockets()
            if (notify && alive) gen else -1
        }
        writerQ.clear()
        latestPointer.set(null)
        opusQ.clear()
        return closedGen
    }

    private fun closeSockets() {
        try {
            control?.getOutputStream()?.let { Wire.writeFrame(it, Wire.BYE, ByteArray(0)) }
        } catch (_: Exception) {
        }
        try {
            control?.close()
        } catch (_: Exception) {
        }
        try {
            video?.close()
        } catch (_: Exception) {
        }
        control = null
        video = null
    }

    private fun handshake(
        gen: Int,
        host: String,
        port: Int,
        pin: String,
        deviceName: String,
        pairHostId: ByteArray?,
        pairKey: ByteArray?
    ) {
        listener.onStatus("Подключение…")
        val sock = Socket()
        sock.tcpNoDelay = true
        sock.connect(InetSocketAddress(host, port), 8000)
        sock.tcpNoDelay = true
        control = sock
        val out = sock.getOutputStream()
        val inp = sock.getInputStream()

        val name = deviceName.encodeToByteArray().let { raw ->
            if (raw.size <= 64) deviceName else {
                var cut = deviceName
                while (cut.encodeToByteArray().size > 64 && cut.isNotEmpty()) {
                    cut = cut.dropLast(1)
                }
                cut
            }
        }
        Wire.writeFrame(out, Wire.CLIENT_HELLO, Message.ClientHello(1, name.ifEmpty { "phone" }).body())

        val (tHello, bHello) = Wire.readFrame(inp)
        val hello = Message.parse(tHello, bHello)
        if (hello !is Message.ServerHello || hello.version != 1) {
            throw IOException("неверная версия сервера")
        }
        listener.onStatus(if (pairKey != null) "Сопряжение…" else "Авторизация…")
        if (pairHostId != null && pairKey != null) {
            Wire.writeFrame(out, Wire.PAIR_AUTH, Message.PairAuth(pairHostId, pairKey).body())
        } else {
            Wire.writeFrame(out, Wire.AUTH, Message.Auth(pin).body())
        }

        while (running.get() && generation.get() == gen) {
            val (t, body) = Wire.readFrame(inp)
            when (val msg = Message.parse(t, body)) {
                is Message.AuthFail -> {
                    listener.onAuthFail(msg.attemptsLeft)
                    halt()
                    return
                }
                is Message.AuthOk -> {
                    if (generation.get() != gen) return
                    openVideo(host, hello.videoPort, msg.token)
                    listener.onAuthed(hello)
                    startLoops(gen, hello)
                    return
                }
                is Message.Bye -> {
                    throw IOException("сервер закрыл соединение")
                }
                else -> {}
            }
        }
    }

    private fun openVideo(host: String, videoPort: Int, token: ByteArray) {
        val vs = Socket()
        vs.tcpNoDelay = true
        vs.connect(InetSocketAddress(host, videoPort), 8000)
        vs.tcpNoDelay = true
        video = vs
        Wire.writeFrame(vs.getOutputStream(), Wire.VIDEO_HELLO, Message.VideoHello(token).body())
    }

    private fun startLoops(gen: Int, hello: Message.ServerHello) {
        val writer = Thread({ writerLoop(gen) }, "ryadom-write")
        val controlReader = Thread({ controlReadLoop(gen) }, "ryadom-ctrl")
        val videoReader = Thread({ videoReadLoop(gen) }, "ryadom-video")
        val pinger = Thread({ pingLoop(gen) }, "ryadom-ping")
        val opus = Thread({ opusLoop(gen) }, "ryadom-opus")
        val extra = listOf(writer, controlReader, videoReader, pinger, opus)
        extra.forEach {
            it.isDaemon = true
            it.start()
        }
        threads = threads + extra
        listener.onStatus("Экран ${hello.screenW}×${hello.screenH}")
    }

    private fun writerLoop(gen: Int) {
        val out = control?.getOutputStream() ?: return
        while (running.get() && generation.get() == gen) {
            val first = writerQ.poll(1, TimeUnit.MILLISECONDS)
            if (first != null && !writeMsg(gen, out, first)) return
            while (true) {
                val more = writerQ.poll() ?: break
                if (!writeMsg(gen, out, more)) return
            }
            val ptr = latestPointer.getAndSet(null)
            if (ptr != null && !writeMsg(gen, out, ptr)) return
        }
    }

    private fun writeMsg(gen: Int, out: java.io.OutputStream, msg: Message): Boolean {
        val outgoing = if (msg is Message.Ping) Message.Ping(System.nanoTime()) else msg
        return try {
            Wire.writeFrame(out, outgoing.type, outgoing.body())
            true
        } catch (e: Exception) {
            fail(gen, e)
            false
        }
    }

    private fun controlReadLoop(gen: Int) {
        val inp = control?.getInputStream() ?: return
        try {
            while (running.get() && generation.get() == gen) {
                val (t, body) = Wire.readFrame(inp)
                val msg = parseQuiet(t, body) ?: continue
                when (msg) {
                    is Message.Pong -> {
                        val now = System.nanoTime()
                        val rtt = (now - msg.clientUnixNano) / 1_000_000L
                        lastRttMs.set(rtt)
                        listener.onRtt(rtt)
                    }
                    is Message.Geometry -> listener.onGeometry(msg.width, msg.height)
                    is Message.Displays -> listener.onDisplays(msg.current, msg.monitors)
                    is Message.PairGrant -> listener.onPaired(msg.name, msg.hostId, msg.key)
                    is Message.LogLine -> listener.onLogLine(msg.text)
                    is Message.Bye -> {
                        fail(gen, IOException("сервер отправил Bye"))
                        return
                    }
                    else -> {}
                }
            }
        } catch (e: Exception) {
            fail(gen, e)
        }
    }

    private fun videoReadLoop(gen: Int) {
        val inp = video?.getInputStream() ?: return
        try {
            while (running.get() && generation.get() == gen) {
                val (t, body) = Wire.readFrame(inp)
                val msg = parseQuiet(t, body) ?: continue
                when (msg) {
                    is Message.Frame -> listener.onFrame(msg)
                    is Message.Audio -> {
                        if (msg.rate == 48000 && msg.channels == 2 && msg.pcm.isNotEmpty()) {
                            when (msg.codec) {
                                Message.Audio.CODEC_OPUS -> {
                                    if (!opusQ.offer(msg.pcm)) {
                                        opusQ.poll()
                                        opusQ.offer(msg.pcm)
                                    }
                                }
                                else -> listener.onAudio(msg.pcm)
                            }
                        }
                    }
                    else -> {}
                }
            }
        } catch (e: Exception) {
            fail(gen, e)
        }
    }

    private fun opusLoop(gen: Int) {
        try {
            while (running.get() && generation.get() == gen) {
                val pkt = opusQ.poll(200, TimeUnit.MILLISECONDS) ?: continue
                val pcm = OpusDecoder.decode(pkt) ?: continue
                if (pcm.isNotEmpty() && generation.get() == gen) listener.onAudio(pcm)
            }
        } finally {
            opusQ.clear()
            OpusDecoder.release()
        }
    }

    private fun pingLoop(gen: Int) {
        while (running.get() && generation.get() == gen) {
            val now = System.nanoTime()
            send(Message.Ping(now))
            try {
                Thread.sleep(1000)
            } catch (_: InterruptedException) {
                return
            }
        }
    }

    private fun parseQuiet(type: Int, body: ByteArray): Message? {
        return try {
            Message.parse(type, body)
        } catch (_: IllegalArgumentException) {
            null
        } catch (_: Exception) {
            null
        }
    }

    private fun fail(gen: Int, e: Exception) {
        val notify = synchronized(gate) {
            if (generation.get() != gen) return
            val was = running.getAndSet(false)
            closeSockets()
            was
        }
        if (notify) listener.onClosed(e.message ?: "соединение закрыто", gen)
    }
}
