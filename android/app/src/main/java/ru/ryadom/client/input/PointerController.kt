package ru.ryadom.client.input

import android.os.Handler
import android.os.Looper
import android.util.TypedValue
import android.view.InputDevice
import android.view.MotionEvent
import android.view.View
import ru.ryadom.client.proto.Message
import kotlin.math.abs
import kotlin.math.roundToInt

/**
 * Касание как у сенсорного экрана ноутбука: короткое касание — клик в точке
 * нажатия, даже если палец чуть дрогнул. Перетаскивание начинается только
 * после заметного сдвига.
 */
class PointerController(
    private val sendImmediate: (Message.Pointer) -> Unit,
    private val sendMove: (Message.Pointer) -> Unit,
    private val onTap: () -> Unit = {},
    private val onPoint: (x: Float, y: Float, show: Boolean) -> Unit = { _, _, _ -> }
) : View.OnTouchListener {
    private val handler = Handler(Looper.getMainLooper())
    private var downX = 0f
    private var downY = 0f
    private var anchorX = 0
    private var anchorY = 0
    private var lastX = 0
    private var lastY = 0
    private var dragging = false
    private var longFired = false
    private var twoFinger = false
    private var lastTwoY = 0f
    private var wheelAcc = 0f
    private var dragSlop = 48f
    private var lastViewX = 0f
    private var lastViewY = 0f
    private var hwButtons = 0
    private val longPress = Runnable {
        if (!dragging && !twoFinger) {
            longFired = true
            sendImmediate(Message.Pointer(anchorX, anchorY, 2, 0))
            sendImmediate(Message.Pointer(anchorX, anchorY, 0, 0))
        }
    }

    override fun onTouch(v: View, event: MotionEvent): Boolean {
        if (isMouseLike(event)) {
            return onMouse(v, event)
        }
        if (dragSlop == 48f) {
            dragSlop = TypedValue.applyDimension(
                TypedValue.COMPLEX_UNIT_DIP, 36f, v.resources.displayMetrics
            )
        }
        when (event.actionMasked) {
            MotionEvent.ACTION_DOWN -> {
                val (x, y) = map(v, event.getX(0), event.getY(0))
                downX = event.getX(0)
                downY = event.getY(0)
                anchorX = x
                anchorY = y
                lastX = x
                lastY = y
                dragging = false
                longFired = false
                twoFinger = false
                wheelAcc = 0f
                handler.removeCallbacks(longPress)
                handler.postDelayed(longPress, 500)
                onPoint(event.getX(0), event.getY(0), true)
                sendMove(Message.Pointer(x, y, 0, 0))
            }
            MotionEvent.ACTION_POINTER_DOWN -> {
                if (event.pointerCount >= 2) {
                    twoFinger = true
                    handler.removeCallbacks(longPress)
                    lastTwoY = (event.getY(0) + event.getY(1)) / 2f
                    wheelAcc = 0f
                    if (dragging) {
                        sendImmediate(Message.Pointer(lastX, lastY, 0, 0))
                        dragging = false
                    }
                }
            }
            MotionEvent.ACTION_MOVE -> {
                if (twoFinger && event.pointerCount >= 2) {
                    val mid = (event.getY(0) + event.getY(1)) / 2f
                    val dy = lastTwoY - mid
                    lastTwoY = mid
                    wheelAcc += dy
                    while (wheelAcc >= 64f) {
                        sendImmediate(Message.Pointer(lastX, lastY, 0, 1))
                        wheelAcc -= 64f
                    }
                    while (wheelAcc <= -64f) {
                        sendImmediate(Message.Pointer(lastX, lastY, 0, -1))
                        wheelAcc += 64f
                    }
                } else if (!twoFinger && event.pointerCount == 1 && !longFired) {
                    val dx = event.x - downX
                    val dy = event.y - downY
                    onPoint(event.x, event.y, true)
                    if (!dragging) {
                        if (abs(dx) < dragSlop && abs(dy) < dragSlop) {
                            return true
                        }
                        handler.removeCallbacks(longPress)
                        dragging = true
                        val (x, y) = map(v, event.x, event.y)
                        lastX = x
                        lastY = y
                        sendImmediate(Message.Pointer(x, y, 1, 0))
                    } else {
                        val (x, y) = map(v, event.x, event.y)
                        lastX = x
                        lastY = y
                        sendMove(Message.Pointer(x, y, 1, 0))
                    }
                }
            }
            MotionEvent.ACTION_UP, MotionEvent.ACTION_CANCEL -> {
                handler.removeCallbacks(longPress)
                if (!twoFinger && !longFired && event.actionMasked == MotionEvent.ACTION_UP) {
                    onPoint(event.x, event.y, true)
                    if (dragging) {
                        val (x, y) = map(v, event.x, event.y)
                        sendImmediate(Message.Pointer(x, y, 0, 0))
                    } else {
                        sendImmediate(Message.Pointer(anchorX, anchorY, 1, 0))
                        sendImmediate(Message.Pointer(anchorX, anchorY, 0, 0))
                        onTap()
                    }
                }
                dragging = false
                longFired = false
                twoFinger = false
            }
        }
        return true
    }

    fun onHover(v: View, event: MotionEvent): Boolean {
        if (!isMouseLike(event)) return false
        return onMouse(v, event)
    }

    fun onGeneric(v: View, event: MotionEvent): Boolean {
        if (isMouseLike(event)) {
            return onMouse(v, event)
        }
        if (isStick(event)) {
            val ax = event.getAxisValue(MotionEvent.AXIS_X)
            val ay = event.getAxisValue(MotionEvent.AXIS_Y)
            nudge(v, ax, ay)
            return true
        }
        return false
    }

    fun nudge(v: View, ax: Float, ay: Float) {
        val dead = 0.22f
        val dx = if (abs(ax) < dead) 0f else ax
        val dy = if (abs(ay) < dead) 0f else ay
        if (dx == 0f && dy == 0f) return
        val step = TypedValue.applyDimension(TypedValue.COMPLEX_UNIT_DIP, 10f, v.resources.displayMetrics)
        val w = v.width.toFloat().coerceAtLeast(1f)
        val h = v.height.toFloat().coerceAtLeast(1f)
        lastViewX = (lastViewX + dx * step).coerceIn(0f, w)
        lastViewY = (lastViewY + dy * step).coerceIn(0f, h)
        val (x, y) = map(v, lastViewX, lastViewY)
        lastX = x
        lastY = y
        onPoint(lastViewX, lastViewY, true)
        sendMove(Message.Pointer(x, y, hwButtons, 0))
    }

    fun clickEdge(bit: Int, down: Boolean) {
        hwButtons = if (down) hwButtons or bit else hwButtons and bit.inv()
        sendImmediate(Message.Pointer(lastX, lastY, hwButtons, 0))
    }

    private fun onMouse(v: View, event: MotionEvent): Boolean {
        lastViewX = event.x.coerceIn(0f, v.width.toFloat().coerceAtLeast(1f))
        lastViewY = event.y.coerceIn(0f, v.height.toFloat().coerceAtLeast(1f))
        val (x, y) = map(v, lastViewX, lastViewY)
        lastX = x
        lastY = y
        val btn = mouseButtons(event)
        var wheel = 0
        if (event.actionMasked == MotionEvent.ACTION_SCROLL) {
            val vs = event.getAxisValue(MotionEvent.AXIS_VSCROLL)
            wheel = when {
                vs > 0.05f -> 1
                vs < -0.05f -> -1
                else -> 0
            }
        }
        hwButtons = btn
        onPoint(lastViewX, lastViewY, true)
        if (wheel != 0 || event.actionMasked == MotionEvent.ACTION_DOWN ||
            event.actionMasked == MotionEvent.ACTION_UP ||
            event.actionMasked == MotionEvent.ACTION_BUTTON_PRESS ||
            event.actionMasked == MotionEvent.ACTION_BUTTON_RELEASE
        ) {
            sendImmediate(Message.Pointer(x, y, btn, wheel))
        } else {
            sendMove(Message.Pointer(x, y, btn, wheel))
        }
        return true
    }

    private fun mouseButtons(event: MotionEvent): Int {
        val state = event.buttonState
        var bits = 0
        if (state and MotionEvent.BUTTON_PRIMARY != 0) bits = bits or 1
        if (state and MotionEvent.BUTTON_SECONDARY != 0) bits = bits or 2
        if (state and MotionEvent.BUTTON_TERTIARY != 0) bits = bits or 4
        return bits
    }

    private fun isMouseLike(event: MotionEvent): Boolean {
        val s = event.source
        return s and InputDevice.SOURCE_MOUSE == InputDevice.SOURCE_MOUSE ||
            s and InputDevice.SOURCE_STYLUS == InputDevice.SOURCE_STYLUS
    }

    private fun isStick(event: MotionEvent): Boolean {
        val s = event.source
        return s and InputDevice.SOURCE_JOYSTICK == InputDevice.SOURCE_JOYSTICK ||
            s and InputDevice.SOURCE_GAMEPAD == InputDevice.SOURCE_GAMEPAD
    }

    private fun map(v: View, x: Float, y: Float): Pair<Int, Int> {
        val w = v.width.coerceAtLeast(1)
        val h = v.height.coerceAtLeast(1)
        val cx = x.coerceIn(0f, w.toFloat())
        val cy = y.coerceIn(0f, h.toFloat())
        val nx = (cx / w * 65535f).roundToInt().coerceIn(0, 65535)
        val ny = (cy / h * 65535f).roundToInt().coerceIn(0, 65535)
        return nx to ny
    }
}
