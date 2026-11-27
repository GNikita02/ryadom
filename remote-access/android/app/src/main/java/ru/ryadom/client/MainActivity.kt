package ru.ryadom.client

import android.content.pm.ActivityInfo
import android.content.pm.PackageManager
import android.content.res.Configuration
import android.media.AudioManager
import android.os.Build
import android.os.Bundle
import android.graphics.SurfaceTexture
import android.view.Gravity
import android.view.InputDevice
import android.view.InputEvent
import android.view.KeyEvent
import android.view.MotionEvent
import android.view.TextureView
import android.view.View
import android.view.inputmethod.InputMethodManager
import android.view.ViewGroup
import android.widget.AdapterView
import android.widget.BaseAdapter
import android.widget.LinearLayout
import android.widget.Spinner
import android.widget.TextView
import android.widget.Toast
import androidx.appcompat.app.AppCompatActivity
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat
import com.google.android.material.button.MaterialButton
import ru.ryadom.client.audio.PcmPlayer
import ru.ryadom.client.databinding.ActivityMainBinding
import ru.ryadom.client.input.HidMap
import ru.ryadom.client.input.PointerController
import ru.ryadom.client.input.RemoteInputConnection
import ru.ryadom.client.log.AppLog
import ru.ryadom.client.net.HostDiscovery
import ru.ryadom.client.proto.Hid
import ru.ryadom.client.proto.Message
import ru.ryadom.client.session.PairStore
import ru.ryadom.client.session.SavedHost
import ru.ryadom.client.session.SessionClient
import ru.ryadom.client.video.H264Decoder

class MainActivity : AppCompatActivity(), SessionClient.Listener, RemoteInputConnection.KeySink {
    private lateinit var binding: ActivityMainBinding
    private lateinit var session: SessionClient
    private lateinit var discovery: HostDiscovery
    private val decoder = H264Decoder()
    private val speaker = PcmPlayer()
    private var soundOn = true

    private var pictureW = 0
    private var pictureH = 0
    private var pictureMaxW = 960
    private var pictureFps = 45
    private var applyingMenu = false
    private var keyboardOn = false
    private var cinema = false
    private var sticky = 0
    private var sessionOn = false
    private var pairing = false
    private var activeHostId = ""
    private var hostKbOn = false
    private var switching = false
    private var applyingHost = false
    private var hostChoices: List<SavedHost> = emptyList()
    private var monitors: List<Message.Monitor> = emptyList()
    private var displayIx = 0
    private lateinit var pairs: PairStore
    private lateinit var pointer: PointerController
    private var videoSurface: android.view.Surface? = null
    private val seenDevices = HashSet<Int>()
    private val logListener: (List<String>) -> Unit = { lines ->
        runOnUiThread { showLogLines(lines) }
    }

    private val widths = intArrayOf(720, 960, 1080, 1280, 1440, 1600, 1920)
    private val rates = intArrayOf(15, 24, 30, 45, 60)
    private val stickyButtons = HashMap<Int, MaterialButton>()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        binding = ActivityMainBinding.inflate(layoutInflater)
        setContentView(binding.root)
        volumeControlStream = AudioManager.STREAM_MUSIC
        session = SessionClient(this)
        pairs = PairStore(this)
        discovery = HostDiscovery(this) { hosts ->
            binding.hostList.removeAllViews()
            for (h in hosts) {
                binding.hostList.addView(makeFocusRow("${h.name}\n${h.host}:${h.port}") {
                    binding.fieldHost.setText(h.host)
                    binding.fieldPort.setText(h.port.toString())
                })
            }
            wireConnectFocus()
        }

        binding.btnDiscover.setOnClickListener { discovery.start() }
        binding.btnConnect.setOnClickListener { connect() }
        binding.btnDisplay.setOnClickListener { nextDisplay() }
        refreshPaired()
        binding.btnDisconnect.setOnClickListener { leaveSession("отключено") }
        binding.btnSound.setOnClickListener { toggleSound() }
        binding.btnCinema.setOnClickListener { setCinema(true) }
        speaker.start()
        bindPictureMenus()
        bindHostSpin()
        binding.btnKeyboard.setOnClickListener { toggleKeyboard() }
        binding.btnKeyboard.alpha = 0.55f
        binding.btnHostKeyboard.setOnClickListener { toggleHostKeyboard() }
        binding.btnHostKeyboard.alpha = 0.55f
        binding.btnLog.setOnClickListener { openLog() }
        binding.btnLogConnect.setOnClickListener { openLog() }
        binding.btnLogClose.setOnClickListener { hideLog() }
        if (!hasTouchScreen()) {
            listOf(
                binding.btnDisplay,
                binding.qualitySpin,
                binding.fpsSpin,
                binding.hostSpin,
                binding.btnKeyboard,
                binding.btnHostKeyboard,
                binding.btnLog,
                binding.btnCinema,
                binding.btnSound,
                binding.btnDisconnect
            ).forEach { it.isFocusableInTouchMode = true }
        }
        AppLog.watch(logListener)

        pointer = PointerController(
            sendImmediate = { session.sendPointerImmediate(it) },
            sendMove = { session.send(it) },
            onTap = { if (keyboardOn) hideIme() },
            onPoint = { x, y, show -> placeCursor(x, y, show) }
        )
        decoder.onConfigured = { session.send(Message.RequestKeyframe) }
        decoder.onError = {
            AppLog.e(it)
            session.send(Message.RequestKeyframe)
        }
        binding.surface.isOpaque = false
        binding.surface.setOnTouchListener(pointer)
        binding.surface.setOnHoverListener { v, ev ->
            if (!sessionOn) return@setOnHoverListener false
            noteDevice(ev)
            pointer.onHover(v, ev)
        }
        binding.surface.setOnGenericMotionListener { v, ev ->
            if (!sessionOn) return@setOnGenericMotionListener false
            noteDevice(ev)
            pointer.onGeneric(v, ev)
        }
        binding.surface.surfaceTextureListener = object : TextureView.SurfaceTextureListener {
            override fun onSurfaceTextureAvailable(st: SurfaceTexture, width: Int, height: Int) {
                bindVideoSurface(st)
            }

            override fun onSurfaceTextureSizeChanged(st: SurfaceTexture, width: Int, height: Int) {}

            override fun onSurfaceTextureDestroyed(st: SurfaceTexture): Boolean {
                decoder.setSurface(null)
                videoSurface?.release()
                videoSurface = null
                return true
            }

            override fun onSurfaceTextureUpdated(st: SurfaceTexture) {}
        }

        binding.imeField.factory = { base, _ ->
            RemoteInputConnection(base, this, { sticky }, { clearStickies() })
        }

        buildKeyBar()
        showConnect("Готово")
    }

    override fun onStop() {
        super.onStop()
        if (sessionOn) {
            leaveSession("onStop")
        }
    }

    override fun onDestroy() {
        binding.cursor.removeCallbacks(hideCursor)
        AppLog.unwatch(logListener)
        discovery.stop()
        decoder.release()
        speaker.stop()
        session.disconnect("destroy")
        super.onDestroy()
    }

    @Deprecated("Use OnBackPressedDispatcher")
    override fun onBackPressed() {
        if (binding.logPanel.visibility == View.VISIBLE) {
            hideLog()
            return
        }
        if (cinema) {
            setCinema(false)
            return
        }
        if (sessionOn) return
        super.onBackPressed()
    }

    override fun dispatchGenericMotionEvent(event: MotionEvent): Boolean {
        if (sessionOn && (
                event.isFromSource(InputDevice.SOURCE_GAMEPAD) ||
                    event.isFromSource(InputDevice.SOURCE_JOYSTICK)
                )
        ) {
            noteDevice(event)
            pointer.onGeneric(binding.surface, event)
            return true
        }
        return super.dispatchGenericMotionEvent(event)
    }

    override fun dispatchKeyEvent(event: KeyEvent): Boolean {
        if (isVolumeKey(event.keyCode)) return super.dispatchKeyEvent(event)
        if (!sessionOn) return super.dispatchKeyEvent(event)
        noteDevice(event)
        if (isGamepad(event)) {
            return handleGamepadKey(event)
        }
        if (isHardwareKeyboard(event)) {
            return handleHardwareKey(event)
        }
        if (event.deviceId < 0 && keyboardOn) {
            return super.dispatchKeyEvent(event)
        }
        val unicode = event.unicodeChar
        val mods = HidMap.modsFromMeta(event.metaState) or sticky
        val combo = mods and (Hid.MOD_CTRL or Hid.MOD_ALT or Hid.MOD_META)
        if (unicode != 0 && combo == 0 && event.action == KeyEvent.ACTION_DOWN) {
            session.send(Message.Text(unicode.toChar().toString()))
            return true
        }
        if (HidMap.isModifier(event.keyCode)) {
            val action = if (event.action == KeyEvent.ACTION_DOWN) Hid.ACTION_DOWN else Hid.ACTION_UP
            session.send(Message.Key(0, action, HidMap.modsFromMeta(event.metaState)))
            return true
        }
        val hid = HidMap.fromKeyCode(event.keyCode)
        if (hid != null) {
            val action = if (event.action == KeyEvent.ACTION_DOWN) Hid.ACTION_DOWN else Hid.ACTION_UP
            session.send(Message.Key(hid, action, mods))
            if (event.action == KeyEvent.ACTION_UP) clearStickies()
            return true
        }
        return super.dispatchKeyEvent(event)
    }

    override fun onConfigurationChanged(newConfig: Configuration) {
        super.onConfigurationChanged(newConfig)
        sizeSurface()
    }

    private fun connect() {
        val host = binding.fieldHost.text?.toString()?.trim().orEmpty()
        val port = binding.fieldPort.text?.toString()?.toIntOrNull() ?: 49500
        val pin = binding.fieldPin.text?.toString()?.trim().orEmpty()
        if (host.isEmpty()) {
            binding.status.text = "Укажите адрес"
            return
        }
        if (pin.length != 6 || pin.any { !it.isDigit() }) {
            binding.status.text = "PIN — 6 цифр"
            return
        }
        pairing = false
        activeHostId = ""
        AppLog.i("подключение $host:$port")
        session.connect(host, port, pin, deviceName())
    }

    private fun connectPaired(saved: SavedHost) {
        pairing = true
        activeHostId = saved.hostId
        selectPicture(saved.maxW, saved.fps)
        binding.fieldHost.setText(saved.host)
        binding.fieldPort.setText(saved.port.toString())
        AppLog.i("сопряжение ${saved.name} ${saved.host}:${saved.port} ${saved.maxW}px ${saved.fps}к/с")
        session.connect(saved.host, saved.port, "", deviceName(), saved.hostId.unhex(), saved.pairKey.unhex())
        refreshHostSpin()
    }

    private fun deviceName(): String = (Build.MODEL ?: "phone").trim().ifEmpty { "phone" }

    private fun nextDisplay() {
        if (monitors.size < 2) return
        val next = (displayIx + 1) % monitors.size
        session.send(Message.SelectDisplay(next))
    }

    private fun applyOrientation(w: Int, h: Int) {
        if (w <= 0 || h <= 0) return
        val want = if (w >= h) {
            ActivityInfo.SCREEN_ORIENTATION_LANDSCAPE
        } else {
            ActivityInfo.SCREEN_ORIENTATION_PORTRAIT
        }
        if (requestedOrientation != want) {
            requestedOrientation = want
        }
    }

    private fun refreshPaired() {
        val saved = pairs.all()
        binding.pairedList.removeAllViews()
        binding.pairedTitle.visibility = if (saved.isEmpty()) View.GONE else View.VISIBLE
        for (item in saved) {
            binding.pairedList.addView(
                makeFocusRow("${item.name}\n${item.host}:${item.port}\n${item.maxW} px, ${item.fps} к/с") {
                    connectPaired(item)
                }
            )
        }
        refreshHostSpin()
        wireConnectFocus()
    }

    private fun makeFocusRow(text: String, onPick: () -> Unit): TextView {
        val row = TextView(this)
        row.id = View.generateViewId()
        row.setTextColor(getColor(R.color.text))
        row.textSize = 16f
        val pad = (12 * resources.displayMetrics.density).toInt()
        row.setPadding(pad, pad, pad, pad)
        row.text = text
        row.setBackgroundResource(R.drawable.focus_row)
        row.isFocusable = true
        row.isFocusableInTouchMode = !hasTouchScreen()
        row.setOnClickListener { onPick() }
        return row
    }

    private fun hasTouchScreen(): Boolean =
        packageManager.hasSystemFeature(PackageManager.FEATURE_TOUCHSCREEN)

    private fun wireConnectFocus() {
        val chain = ArrayList<View>()
        for (i in 0 until binding.pairedList.childCount) chain.add(binding.pairedList.getChildAt(i))
        chain.add(binding.btnDiscover)
        for (i in 0 until binding.hostList.childCount) chain.add(binding.hostList.getChildAt(i))
        chain.add(binding.fieldHost)
        chain.add(binding.fieldPort)
        chain.add(binding.fieldPin)
        chain.add(binding.btnConnect)
        chain.add(binding.btnLogConnect)
        val tv = !hasTouchScreen()
        for (i in chain.indices) {
            val view = chain[i]
            view.isFocusable = true
            if (tv) view.isFocusableInTouchMode = true
            if (i > 0) view.nextFocusUpId = chain[i - 1].id
            if (i + 1 < chain.size) view.nextFocusDownId = chain[i + 1].id
        }
    }

    private fun setCinema(on: Boolean) {
        cinema = on
        binding.topBarRow.visibility = if (on) View.GONE else View.VISIBLE
        val controller = WindowInsetsControllerCompat(window, window.decorView)
        if (on) {
            WindowCompat.setDecorFitsSystemWindows(window, false)
            controller.hide(WindowInsetsCompat.Type.systemBars())
            controller.systemBarsBehavior =
                WindowInsetsControllerCompat.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
            Toast.makeText(this, "Назад вернёт панель", Toast.LENGTH_SHORT).show()
        } else {
            controller.show(WindowInsetsCompat.Type.systemBars())
            WindowCompat.setDecorFitsSystemWindows(window, true)
        }
        binding.videoHolder.post { sizeSurface() }
    }

    private fun bindHostSpin() {
        binding.hostSpin.onItemSelectedListener = object : AdapterView.OnItemSelectedListener {
            override fun onItemSelected(parent: AdapterView<*>?, view: View?, position: Int, id: Long) {
                if (applyingHost || !sessionOn) return
                val picked = hostChoices.getOrNull(position) ?: return
                if (picked.hostId == activeHostId) return
                switchHost(picked)
            }

            override fun onNothingSelected(parent: AdapterView<*>?) {}
        }
        refreshHostSpin()
    }

    private fun refreshHostSpin() {
        if (!::binding.isInitialized) return
        hostChoices = pairs.all()
        binding.hostSpin.isEnabled = hostChoices.size > 1
        applyingHost = true
        val labels = hostChoices.map { it.name.ifEmpty { it.host } }.ifEmpty { listOf("—") }
        binding.hostSpin.adapter = MenuAdapter(binding.hostSpin, labels, labels)
        val ix = hostChoices.indexOfFirst { it.hostId == activeHostId }.coerceAtLeast(0)
        if (labels.isNotEmpty()) binding.hostSpin.setSelection(ix.coerceAtMost(labels.lastIndex), false)
        applyingHost = false
    }

    private fun switchHost(saved: SavedHost) {
        AppLog.i("смена компьютера ${saved.name} ${saved.host}")
        switching = true
        hostKbOn = false
        hideIme()
        speaker.clear()
        session.disconnect("switch")
        connectPaired(saved)
    }

    private fun leaveSession(reason: String) {
        hideIme()
        hostKbOn = false
        switching = false
        speaker.clear()
        AppLog.i("отключение: $reason")
        session.disconnect(reason)
        decoder.release()
        sessionOn = false
        showConnect(reason)
    }

    private fun toggleSound() {
        soundOn = !soundOn
        speaker.setEnabled(soundOn)
        binding.btnSound.setImageResource(if (soundOn) R.drawable.ic_volume else R.drawable.ic_volume_off)
    }

    private fun bindPictureMenus() {
        binding.qualitySpin.adapter = MenuAdapter(
            binding.qualitySpin,
            widths.map { it.toString() },
            widths.map { "$it px" }
        )
        binding.fpsSpin.adapter = MenuAdapter(
            binding.fpsSpin,
            rates.map { it.toString() },
            rates.map { "$it к/с" }
        )
        selectPicture(pictureMaxW, pictureFps)
        val listener = object : AdapterView.OnItemSelectedListener {
            override fun onItemSelected(parent: AdapterView<*>?, view: View?, position: Int, id: Long) {
                if (applyingMenu) return
                val maxW = widths[binding.qualitySpin.selectedItemPosition]
                val fps = rates[binding.fpsSpin.selectedItemPosition]
                if (maxW == pictureMaxW && fps == pictureFps) return
                pictureMaxW = maxW
                pictureFps = fps
                pairs.savePicture(activeHostId, maxW, fps)
                if (sessionOn) session.send(Message.Quality(pictureMaxW, pictureFps))
            }

            override fun onNothingSelected(parent: AdapterView<*>?) {}
        }
        binding.qualitySpin.onItemSelectedListener = listener
        binding.fpsSpin.onItemSelectedListener = listener
    }

    private fun selectPicture(maxW: Int, fps: Int) {
        val w = if (widths.contains(maxW)) maxW else widths[0]
        val f = if (rates.contains(fps)) fps else 45
        pictureMaxW = w
        pictureFps = if (rates.contains(f)) f else rates[0]
        applyingMenu = true
        binding.qualitySpin.setSelection(widths.indexOf(pictureMaxW), false)
        binding.fpsSpin.setSelection(rates.indexOf(pictureFps), false)
        applyingMenu = false
    }

    private inner class MenuAdapter(
        private val spinner: Spinner,
        private val closed: List<String>,
        private val opened: List<String>
    ) : BaseAdapter() {
        override fun getCount() = closed.size
        override fun getItem(position: Int) = closed[position]
        override fun getItemId(position: Int) = position.toLong()

        override fun getView(position: Int, convertView: View?, parent: ViewGroup): View {
            val view = convertView as? TextView
                ?: layoutInflater.inflate(R.layout.spinner_item, parent, false) as TextView
            view.text = closed[position]
            return view
        }

        override fun getDropDownView(position: Int, convertView: View?, parent: ViewGroup): View {
            val view = convertView as? TextView
                ?: layoutInflater.inflate(R.layout.spinner_dropdown_item, parent, false) as TextView
            view.text = opened[position]
            val selected = position == spinner.selectedItemPosition
            view.setTextColor(getColor(if (selected) R.color.teal else R.color.text))
            view.setBackgroundResource(
                if (selected) R.drawable.spinner_item_selected else android.R.color.transparent
            )
            return view
        }
    }

    private fun toggleHostKeyboard() {
        hostKbOn = !hostKbOn
        session.send(Message.HostKeyboard(hostKbOn))
        binding.btnHostKeyboard.alpha = if (hostKbOn) 1f else 0.55f
        AppLog.i(if (hostKbOn) "клавиатура компьютера вкл" else "клавиатура компьютера выкл")
    }

    private fun openLog() {
        binding.logPanel.visibility = View.VISIBLE
        showLogLines(AppLog.snapshot())
        binding.btnLogClose.requestFocus()
    }

    private fun hideLog() {
        binding.logPanel.visibility = View.GONE
        binding.btnLogClose.clearFocus()
    }

    private fun showLogLines(lines: List<String>) {
        binding.logBody.text = lines.joinToString("\n")
        binding.logScroll.post { binding.logScroll.fullScroll(View.FOCUS_DOWN) }
    }

    private fun noteDevice(event: InputEvent) {
        val id = event.deviceId
        if (id < 0 || !seenDevices.add(id)) return
        val name = event.device?.name ?: "id=$id"
        AppLog.i("устройство $name")
    }

    private fun isVolumeKey(code: Int): Boolean {
        return code == KeyEvent.KEYCODE_VOLUME_UP ||
            code == KeyEvent.KEYCODE_VOLUME_DOWN ||
            code == KeyEvent.KEYCODE_VOLUME_MUTE
    }

    private fun isHardwareKeyboard(event: KeyEvent): Boolean {
        if (event.deviceId < 0) return false
        if (event.isFromSource(InputDevice.SOURCE_GAMEPAD) || event.isFromSource(InputDevice.SOURCE_JOYSTICK)) {
            return false
        }
        return event.isFromSource(InputDevice.SOURCE_KEYBOARD)
    }

    private fun isGamepad(event: KeyEvent): Boolean {
        return event.isFromSource(InputDevice.SOURCE_GAMEPAD) || event.isFromSource(InputDevice.SOURCE_JOYSTICK)
    }

    private fun handleHardwareKey(event: KeyEvent): Boolean {
        if (event.repeatCount > 0 && event.action == KeyEvent.ACTION_DOWN) return true
        val mods = HidMap.modsFromMeta(event.metaState) or sticky
        if (HidMap.isModifier(event.keyCode)) {
            val action = if (event.action == KeyEvent.ACTION_DOWN) Hid.ACTION_DOWN else Hid.ACTION_UP
            session.send(Message.Key(0, action, HidMap.modsFromMeta(event.metaState)))
            return true
        }
        val hid = HidMap.fromKeyCode(event.keyCode)
        if (hid != null) {
            val action = if (event.action == KeyEvent.ACTION_DOWN) Hid.ACTION_DOWN else Hid.ACTION_UP
            session.send(Message.Key(hid, action, mods))
            if (event.action == KeyEvent.ACTION_UP) clearStickies()
            return true
        }
        if (event.action == KeyEvent.ACTION_DOWN) {
            val ch = event.unicodeChar
            if (ch != 0) {
                session.send(Message.Text(ch.toChar().toString()))
                return true
            }
        }
        return true
    }

    private fun handleGamepadKey(event: KeyEvent): Boolean {
        if (event.repeatCount > 0 && event.action == KeyEvent.ACTION_DOWN) return true
        val down = event.action == KeyEvent.ACTION_DOWN
        val up = event.action == KeyEvent.ACTION_UP
        if (!down && !up) return true
        when (event.keyCode) {
            KeyEvent.KEYCODE_BUTTON_A -> {
                pointer.clickEdge(1, down)
                return true
            }
            KeyEvent.KEYCODE_BUTTON_B -> {
                pointer.clickEdge(2, down)
                return true
            }
            KeyEvent.KEYCODE_DPAD_UP -> return sendHid(Hid.UP, down)
            KeyEvent.KEYCODE_DPAD_DOWN -> return sendHid(Hid.DOWN, down)
            KeyEvent.KEYCODE_DPAD_LEFT -> return sendHid(Hid.LEFT, down)
            KeyEvent.KEYCODE_DPAD_RIGHT -> return sendHid(Hid.RIGHT, down)
            else -> return true
        }
    }

    private fun sendHid(hid: Int, down: Boolean): Boolean {
        session.send(Message.Key(hid, if (down) Hid.ACTION_DOWN else Hid.ACTION_UP, sticky))
        if (!down) clearStickies()
        return true
    }

    private fun toggleKeyboard() {
        if (keyboardOn) hideIme() else showIme()
    }

    private fun showIme() {
        keyboardOn = true
        binding.btnKeyboard.alpha = 1f
        binding.imeField.setText("")
        binding.keyBar.visibility = View.VISIBLE
        binding.imeField.requestFocus()
        val imm = getSystemService(INPUT_METHOD_SERVICE) as InputMethodManager
        imm.showSoftInput(binding.imeField, InputMethodManager.SHOW_IMPLICIT)
    }

    private fun hideIme() {
        keyboardOn = false
        binding.btnKeyboard.alpha = 0.55f
        binding.keyBar.visibility = View.GONE
        binding.fnBar.visibility = View.GONE
        val imm = getSystemService(INPUT_METHOD_SERVICE) as InputMethodManager
        imm.hideSoftInputFromWindow(binding.imeField.windowToken, 0)
        binding.imeField.clearFocus()
    }

    private fun buildKeyBar() {
        val keys = listOf(
            "Esc" to Hid.ESCAPE,
            "Tab" to Hid.TAB,
            "Ctrl" to -1,
            "Alt" to -2,
            "Shift" to -3,
            "Win" to -4,
            "←" to Hid.LEFT,
            "↑" to Hid.UP,
            "↓" to Hid.DOWN,
            "→" to Hid.RIGHT,
            "⌫" to Hid.BACKSPACE,
            "Enter" to Hid.ENTER
        )
        for ((label, hid) in keys) {
            binding.keyBarInner.addView(makeBarKey(label, hid))
        }
        val fn = MaterialButton(this, null, com.google.android.material.R.attr.materialButtonOutlinedStyle)
        fn.text = "Fn"
        fn.setOnClickListener {
            binding.fnBar.visibility =
                if (binding.fnBar.visibility == View.VISIBLE) View.GONE else View.VISIBLE
        }
        binding.keyBarInner.addView(fn)
        for (i in 1..12) {
            binding.fnBarInner.addView(makeBarKey("F$i", 0x39 + i))
        }
    }

    private fun makeBarKey(label: String, hid: Int): MaterialButton {
        val b = MaterialButton(this, null, com.google.android.material.R.attr.materialButtonOutlinedStyle)
        b.text = label
        b.minWidth = 0
        val lp = LinearLayout.LayoutParams(
            LinearLayout.LayoutParams.WRAP_CONTENT,
            LinearLayout.LayoutParams.WRAP_CONTENT
        )
        lp.marginEnd = 6
        b.layoutParams = lp
        when (hid) {
            -1 -> bindSticky(b, Hid.MOD_CTRL)
            -2 -> bindSticky(b, Hid.MOD_ALT)
            -3 -> bindSticky(b, Hid.MOD_SHIFT)
            -4 -> bindSticky(b, Hid.MOD_META)
            else -> {
                b.setOnTouchListener { _, ev ->
                    when (ev.actionMasked) {
                        KeyEvent.ACTION_DOWN, android.view.MotionEvent.ACTION_DOWN -> {
                            session.send(Message.Key(hid, Hid.ACTION_DOWN, sticky))
                            true
                        }
                        android.view.MotionEvent.ACTION_UP, android.view.MotionEvent.ACTION_CANCEL -> {
                            session.send(Message.Key(hid, Hid.ACTION_UP, sticky))
                            clearStickies()
                            true
                        }
                        else -> true
                    }
                }
            }
        }
        return b
    }

    private fun bindSticky(b: MaterialButton, bit: Int) {
        stickyButtons[bit] = b
        b.setOnClickListener {
            sticky = sticky xor bit
            b.isChecked = sticky and bit != 0
            refreshStickyLooks()
        }
        b.isCheckable = true
    }

    private fun clearStickies() {
        sticky = 0
        refreshStickyLooks()
    }

    private fun refreshStickyLooks() {
        for ((bit, b) in stickyButtons) {
            b.isChecked = sticky and bit != 0
        }
    }

    private fun showConnect(status: String) {
        if (cinema) setCinema(false)
        binding.sessionGroup.visibility = View.GONE
        binding.connectGroup.visibility = View.VISIBLE
        binding.status.text = status
        binding.rtt.text = "— мс"
        requestedOrientation = ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED
        refreshPaired()
    }

    private fun showSession() {
        if (cinema) setCinema(false)
        binding.fieldPin.clearFocus()
        binding.fieldHost.clearFocus()
        hideIme()
        binding.imeField.setText("")
        binding.connectGroup.visibility = View.GONE
        binding.sessionGroup.visibility = View.VISIBLE
        sessionOn = true
        session.send(Message.Quality(pictureMaxW, pictureFps))
        binding.surface.post { reattachDecoder() }
        sizeSurface()
    }

    private fun reattachDecoder() {
        val texture = binding.surface.surfaceTexture ?: return
        if (videoSurface?.isValid == true) {
            decoder.setSurface(videoSurface)
            return
        }
        bindVideoSurface(texture)
    }

    private fun bindVideoSurface(texture: SurfaceTexture) {
        val surface = android.view.Surface(texture)
        videoSurface?.release()
        videoSurface = surface
        decoder.setSurface(surface)
    }

    private val hideCursor = Runnable {
        binding.cursor.visibility = View.INVISIBLE
    }

    private fun placeCursor(x: Float, y: Float, show: Boolean) {
        val c = binding.cursor
        c.removeCallbacks(hideCursor)
        if (!show) {
            c.visibility = View.INVISIBLE
            return
        }
        val half = if (c.width > 0) c.width / 2f else 7f * resources.displayMetrics.density
        c.translationX = binding.surface.left + x - half
        c.translationY = binding.surface.top + y - half
        c.visibility = View.VISIBLE
        c.postDelayed(hideCursor, CURSOR_HOLD_MS)
    }

    private fun sizeSurface() {
        val holder = binding.videoHolder
        holder.post {
            val boxW = holder.width
            val boxH = holder.height
            if (boxW <= 0 || boxH <= 0) return@post
            val w = if (pictureW > 0) pictureW else 16
            val h = if (pictureH > 0) pictureH else 9
            val byWidth = boxW to (boxW * h / w)
            val byHeight = (boxH * w / h) to boxH
            val (vw, vh) = if (byWidth.second <= boxH) byWidth else byHeight
            val lp = binding.surface.layoutParams as android.widget.FrameLayout.LayoutParams
            lp.width = vw
            lp.height = vh
            lp.gravity = Gravity.CENTER
            binding.surface.layoutParams = lp
        }
    }

    override fun onStatus(text: String) {
        runOnUiThread { binding.status.text = text }
    }

    override fun onAuthFail(attemptsLeft: Int) {
        runOnUiThread {
            switching = false
            hostKbOn = false
            sessionOn = false
            binding.connectGroup.visibility = View.VISIBLE
            binding.sessionGroup.visibility = View.GONE
            val text = when {
                pairing -> "Сопряжение устарело, введите PIN"
                attemptsLeft == 0 -> "Подождите 30 секунд"
                else -> "Неверный PIN, осталось попыток: $attemptsLeft"
            }
            binding.status.text = text
            AppLog.w("ошибка входа: $text")
            pairing = false
        }
    }

    override fun onAuthed(hello: Message.ServerHello) {
        runOnUiThread {
            if (pictureW == 0) {
                pictureW = hello.screenW
                pictureH = hello.screenH
            }
            applyOrientation(hello.screenW, hello.screenH)
            switching = false
            hostKbOn = false
            AppLog.i("вход ${hello.screenW}×${hello.screenH}")
            showSession()
            refreshHostSpin()
        }
    }

    override fun onGeometry(width: Int, height: Int) {
        runOnUiThread {
            pictureW = width
            pictureH = height
            decoder.setGeometry(width, height)
            applyOrientation(width, height)
            sizeSurface()
        }
    }

    override fun onDisplays(current: Int, monitors: List<Message.Monitor>) {
        runOnUiThread {
            this.monitors = monitors
            displayIx = current
            val n = monitors.size.coerceAtLeast(1)
            binding.btnDisplay.text = "Экран ${current + 1}/$n"
            val mon = monitors.getOrNull(current)
            if (mon != null) {
                applyOrientation(mon.w, mon.h)
            }
        }
    }

    override fun onPaired(name: String, hostId: ByteArray, key: ByteArray) {
        val host = session.endpointHost
        val port = session.endpointPort
        if (host.isEmpty() || hostId.size != 16 || key.size != 32) return
        val id = hostId.hex()
        activeHostId = id
        pairs.save(
            SavedHost(
                name = name.ifEmpty { host },
                host = host,
                port = port,
                hostId = id,
                pairKey = key.hex(),
                maxW = pictureMaxW,
                fps = pictureFps
            )
        )
    }

    override fun onRtt(ms: Long) {
        runOnUiThread {
            binding.rtt.text = "%3d мс".format(ms)
        }
    }

    override fun onFrame(frame: Message.Frame) {
        decoder.onAnnexB(frame.annexB, frame.idr)
    }

    override fun onAudio(pcm: ByteArray) {
        speaker.push(pcm)
    }

    override fun onLogLine(text: String) {
        AppLog.i("хост: $text")
    }

    override fun onClosed(reason: String, generation: Int) {
        runOnUiThread {
            if (session.generation() != generation) return@runOnUiThread
            decoder.release()
            if (switching) {
                AppLog.i("переключение, поверхность сохранена")
                return@runOnUiThread
            }
            hostKbOn = false
            sessionOn = false
            AppLog.i("сессия закрыта: $reason")
            showConnect(reason)
        }
    }

    override fun sendKey(hid: Int, action: Int, mods: Int) {
        session.send(Message.Key(hid, action, mods))
        if (hid == Hid.ENTER && action == Hid.ACTION_UP) {
            hideIme()
        }
    }

    override fun sendText(text: String) {
        session.send(Message.Text(text))
    }

    private companion object {
        const val CURSOR_HOLD_MS = 7_000L
    }
}

private fun ByteArray.hex(): String = joinToString("") { "%02x".format(it) }

private fun String.unhex(): ByteArray {
    val out = ByteArray(length / 2)
    for (i in out.indices) {
        out[i] = substring(i * 2, i * 2 + 2).toInt(16).toByte()
    }
    return out
}
