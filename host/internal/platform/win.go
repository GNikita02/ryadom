//go:build windows

package platform

import (
	"fmt"
	"sync"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
	"ryadom/host/internal/proto"
)

const (
	inputMouse    = 0
	inputKeyboard = 1

	mouseMove        = 0x0001
	mouseLeftDown    = 0x0002
	mouseLeftUp      = 0x0004
	mouseRightDown   = 0x0008
	mouseRightUp     = 0x0010
	mouseMiddleDown  = 0x0020
	mouseMiddleUp    = 0x0040
	mouseWheel       = 0x0800
	mouseAbsolute    = 0x8000
	mouseVirtualDesk = 0x4000

	keyUp      = 0x0002
	keyUnicode = 0x0004

	vkShift = 0x10
	vkCtrl  = 0x11
	vkAlt   = 0x12
	vkWin   = 0x5B

	smXVirtual = 76
	smYVirtual = 77
	smWVirtual = 78
	smHVirtual = 79
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	procSendInput    = user32.NewProc("SendInput")
	procSystemMetric = user32.NewProc("GetSystemMetrics")
)

type keyInput struct {
	vk    uint16
	scan  uint16
	flags uint32
	time  uint32
	extra uintptr
}

type mouseInput struct {
	dx    int32
	dy    int32
	data  uint32
	flags uint32
	time  uint32
	extra uintptr
}

type winInput struct {
	kind uint32
	_    uint32
	raw  [32]byte
}

type Win struct {
	mu          sync.Mutex
	lastButtons uint8
}

func OpenWin() (*Win, error) {
	if unsafe.Sizeof(winInput{}) != 40 {
		return nil, fmt.Errorf("input struct size %d", unsafe.Sizeof(winInput{}))
	}
	return &Win{}, nil
}

func (w *Win) Close() {}

func (w *Win) Pointer(p proto.Pointer, screenW, screenH, originX, originY int) error {
	px, py := proto.MapPointer(p.X, p.Y, screenW, screenH)
	ax, ay := virtualPoint(originX+px, originY+py, screenW, screenH)
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := sendMouse(ax, ay, 0, mouseMove|mouseAbsolute|mouseVirtualDesk); err != nil {
		return err
	}
	pairs := []struct {
		bit  uint8
		down uint32
		up   uint32
	}{
		{1, mouseLeftDown, mouseLeftUp},
		{2, mouseRightDown, mouseRightUp},
		{4, mouseMiddleDown, mouseMiddleUp},
	}
	for _, b := range pairs {
		was := w.lastButtons&b.bit != 0
		now := p.Buttons&b.bit != 0
		if was == now {
			continue
		}
		flag := b.down
		if !now {
			flag = b.up
		}
		if err := sendMouse(ax, ay, 0, flag|mouseAbsolute|mouseVirtualDesk); err != nil {
			return err
		}
	}
	w.lastButtons = p.Buttons & 7
	if p.Wheel != 0 {
		n := int(p.Wheel)
		if n > 20 {
			n = 20
		}
		if n < -20 {
			n = -20
		}
		if err := sendMouse(ax, ay, uint32(int32(n)*120), mouseWheel|mouseAbsolute|mouseVirtualDesk); err != nil {
			return err
		}
	}
	return nil
}

func (w *Win) Key(k proto.Key) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if k.HID == 0 {
		return tapMods(k.Mods, k.Action == proto.KeyDown)
	}
	if k.Action == proto.KeyDown {
		if err := tapMods(k.Mods, true); err != nil {
			return err
		}
		return tapVK(hidToVK(k.HID), true)
	}
	if err := tapVK(hidToVK(k.HID), false); err != nil {
		return err
	}
	return tapMods(k.Mods, false)
}

func (w *Win) PasteText(s string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, r := range s {
		if r == '\r' {
			continue
		}
		if r == '\n' {
			if err := tapVK(0x0D, true); err != nil {
				return err
			}
			if err := tapVK(0x0D, false); err != nil {
				return err
			}
			continue
		}
		for _, cu := range utf16.Encode([]rune{r}) {
			if err := tapScan(cu, true); err != nil {
				return err
			}
			if err := tapScan(cu, false); err != nil {
				return err
			}
		}
	}
	return nil
}

func hidToVK(hid uint16) uint16 {
	switch {
	case hid >= 0x04 && hid <= 0x1d:
		return 0x41 + (hid - 0x04)
	case hid >= 0x1e && hid <= 0x26:
		return 0x31 + (hid - 0x1e)
	case hid == 0x27:
		return 0x30
	case hid == 0x28:
		return 0x0D
	case hid == 0x29:
		return 0x1B
	case hid == 0x2a:
		return 0x08
	case hid == 0x2b:
		return 0x09
	case hid == 0x2c:
		return 0x20
	case hid >= 0x3a && hid <= 0x45:
		return 0x70 + (hid - 0x3a)
	case hid == 0x4f:
		return 0x27
	case hid == 0x50:
		return 0x25
	case hid == 0x51:
		return 0x28
	case hid == 0x52:
		return 0x26
	default:
		return 0
	}
}

func tapMods(mods uint8, down bool) error {
	keys := []uint16{}
	if mods&1 != 0 {
		keys = append(keys, vkCtrl)
	}
	if mods&2 != 0 {
		keys = append(keys, vkAlt)
	}
	if mods&4 != 0 {
		keys = append(keys, vkShift)
	}
	if mods&8 != 0 {
		keys = append(keys, vkWin)
	}
	if down {
		for _, vk := range keys {
			if err := tapVK(vk, true); err != nil {
				return err
			}
		}
		return nil
	}
	for i := len(keys) - 1; i >= 0; i-- {
		if err := tapVK(keys[i], false); err != nil {
			return err
		}
	}
	return nil
}

func tapVK(vk uint16, down bool) error {
	if vk == 0 {
		return fmt.Errorf("unknown key")
	}
	var in winInput
	in.kind = inputKeyboard
	ki := (*keyInput)(unsafe.Pointer(&in.raw[0]))
	ki.vk = vk
	if !down {
		ki.flags = keyUp
	}
	return send(&in)
}

func tapScan(scan uint16, down bool) error {
	var in winInput
	in.kind = inputKeyboard
	ki := (*keyInput)(unsafe.Pointer(&in.raw[0]))
	ki.scan = scan
	ki.flags = keyUnicode
	if !down {
		ki.flags |= keyUp
	}
	return send(&in)
}

func sendMouse(x, y int, data, flags uint32) error {
	var in winInput
	in.kind = inputMouse
	mi := (*mouseInput)(unsafe.Pointer(&in.raw[0]))
	mi.dx = int32(x)
	mi.dy = int32(y)
	mi.data = data
	mi.flags = flags
	return send(&in)
}

func send(in *winInput) error {
	r, _, err := procSendInput.Call(1, uintptr(unsafe.Pointer(in)), unsafe.Sizeof(*in))
	if r != 1 {
		if err != nil && err != windows.ERROR_SUCCESS {
			return err
		}
		return fmt.Errorf("SendInput")
	}
	return nil
}

func virtualPoint(x, y, screenW, screenH int) (int, int) {
	left := metric(smXVirtual)
	top := metric(smYVirtual)
	vw := metric(smWVirtual)
	vh := metric(smHVirtual)
	if vw < 2 {
		vw = screenW
	}
	if vh < 2 {
		vh = screenH
	}
	if vw < 2 {
		vw = 2
	}
	if vh < 2 {
		vh = 2
	}
	ax := (x - left) * 65535 / (vw - 1)
	ay := (y - top) * 65535 / (vh - 1)
	if ax < 0 {
		ax = 0
	}
	if ay < 0 {
		ay = 0
	}
	if ax > 65535 {
		ax = 65535
	}
	if ay > 65535 {
		ay = 65535
	}
	return ax, ay
}

func metric(i int) int {
	r, _, _ := procSystemMetric.Call(uintptr(i))
	return int(int32(r))
}
