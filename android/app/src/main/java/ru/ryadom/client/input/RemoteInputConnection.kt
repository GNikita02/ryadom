package ru.ryadom.client.input

import android.view.KeyEvent
import android.view.inputmethod.InputConnection
import android.view.inputmethod.InputConnectionWrapper
import ru.ryadom.client.proto.Hid

class RemoteInputConnection(
    target: InputConnection,
    private val sink: KeySink,
    private val stickyMods: () -> Int,
    private val clearStickies: () -> Unit
) : InputConnectionWrapper(target, true) {

    interface KeySink {
        fun sendKey(hid: Int, action: Int, mods: Int)
        fun sendText(text: String)
    }

    private var sentComposing = ""

    override fun commitText(text: CharSequence?, newCursorPosition: Int): Boolean {
        val s = text?.toString() ?: return super.commitText(text, newCursorPosition)
        if (s == "\n") {
            sentComposing = ""
            tap(Hid.ENTER, stickyMods())
            clearStickies()
            return super.commitText(text, newCursorPosition)
        }
        val mods = stickyMods()
        val combo = mods and (Hid.MOD_CTRL or Hid.MOD_ALT or Hid.MOD_META)
        val hid = Hid.asciiLetterOrDigitHid(s)
        if (combo != 0 && hid != null && sentComposing.isEmpty()) {
            tap(hid, mods)
            clearStickies()
            return super.commitText(text, newCursorPosition)
        }
        if (sentComposing.isNotEmpty()) {
            replaceSent(s)
        } else if (s.isNotEmpty()) {
            sink.sendText(s)
        }
        if (mods != 0) clearStickies()
        return super.commitText(text, newCursorPosition)
    }

    override fun setComposingText(text: CharSequence?, newCursorPosition: Int): Boolean {
        replaceSent(text?.toString().orEmpty())
        sentComposing = text?.toString().orEmpty()
        return super.setComposingText(text, newCursorPosition)
    }

    override fun finishComposingText(): Boolean {
        sentComposing = ""
        return super.finishComposingText()
    }

    override fun deleteSurroundingText(beforeLength: Int, afterLength: Int): Boolean {
        var left = beforeLength.coerceAtLeast(0)
        if (sentComposing.isNotEmpty() && left > 0) {
            val drop = minOf(left, sentComposing.length)
            sentComposing = sentComposing.dropLast(drop)
            repeat(drop) { tap(Hid.BACKSPACE, 0) }
            left -= drop
        }
        val mods = stickyMods()
        repeat(left) { tap(Hid.BACKSPACE, mods) }
        if (left > 0) clearStickies()
        return super.deleteSurroundingText(beforeLength, afterLength)
    }

    override fun sendKeyEvent(event: KeyEvent): Boolean {
        if (event.keyCode == KeyEvent.KEYCODE_UNKNOWN) {
            return super.sendKeyEvent(event)
        }
        val mods = HidMap.modsFromMeta(event.metaState) or stickyMods()
        if (HidMap.isModifier(event.keyCode)) {
            sink.sendKey(0, if (event.action == KeyEvent.ACTION_DOWN) Hid.ACTION_DOWN else Hid.ACTION_UP, mods)
            return true
        }
        val hid = HidMap.fromKeyCode(event.keyCode)
        if (hid != null) {
            val action = if (event.action == KeyEvent.ACTION_DOWN) Hid.ACTION_DOWN else Hid.ACTION_UP
            sink.sendKey(hid, action, mods)
            if (event.action == KeyEvent.ACTION_UP) clearStickies()
            return true
        }
        if (event.action == KeyEvent.ACTION_DOWN) {
            val ch = event.unicodeChar
            if (ch != 0) {
                sink.sendText(ch.toChar().toString())
                clearStickies()
                return true
            }
        }
        return super.sendKeyEvent(event)
    }

    private fun replaceSent(next: String) {
        val prev = sentComposing
        val common = commonPrefix(prev, next)
        repeat(prev.length - common) { tap(Hid.BACKSPACE, 0) }
        val add = next.substring(common)
        if (add.isNotEmpty()) sink.sendText(add)
        sentComposing = ""
    }

    private fun tap(hid: Int, mods: Int) {
        sink.sendKey(hid, Hid.ACTION_DOWN, mods)
        sink.sendKey(hid, Hid.ACTION_UP, mods)
    }

    private fun commonPrefix(a: String, b: String): Int {
        val n = minOf(a.length, b.length)
        var i = 0
        while (i < n && a[i] == b[i]) i++
        return i
    }
}
