//go:build !windows

package platform

import (
	"fmt"
	"strings"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
	"github.com/jezek/xgbutil/keybind"
)

const (
	xkbUseCoreKbd  = 0x0100
	xkbReqUse      = 0
	xkbReqState    = 4
	xkbReqLatch    = 5
	xkbReqControls = 6
	keysymShiftL   = 0xffe1
	keysymReturn   = 0xff0d
)

type xkbSnap struct {
	group  int
	locked int
}

type keyHit struct {
	code  xproto.Keycode
	group int
	level int
}

func (x *X11) initXKB() error {
	rep, err := xproto.QueryExtension(x.conn, uint16(len("XKEYBOARD")), "XKEYBOARD").Reply()
	if err != nil || rep == nil || !rep.Present {
		return fmt.Errorf("xkb missing")
	}
	x.xkbOpcode = rep.MajorOpcode
	cookie := x.conn.NewCookie(true, true)
	buf := make([]byte, 8)
	buf[0] = x.xkbOpcode
	buf[1] = xkbReqUse
	xgb.Put16(buf[2:], 2)
	xgb.Put16(buf[4:], 1)
	x.conn.NewRequest(buf, cookie)
	raw, err := cookie.Reply()
	if err != nil || len(raw) < 2 || raw[1] == 0 {
		return fmt.Errorf("xkb unsupported")
	}
	x.xkbReady = true
	x.groups = x.groupCount()
	if x.groups < 1 {
		x.groups = 1
	}
	return nil
}

func (x *X11) groupCount() int {
	cookie := x.conn.NewCookie(true, true)
	buf := make([]byte, 8)
	buf[0] = x.xkbOpcode
	buf[1] = xkbReqControls
	xgb.Put16(buf[2:], 2)
	xgb.Put16(buf[4:], xkbUseCoreKbd)
	x.conn.NewRequest(buf, cookie)
	raw, err := cookie.Reply()
	if err != nil || len(raw) < 10 || raw[9] == 0 {
		return 2
	}
	return int(raw[9])
}

func (x *X11) xkbState() (xkbSnap, error) {
	if !x.xkbReady {
		return xkbSnap{}, fmt.Errorf("xkb off")
	}
	cookie := x.conn.NewCookie(true, true)
	buf := make([]byte, 8)
	buf[0] = x.xkbOpcode
	buf[1] = xkbReqState
	xgb.Put16(buf[2:], 2)
	xgb.Put16(buf[4:], xkbUseCoreKbd)
	x.conn.NewRequest(buf, cookie)
	raw, err := cookie.Reply()
	if err != nil {
		return xkbSnap{}, err
	}
	if len(raw) < 14 {
		return xkbSnap{}, fmt.Errorf("short xkb state")
	}
	return xkbSnap{group: int(raw[12]), locked: int(raw[13])}, nil
}

func (x *X11) setLockedGroup(group int) error {
	if !x.xkbReady {
		return fmt.Errorf("xkb off")
	}
	cookie := x.conn.NewCookie(true, false)
	buf := make([]byte, 16)
	buf[0] = x.xkbOpcode
	buf[1] = xkbReqLatch
	xgb.Put16(buf[2:], 4)
	xgb.Put16(buf[4:], xkbUseCoreKbd)
	buf[8] = 1
	buf[9] = byte(group)
	x.conn.NewRequest(buf, cookie)
	return cookie.Check()
}

// typeTextLocked types Unicode with the layout group that actually produces
// each character. The caller holds x.mu. Runs that are not on the keymap are
// pasted, and the lock is dropped around the clipboard round-trip.
func (x *X11) typeTextLocked(s string) error {
	if !x.xkbReady {
		x.mu.Unlock()
		err := x.pasteClipboard(s)
		x.mu.Lock()
		return err
	}
	snap, err := x.xkbState()
	if err != nil {
		x.mu.Unlock()
		err = x.pasteClipboard(s)
		x.mu.Lock()
		return err
	}
	cur := snap.group
	defer func() {
		if cur != snap.group {
			_ = x.setLockedGroup(snap.locked)
		}
	}()
	var pending strings.Builder
	flush := func() error {
		if pending.Len() == 0 {
			return nil
		}
		text := pending.String()
		pending.Reset()
		x.mu.Unlock()
		err := x.pasteClipboard(text)
		x.mu.Lock()
		return err
	}
	for _, r := range s {
		if r == '\r' {
			continue
		}
		if r == '\n' {
			if err := flush(); err != nil {
				return err
			}
			hit, ok := x.findHit(keysymReturn, cur)
			if !ok {
				return fmt.Errorf("no return key")
			}
			if err := x.pressHit(&cur, hit); err != nil {
				return err
			}
			continue
		}
		hit, ok := x.findHit(runeToKeysym(r), cur)
		if !ok {
			pending.WriteRune(r)
			continue
		}
		if err := flush(); err != nil {
			return err
		}
		if err := x.pressHit(&cur, hit); err != nil {
			return err
		}
	}
	return flush()
}

func (x *X11) pressHit(cur *int, hit keyHit) error {
	if hit.group != *cur {
		if err := x.setLockedGroup(hit.group); err != nil {
			return err
		}
		*cur = hit.group
	}
	shifted := hit.level == 1
	if shifted {
		if err := x.fakeSym(keysymShiftL, true); err != nil {
			return err
		}
	}
	err := x.fakeCode(hit.code, true)
	if err == nil {
		err = x.fakeCode(hit.code, false)
	}
	if shifted {
		_ = x.fakeSym(keysymShiftL, false)
	}
	return err
}

func (x *X11) fakeCode(kc xproto.Keycode, down bool) error {
	typ := byte(xKeyPress)
	if !down {
		typ = xKeyRelease
	}
	return xtest.FakeInputChecked(x.conn, typ, byte(kc), 0, x.root, 0, 0, 0).Check()
}

func (x *X11) findHit(sym xproto.Keysym, prefer int) (keyHit, bool) {
	if sym == 0 {
		return keyHit{}, false
	}
	setup := x.xu.Setup()
	keyMap := keybind.KeyMapGet(x.xu)
	if keyMap == nil {
		return keyHit{}, false
	}
	per := int(keyMap.KeysymsPerKeycode)
	if per < 1 {
		return keyHit{}, false
	}
	const levels = 2
	groups := x.groups
	if groups < 1 {
		groups = 1
	}
	var best keyHit
	found := false
	for kc := int(setup.MinKeycode); kc <= int(setup.MaxKeycode); kc++ {
		code := xproto.Keycode(kc)
		for col := 0; col+1 < per; col += levels {
			base := keybind.KeysymGet(x.xu, code, byte(col))
			shift := keybind.KeysymGet(x.xu, code, byte(col+1))
			group := col / levels
			if group >= groups {
				continue
			}
			try := func(symAt xproto.Keysym, level int) {
				if symAt == 0 || symAt != sym {
					return
				}
				hit := keyHit{code: code, group: group, level: level}
				if !found || betterHit(hit, best, prefer) {
					best = hit
					found = true
				}
			}
			try(base, 0)
			try(shift, 1)
		}
	}
	return best, found
}

func betterHit(hit, best keyHit, prefer int) bool {
	hitHome := hit.group == prefer
	bestHome := best.group == prefer
	if hitHome != bestHome {
		return hitHome
	}
	return hit.level < best.level
}

func runeToKeysym(r rune) xproto.Keysym {
	if r >= 0x20 && r <= 0x7e {
		return xproto.Keysym(r)
	}
	if ks, ok := cyrillicKeysym[r]; ok {
		return ks
	}
	return 0
}

// cyrillicKeysym maps Unicode Cyrillic letters to the keysyms stored in a
// us,ru XKB map. The values follow /usr/include/X11/keysymdef.h.
var cyrillicKeysym = map[rune]xproto.Keysym{
	0x0401: 0x06b3,
	0x0408: 0x06b8,
	0x0409: 0x06b9,
	0x040a: 0x06ba,
	0x040f: 0x06bf,
	0x0410: 0x06e1,
	0x0411: 0x06e2,
	0x0412: 0x06f7,
	0x0413: 0x06e7,
	0x0414: 0x06e4,
	0x0415: 0x06e5,
	0x0416: 0x06f6,
	0x0417: 0x06fa,
	0x0418: 0x06e9,
	0x0419: 0x06ea,
	0x041a: 0x06eb,
	0x041b: 0x06ec,
	0x041c: 0x06ed,
	0x041d: 0x06ee,
	0x041e: 0x06ef,
	0x041f: 0x06f0,
	0x0420: 0x06f2,
	0x0421: 0x06f3,
	0x0422: 0x06f4,
	0x0423: 0x06f5,
	0x0424: 0x06e6,
	0x0425: 0x06e8,
	0x0426: 0x06e3,
	0x0427: 0x06fe,
	0x0428: 0x06fb,
	0x0429: 0x06fd,
	0x042a: 0x06ff,
	0x042b: 0x06f9,
	0x042c: 0x06f8,
	0x042d: 0x06fc,
	0x042e: 0x06e0,
	0x042f: 0x06f1,
	0x0430: 0x06c1,
	0x0431: 0x06c2,
	0x0432: 0x06d7,
	0x0433: 0x06c7,
	0x0434: 0x06c4,
	0x0435: 0x06c5,
	0x0436: 0x06d6,
	0x0437: 0x06da,
	0x0438: 0x06c9,
	0x0439: 0x06ca,
	0x043a: 0x06cb,
	0x043b: 0x06cc,
	0x043c: 0x06cd,
	0x043d: 0x06ce,
	0x043e: 0x06cf,
	0x043f: 0x06d0,
	0x0440: 0x06d2,
	0x0441: 0x06d3,
	0x0442: 0x06d4,
	0x0443: 0x06d5,
	0x0444: 0x06c6,
	0x0445: 0x06c8,
	0x0446: 0x06c3,
	0x0447: 0x06de,
	0x0448: 0x06db,
	0x0449: 0x06dd,
	0x044a: 0x06df,
	0x044b: 0x06d9,
	0x044c: 0x06d8,
	0x044d: 0x06dc,
	0x044e: 0x06c0,
	0x044f: 0x06d1,
	0x0451: 0x06a3,
	0x0458: 0x06a8,
	0x0459: 0x06a9,
	0x045a: 0x06aa,
	0x045f: 0x06af,
}
