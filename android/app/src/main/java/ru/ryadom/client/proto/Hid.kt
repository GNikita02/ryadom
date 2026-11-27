package ru.ryadom.client.proto

object Hid {
    const val ACTION_UP = 0
    const val ACTION_DOWN = 1

    const val MOD_CTRL = 1
    const val MOD_ALT = 2
    const val MOD_SHIFT = 4
    const val MOD_META = 8

    const val ENTER = 0x28
    const val ESCAPE = 0x29
    const val BACKSPACE = 0x2A
    const val TAB = 0x2B
    const val SPACE = 0x2C
    const val F1 = 0x3A
    const val RIGHT = 0x4F
    const val LEFT = 0x50
    const val DOWN = 0x51
    const val UP = 0x52

    fun letterOrDigit(ch: Char): Int? {
        val c = ch.lowercaseChar()
        return when (c) {
            in 'a'..'z' -> 0x04 + (c - 'a')
            in '1'..'9' -> 0x1E + (c - '1')
            '0' -> 0x27
            else -> null
        }
    }

    fun asciiLetterOrDigitHid(s: String): Int? {
        if (s.length != 1) return null
        val ch = s[0]
        if (ch.code > 127) return null
        return letterOrDigit(ch)
    }
}
