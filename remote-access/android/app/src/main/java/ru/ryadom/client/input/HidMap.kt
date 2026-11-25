package ru.ryadom.client.input

import android.view.KeyEvent
import ru.ryadom.client.proto.Hid

object HidMap {
    fun fromKeyCode(code: Int): Int? {
        return when (code) {
            KeyEvent.KEYCODE_A -> 0x04
            KeyEvent.KEYCODE_B -> 0x05
            KeyEvent.KEYCODE_C -> 0x06
            KeyEvent.KEYCODE_D -> 0x07
            KeyEvent.KEYCODE_E -> 0x08
            KeyEvent.KEYCODE_F -> 0x09
            KeyEvent.KEYCODE_G -> 0x0A
            KeyEvent.KEYCODE_H -> 0x0B
            KeyEvent.KEYCODE_I -> 0x0C
            KeyEvent.KEYCODE_J -> 0x0D
            KeyEvent.KEYCODE_K -> 0x0E
            KeyEvent.KEYCODE_L -> 0x0F
            KeyEvent.KEYCODE_M -> 0x10
            KeyEvent.KEYCODE_N -> 0x11
            KeyEvent.KEYCODE_O -> 0x12
            KeyEvent.KEYCODE_P -> 0x13
            KeyEvent.KEYCODE_Q -> 0x14
            KeyEvent.KEYCODE_R -> 0x15
            KeyEvent.KEYCODE_S -> 0x16
            KeyEvent.KEYCODE_T -> 0x17
            KeyEvent.KEYCODE_U -> 0x18
            KeyEvent.KEYCODE_V -> 0x19
            KeyEvent.KEYCODE_W -> 0x1A
            KeyEvent.KEYCODE_X -> 0x1B
            KeyEvent.KEYCODE_Y -> 0x1C
            KeyEvent.KEYCODE_Z -> 0x1D
            KeyEvent.KEYCODE_1, KeyEvent.KEYCODE_NUMPAD_1 -> 0x1E
            KeyEvent.KEYCODE_2, KeyEvent.KEYCODE_NUMPAD_2 -> 0x1F
            KeyEvent.KEYCODE_3, KeyEvent.KEYCODE_NUMPAD_3 -> 0x20
            KeyEvent.KEYCODE_4, KeyEvent.KEYCODE_NUMPAD_4 -> 0x21
            KeyEvent.KEYCODE_5, KeyEvent.KEYCODE_NUMPAD_5 -> 0x22
            KeyEvent.KEYCODE_6, KeyEvent.KEYCODE_NUMPAD_6 -> 0x23
            KeyEvent.KEYCODE_7, KeyEvent.KEYCODE_NUMPAD_7 -> 0x24
            KeyEvent.KEYCODE_8, KeyEvent.KEYCODE_NUMPAD_8 -> 0x25
            KeyEvent.KEYCODE_9, KeyEvent.KEYCODE_NUMPAD_9 -> 0x26
            KeyEvent.KEYCODE_0, KeyEvent.KEYCODE_NUMPAD_0 -> 0x27
            KeyEvent.KEYCODE_ENTER, KeyEvent.KEYCODE_NUMPAD_ENTER -> Hid.ENTER
            KeyEvent.KEYCODE_ESCAPE -> Hid.ESCAPE
            KeyEvent.KEYCODE_DEL -> Hid.BACKSPACE
            KeyEvent.KEYCODE_TAB -> Hid.TAB
            KeyEvent.KEYCODE_SPACE -> Hid.SPACE
            KeyEvent.KEYCODE_F1 -> 0x3A
            KeyEvent.KEYCODE_F2 -> 0x3B
            KeyEvent.KEYCODE_F3 -> 0x3C
            KeyEvent.KEYCODE_F4 -> 0x3D
            KeyEvent.KEYCODE_F5 -> 0x3E
            KeyEvent.KEYCODE_F6 -> 0x3F
            KeyEvent.KEYCODE_F7 -> 0x40
            KeyEvent.KEYCODE_F8 -> 0x41
            KeyEvent.KEYCODE_F9 -> 0x42
            KeyEvent.KEYCODE_F10 -> 0x43
            KeyEvent.KEYCODE_F11 -> 0x44
            KeyEvent.KEYCODE_F12 -> 0x45
            KeyEvent.KEYCODE_DPAD_RIGHT, KeyEvent.KEYCODE_MOVE_END -> Hid.RIGHT
            KeyEvent.KEYCODE_DPAD_LEFT -> Hid.LEFT
            KeyEvent.KEYCODE_DPAD_DOWN -> Hid.DOWN
            KeyEvent.KEYCODE_DPAD_UP -> Hid.UP
            else -> null
        }
    }

    fun modsFromMeta(meta: Int): Int {
        var m = 0
        if (meta and (KeyEvent.META_CTRL_ON or KeyEvent.META_CTRL_LEFT_ON or KeyEvent.META_CTRL_RIGHT_ON) != 0) {
            m = m or Hid.MOD_CTRL
        }
        if (meta and (KeyEvent.META_ALT_ON or KeyEvent.META_ALT_LEFT_ON or KeyEvent.META_ALT_RIGHT_ON) != 0) {
            m = m or Hid.MOD_ALT
        }
        if (meta and (KeyEvent.META_SHIFT_ON or KeyEvent.META_SHIFT_LEFT_ON or KeyEvent.META_SHIFT_RIGHT_ON) != 0) {
            m = m or Hid.MOD_SHIFT
        }
        if (meta and (KeyEvent.META_META_ON or KeyEvent.META_META_LEFT_ON or KeyEvent.META_META_RIGHT_ON) != 0) {
            m = m or Hid.MOD_META
        }
        return m
    }

    fun isModifier(code: Int): Boolean {
        return code == KeyEvent.KEYCODE_CTRL_LEFT ||
            code == KeyEvent.KEYCODE_CTRL_RIGHT ||
            code == KeyEvent.KEYCODE_ALT_LEFT ||
            code == KeyEvent.KEYCODE_ALT_RIGHT ||
            code == KeyEvent.KEYCODE_SHIFT_LEFT ||
            code == KeyEvent.KEYCODE_SHIFT_RIGHT ||
            code == KeyEvent.KEYCODE_META_LEFT ||
            code == KeyEvent.KEYCODE_META_RIGHT
    }
}
