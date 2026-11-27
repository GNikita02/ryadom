package session

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/binary"
	"fmt"
	"image"
	"io"
	"net"
	"sync"
	"time"

	"ryadom/host/internal/audio"
	"ryadom/host/internal/discover"
	"ryadom/host/internal/identity"
	"ryadom/host/internal/logx"
	"ryadom/host/internal/platform"
	"ryadom/host/internal/proto"
	"ryadom/host/internal/video"
)

type Status struct {
	Hostname string
	Addrs    []string
	Port     int
	PIN      string
	Client   string
	FPS      int
	EncW     int
	EncH     int
	Display  int
	DisplayN int
	Logs     []string
}

type Server struct {
	pin   [6]byte
	token [16]byte

	ctrlLn  net.Listener
	vidLn   net.Listener
	Port    int
	VidPort int

	inp  platform.Input
	mdns *discover.Service

	mu         sync.Mutex
	clientName string
	hasClient  bool
	authed     bool
	fails      int
	lockUntil  time.Time

	ctrl     net.Conn
	video    net.Conn
	ctrlW    *bufio.Writer
	videoW   *bufio.Writer
	ctrlWMu  sync.Mutex
	videoWMu sync.Mutex

	quality  uint8
	fps      int
	maxW     int
	encW     int
	encH     int
	wantKey  bool
	seq      uint32
	screenW  int
	screenH  int
	displays []image.Rectangle
	dispIx   int
	ident    identity.Identity
	lastIDR  time.Time
	lastSend time.Time
	repeat   bool

	enc    video.Encoder
	grab   *video.Stream
	cap    video.Capture
	sendMu sync.Mutex

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	textMu   sync.Mutex
	textBuf  string
	textTime time.Time

	inMu   sync.Mutex
	inQ    []inEvent
	inWake chan struct{}

	OnStatus func(Status)
}

const (
	inPtr = iota + 1
	inKey
	inText
	inQueueCap = 128
)

type inEvent struct {
	kind int
	ptr  proto.Pointer
	key  proto.Key
	text string
}

func New() (*Server, error) {
	var pinN [4]byte
	if _, err := rand.Read(pinN[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(pinN[:]) % 1000000
	pin := fmt.Sprintf("%06d", n)
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return nil, err
	}
	sz, err := platform.PrimarySize()
	if err != nil {
		sz = platform.ScreenSize{W: 1920, H: 1080}
	}
	inp, err := platform.Open()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &Server{
		inp:     inp,
		quality: proto.QualityNormal,
		fps:     24,
		maxW:    1280,
		screenW: sz.W,
		screenH: sz.H,
		ctx:     ctx,
		cancel:  cancel,
		inWake:  make(chan struct{}, 1),
	}
	copy(s.pin[:], pin)
	s.token = token
	id, err := identity.Load()
	if err != nil {
		cancel()
		inp.Close()
		return nil, err
	}
	s.ident = id
	logx.AddHook(s.forwardLog)
	s.displays = platform.DisplayBounds()
	if len(s.displays) == 0 {
		s.displays = []image.Rectangle{image.Rect(0, 0, s.screenW, s.screenH)}
	}
	s.screenW = s.displays[0].Dx()
	s.screenH = s.displays[0].Dy()
	return s, nil
}

func (s *Server) PIN() string { return string(s.pin[:]) }

func (s *Server) Listen() error {
	for p := 49500; p < 60000; p += 2 {
		cl, err1 := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", p))
		if err1 != nil {
			continue
		}
		vl, err2 := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", p+1))
		if err2 != nil {
			_ = cl.Close()
			continue
		}
		s.ctrlLn = cl
		s.vidLn = vl
		s.Port = p
		s.VidPort = p + 1
		mdns, err := discover.Publish(discover.Hostname(), p)
		if err == nil {
			s.mdns = mdns
		}
		logx.Line("слушаем %s и видеопорт %d", cl.Addr().String(), s.VidPort)
		return nil
	}
	return fmt.Errorf("no free port pair from 49500")
}

func (s *Server) Start() {
	s.wg.Add(5)
	go func() {
		defer s.wg.Done()
		s.acceptControl()
	}()
	go func() {
		defer s.wg.Done()
		s.inputLoop()
	}()
	go func() {
		defer s.wg.Done()
		s.acceptVideo()
	}()
	go func() {
		defer s.wg.Done()
		s.captureLoop()
	}()
	go func() {
		defer s.wg.Done()
		s.audioLoop()
	}()
	s.pushStatus()
}

func (s *Server) Stop() {
	s.cancel()
	if s.ctrlLn != nil {
		_ = s.ctrlLn.Close()
	}
	if s.vidLn != nil {
		_ = s.vidLn.Close()
	}
	s.mu.Lock()
	if s.ctrl != nil {
		_ = s.ctrl.Close()
	}
	if s.video != nil {
		_ = s.video.Close()
	}
	s.mu.Unlock()
	s.mu.Lock()
	if s.grab != nil {
		s.grab.Close()
		s.grab = nil
	}
	s.mu.Unlock()
	s.enc.Close()
	if s.mdns != nil {
		s.mdns.Shutdown()
	}
	if s.inp != nil {
		s.inp.Close()
	}
	s.wg.Wait()
}

func nodelay(c net.Conn) {
	if t, ok := c.(*net.TCPConn); ok {
		_ = t.SetNoDelay(true)
	}
}

func (s *Server) acceptControl() {
	for {
		c, err := s.ctrlLn.Accept()
		if err != nil {
			return
		}
		nodelay(c)
		s.mu.Lock()
		if s.ctrl != nil {
			_ = s.ctrl.Close()
		}
		if s.video != nil {
			_ = s.video.Close()
			s.video = nil
			s.videoW = nil
		}
		s.hasClient = true
		s.ctrl = c
		s.ctrlW = bufio.NewWriter(c)
		s.authed = false
		s.fails = 0
		s.mu.Unlock()
		logx.Line("клиент подключился %s", c.RemoteAddr())
		go s.serveControl(c)
	}
}

func (s *Server) acceptVideo() {
	for {
		c, err := s.vidLn.Accept()
		if err != nil {
			return
		}
		nodelay(c)
		go s.serveVideo(c)
	}
}

func (s *Server) writeCtrl(typ byte, body []byte) error {
	s.ctrlWMu.Lock()
	defer s.ctrlWMu.Unlock()
	s.mu.Lock()
	w := s.ctrlW
	s.mu.Unlock()
	if w == nil {
		return io.ErrClosedPipe
	}
	return proto.WriteMessage(w, typ, body)
}

func (s *Server) writeVideo(typ byte, body []byte) error {
	s.videoWMu.Lock()
	defer s.videoWMu.Unlock()
	s.mu.Lock()
	w := s.videoW
	s.mu.Unlock()
	if w == nil {
		return io.ErrClosedPipe
	}
	return proto.WriteMessage(w, typ, body)
}

func (s *Server) serveControl(c net.Conn) {
	defer func() {
		s.flushText()
		_ = c.Close()
		dropped := false
		s.mu.Lock()
		if s.ctrl == c {
			dropped = true
			s.ctrl = nil
			s.ctrlW = nil
			s.hasClient = false
			s.authed = false
			s.clientName = ""
			if s.video != nil {
				_ = s.video.Close()
				s.video = nil
				s.videoW = nil
			}
			s.seq = 0
		}
		s.mu.Unlock()
		if dropped {
			logx.Line("клиент отключился %s", c.RemoteAddr())
		}
		s.pushStatus()
	}()
	for {
		typ, body, err := proto.ReadMessage(c)
		if err != nil {
			return
		}
		if err := s.onControl(typ, body); err != nil {
			return
		}
	}
}

func (s *Server) onControl(typ byte, body []byte) error {
	s.mu.Lock()
	authed := s.authed
	s.mu.Unlock()
	if !authed {
		switch typ {
		case proto.TypeClientHello:
			var m proto.ClientHello
			if err := m.Unmarshal(body); err != nil {
				return err
			}
			s.mu.Lock()
			s.clientName = m.Name
			s.mu.Unlock()
			hello := proto.ServerHello{
				Version:   proto.Version,
				ScreenW:   uint16(s.screenW),
				ScreenH:   uint16(s.screenH),
				VideoPort: uint16(s.VidPort),
			}
			b, err := hello.Marshal()
			if err != nil {
				return err
			}
			return s.writeCtrl(proto.TypeServerHello, b)
		case proto.TypeAuth:
			return s.handleAuth(body)
		case proto.TypePairAuth:
			return s.handlePair(body)
		case proto.TypeBye:
			return io.EOF
		default:
			return fmt.Errorf("unexpected type %d before auth", typ)
		}
	}
	switch typ {
	case proto.TypePing:
		var p proto.Ping
		if err := p.Unmarshal(body); err != nil {
			return err
		}
		pong := proto.Pong{ClientUnixNano: p.ClientUnixNano, HostUnixNano: uint64(time.Now().UnixNano())}
		b, err := pong.Marshal()
		if err != nil {
			return err
		}
		return s.writeCtrl(proto.TypePong, b)
	case proto.TypePointer:
		var p proto.Pointer
		if err := p.Unmarshal(body); err != nil {
			return err
		}
		s.enqueueInput(inEvent{kind: inPtr, ptr: p})
		return nil
	case proto.TypeSelectDisplay:
		var d proto.SelectDisplay
		if err := d.Unmarshal(body); err != nil {
			return err
		}
		s.switchDisplay(int(d.Index))
		return nil
	case proto.TypeKey:
		var k proto.Key
		if err := k.Unmarshal(body); err != nil {
			return err
		}
		s.enqueueInput(inEvent{kind: inKey, key: k})
		return nil
	case proto.TypeText:
		var t proto.Text
		if err := t.Unmarshal(body); err != nil {
			return err
		}
		s.queueText(t.UTF8)
		return nil
	case proto.TypeQuality:
		var q proto.Quality
		if err := q.Unmarshal(body); err != nil {
			return err
		}
		fps, maxW := proto.ResolveQuality(q)
		s.mu.Lock()
		changed := fps != s.fps || maxW != s.maxW
		s.quality = q.Mode
		s.fps = fps
		s.maxW = maxW
		if changed {
			s.wantKey = true
		}
		s.mu.Unlock()
		if changed {
			logx.Line("качество: %d fps, ширина %d", fps, maxW)
			s.pushStatus()
		}
		return nil
	case proto.TypeHostKeyboard:
		var k proto.HostKeyboard
		if err := k.Unmarshal(body); err != nil {
			return err
		}
		if k.Show {
			if err := platform.ShowOSK(); err != nil {
				logx.Line("клавиатура: не открылась: %v", err)
			} else {
				logx.Line("клавиатура: показана")
			}
		} else {
			if err := platform.HideOSK(); err != nil {
				logx.Line("клавиатура: не закрылась: %v", err)
			} else {
				logx.Line("клавиатура: скрыта")
			}
		}
		return nil
	case proto.TypeRequestKeyframe:
		s.mu.Lock()
		s.wantKey = true
		s.mu.Unlock()
		return nil
	case proto.TypeBye:
		b, _ := proto.Encode(proto.TypeBye, nil)
		_ = b
		_ = s.writeCtrl(proto.TypeBye, nil)
		return io.EOF
	default:
		return nil
	}
}

func (s *Server) handleAuth(body []byte) error {
	var a proto.Auth
	if err := a.Unmarshal(body); err != nil {
		return err
	}
	s.mu.Lock()
	if time.Now().Before(s.lockUntil) {
		s.mu.Unlock()
		logx.Line("вход по PIN отклонён: пауза после ошибок")
		fail := proto.AuthFail{AttemptsLeft: 0}
		b, _ := fail.Marshal()
		return s.writeCtrl(proto.TypeAuthFail, b)
	}
	if subtle.ConstantTimeCompare(a.PIN[:], s.pin[:]) == 1 {
		s.fails = 0
		s.authed = true
		tok := s.token
		name := s.clientName
		s.mu.Unlock()
		logx.Line("вход по PIN принят (%s)", name)
		ok := proto.AuthOk{Token: tok}
		b, err := ok.Marshal()
		if err != nil {
			return err
		}
		err = s.writeCtrl(proto.TypeAuthOk, b)
		s.pushStatus()
		if err != nil {
			return err
		}
		return s.afterAuth()
	}
	s.fails++
	left := 5 - s.fails
	if left <= 0 {
		left = 0
		s.lockUntil = time.Now().Add(30 * time.Second)
		s.fails = 0
	}
	s.mu.Unlock()
	logx.Line("вход по PIN отклонён, осталось попыток: %d", left)
	fail := proto.AuthFail{AttemptsLeft: uint8(left)}
	b, _ := fail.Marshal()
	return s.writeCtrl(proto.TypeAuthFail, b)
}

func (s *Server) handlePair(body []byte) error {
	var a proto.PairAuth
	if err := a.Unmarshal(body); err != nil {
		return err
	}
	idOK := subtle.ConstantTimeCompare(a.HostID[:], s.ident.HostID[:]) == 1
	keyOK := subtle.ConstantTimeCompare(a.Key[:], s.ident.Key[:]) == 1
	if !idOK || !keyOK {
		logx.Line("вход по ключу пары отклонён")
		fail := proto.AuthFail{AttemptsLeft: 1}
		b, _ := fail.Marshal()
		return s.writeCtrl(proto.TypeAuthFail, b)
	}
	s.mu.Lock()
	s.fails = 0
	s.authed = true
	tok := s.token
	name := s.clientName
	s.mu.Unlock()
	logx.Line("вход по ключу пары принят (%s)", name)
	ok := proto.AuthOk{Token: tok}
	b, err := ok.Marshal()
	if err != nil {
		return err
	}
	if err := s.writeCtrl(proto.TypeAuthOk, b); err != nil {
		return err
	}
	s.pushStatus()
	return s.afterAuth()
}

func (s *Server) afterAuth() error {
	if err := s.sendPairGrant(); err != nil {
		return err
	}
	s.refreshDisplays()
	return s.sendDisplays()
}

func (s *Server) sendPairGrant() error {
	g := proto.PairGrant{Name: discover.Hostname(), HostID: s.ident.HostID, Key: s.ident.Key}
	b, err := g.Marshal()
	if err != nil {
		return err
	}
	return s.writeCtrl(proto.TypePairGrant, b)
}

func (s *Server) refreshDisplays() {
	ds := platform.DisplayBounds()
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(ds) == 0 {
		return
	}
	s.displays = ds
	if s.dispIx >= len(ds) {
		s.dispIx = 0
	}
	b := ds[s.dispIx]
	s.screenW = b.Dx()
	s.screenH = b.Dy()
}

func (s *Server) sendDisplays() error {
	s.mu.Lock()
	msg := proto.Displays{Current: uint8(s.dispIx)}
	for i, b := range s.displays {
		w, h := b.Dx(), b.Dy()
		if w > 65535 {
			w = 65535
		}
		if h > 65535 {
			h = 65535
		}
		msg.Monitors = append(msg.Monitors, proto.Monitor{
			Index:  uint8(i),
			X:      int32(b.Min.X),
			Y:      int32(b.Min.Y),
			Width:  uint16(w),
			Height: uint16(h),
		})
	}
	s.mu.Unlock()
	body, err := msg.Marshal()
	if err != nil {
		return err
	}
	return s.writeCtrl(proto.TypeDisplays, body)
}

func (s *Server) switchDisplay(index int) {
	s.mu.Lock()
	if index < 0 || index >= len(s.displays) || index == s.dispIx {
		s.mu.Unlock()
		return
	}
	s.dispIx = index
	b := s.displays[index]
	s.screenW = b.Dx()
	s.screenH = b.Dy()
	s.wantKey = true
	s.mu.Unlock()
	s.cap.Reset()
	s.pushStatus()
	_ = s.sendDisplays()
}

func (s *Server) enqueueInput(ev inEvent) {
	s.inMu.Lock()
	q := s.inQ
	if ev.kind == inPtr && ev.ptr.Wheel == 0 && len(q) > 0 {
		last := &q[len(q)-1]
		if last.kind == inPtr && last.ptr.Wheel == 0 && last.ptr.Buttons == ev.ptr.Buttons {
			*last = ev
			s.inMu.Unlock()
			s.wakeInput()
			return
		}
	}
	if len(q) >= inQueueCap {
		kept := q[:0]
		skipped := false
		for _, e := range q {
			if !skipped && e.kind == inPtr && e.ptr.Wheel == 0 {
				skipped = true
				continue
			}
			kept = append(kept, e)
		}
		if !skipped {
			s.inMu.Unlock()
			return
		}
		q = kept
	}
	s.inQ = append(q, ev)
	s.inMu.Unlock()
	s.wakeInput()
}

func (s *Server) wakeInput() {
	select {
	case s.inWake <- struct{}{}:
	default:
	}
}

func (s *Server) inputLoop() {
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-s.inWake:
		}
		for {
			s.inMu.Lock()
			if len(s.inQ) == 0 {
				s.inMu.Unlock()
				break
			}
			ev := s.inQ[0]
			s.inQ = s.inQ[1:]
			s.inMu.Unlock()
			switch ev.kind {
			case inPtr:
				b := s.currentBounds()
				_ = s.inp.Pointer(ev.ptr, b.Dx(), b.Dy(), b.Min.X, b.Min.Y)
			case inKey:
				s.flushTextNow()
				_ = s.inp.Key(ev.key)
			case inText:
				s.queueText(ev.text)
			}
		}
	}
}

func (s *Server) currentBounds() image.Rectangle {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.displays) == 0 {
		return image.Rect(0, 0, s.screenW, s.screenH)
	}
	i := s.dispIx
	if i < 0 || i >= len(s.displays) {
		i = 0
	}
	return s.displays[i]
}

func (s *Server) serveVideo(c net.Conn) {
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	typ, body, err := proto.ReadMessage(c)
	if err != nil || typ != proto.TypeVideoHello {
		_ = c.Close()
		return
	}
	var h proto.VideoHello
	if err := h.Unmarshal(body); err != nil {
		_ = c.Close()
		return
	}
	s.mu.Lock()
	ok := s.authed && subtle.ConstantTimeCompare(h.Token[:], s.token[:]) == 1
	if !ok {
		s.mu.Unlock()
		_ = c.Close()
		return
	}
	if s.video != nil && s.video != c {
		_ = s.video.Close()
	}
	_ = c.SetDeadline(time.Time{})
	s.video = c
	s.videoW = bufio.NewWriter(c)
	s.seq = 0
	s.wantKey = true
	s.mu.Unlock()
	s.pushStatus()
	buf := make([]byte, 1)
	_, _ = c.Read(buf)
	_ = c.Close()
	s.mu.Lock()
	if s.video == c {
		s.video = nil
		s.videoW = nil
	}
	s.mu.Unlock()
}

func (s *Server) sendGeometry(w, h int) {
	g := proto.Geometry{Width: uint16(w), Height: uint16(h)}
	b, err := g.Marshal()
	if err != nil {
		return
	}
	_ = s.writeCtrl(proto.TypeGeometry, b)
}

func (s *Server) captureLoop() {
	defer func() {
		s.mu.Lock()
		if s.grab != nil {
			s.grab.Close()
			s.grab = nil
		}
		s.mu.Unlock()
	}()
	for {
		if s.ctx.Err() != nil {
			return
		}
		s.mu.Lock()
		ready := s.video != nil && s.authed
		fps := s.fps
		maxW := s.maxW
		wantKey := s.wantKey
		bounds := image.Rectangle{}
		if ready {
			if len(s.displays) == 0 {
				bounds = image.Rect(0, 0, s.screenW, s.screenH)
			} else {
				i := s.dispIx
				if i < 0 || i >= len(s.displays) {
					i = 0
				}
				bounds = s.displays[i]
			}
		}
		s.mu.Unlock()
		if fps < 1 {
			fps = 24
		}
		if maxW < 640 {
			maxW = 1280
		}
		if !ready || bounds.Dx() < 2 {
			time.Sleep(30 * time.Millisecond)
			continue
		}
		s.mu.Lock()
		g := s.grab
		same := g != nil && g.Rect == bounds && g.FPS == fps && g.MaxW == maxW && !wantKey
		s.mu.Unlock()
		if !same {
			if g != nil {
				g.Close()
			}
			ng, err := video.StartStream(bounds, maxW, fps)
			if err != nil {
				s.mu.Lock()
				if s.grab == g {
					s.grab = nil
				}
				s.mu.Unlock()
				time.Sleep(200 * time.Millisecond)
				continue
			}
			s.mu.Lock()
			s.grab = ng
			s.encW, s.encH = ng.W, ng.H
			s.wantKey = false
			s.mu.Unlock()
			s.sendGeometry(ng.W, ng.H)
			s.pushStatus()
			g = ng
		}
		au, err := g.ReadAU()
		if err != nil {
			g.Close()
			s.mu.Lock()
			if s.grab == g {
				s.grab = nil
			}
			s.mu.Unlock()
			if s.ctx.Err() != nil {
				return
			}
			continue
		}
		if len(au) == 0 {
			continue
		}
		s.sendAU(au)
	}
}

func (s *Server) sendAU(au []byte) {
	s.mu.Lock()
	s.seq++
	seq := s.seq
	s.mu.Unlock()
	fr := proto.Frame{Seq: seq, CaptureUnixNano: uint64(time.Now().UnixNano()), AnnexB: au}
	if video.HasNAL(au, video.NALIDR) {
		fr.Flags = proto.FrameFlagIDR
		s.lastIDR = time.Now()
	}
	body, err := fr.Marshal()
	if err != nil {
		return
	}
	if err := s.writeVideo(proto.TypeFrame, body); err == nil {
		s.lastSend = time.Now()
	}
}

func (s *Server) audioLoop() {
	var cap *audio.Capture
	defer func() {
		if cap != nil {
			cap.Close()
		}
	}()
	var seq uint32
	for {
		if s.ctx.Err() != nil {
			return
		}
		s.mu.Lock()
		ready := s.video != nil && s.authed
		s.mu.Unlock()
		if !ready {
			if cap != nil {
				cap.Close()
				cap = nil
			}
			select {
			case <-s.ctx.Done():
				return
			case <-time.After(50 * time.Millisecond):
			}
			continue
		}
		if cap == nil {
			dev, err := audio.MonitorDevice()
			if err != nil {
				logx.Line("аудио: устройство не найдено: %v", err)
				time.Sleep(time.Second)
				continue
			}
			next, err := audio.Start(dev)
			if err != nil {
				logx.Line("аудио: не запустилось: %v", err)
				time.Sleep(time.Second)
				continue
			}
			cap = next
		}
		buf, err := cap.Read()
		if err != nil {
			cap.Close()
			cap = nil
			continue
		}
		seq++
		pkt := proto.Audio{
			Seq:      seq,
			Rate:     audio.Rate,
			Channels: audio.Channels,
			Codec:    cap.Codec(),
			PCM:      buf,
		}
		body, err := pkt.Marshal()
		if err != nil {
			continue
		}
		_ = s.writeVideo(proto.TypeAudio, body)
	}
}

func (s *Server) queueText(t string) {
	s.textMu.Lock()
	s.textBuf += t
	s.textTime = time.Now()
	s.textMu.Unlock()
	time.AfterFunc(8*time.Millisecond, s.flushText)
}

func (s *Server) flushText() {
	s.textMu.Lock()
	if s.textBuf == "" || time.Since(s.textTime) < 8*time.Millisecond {
		s.textMu.Unlock()
		return
	}
	batch := s.textBuf
	s.textBuf = ""
	s.textMu.Unlock()
	_ = s.inp.PasteText(batch)
}

func (s *Server) flushTextNow() {
	s.textMu.Lock()
	batch := s.textBuf
	s.textBuf = ""
	s.textMu.Unlock()
	if batch == "" {
		return
	}
	_ = s.inp.PasteText(batch)
}

func (s *Server) pushStatus() {
	s.mu.Lock()
	s.pushStatusLocked()
	s.mu.Unlock()
}

func (s *Server) pushStatusLocked() {
	if s.OnStatus == nil {
		return
	}
	name := s.clientName
	if !s.authed || name == "" {
		name = ""
	}
	fps := s.fps
	st := Status{
		Hostname: discover.Hostname(),
		Addrs:    platform.LANIPv4(),
		Port:     s.Port,
		PIN:      string(s.pin[:]),
		Client:   name,
		FPS:      fps,
		EncW:     s.encW,
		EncH:     s.encH,
		Display:  s.dispIx + 1,
		DisplayN: len(s.displays),
		Logs:     logx.Recent(15),
	}
	fn := s.OnStatus
	go fn(st)
}

func (s *Server) forwardLog(line string) {
	s.mu.Lock()
	ok := s.authed && s.ctrlW != nil
	s.mu.Unlock()
	if !ok {
		return
	}
	m := proto.LogLine{Text: line}
	b, err := m.Marshal()
	if err != nil {
		return
	}
	_ = s.writeCtrl(proto.TypeLog, b)
	s.pushStatus()
}

func (s *Server) StatusSnapshot() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	name := s.clientName
	if !s.authed {
		name = ""
	}
	fps := s.fps
	return Status{
		Hostname: discover.Hostname(),
		Addrs:    platform.LANIPv4(),
		Port:     s.Port,
		PIN:      string(s.pin[:]),
		Client:   name,
		FPS:      fps,
		EncW:     s.encW,
		EncH:     s.encH,
		Display:  s.dispIx + 1,
		DisplayN: len(s.displays),
		Logs:     logx.Recent(15),
	}
}
