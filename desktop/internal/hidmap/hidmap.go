package hidmap

const (
	ModCtrl  = 1
	ModAlt   = 2
	ModShift = 4
	ModMeta  = 8

	Enter     = 0x28
	Escape    = 0x29
	Backspace = 0x2A
	Tab       = 0x2B
	Space     = 0x2C
	Right     = 0x4F
	Left      = 0x50
	Down      = 0x51
	Up        = 0x52
)

// FromASCIILetterDigit maps a single ASCII letter or digit to HID.
func FromASCIILetterDigit(r rune) uint16 {
	if r >= 'A' && r <= 'Z' {
		r = r - 'A' + 'a'
	}
	if r >= 'a' && r <= 'z' {
		return uint16(0x04 + (r - 'a'))
	}
	if r >= '1' && r <= '9' {
		return uint16(0x1E + (r - '1'))
	}
	if r == '0' {
		return 0x27
	}
	return 0
}

// LinuxEV maps evdev KEY_* (and X11 keycode-8) to HID usage.
func LinuxEV(code uint16) uint16 {
	switch code {
	case 30:
		return 0x04 // A
	case 48:
		return 0x05
	case 46:
		return 0x06
	case 32:
		return 0x07
	case 18:
		return 0x08
	case 33:
		return 0x09
	case 34:
		return 0x0A
	case 35:
		return 0x0B
	case 23:
		return 0x0C
	case 36:
		return 0x0D
	case 37:
		return 0x0E
	case 38:
		return 0x0F
	case 50:
		return 0x10
	case 49:
		return 0x11
	case 24:
		return 0x12
	case 25:
		return 0x13
	case 16:
		return 0x14
	case 19:
		return 0x15
	case 31:
		return 0x16
	case 20:
		return 0x17
	case 22:
		return 0x18
	case 47:
		return 0x19
	case 17:
		return 0x1A
	case 45:
		return 0x1B
	case 21:
		return 0x1C
	case 44:
		return 0x1D
	case 2:
		return 0x1E
	case 3:
		return 0x1F
	case 4:
		return 0x20
	case 5:
		return 0x21
	case 6:
		return 0x22
	case 7:
		return 0x23
	case 8:
		return 0x24
	case 9:
		return 0x25
	case 10:
		return 0x26
	case 11:
		return 0x27
	case 28, 96:
		return Enter
	case 1:
		return Escape
	case 14:
		return Backspace
	case 15:
		return Tab
	case 57:
		return Space
	case 59:
		return 0x3A
	case 60:
		return 0x3B
	case 61:
		return 0x3C
	case 62:
		return 0x3D
	case 63:
		return 0x3E
	case 64:
		return 0x3F
	case 65:
		return 0x40
	case 66:
		return 0x41
	case 67:
		return 0x42
	case 68:
		return 0x43
	case 87:
		return 0x44
	case 88:
		return 0x45
	case 106, 77:
		return Right
	case 105:
		return Left
	case 108:
		return Down
	case 103:
		return Up
	}
	return 0
}

func LinuxMod(code uint16) byte {
	switch code {
	case 29, 97:
		return ModCtrl
	case 56, 100:
		return ModAlt
	case 42, 54:
		return ModShift
	case 125, 126:
		return ModMeta
	}
	return 0
}

// WinVK maps Windows virtual-key codes to HID.
func WinVK(vk uint16) uint16 {
	switch {
	case vk >= 0x41 && vk <= 0x5A:
		return uint16(0x04 + (vk - 0x41))
	case vk >= 0x31 && vk <= 0x39:
		return uint16(0x1E + (vk - 0x31))
	case vk == 0x30:
		return 0x27
	case vk >= 0x70 && vk <= 0x7B:
		return uint16(0x3A + (vk - 0x70))
	}
	switch vk {
	case 0x0D:
		return Enter
	case 0x1B:
		return Escape
	case 0x08:
		return Backspace
	case 0x09:
		return Tab
	case 0x20:
		return Space
	case 0x27:
		return Right
	case 0x25:
		return Left
	case 0x28:
		return Down
	case 0x26:
		return Up
	case 0x61, 0x62, 0x63, 0x64, 0x65, 0x66, 0x67, 0x68, 0x69:
		return uint16(0x1E + (vk - 0x61))
	case 0x60:
		return 0x27
	}
	return 0
}

func WinMod(vk uint16) byte {
	switch vk {
	case 0x11, 0xA2, 0xA3:
		return ModCtrl
	case 0x12, 0xA4, 0xA5:
		return ModAlt
	case 0x10, 0xA0, 0xA1:
		return ModShift
	case 0x5B, 0x5C:
		return ModMeta
	}
	return 0
}

func ClampU16(v int) uint16 {
	if v < 0 {
		return 0
	}
	if v > 65535 {
		return 65535
	}
	return uint16(v)
}

// NormInRect maps client pixels of the video window to 0..65535.
// Outside the rectangle (or a degenerate size) returns ok=false.
func NormInRect(x, y, w, h int) (nx, ny uint16, ok bool) {
	if w <= 1 || h <= 1 || x < 0 || y < 0 || x >= w || y >= h {
		return 0, 0, false
	}
	return ClampU16(x * 65535 / (w - 1)), ClampU16(y * 65535 / (h - 1)), true
}
