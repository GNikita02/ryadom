//go:build !windows

package platform

import (
	"fmt"
	"sync"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
	"github.com/jezek/xgbutil"
	"github.com/jezek/xgbutil/keybind"
	"ryadom/host/internal/proto"
)

const (
	xKeyPress      = 2
	xKeyRelease    = 3
	xButtonPress   = 4
	xButtonRelease = 5
	xMotionNotify  = 6
)

type X11 struct {
	xu   *xgbutil.XUtil
	conn *xgb.Conn
	root xproto.Window
	win  xproto.Window

	mu          sync.Mutex
	lastButtons uint8

	clipAtom    xproto.Atom
	utf8Atom    xproto.Atom
	stringAtom  xproto.Atom
	targetsAtom xproto.Atom
	propAtom    xproto.Atom

	ownText   string
	owning    bool
	selNotify chan xproto.SelectionNotifyEvent
	stop      chan struct{}

	xkbOpcode byte
	xkbReady  bool
	groups    int
}

func OpenX11() (*X11, error) {
	xu, err := xgbutil.NewConn()
	if err != nil {
		return nil, err
	}
	conn := xu.Conn()
	if err := xtest.Init(conn); err != nil {
		conn.Close()
		return nil, err
	}
	keybind.Initialize(xu)
	x := &X11{
		xu:        xu,
		conn:      conn,
		root:      xu.RootWin(),
		win:       xu.Dummy(),
		selNotify: make(chan xproto.SelectionNotifyEvent, 4),
		stop:      make(chan struct{}),
	}
	if err := x.internAtoms(); err != nil {
		conn.Close()
		return nil, err
	}
	_ = x.initXKB()
	go x.events()
	return x, nil
}

func (x *X11) Close() {
	select {
	case <-x.stop:
	default:
		close(x.stop)
	}
	x.conn.Close()
}

func (x *X11) internAtoms() error {
	var err error
	if x.clipAtom, err = intern(x.conn, "CLIPBOARD"); err != nil {
		return err
	}
	if x.utf8Atom, err = intern(x.conn, "UTF8_STRING"); err != nil {
		return err
	}
	if x.stringAtom, err = intern(x.conn, "STRING"); err != nil {
		return err
	}
	if x.targetsAtom, err = intern(x.conn, "TARGETS"); err != nil {
		return err
	}
	if x.propAtom, err = intern(x.conn, "RYADOM_CLIP"); err != nil {
		return err
	}
	return nil
}

func intern(c *xgb.Conn, name string) (xproto.Atom, error) {
	r, err := xproto.InternAtom(c, false, uint16(len(name)), name).Reply()
	if err != nil {
		return 0, err
	}
	return r.Atom, nil
}

func (x *X11) events() {
	for {
		ev, err := x.conn.WaitForEvent()
		if err != nil {
			return
		}
		if ev == nil {
			select {
			case <-x.stop:
				return
			default:
				continue
			}
		}
		switch e := ev.(type) {
		case xproto.SelectionRequestEvent:
			x.handleSelectionRequest(e)
		case xproto.SelectionClearEvent:
			x.mu.Lock()
			x.owning = false
			x.mu.Unlock()
		case xproto.SelectionNotifyEvent:
			select {
			case x.selNotify <- e:
			default:
			}
		}
	}
}

func (x *X11) handleSelectionRequest(e xproto.SelectionRequestEvent) {
	x.mu.Lock()
	text := x.ownText
	x.mu.Unlock()
	prop := e.Property
	if prop == 0 {
		prop = e.Target
	}
	ok := true
	switch e.Target {
	case x.targetsAtom:
		atoms := []xproto.Atom{x.targetsAtom, x.utf8Atom, x.stringAtom}
		buf := make([]byte, 4*len(atoms))
		for i, a := range atoms {
			xgb.Put32(buf[i*4:], uint32(a))
		}
		_ = xproto.ChangePropertyChecked(x.conn, xproto.PropModeReplace, e.Requestor, prop,
			xproto.AtomAtom, 32, uint32(len(atoms)), buf).Check()
	case x.utf8Atom, x.stringAtom:
		_ = xproto.ChangePropertyChecked(x.conn, xproto.PropModeReplace, e.Requestor, prop,
			e.Target, 8, uint32(len(text)), []byte(text)).Check()
	default:
		ok = false
		prop = 0
	}
	ev := xproto.SelectionNotifyEvent{
		Time:      e.Time,
		Requestor: e.Requestor,
		Selection: e.Selection,
		Target:    e.Target,
		Property:  prop,
	}
	if !ok {
		ev.Property = 0
	}
	_ = xproto.SendEventChecked(x.conn, false, e.Requestor, 0, string(ev.Bytes())).Check()
}

func clamp16(v int) int16 {
	if v > 32767 {
		return 32767
	}
	if v < -32768 {
		return -32768
	}
	return int16(v)
}

func (x *X11) Pointer(p proto.Pointer, screenW, screenH, originX, originY int) error {
	px, py := proto.MapPointer(p.X, p.Y, screenW, screenH)
	ax := clamp16(originX + px)
	ay := clamp16(originY + py)
	x.mu.Lock()
	defer x.mu.Unlock()
	if err := xtest.FakeInputChecked(x.conn, xMotionNotify, 0, 0, x.root, ax, ay, 0).Check(); err != nil {
		return err
	}
	pairs := []struct {
		bit    uint8
		button byte
	}{
		{1, 1},
		{2, 3},
		{4, 2},
	}
	for _, b := range pairs {
		was := x.lastButtons&b.bit != 0
		now := p.Buttons&b.bit != 0
		if was == now {
			continue
		}
		typ := byte(xButtonPress)
		if !now {
			typ = xButtonRelease
		}
		if err := xtest.FakeInputChecked(x.conn, typ, b.button, 0, x.root, 0, 0, 0).Check(); err != nil {
			return err
		}
	}
	x.lastButtons = p.Buttons & 7
	if p.Wheel != 0 {
		btn := byte(4)
		n := int(p.Wheel)
		if n < 0 {
			btn = 5
			n = -n
		}
		if n > 20 {
			n = 20
		}
		for i := 0; i < n; i++ {
			if err := xtest.FakeInputChecked(x.conn, xButtonPress, btn, 0, x.root, 0, 0, 0).Check(); err != nil {
				return err
			}
			if err := xtest.FakeInputChecked(x.conn, xButtonRelease, btn, 0, x.root, 0, 0, 0).Check(); err != nil {
				return err
			}
		}
	}
	return nil
}

func (x *X11) Key(k proto.Key) error {
	x.mu.Lock()
	defer x.mu.Unlock()
	if k.HID == 0 {
		return x.applyMods(k.Mods, k.Action == proto.KeyDown)
	}
	if k.Action == proto.KeyDown {
		if err := x.applyMods(k.Mods, true); err != nil {
			return err
		}
		return x.fakeKey(k.HID, true)
	}
	if err := x.fakeKey(k.HID, false); err != nil {
		return err
	}
	return x.applyMods(k.Mods, false)
}

func (x *X11) applyMods(mods uint8, down bool) error {
	syms := []xproto.Keysym{}
	if mods&1 != 0 {
		syms = append(syms, 0xffe3)
	}
	if mods&2 != 0 {
		syms = append(syms, 0xffe9)
	}
	if mods&4 != 0 {
		syms = append(syms, 0xffe1)
	}
	if mods&8 != 0 {
		syms = append(syms, 0xffeb)
	}
	if down {
		for _, s := range syms {
			if err := x.fakeSym(s, true); err != nil {
				return err
			}
		}
		return nil
	}
	for i := len(syms) - 1; i >= 0; i-- {
		if err := x.fakeSym(syms[i], false); err != nil {
			return err
		}
	}
	return nil
}

func (x *X11) fakeKey(hid uint16, down bool) error {
	sym, ok := hidToKeysym(hid)
	if !ok {
		return fmt.Errorf("unknown hid 0x%x", hid)
	}
	return x.fakeSym(sym, down)
}

func (x *X11) fakeSym(sym xproto.Keysym, down bool) error {
	kc, ok := x.keycode(sym)
	if !ok {
		return fmt.Errorf("no keycode for keysym 0x%x", sym)
	}
	typ := byte(xKeyPress)
	if !down {
		typ = xKeyRelease
	}
	return xtest.FakeInputChecked(x.conn, typ, byte(kc), 0, x.root, 0, 0, 0).Check()
}

func (x *X11) keycode(sym xproto.Keysym) (xproto.Keycode, bool) {
	setup := x.xu.Setup()
	keyMap := keybind.KeyMapGet(x.xu)
	if keyMap == nil {
		return 0, false
	}
	for kc := int(setup.MinKeycode); kc <= int(setup.MaxKeycode); kc++ {
		code := xproto.Keycode(kc)
		for col := byte(0); col < keyMap.KeysymsPerKeycode; col++ {
			if keybind.KeysymGet(x.xu, code, col) == sym {
				return code, true
			}
		}
	}
	return 0, false
}

func hidToKeysym(hid uint16) (xproto.Keysym, bool) {
	switch {
	case hid >= 0x04 && hid <= 0x1d:
		return xproto.Keysym(0x61 + (hid - 0x04)), true
	case hid >= 0x1e && hid <= 0x26:
		return xproto.Keysym(0x31 + (hid - 0x1e)), true
	case hid == 0x27:
		return 0x30, true
	case hid == 0x28:
		return 0xff0d, true
	case hid == 0x29:
		return 0xff1b, true
	case hid == 0x2a:
		return 0xff08, true
	case hid == 0x2b:
		return 0xff09, true
	case hid == 0x2c:
		return 0x20, true
	case hid >= 0x3a && hid <= 0x45:
		return xproto.Keysym(0xffbe + (hid - 0x3a)), true
	case hid == 0x4f:
		return 0xff53, true
	case hid == 0x50:
		return 0xff51, true
	case hid == 0x51:
		return 0xff54, true
	case hid == 0x52:
		return 0xff52, true
	default:
		return 0, false
	}
}

func (x *X11) PasteText(s string) error {
	x.mu.Lock()
	err := x.typeTextLocked(s)
	x.mu.Unlock()
	return err
}

func (x *X11) pasteClipboard(s string) error {
	prev, _ := x.readClipboard()
	if err := x.setClipboard(s); err != nil {
		return err
	}
	x.mu.Lock()
	snap, snapErr := x.xkbState()
	cur := snap.group
	if snapErr == nil {
		if hit, ok := x.findHit(0x76, cur); ok && hit.group != cur {
			if err := x.setLockedGroup(hit.group); err != nil {
				x.mu.Unlock()
				return err
			}
			cur = hit.group
		}
	}
	err := x.fakeSym(0xffe3, true)
	if err == nil {
		err = x.fakeSym(0x76, true)
	}
	_ = x.fakeSym(0x76, false)
	_ = x.fakeSym(0xffe3, false)
	if snapErr == nil && cur != snap.group {
		_ = x.setLockedGroup(snap.locked)
	}
	x.mu.Unlock()
	if err != nil {
		return err
	}
	time.AfterFunc(300*time.Millisecond, func() {
		_ = x.setClipboard(prev)
	})
	return nil
}

func (x *X11) setClipboard(s string) error {
	x.mu.Lock()
	x.ownText = s
	x.owning = true
	x.mu.Unlock()
	_ = xproto.ChangePropertyChecked(x.conn, xproto.PropModeReplace, x.win, x.propAtom,
		x.utf8Atom, 8, uint32(len(s)), []byte(s)).Check()
	return xproto.SetSelectionOwnerChecked(x.conn, x.win, x.clipAtom, 0).Check()
}

func (x *X11) readClipboard() (string, error) {
	for len(x.selNotify) > 0 {
		<-x.selNotify
	}
	if err := xproto.ConvertSelectionChecked(x.conn, x.win, x.clipAtom, x.utf8Atom, x.propAtom, 0).Check(); err != nil {
		return "", err
	}
	t := time.NewTimer(250 * time.Millisecond)
	defer t.Stop()
	select {
	case ev := <-x.selNotify:
		if ev.Property == 0 {
			return "", fmt.Errorf("clipboard empty")
		}
	case <-t.C:
		return "", fmt.Errorf("clipboard timeout")
	}
	rep, err := xproto.GetProperty(x.conn, true, x.win, x.propAtom, xproto.GetPropertyTypeAny, 0, 1<<16).Reply()
	if err != nil || rep == nil {
		return "", err
	}
	return string(rep.Value), nil
}

func (x *X11) Conn() *xgb.Conn { return x.conn }
