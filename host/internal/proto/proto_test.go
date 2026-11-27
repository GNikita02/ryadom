package proto

import (
	"bytes"
	"encoding/hex"
	"io"
	"strings"
	"testing"
)

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	s = strings.ReplaceAll(s, " ", "")
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestVectors(t *testing.T) {
	cases := []struct {
		name string
		hex  string
		typ  byte
	}{
		{"ClientHello", "09 00 00 00 01 01 05 00 70 68 6f 6e 65", TypeClientHello},
		{"Auth", "07 00 00 00 03 30 34 32 30 36 39", TypeAuth},
		{"Pointer", "08 00 00 00 08 00 00 ff ff 01 00 00", TypePointer},
		{"Frame", "0e 00 00 00 15 01 00 00 00 00 00 00 00 00 00 00 00 01", TypeFrame},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			want := mustHex(t, tc.hex)
			typ, body, err := ReadMessage(bytes.NewReader(want))
			if err != nil {
				t.Fatal(err)
			}
			if typ != tc.typ {
				t.Fatalf("type %d want %d", typ, tc.typ)
			}
			var marshaled []byte
			switch typ {
			case TypeClientHello:
				var m ClientHello
				if err := m.Unmarshal(body); err != nil {
					t.Fatal(err)
				}
				if m.Version != 1 || m.Name != "phone" {
					t.Fatalf("%+v", m)
				}
				marshaled, err = m.Marshal()
			case TypeAuth:
				var m Auth
				if err := m.Unmarshal(body); err != nil {
					t.Fatal(err)
				}
				if string(m.PIN[:]) != "042069" {
					t.Fatalf("pin %q", m.PIN)
				}
				marshaled, err = m.Marshal()
			case TypePointer:
				var m Pointer
				if err := m.Unmarshal(body); err != nil {
					t.Fatal(err)
				}
				if m.X != 0 || m.Y != 65535 || m.Buttons != 1 || m.Wheel != 0 {
					t.Fatalf("%+v", m)
				}
				marshaled, err = m.Marshal()
			case TypeFrame:
				var m Frame
				if err := m.Unmarshal(body); err != nil {
					t.Fatal(err)
				}
				if m.Seq != 1 || m.CaptureUnixNano != 0 || m.Flags != FrameFlagIDR || len(m.AnnexB) != 0 {
					t.Fatalf("%+v", m)
				}
				marshaled, err = m.Marshal()
			}
			if err != nil {
				t.Fatal(err)
			}
			got, err := Encode(typ, marshaled)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("got %x want %x", got, want)
			}
		})
	}
}

func TestRoundTrips(t *testing.T) {
	t.Run("TextCyrillic", func(t *testing.T) {
		m := Text{UTF8: "привет"}
		body, err := m.Marshal()
		if err != nil {
			t.Fatal(err)
		}
		var back Text
		if err := back.Unmarshal(body); err != nil {
			t.Fatal(err)
		}
		if back.UTF8 != m.UTF8 {
			t.Fatalf("%q", back.UTF8)
		}
		frame, err := Encode(TypeText, body)
		if err != nil {
			t.Fatal(err)
		}
		typ, got, err := ReadMessage(bytes.NewReader(frame))
		if err != nil || typ != TypeText {
			t.Fatalf("%v %d", err, typ)
		}
		if !bytes.Equal(got, body) {
			t.Fatal(got)
		}
	})
	t.Run("Key", func(t *testing.T) {
		m := Key{HID: 0x04, Action: KeyDown, Mods: 1}
		body, _ := m.Marshal()
		var back Key
		if err := back.Unmarshal(body); err != nil || back != m {
			t.Fatalf("%+v %v", back, err)
		}
	})
	t.Run("KeyModsOnly", func(t *testing.T) {
		m := Key{HID: 0, Action: KeyDown, Mods: 0x0f}
		body, _ := m.Marshal()
		var back Key
		if err := back.Unmarshal(body); err != nil || back != m {
			t.Fatalf("%+v %v", back, err)
		}
	})
	t.Run("Quality", func(t *testing.T) {
		m := Quality{Mode: QualityFast}
		body, _ := m.Marshal()
		var back Quality
		if err := back.Unmarshal(body); err != nil || back != m {
			t.Fatal(back)
		}
	})
	t.Run("QualitySplit", func(t *testing.T) {
		m := Quality{FPS: 45, MaxW: 960}
		body, _ := m.Marshal()
		var back Quality
		if err := back.Unmarshal(body); err != nil || back != m {
			t.Fatal(back)
		}
		fps, maxW := ResolveQuality(m)
		if fps != 45 || maxW != 960 {
			t.Fatalf("resolved %d %d", fps, maxW)
		}
	})
	t.Run("Geometry", func(t *testing.T) {
		m := Geometry{Width: 1280, Height: 720}
		body, _ := m.Marshal()
		var back Geometry
		if err := back.Unmarshal(body); err != nil || back != m {
			t.Fatal(back)
		}
	})
	t.Run("AuthOk", func(t *testing.T) {
		var m AuthOk
		copy(m.Token[:], []byte("0123456789abcdef"))
		body, _ := m.Marshal()
		var back AuthOk
		if err := back.Unmarshal(body); err != nil || back != m {
			t.Fatal(back)
		}
	})
	t.Run("ServerHello", func(t *testing.T) {
		m := ServerHello{Version: 1, ScreenW: 1920, ScreenH: 1080, VideoPort: 49501}
		body, err := m.Marshal()
		if err != nil {
			t.Fatal(err)
		}
		var back ServerHello
		if err := back.Unmarshal(body); err != nil || back != m {
			t.Fatal(back)
		}
	})
}

func TestRejectPayloadLen(t *testing.T) {
	zero := []byte{0, 0, 0, 0}
	if _, _, err := ReadMessage(bytes.NewReader(zero)); err != ErrBadLen {
		t.Fatalf("zero: %v", err)
	}
	tooBig := make([]byte, 4)
	// 8388609
	tooBig[0] = 0x01
	tooBig[1] = 0x00
	tooBig[2] = 0x80
	tooBig[3] = 0x00
	if _, _, err := ReadMessage(bytes.NewReader(tooBig)); err != ErrBadLen {
		t.Fatalf("big: %v", err)
	}
}

func TestReadEOF(t *testing.T) {
	_, _, err := ReadMessage(bytes.NewReader(nil))
	if err != io.EOF {
		t.Fatal(err)
	}
}

func TestAudioRoundTrip(t *testing.T) {
	pcm := []byte{0, 1, 2, 3, 4, 5}
	msg := Audio{Seq: 7, Rate: 48000, Channels: 2, Codec: AudioOpus, PCM: pcm}
	body, err := msg.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if body[9] != AudioOpus {
		t.Fatalf("codec byte %d", body[9])
	}
	var back Audio
	if err := back.Unmarshal(body); err != nil {
		t.Fatal(err)
	}
	if back.Seq != 7 || back.Rate != 48000 || back.Channels != 2 || back.Codec != AudioOpus || string(back.PCM) != string(pcm) {
		t.Fatalf("%+v", back)
	}
}

func TestAudioPCMCodecZero(t *testing.T) {
	msg := Audio{Seq: 1, Rate: 48000, Channels: 2, Codec: AudioPCM, PCM: []byte{9, 8}}
	body, err := msg.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if body[9] != 0 {
		t.Fatal(body[9])
	}
}
