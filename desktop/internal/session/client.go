package session

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"ryadom/desktop/internal/audioplay"
	"ryadom/desktop/internal/logbuf"
	"ryadom/desktop/internal/pairs"
	"ryadom/desktop/internal/proto"
)

type Events struct {
	OnGeometry func(w, h int)
	OnFrame    func(annex []byte, flags byte)
	OnAudio    func(pcm []byte, rate uint32, ch uint8)
	OnAuthFail func(left uint8)
	OnAuthed   func(screenW, screenH int, videoPort int)
	OnPaired   func(name string, id [16]byte, key [32]byte)
	OnClosed   func(reason string)
	OnDisplays func(cur uint8, mons []proto.Monitor)
}

type Client struct {
	Log *logbuf.Buf
	Ev  Events

	mu      sync.Mutex
	ctrl    net.Conn
	video   net.Conn
	ctrlW   *bufio.Writer
	running bool
	gen     int
	addr    string
	port    int
}

func (c *Client) Connected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.running
}

func (c *Client) Endpoint() (string, int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.addr, c.port
}

func (c *Client) Connect(host string, port int, pin string, pair *pairs.Pair) {
	c.Disconnect("переподключение")
	c.mu.Lock()
	c.gen++
	gen := c.gen
	c.running = true
	c.addr = host
	c.port = port
	c.mu.Unlock()
	go c.run(gen, host, port, pin, pair)
}

func (c *Client) Disconnect(reason string) {
	c.mu.Lock()
	c.gen++
	was := c.running || c.ctrl != nil || c.video != nil
	c.running = false
	c.closeLocked()
	c.mu.Unlock()
	if was && c.Ev.OnClosed != nil {
		c.Ev.OnClosed(reason)
	}
}

func (c *Client) closeLocked() {
	if c.ctrl != nil {
		_ = proto.WriteMessage(c.ctrlW, proto.TypeBye, nil)
		_ = c.ctrl.Close()
		c.ctrl = nil
		c.ctrlW = nil
	}
	if c.video != nil {
		_ = c.video.Close()
		c.video = nil
	}
}

func (c *Client) Send(typ byte, body []byte) {
	c.mu.Lock()
	w := c.ctrlW
	c.mu.Unlock()
	if w == nil {
		return
	}
	if err := proto.WriteMessage(w, typ, body); err != nil && c.Log != nil {
		c.Log.Print("отправка: %v", err)
	}
}

func (c *Client) SendPointer(x, y uint16, buttons uint8, wheel int16) {
	m := proto.Pointer{X: x, Y: y, Buttons: buttons, Wheel: wheel}
	b, err := m.Marshal()
	if err != nil {
		return
	}
	c.Send(proto.TypePointer, b)
}

func (c *Client) SendKey(hid uint16, down bool, mods uint8) {
	act := byte(proto.KeyUp)
	if down {
		act = proto.KeyDown
	}
	m := proto.Key{HID: hid, Action: act, Mods: mods}
	b, _ := m.Marshal()
	c.Send(proto.TypeKey, b)
}

func (c *Client) SendText(s string) {
	if s == "" {
		return
	}
	m := proto.Text{UTF8: s}
	b, err := m.Marshal()
	if err != nil {
		return
	}
	c.Send(proto.TypeText, b)
}

func (c *Client) SendQuality(mode, fps uint8, maxW uint16) {
	m := proto.Quality{Mode: mode, FPS: fps, MaxW: maxW}
	b, _ := m.Marshal()
	c.Send(proto.TypeQuality, b)
}

func (c *Client) SendHostKeyboard(show bool) {
	m := proto.HostKeyboard{Show: show}
	b, _ := m.Marshal()
	c.Send(proto.TypeHostKeyboard, b)
}

func (c *Client) run(gen int, host string, port int, pin string, pair *pairs.Pair) {
	if err := c.handshake(gen, host, port, pin, pair); err != nil {
		if c.alive(gen) && c.Log != nil {
			c.Log.Print("соединение: %v", err)
		}
		c.fail(gen, err.Error())
	}
}

func (c *Client) alive(gen int) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.running && c.gen == gen
}

func (c *Client) fail(gen int, reason string) {
	c.mu.Lock()
	if c.gen != gen {
		c.mu.Unlock()
		return
	}
	c.running = false
	c.closeLocked()
	c.mu.Unlock()
	if c.Ev.OnClosed != nil {
		c.Ev.OnClosed(reason)
	}
}

func (c *Client) handshake(gen int, host string, port int, pin string, pair *pairs.Pair) error {
	if c.Log != nil {
		c.Log.Print("подключение к %s:%d", host, port)
	}
	d := net.Dialer{Timeout: 8 * time.Second}
	conn, err := d.Dial("tcp", net.JoinHostPort(host, fmt.Sprintf("%d", port)))
	if err != nil {
		return err
	}
	if tc, ok := conn.(*net.TCPConn); ok {
		_ = tc.SetNoDelay(true)
	}
	c.mu.Lock()
	if c.gen != gen {
		c.mu.Unlock()
		_ = conn.Close()
		return errors.New("отменено")
	}
	c.ctrl = conn
	c.ctrlW = bufio.NewWriter(conn)
	c.mu.Unlock()

	hello := proto.ClientHello{Version: proto.Version, Name: "desktop"}
	hb, err := hello.Marshal()
	if err != nil {
		return err
	}
	if err := proto.WriteMessage(c.ctrlW, proto.TypeClientHello, hb); err != nil {
		return err
	}

	typ, body, err := proto.ReadMessage(conn)
	if err != nil {
		return err
	}
	if typ != proto.TypeServerHello {
		return fmt.Errorf("ожидался ServerHello, type=%d", typ)
	}
	var sh proto.ServerHello
	if err := sh.Unmarshal(body); err != nil {
		return err
	}

	if pair != nil {
		id, ok1 := pairs.DecodeID(pair.HostID)
		key, ok2 := pairs.DecodeKey(pair.Key)
		if !ok1 || !ok2 {
			return errors.New("повреждена запись сопряжения")
		}
		pa := proto.PairAuth{HostID: id, Key: key}
		b, _ := pa.Marshal()
		if err := proto.WriteMessage(c.ctrlW, proto.TypePairAuth, b); err != nil {
			return err
		}
		if c.Log != nil {
			c.Log.Print("авторизация по сопряжению")
		}
	} else {
		if len(pin) != proto.PINLen {
			return errors.New("PIN должен быть из 6 цифр")
		}
		var a proto.Auth
		copy(a.PIN[:], pin)
		b, _ := a.Marshal()
		if err := proto.WriteMessage(c.ctrlW, proto.TypeAuth, b); err != nil {
			return err
		}
		if c.Log != nil {
			c.Log.Print("авторизация по PIN")
		}
	}

	for c.alive(gen) {
		typ, body, err := proto.ReadMessage(conn)
		if err != nil {
			return err
		}
		switch typ {
		case proto.TypeAuthFail:
			var f proto.AuthFail
			_ = f.Unmarshal(body)
			if c.Ev.OnAuthFail != nil {
				c.Ev.OnAuthFail(f.AttemptsLeft)
			}
			return fmt.Errorf("отказ в авторизации, осталось попыток: %d", f.AttemptsLeft)
		case proto.TypeAuthOk:
			var okm proto.AuthOk
			if err := okm.Unmarshal(body); err != nil {
				return err
			}
			vport := int(sh.VideoPort)
			if vport == 0 {
				vport = port + 1
			}
			if err := c.openVideo(gen, host, vport, okm.Token); err != nil {
				return err
			}
			if c.Ev.OnAuthed != nil {
				c.Ev.OnAuthed(int(sh.ScreenW), int(sh.ScreenH), vport)
			}
			if c.Log != nil {
				c.Log.Print("вход выполнен, видеопорт %d, экран %dx%d", vport, sh.ScreenW, sh.ScreenH)
			}
			go c.ctrlLoop(gen, conn)
			go c.videoLoop(gen)
			go c.pingLoop(gen)
			return nil
		case proto.TypeBye:
			return errors.New("хост закрыл соединение")
		case proto.TypeLog:
			c.handleLog(body)
		default:
			// ignore until AuthOk
		}
	}
	return errors.New("отменено")
}

func (c *Client) openVideo(gen int, host string, port int, token [16]byte) error {
	d := net.Dialer{Timeout: 8 * time.Second}
	conn, err := d.Dial("tcp", net.JoinHostPort(host, fmt.Sprintf("%d", port)))
	if err != nil {
		return fmt.Errorf("видеосокет: %w", err)
	}
	if tc, ok := conn.(*net.TCPConn); ok {
		_ = tc.SetNoDelay(true)
	}
	vh := proto.VideoHello{Token: token}
	b, _ := vh.Marshal()
	if err := proto.WriteMessage(conn, proto.TypeVideoHello, b); err != nil {
		_ = conn.Close()
		return err
	}
	c.mu.Lock()
	if c.gen != gen {
		c.mu.Unlock()
		_ = conn.Close()
		return errors.New("отменено")
	}
	c.video = conn
	c.mu.Unlock()
	return nil
}

func (c *Client) handleLog(body []byte) {
	var m proto.LogLine
	if err := m.Unmarshal(body); err != nil {
		if c.Log != nil {
			c.Log.Print("строка журнала хоста: не разобрана")
		}
		return
	}
	if c.Log != nil {
		c.Log.Print("хост: %s", m.Text)
	}
}

func (c *Client) ctrlLoop(gen int, conn net.Conn) {
	for c.alive(gen) {
		typ, body, err := proto.ReadMessage(conn)
		if err != nil {
			if c.alive(gen) {
				c.fail(gen, err.Error())
			}
			return
		}
		switch typ {
		case proto.TypePong:
		case proto.TypeGeometry:
			var g proto.Geometry
			if err := g.Unmarshal(body); err != nil {
				continue
			}
			if c.Log != nil {
				c.Log.Print("геометрия %dx%d", g.Width, g.Height)
			}
			if c.Ev.OnGeometry != nil {
				c.Ev.OnGeometry(int(g.Width), int(g.Height))
			}
		case proto.TypeDisplays:
			var d proto.Displays
			if err := d.Unmarshal(body); err != nil {
				continue
			}
			if c.Ev.OnDisplays != nil {
				c.Ev.OnDisplays(d.Current, d.Monitors)
			}
		case proto.TypePairGrant:
			var g proto.PairGrant
			if err := g.Unmarshal(body); err != nil {
				continue
			}
			if c.Log != nil {
				c.Log.Print("сопряжение с «%s»", g.Name)
			}
			if c.Ev.OnPaired != nil {
				c.Ev.OnPaired(g.Name, g.HostID, g.Key)
			}
		case proto.TypeLog:
			c.handleLog(body)
		case proto.TypeAudio:
			c.handleAudio(body)
		case proto.TypeBye:
			c.fail(gen, "хост закрыл соединение")
			return
		default:
			// неизвестный тип — не фатально
		}
	}
}

func (c *Client) videoLoop(gen int) {
	c.mu.Lock()
	v := c.video
	c.mu.Unlock()
	if v == nil {
		return
	}
	for c.alive(gen) {
		typ, body, err := proto.ReadMessage(v)
		if err != nil {
			if c.alive(gen) {
				if !errors.Is(err, io.EOF) && c.Log != nil {
					c.Log.Print("видео: %v", err)
				}
				c.fail(gen, "видеосокет закрыт")
			}
			return
		}
		switch typ {
		case proto.TypeFrame:
			var f proto.Frame
			if err := f.Unmarshal(body); err != nil {
				continue
			}
			if c.Ev.OnFrame != nil {
				c.Ev.OnFrame(f.AnnexB, f.Flags)
			}
		case proto.TypeAudio:
			c.handleAudio(body)
		case proto.TypeLog:
			c.handleLog(body)
		default:
		}
	}
}

func (c *Client) handleAudio(body []byte) {
	var a proto.Audio
	if err := a.Unmarshal(body); err != nil {
		return
	}
	if c.Ev.OnAudio == nil {
		return
	}
	if a.Codec == proto.AudioOpus {
		cb := c.Ev.OnAudio
		rate, ch := a.Rate, a.Channels
		audioplay.SubmitOpus(a.PCM, func(pcm []byte) {
			cb(pcm, rate, ch)
		})
		return
	}
	c.Ev.OnAudio(a.PCM, a.Rate, a.Channels)
}

func (c *Client) pingLoop(gen int) {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for c.alive(gen) {
		<-t.C
		if !c.alive(gen) {
			return
		}
		var p proto.Ping
		p.ClientUnixNano = uint64(time.Now().UnixNano())
		b := make([]byte, 8)
		binary.LittleEndian.PutUint64(b, p.ClientUnixNano)
		c.Send(proto.TypePing, b)
	}
}
