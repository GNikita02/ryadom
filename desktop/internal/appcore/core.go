package appcore

import (
	"sync"

	"ryadom/desktop/internal/audioplay"
	"ryadom/desktop/internal/decode"
	"ryadom/desktop/internal/hidmap"
	"ryadom/desktop/internal/inputdev"
	"ryadom/desktop/internal/logbuf"
	"ryadom/desktop/internal/pairs"
	"ryadom/desktop/internal/proto"
	"ryadom/desktop/internal/session"
)

type Frame struct {
	W, H int
	RGB  []byte
}

type Core struct {
	Log    *logbuf.Buf
	Sess   *session.Client
	Pairs  *pairs.Store
	Dec    *decode.Decoder
	Audio  *audioplay.Player
	Inputs chan inputdev.Event

	mu      sync.Mutex
	frame   Frame
	cx, cy  int
	buttons uint8
	mods    uint8
	osk     bool
	status  string
	addr    string
	port    string
	pin     string
	text    string
	focus   string // addr, port, pin, text, video
	quality uint8
	repaint func()
}

func New() *Core {
	lg := logbuf.New(200)
	st, err := pairs.Load()
	if err != nil && lg != nil {
		lg.Print("сопряжения: %v (продолжаем без файла)", err)
	}
	if st == nil {
		st = &pairs.Store{}
	}
	c := &Core{
		Log:     lg,
		Pairs:   st,
		Dec:     &decode.Decoder{Log: lg},
		Audio:   &audioplay.Player{Log: lg},
		Inputs:  make(chan inputdev.Event, 256),
		addr:    "127.0.0.1",
		port:    "49500",
		focus:   "addr",
		quality: proto.QualityNormal,
		cx:      32767,
		cy:      32767,
		status:  "нет соединения",
	}
	c.Sess = &session.Client{Log: lg}
	c.Sess.Ev = session.Events{
		OnGeometry: func(w, h int) {
			c.Dec.SetGeometry(w, h)
			c.mu.Lock()
			c.frame.W, c.frame.H = w, h
			c.mu.Unlock()
			c.kick()
		},
		OnFrame: func(annex []byte, _ byte) {
			rgb := c.Dec.Push(annex)
			if rgb == nil {
				return
			}
			w, h := c.Dec.Size()
			c.mu.Lock()
			c.frame = Frame{W: w, H: h, RGB: rgb}
			c.mu.Unlock()
			c.kick()
		},
		OnAudio: func(pcm []byte, rate uint32, ch uint8) {
			c.Audio.Play(pcm, rate, ch)
		},
		OnAuthFail: func(left uint8) {
			c.Log.Print("ошибка PIN, осталось попыток: %d", left)
			c.setStatus("отказ в авторизации")
		},
		OnAuthed: func(sw, sh, vp int) {
			c.setStatus("подключено")
		},
		OnPaired: func(name string, id [16]byte, key [32]byte) {
			host, port := c.Sess.Endpoint()
			_ = c.Pairs.Save(pairs.Pair{
				Name:   name,
				Host:   host,
				Port:   port,
				HostID: pairs.EncodeID(id),
				Key:    pairs.EncodeKey(key),
			})
			c.Log.Print("компьютер «%s» сохранён для быстрого входа", name)
			c.kick()
		},
		OnClosed: func(reason string) {
			c.Dec.Close()
			c.setStatus("нет соединения: " + reason)
			c.Log.Print("отключено: %s", reason)
		},
	}
	go c.inputLoop()
	return c
}

func (c *Core) SetRepaint(fn func()) { c.repaint = fn }

func (c *Core) kick() {
	if c.repaint != nil {
		c.repaint()
	}
}

func (c *Core) setStatus(s string) {
	c.mu.Lock()
	c.status = s
	c.mu.Unlock()
	c.kick()
}

func (c *Core) Snapshot() (Frame, string, string, string, string, string, bool, bool, []pairs.Pair, uint16, uint16, string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	f := c.frame
	if f.RGB != nil {
		rgb := make([]byte, len(f.RGB))
		copy(rgb, f.RGB)
		f.RGB = rgb
	}
	return f, c.addr, c.port, c.pin, c.text, c.status, c.Sess.Connected(), c.Audio.Mute(), c.Pairs.All(), uint16(c.cx), uint16(c.cy), c.focus
}

func (c *Core) SetField(name, v string) {
	c.mu.Lock()
	switch name {
	case "addr":
		c.addr = v
	case "port":
		c.port = v
	case "pin":
		if len(v) > 6 {
			v = v[:6]
		}
		c.pin = v
	case "text":
		c.text = v
	case "focus":
		c.focus = v
	}
	c.mu.Unlock()
}

func (c *Core) Focus() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.focus
}

func (c *Core) AppendFocus(r rune) {
	c.mu.Lock()
	switch c.focus {
	case "addr":
		c.addr += string(r)
	case "port":
		if r >= '0' && r <= '9' && len(c.port) < 5 {
			c.port += string(r)
		}
	case "pin":
		if r >= '0' && r <= '9' && len(c.pin) < 6 {
			c.pin += string(r)
		}
	case "text":
		c.text += string(r)
	}
	c.mu.Unlock()
}

func (c *Core) BackspaceFocus() {
	c.mu.Lock()
	cut := func(s string) string {
		if s == "" {
			return s
		}
		rs := []rune(s)
		return string(rs[:len(rs)-1])
	}
	switch c.focus {
	case "addr":
		c.addr = cut(c.addr)
	case "port":
		c.port = cut(c.port)
	case "pin":
		c.pin = cut(c.pin)
	case "text":
		c.text = cut(c.text)
	}
	c.mu.Unlock()
}

func (c *Core) ConnectPIN() {
	c.mu.Lock()
	addr, port, pin := c.addr, c.port, c.pin
	c.mu.Unlock()
	p := 49500
	if _, err := parsePort(port); err == nil {
		p, _ = parsePort(port)
	}
	c.Sess.Connect(addr, p, pin, nil)
}

func (c *Core) ConnectPair(p pairs.Pair) {
	c.mu.Lock()
	c.addr = p.Host
	c.port = itoa(p.Port)
	c.mu.Unlock()
	cp := p
	c.Sess.Connect(p.Host, p.Port, "", &cp)
}

func (c *Core) Disconnect() {
	c.Sess.Disconnect("пользователь")
}

func (c *Core) ToggleMute() {
	c.Audio.SetMute(!c.Audio.Mute())
	if c.Audio.Mute() {
		c.Log.Print("звук выключен")
	} else {
		c.Log.Print("звук включён")
	}
	c.kick()
}

func (c *Core) ToggleOSK() {
	c.mu.Lock()
	c.osk = !c.osk
	show := c.osk
	c.mu.Unlock()
	c.Sess.SendHostKeyboard(show)
	if show {
		c.Log.Print("клавиатура компьютера: показать")
	} else {
		c.Log.Print("клавиатура компьютера: скрыть")
	}
}

func (c *Core) SendTextField() {
	c.mu.Lock()
	s := c.text
	c.text = ""
	c.mu.Unlock()
	if s == "" {
		return
	}
	c.Sess.SendText(s)
}

func (c *Core) SetQuality(mode uint8) {
	c.quality = mode
	c.Sess.SendQuality(mode, 0, 0)
	c.Log.Print("качество mode=%d", mode)
}

func (c *Core) WindowPointer(nx, ny uint16, buttons uint8, wheel int16) {
	c.mu.Lock()
	c.cx, c.cy = int(nx), int(ny)
	c.buttons = buttons
	c.mu.Unlock()
	c.Sess.SendPointer(nx, ny, buttons, wheel)
}

func (c *Core) WindowKey(hid uint16, down bool, extraMod byte) {
	if c.Focus() != "video" && c.Focus() != "" {
		return
	}
	c.mu.Lock()
	if extraMod != 0 {
		if down {
			c.mods |= extraMod
		} else {
			c.mods &^= extraMod
		}
	}
	mods := c.mods
	c.mu.Unlock()
	c.Sess.SendKey(hid, down, mods)
}

func (c *Core) inputLoop() {
	for e := range c.Inputs {
		switch e.Kind {
		case inputdev.EvPointer:
			c.mu.Lock()
			if e.DX != 0 || e.DY != 0 {
				c.cx += e.DX
				c.cy += e.DY
				c.cx, c.cy = int(hidmap.ClampU16(c.cx)), int(hidmap.ClampU16(c.cy))
			}
			if e.Buttons != 0 {
				bit := e.Buttons & 0x7f
				if e.Buttons&0x80 != 0 {
					c.buttons |= bit
				} else {
					c.buttons &^= bit
				}
			}
			x, y, b := uint16(c.cx), uint16(c.cy), c.buttons
			c.mu.Unlock()
			c.Sess.SendPointer(x, y, b, e.Wheel)
			c.kick()
		case inputdev.EvKey, inputdev.EvDpad:
			c.WindowKey(e.HID, e.Down, e.Mods)
			if e.Kind == inputdev.EvDpad && e.Down && e.HID != 0 {
				c.Sess.SendKey(e.HID, false, 0)
			}
		}
	}
}

func parsePort(s string) (int, error) {
	n := 0
	if s == "" {
		return 49500, nil
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, errPort
		}
		n = n*10 + int(r-'0')
	}
	if n <= 0 || n > 65535 {
		return 0, errPort
	}
	return n, nil
}

var errPort = errString("порт")

type errString string

func (e errString) Error() string { return string(e) }

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	if neg {
		return "-" + s
	}
	return s
}
