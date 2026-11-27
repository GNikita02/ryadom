package session

import (
	"bufio"
	"net"
	"sync"
	"testing"
	"time"

	"ryadom/desktop/internal/logbuf"
	"ryadom/desktop/internal/pairs"
	"ryadom/desktop/internal/proto"
)

func TestVectorsRoundtrip(t *testing.T) {
	ch := proto.ClientHello{Version: 1, Name: "phone"}
	b, err := ch.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	enc, err := proto.Encode(proto.TypeClientHello, b)
	if err != nil {
		t.Fatal(err)
	}
	if len(enc) != 13 {
		t.Fatalf("len %d", len(enc))
	}
	var a proto.Auth
	copy(a.PIN[:], "042069")
	ab, _ := a.Marshal()
	ae, _ := proto.Encode(proto.TypeAuth, ab)
	if ae[4] != proto.TypeAuth {
		t.Fatal(ae)
	}
	p := proto.Pointer{X: 0, Y: 65535, Buttons: 1}
	pb, _ := p.Marshal()
	pe, _ := proto.Encode(proto.TypePointer, pb)
	if pe[4] != 8 {
		t.Fatal()
	}
}

func TestLogDoesNotCrash(t *testing.T) {
	var m proto.LogLine
	if err := m.Unmarshal([]byte{3, 0, 'a', 'b', 'c'}); err != nil {
		t.Fatal(err)
	}
	if m.Text != "abc" {
		t.Fatal(m.Text)
	}
	c := &Client{Log: logbuf.New(10)}
	c.handleLog([]byte{3, 0, 'x', 'y', 'z'})
	c.handleLog([]byte{1}) // short, must not panic
}

func TestUnknownTypeIgnored(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	vln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer vln.Close()
	vport := vln.Addr().(*net.TCPAddr).Port

	var sawLog, sawFrame, closed string
	var mu sync.Mutex
	c := &Client{Log: logbuf.New(20)}
	c.Ev.OnFrame = func(a []byte, _ byte) {
		mu.Lock()
		sawFrame = "ok"
		mu.Unlock()
	}
	done := make(chan struct{})
	c.Ev.OnClosed = func(r string) {
		mu.Lock()
		closed = r
		mu.Unlock()
		close(done)
	}

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		w := bufio.NewWriter(conn)
		typ, _, err := proto.ReadMessage(conn)
		if err != nil || typ != proto.TypeClientHello {
			return
		}
		sh := proto.ServerHello{Version: 1, ScreenW: 100, ScreenH: 80, VideoPort: uint16(vport)}
		b, _ := sh.Marshal()
		_ = proto.WriteMessage(w, proto.TypeServerHello, b)
		typ, _, _ = proto.ReadMessage(conn)
		if typ != proto.TypeAuth && typ != proto.TypePairAuth {
			return
		}
		tok := proto.AuthOk{}
		tb, _ := tok.Marshal()
		_ = proto.WriteMessage(w, proto.TypeAuthOk, tb)
		lg := proto.LogLine{Text: "host-line"}
		lb, _ := lg.Marshal()
		_ = proto.WriteMessage(w, proto.TypeLog, lb)
		_ = proto.WriteMessage(w, 99, []byte{1, 2, 3}) // unknown
		geo := proto.Geometry{Width: 16, Height: 16}
		gb, _ := geo.Marshal()
		_ = proto.WriteMessage(w, proto.TypeGeometry, gb)
		time.Sleep(200 * time.Millisecond)
		_ = proto.WriteMessage(w, proto.TypeBye, nil)
	}()
	go func() {
		vc, err := vln.Accept()
		if err != nil {
			return
		}
		defer vc.Close()
		typ, _, err := proto.ReadMessage(vc)
		if err != nil || typ != proto.TypeVideoHello {
			return
		}
		_ = proto.WriteMessage(vc, 77, []byte{9}) // unknown video
		fr := proto.Frame{Seq: 1, Flags: proto.FrameFlagIDR, AnnexB: []byte{0, 0, 0, 1}}
		fb, _ := fr.Marshal()
		_ = proto.WriteMessage(vc, proto.TypeFrame, fb)
		time.Sleep(300 * time.Millisecond)
	}()

	c.Connect("127.0.0.1", port, "123456", nil)
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("timeout")
	}
	mu.Lock()
	defer mu.Unlock()
	if sawFrame != "ok" {
		t.Fatalf("frame not received, closed=%s", closed)
	}
	_ = sawLog
}

func TestPairAuthBytes(t *testing.T) {
	var id [16]byte
	var key [32]byte
	id[0] = 1
	key[0] = 2
	p := pairs.Pair{HostID: pairs.EncodeID(id), Key: pairs.EncodeKey(key)}
	got, ok1 := pairs.DecodeID(p.HostID)
	k2, ok2 := pairs.DecodeKey(p.Key)
	if !ok1 || !ok2 || got[0] != 1 || k2[0] != 2 {
		t.Fatal(p)
	}
}
