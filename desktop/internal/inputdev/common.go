package inputdev

import "ryadom/desktop/internal/hidmap"

type EventKind int

const (
	EvPointer EventKind = iota
	EvKey
	EvDpad
)

type Event struct {
	Kind    EventKind
	DX, DY  int
	Buttons uint8
	Wheel   int16
	AbsX    bool
	X, Y    uint16
	HID     uint16
	Down    bool
	Mods    uint8
}

func ApplyStick(x, y int32, dead int32) (dx, dy int) {
	if x > -dead && x < dead {
		x = 0
	}
	if y > -dead && y < dead {
		y = 0
	}
	// typical ±32767 → step
	dx = int(x) / 4000
	dy = int(y) / 4000
	return dx, dy
}

func ClampCursor(x, y int) (uint16, uint16) {
	return hidmap.ClampU16(x), hidmap.ClampU16(y)
}
