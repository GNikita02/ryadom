//go:build linux

package inputdev

import (
	"bufio"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ryadom/desktop/internal/hidmap"
	"ryadom/desktop/internal/logbuf"
)

type evpack struct {
	Sec, Usec uint64
	Type      uint16
	Code      uint16
	Value     int32
}

const (
	evSyn    = 0
	evKey    = 1
	evRel    = 2
	evAbs    = 3
	relX     = 0
	relY     = 1
	relW     = 8
	absX     = 0
	absY     = 1
	absHat0X = 16
	absHat0Y = 17
	btnLeft  = 272
	btnRight = 273
	btnMid   = 274
	btnSouth = 304
	btnEast  = 305
)

func Start(log *logbuf.Buf, out chan<- Event) {
	go scanLoop(log, out)
}

func scanLoop(log *logbuf.Buf, out chan<- Event) {
	seen := map[string]bool{}
	for {
		matches, _ := filepath.Glob("/dev/input/event*")
		for _, p := range matches {
			if seen[p] {
				continue
			}
			seen[p] = true
			f, err := os.Open(p)
			if err != nil {
				if log != nil {
					log.Print("устройство %s: %v", p, err)
				}
				continue
			}
			kind := classify(p)
			if log != nil {
				log.Print("вход: %s (%s)", p, kind)
			}
			go readDev(f, kind, out)
		}
		time.Sleep(3 * time.Second)
	}
}

func classify(path string) string {
	base := filepath.Base(path)
	f, err := os.Open("/proc/bus/input/devices")
	if err != nil {
		return "unknown"
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	block := ""
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			if strings.Contains(block, "Handlers=") && strings.Contains(block, base) {
				low := strings.ToLower(block)
				switch {
				case strings.Contains(low, "js") || strings.Contains(low, "gamepad") || strings.Contains(low, "joystick"):
					return "gamepad"
				case strings.Contains(low, "mouse"):
					return "mouse"
				case strings.Contains(low, "kbd") || strings.Contains(low, "keyboard"):
					return "keyboard"
				default:
					return "hid"
				}
			}
			block = ""
			continue
		}
		block += line + "\n"
	}
	return "hid"
}

func readDev(f *os.File, kind string, out chan<- Event) {
	defer f.Close()
	var stickX, stickY int32
	buf := make([]byte, 24)
	for {
		if _, err := f.Read(buf); err != nil {
			return
		}
		var ev evpack
		ev.Type = binary.LittleEndian.Uint16(buf[16:18])
		ev.Code = binary.LittleEndian.Uint16(buf[18:20])
		ev.Value = int32(binary.LittleEndian.Uint32(buf[20:24]))
		switch ev.Type {
		case evRel:
			if kind == "keyboard" {
				continue
			}
			var e Event
			e.Kind = EvPointer
			if ev.Code == relX {
				e.DX = int(ev.Value) * 40
			}
			if ev.Code == relY {
				e.DY = int(ev.Value) * 40
			}
			if ev.Code == relW {
				e.Wheel = int16(ev.Value)
			}
			select {
			case out <- e:
			default:
			}
		case evKey:
			down := ev.Value != 0
			if ev.Code == btnLeft || ev.Code == btnSouth {
				var e Event
				e.Kind = EvPointer
				if down {
					e.Buttons = 1
				}
				if ev.Code == btnSouth {
					e.Buttons = 0
					if down {
						e.Buttons = 1
					}
				}
				// button bits encoded as 0xff means set mask? Use dedicated path
				select {
				case out <- Event{Kind: EvPointer, Buttons: buttonDelta(ev.Code, down)}:
				default:
				}
				continue
			}
			if ev.Code == btnRight || ev.Code == btnEast {
				select {
				case out <- Event{Kind: EvPointer, Buttons: buttonDelta(ev.Code, down)}:
				default:
				}
				continue
			}
			if ev.Code == btnMid {
				select {
				case out <- Event{Kind: EvPointer, Buttons: buttonDelta(ev.Code, down)}:
				default:
				}
				continue
			}
			if hid := hidmap.LinuxEV(ev.Code); hid != 0 {
				select {
				case out <- Event{Kind: EvKey, HID: hid, Down: down, Mods: hidmap.LinuxMod(ev.Code)}:
				default:
				}
			} else if m := hidmap.LinuxMod(ev.Code); m != 0 {
				select {
				case out <- Event{Kind: EvKey, HID: 0, Down: down, Mods: m}:
				default:
				}
			}
		case evAbs:
			if ev.Code == absX {
				stickX = ev.Value
			}
			if ev.Code == absY {
				stickY = ev.Value
			}
			if ev.Code == absHat0X {
				hid := uint16(0)
				if ev.Value < 0 {
					hid = hidmap.Left
				} else if ev.Value > 0 {
					hid = hidmap.Right
				}
				if hid != 0 {
					select {
					case out <- Event{Kind: EvDpad, HID: hid, Down: true}:
					default:
					}
				}
			}
			if ev.Code == absHat0Y {
				hid := uint16(0)
				if ev.Value < 0 {
					hid = hidmap.Up
				} else if ev.Value > 0 {
					hid = hidmap.Down
				}
				if hid != 0 {
					select {
					case out <- Event{Kind: EvDpad, HID: hid, Down: true}:
					default:
					}
				}
			}
			if ev.Code == absX || ev.Code == absY {
				dx, dy := ApplyStick(stickX, stickY, 4000)
				if dx != 0 || dy != 0 {
					select {
					case out <- Event{Kind: EvPointer, DX: dx * 80, DY: dy * 80}:
					default:
					}
				}
			}
		}
	}
}

func buttonDelta(code uint16, down bool) uint8 {
	var bit uint8
	switch code {
	case btnLeft, btnSouth:
		bit = 1
	case btnRight, btnEast:
		bit = 2
	case btnMid:
		bit = 4
	}
	if down {
		return 0x80 | bit
	}
	return bit
}
