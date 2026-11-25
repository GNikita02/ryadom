//go:build windows

package inputdev

import (
	"unsafe"

	"golang.org/x/sys/windows"
	"ryadom/desktop/internal/hidmap"
	"ryadom/desktop/internal/logbuf"
)

var (
	user32                      = windows.NewLazySystemDLL("user32.dll")
	procRegisterRawInputDevices = user32.NewProc("RegisterRawInputDevices")
	procGetRawInputData         = user32.NewProc("GetRawInputData")
)

const (
	ridInput        = 0x10000003
	rimTypeMouse    = 0
	rimTypeKeyboard = 1
	rimTypeHID      = 2
	wmInput         = 0x00FF
)

type rawInputDevice struct {
	UsagePage uint16
	Usage     uint16
	Flags     uint32
	Target    windows.HWND
}

type rawHeader struct {
	Type   uint32
	Size   uint32
	Device windows.Handle
	WParam uintptr
}

type rawMouse struct {
	Flags       uint16
	ButtonFlags uint16
	ButtonData  uint16
	RawButtons  uint32
	LastX       int32
	LastY       int32
	Extra       uint32
}

type rawKeyboard struct {
	MakeCode uint16
	Flags    uint16
	Reserved uint16
	VKey     uint16
	Message  uint32
	Extra    uint32
}

func Register(hwnd windows.HWND, log *logbuf.Buf) {
	devs := []rawInputDevice{
		{UsagePage: 1, Usage: 6, Target: hwnd}, // keyboard
		{UsagePage: 1, Usage: 2, Target: hwnd}, // mouse
		{UsagePage: 1, Usage: 5, Target: hwnd}, // gamepad
		{UsagePage: 1, Usage: 4, Target: hwnd}, // joystick
	}
	r, _, err := procRegisterRawInputDevices.Call(
		uintptr(unsafe.Pointer(&devs[0])),
		uintptr(len(devs)),
		unsafe.Sizeof(devs[0]),
	)
	if r == 0 && log != nil {
		log.Print("Raw Input: %v", err)
	} else if log != nil {
		log.Print("вход: Raw Input клавиатура/мышь/геймпад")
	}
}

func HandleWMInput(lparam uintptr, out chan<- Event) {
	var sz uint32
	procGetRawInputData.Call(lparam, ridInput, 0, uintptr(unsafe.Pointer(&sz)), unsafe.Sizeof(rawHeader{}))
	if sz == 0 {
		return
	}
	buf := make([]byte, sz)
	procGetRawInputData.Call(lparam, ridInput, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&sz)), unsafe.Sizeof(rawHeader{}))
	hdr := (*rawHeader)(unsafe.Pointer(&buf[0]))
	switch hdr.Type {
	case rimTypeMouse:
		m := (*rawMouse)(unsafe.Pointer(&buf[unsafe.Sizeof(rawHeader{})]))
		e := Event{Kind: EvPointer, DX: int(m.LastX) * 40, DY: int(m.LastY) * 40}
		if m.ButtonFlags&0x0001 != 0 {
			e.Buttons = 0x80 | 1
		}
		if m.ButtonFlags&0x0002 != 0 {
			e.Buttons = 1
		}
		if m.ButtonFlags&0x0004 != 0 {
			e.Buttons = 0x80 | 2
		}
		if m.ButtonFlags&0x0008 != 0 {
			e.Buttons = 2
		}
		if m.ButtonFlags&0x0400 != 0 {
			e.Wheel = int16(int16(m.ButtonData) / 120)
		}
		select {
		case out <- e:
		default:
		}
	case rimTypeKeyboard:
		k := (*rawKeyboard)(unsafe.Pointer(&buf[unsafe.Sizeof(rawHeader{})]))
		down := k.Flags&1 == 0
		hid := hidmap.WinVK(k.VKey)
		mod := hidmap.WinMod(k.VKey)
		select {
		case out <- Event{Kind: EvKey, HID: hid, Down: down, Mods: mod}:
		default:
		}
	case rimTypeHID:
		// minimal: first two bytes as stick-ish if present
		payload := buf[unsafe.Sizeof(rawHeader{}):]
		if len(payload) >= 4 {
			x := int32(int8(payload[len(payload)-2]))
			y := int32(int8(payload[len(payload)-1]))
			dx, dy := ApplyStick(x*256, y*256, 2000)
			if dx != 0 || dy != 0 {
				select {
				case out <- Event{Kind: EvPointer, DX: dx * 80, DY: dy * 80}:
				default:
				}
			}
		}
	}
}
