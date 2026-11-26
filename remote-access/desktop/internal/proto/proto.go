// Package proto is a wire-compatible copy of ryadom/host/internal/proto.
// Go forbids importing another module's internal/ tree, so the desktop
// client cannot use "ryadom/host/internal/proto" even with a replace.
package proto

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const (
	MaxPayload = 8388608
	Version    = 1
	MaxName    = 64
	MaxText    = 4096
	TokenLen   = 16
	PINLen     = 6
)

const (
	TypeClientHello     byte = 1
	TypeServerHello     byte = 2
	TypeAuth            byte = 3
	TypeAuthOk          byte = 4
	TypeAuthFail        byte = 5
	TypePing            byte = 6
	TypePong            byte = 7
	TypePointer         byte = 8
	TypeKey             byte = 9
	TypeText            byte = 10
	TypeBye             byte = 11
	TypeRequestKeyframe byte = 12
	TypeQuality         byte = 13
	TypeGeometry        byte = 14
	TypeDisplays        byte = 15
	TypeSelectDisplay   byte = 16
	TypePairGrant       byte = 18
	TypePairAuth        byte = 19
	TypeVideoHello      byte = 20
	TypeFrame           byte = 21
	TypeAudio           byte = 22
	TypeLog             byte = 23
	TypeHostKeyboard    byte = 24
)

const (
	QualityEco    = 0
	QualityNormal = 1
	QualityFast   = 2

	KeyUp   = 0
	KeyDown = 1

	FrameFlagIDR = 1
)

var (
	ErrBadLen     = errors.New("invalid payload_len")
	ErrShort      = errors.New("short message body")
	ErrBadVersion = errors.New("unsupported protocol version")
	ErrBadName    = errors.New("invalid client name")
	ErrBadText    = errors.New("invalid text payload")
	ErrBadType    = errors.New("unknown message type")
)

func ReadMessage(r io.Reader) (typ byte, body []byte, err error) {
	var plen uint32
	if err = binary.Read(r, binary.LittleEndian, &plen); err != nil {
		return 0, nil, err
	}
	if plen == 0 || plen > MaxPayload {
		return 0, nil, ErrBadLen
	}
	buf := make([]byte, plen)
	if _, err = io.ReadFull(r, buf); err != nil {
		return 0, nil, err
	}
	return buf[0], buf[1:], nil
}

func WriteMessage(w io.Writer, typ byte, body []byte) error {
	plen := uint32(1 + len(body))
	if plen == 0 || plen > MaxPayload {
		return ErrBadLen
	}
	hdr := make([]byte, 5+len(body))
	binary.LittleEndian.PutUint32(hdr[:4], plen)
	hdr[4] = typ
	copy(hdr[5:], body)
	if _, err := w.Write(hdr); err != nil {
		return err
	}
	if bw, ok := w.(*bufio.Writer); ok {
		return bw.Flush()
	}
	return nil
}

type ClientHello struct {
	Version uint8
	Name    string
}

func (m ClientHello) Marshal() ([]byte, error) {
	if len(m.Name) > MaxName {
		return nil, ErrBadName
	}
	b := make([]byte, 3+len(m.Name))
	b[0] = m.Version
	binary.LittleEndian.PutUint16(b[1:3], uint16(len(m.Name)))
	copy(b[3:], m.Name)
	return b, nil
}

func (m *ClientHello) Unmarshal(body []byte) error {
	if len(body) < 3 {
		return ErrShort
	}
	m.Version = body[0]
	n := int(binary.LittleEndian.Uint16(body[1:3]))
	if n > MaxName || 3+n != len(body) {
		return ErrBadName
	}
	m.Name = string(body[3 : 3+n])
	if m.Version != Version {
		return ErrBadVersion
	}
	return nil
}

type ServerHello struct {
	Version   uint8
	ScreenW   uint16
	ScreenH   uint16
	VideoPort uint16
}

func (m ServerHello) Marshal() ([]byte, error) {
	b := make([]byte, 7)
	b[0] = m.Version
	binary.LittleEndian.PutUint16(b[1:3], m.ScreenW)
	binary.LittleEndian.PutUint16(b[3:5], m.ScreenH)
	binary.LittleEndian.PutUint16(b[5:7], m.VideoPort)
	return b, nil
}

func (m *ServerHello) Unmarshal(body []byte) error {
	if len(body) < 7 {
		return ErrShort
	}
	m.Version = body[0]
	m.ScreenW = binary.LittleEndian.Uint16(body[1:3])
	m.ScreenH = binary.LittleEndian.Uint16(body[3:5])
	m.VideoPort = binary.LittleEndian.Uint16(body[5:7])
	if m.Version != Version {
		return ErrBadVersion
	}
	return nil
}

type Auth struct {
	PIN [PINLen]byte
}

func (m Auth) Marshal() ([]byte, error) {
	return append([]byte(nil), m.PIN[:]...), nil
}

func (m *Auth) Unmarshal(body []byte) error {
	if len(body) != PINLen {
		return ErrShort
	}
	copy(m.PIN[:], body)
	return nil
}

type AuthOk struct {
	Token [TokenLen]byte
}

func (m AuthOk) Marshal() ([]byte, error) {
	return append([]byte(nil), m.Token[:]...), nil
}

func (m *AuthOk) Unmarshal(body []byte) error {
	if len(body) != TokenLen {
		return ErrShort
	}
	copy(m.Token[:], body)
	return nil
}

type AuthFail struct {
	AttemptsLeft uint8
}

func (m AuthFail) Marshal() ([]byte, error) {
	return []byte{m.AttemptsLeft}, nil
}

func (m *AuthFail) Unmarshal(body []byte) error {
	if len(body) < 1 {
		return ErrShort
	}
	m.AttemptsLeft = body[0]
	return nil
}

type Ping struct {
	ClientUnixNano uint64
}

func (m Ping) Marshal() ([]byte, error) {
	b := make([]byte, 8)
	binary.LittleEndian.PutUint64(b, m.ClientUnixNano)
	return b, nil
}

func (m *Ping) Unmarshal(body []byte) error {
	if len(body) < 8 {
		return ErrShort
	}
	m.ClientUnixNano = binary.LittleEndian.Uint64(body)
	return nil
}

type Pong struct {
	ClientUnixNano uint64
	HostUnixNano   uint64
}

func (m Pong) Marshal() ([]byte, error) {
	b := make([]byte, 16)
	binary.LittleEndian.PutUint64(b[0:8], m.ClientUnixNano)
	binary.LittleEndian.PutUint64(b[8:16], m.HostUnixNano)
	return b, nil
}

func (m *Pong) Unmarshal(body []byte) error {
	if len(body) < 16 {
		return ErrShort
	}
	m.ClientUnixNano = binary.LittleEndian.Uint64(body[0:8])
	m.HostUnixNano = binary.LittleEndian.Uint64(body[8:16])
	return nil
}

type Pointer struct {
	X       uint16
	Y       uint16
	Buttons uint8
	Wheel   int16
}

func (m Pointer) Marshal() ([]byte, error) {
	b := make([]byte, 7)
	binary.LittleEndian.PutUint16(b[0:2], m.X)
	binary.LittleEndian.PutUint16(b[2:4], m.Y)
	b[4] = m.Buttons
	binary.LittleEndian.PutUint16(b[5:7], uint16(m.Wheel))
	return b, nil
}

func (m *Pointer) Unmarshal(body []byte) error {
	if len(body) < 7 {
		return ErrShort
	}
	m.X = binary.LittleEndian.Uint16(body[0:2])
	m.Y = binary.LittleEndian.Uint16(body[2:4])
	m.Buttons = body[4]
	m.Wheel = int16(binary.LittleEndian.Uint16(body[5:7]))
	return nil
}

type Key struct {
	HID    uint16
	Action uint8
	Mods   uint8
}

func (m Key) Marshal() ([]byte, error) {
	b := make([]byte, 4)
	binary.LittleEndian.PutUint16(b[0:2], m.HID)
	b[2] = m.Action
	b[3] = m.Mods
	return b, nil
}

func (m *Key) Unmarshal(body []byte) error {
	if len(body) < 4 {
		return ErrShort
	}
	m.HID = binary.LittleEndian.Uint16(body[0:2])
	m.Action = body[2]
	m.Mods = body[3]
	return nil
}

type Text struct {
	UTF8 string
}

func (m Text) Marshal() ([]byte, error) {
	if len(m.UTF8) > MaxText {
		return nil, ErrBadText
	}
	b := make([]byte, 4+len(m.UTF8))
	binary.LittleEndian.PutUint32(b[0:4], uint32(len(m.UTF8)))
	copy(b[4:], m.UTF8)
	return b, nil
}

func (m *Text) Unmarshal(body []byte) error {
	if len(body) < 4 {
		return ErrShort
	}
	n := int(binary.LittleEndian.Uint32(body[0:4]))
	if n > MaxText || 4+n != len(body) {
		return ErrBadText
	}
	m.UTF8 = string(body[4 : 4+n])
	return nil
}

type Quality struct {
	Mode uint8
	FPS  uint8
	MaxW uint16
}

func (m Quality) Marshal() ([]byte, error) {
	if m.FPS == 0 && m.MaxW == 0 {
		return []byte{m.Mode}, nil
	}
	b := make([]byte, 4)
	b[0] = m.Mode
	b[1] = m.FPS
	binary.LittleEndian.PutUint16(b[2:4], m.MaxW)
	return b, nil
}

func (m *Quality) Unmarshal(body []byte) error {
	if len(body) < 1 {
		return ErrShort
	}
	m.Mode = body[0]
	if len(body) >= 2 {
		m.FPS = body[1]
	}
	if len(body) >= 4 {
		m.MaxW = binary.LittleEndian.Uint16(body[2:4])
	}
	return nil
}

func ResolveQuality(q Quality) (fps, maxW int) {
	fps, maxW = QualityParams(q.Mode)
	if q.FPS >= 5 && q.FPS <= 60 {
		fps = int(q.FPS)
	}
	if q.MaxW >= 640 && q.MaxW <= 1920 {
		maxW = int(q.MaxW)
	}
	return fps, maxW
}

type Geometry struct {
	Width  uint16
	Height uint16
}

func (m Geometry) Marshal() ([]byte, error) {
	b := make([]byte, 4)
	binary.LittleEndian.PutUint16(b[0:2], m.Width)
	binary.LittleEndian.PutUint16(b[2:4], m.Height)
	return b, nil
}

func (m *Geometry) Unmarshal(body []byte) error {
	if len(body) < 4 {
		return ErrShort
	}
	m.Width = binary.LittleEndian.Uint16(body[0:2])
	m.Height = binary.LittleEndian.Uint16(body[2:4])
	return nil
}

type Monitor struct {
	Index  uint8
	X      int32
	Y      int32
	Width  uint16
	Height uint16
}

type Displays struct {
	Current  uint8
	Monitors []Monitor
}

func (m Displays) Marshal() ([]byte, error) {
	b := make([]byte, 2, 2+len(m.Monitors)*13)
	b[0] = m.Current
	b[1] = uint8(len(m.Monitors))
	for _, mon := range m.Monitors {
		var row [13]byte
		row[0] = mon.Index
		binary.LittleEndian.PutUint32(row[1:5], uint32(mon.X))
		binary.LittleEndian.PutUint32(row[5:9], uint32(mon.Y))
		binary.LittleEndian.PutUint16(row[9:11], mon.Width)
		binary.LittleEndian.PutUint16(row[11:13], mon.Height)
		b = append(b, row[:]...)
	}
	return b, nil
}

func (m *Displays) Unmarshal(body []byte) error {
	if len(body) < 2 {
		return ErrShort
	}
	m.Current = body[0]
	n := int(body[1])
	if len(body) < 2+n*13 {
		return ErrShort
	}
	m.Monitors = make([]Monitor, n)
	off := 2
	for i := 0; i < n; i++ {
		m.Monitors[i] = Monitor{
			Index:  body[off],
			X:      int32(binary.LittleEndian.Uint32(body[off+1 : off+5])),
			Y:      int32(binary.LittleEndian.Uint32(body[off+5 : off+9])),
			Width:  binary.LittleEndian.Uint16(body[off+9 : off+11]),
			Height: binary.LittleEndian.Uint16(body[off+11 : off+13]),
		}
		off += 13
	}
	return nil
}

type SelectDisplay struct {
	Index uint8
}

func (m SelectDisplay) Marshal() ([]byte, error) { return []byte{m.Index}, nil }

func (m *SelectDisplay) Unmarshal(body []byte) error {
	if len(body) < 1 {
		return ErrShort
	}
	m.Index = body[0]
	return nil
}

type PairGrant struct {
	Name   string
	HostID [16]byte
	Key    [32]byte
}

func (m PairGrant) Marshal() ([]byte, error) {
	if len(m.Name) > MaxName {
		return nil, ErrBadName
	}
	b := make([]byte, 2+len(m.Name)+16+32)
	binary.LittleEndian.PutUint16(b[0:2], uint16(len(m.Name)))
	copy(b[2:], m.Name)
	off := 2 + len(m.Name)
	copy(b[off:], m.HostID[:])
	copy(b[off+16:], m.Key[:])
	return b, nil
}

func (m *PairGrant) Unmarshal(body []byte) error {
	if len(body) < 2 {
		return ErrShort
	}
	n := int(binary.LittleEndian.Uint16(body[0:2]))
	if n > MaxName || len(body) != 2+n+48 {
		return ErrShort
	}
	m.Name = string(body[2 : 2+n])
	copy(m.HostID[:], body[2+n:2+n+16])
	copy(m.Key[:], body[2+n+16:])
	return nil
}

type PairAuth struct {
	HostID [16]byte
	Key    [32]byte
}

func (m PairAuth) Marshal() ([]byte, error) {
	b := make([]byte, 48)
	copy(b, m.HostID[:])
	copy(b[16:], m.Key[:])
	return b, nil
}

func (m *PairAuth) Unmarshal(body []byte) error {
	if len(body) != 48 {
		return ErrShort
	}
	copy(m.HostID[:], body[:16])
	copy(m.Key[:], body[16:])
	return nil
}

type VideoHello struct {
	Token [TokenLen]byte
}

func (m VideoHello) Marshal() ([]byte, error) {
	return append([]byte(nil), m.Token[:]...), nil
}

func (m *VideoHello) Unmarshal(body []byte) error {
	if len(body) != TokenLen {
		return ErrShort
	}
	copy(m.Token[:], body)
	return nil
}

type Frame struct {
	Seq             uint32
	CaptureUnixNano uint64
	Flags           uint8
	AnnexB          []byte
}

func (m Frame) Marshal() ([]byte, error) {
	b := make([]byte, 13+len(m.AnnexB))
	binary.LittleEndian.PutUint32(b[0:4], m.Seq)
	binary.LittleEndian.PutUint64(b[4:12], m.CaptureUnixNano)
	b[12] = m.Flags
	copy(b[13:], m.AnnexB)
	return b, nil
}

func (m *Frame) Unmarshal(body []byte) error {
	if len(body) < 13 {
		return ErrShort
	}
	m.Seq = binary.LittleEndian.Uint32(body[0:4])
	m.CaptureUnixNano = binary.LittleEndian.Uint64(body[4:12])
	m.Flags = body[12]
	m.AnnexB = append([]byte(nil), body[13:]...)
	return nil
}

const (
	AudioPCM  uint8 = 0
	AudioOpus uint8 = 1
)

type Audio struct {
	Seq      uint32
	Rate     uint32
	Channels uint8
	Codec    uint8
	PCM      []byte
}

func (m Audio) Marshal() ([]byte, error) {
	b := make([]byte, 10+len(m.PCM))
	binary.LittleEndian.PutUint32(b[0:4], m.Seq)
	binary.LittleEndian.PutUint32(b[4:8], m.Rate)
	b[8] = m.Channels
	b[9] = m.Codec
	copy(b[10:], m.PCM)
	return b, nil
}

func (m *Audio) Unmarshal(body []byte) error {
	if len(body) < 10 {
		return ErrShort
	}
	m.Seq = binary.LittleEndian.Uint32(body[0:4])
	m.Rate = binary.LittleEndian.Uint32(body[4:8])
	m.Channels = body[8]
	m.Codec = body[9]
	m.PCM = append([]byte(nil), body[10:]...)
	return nil
}

type LogLine struct {
	Text string
}

func (m LogLine) Marshal() ([]byte, error) {
	b := []byte(m.Text)
	if len(b) > 1024 {
		b = b[:1024]
	}
	out := make([]byte, 2+len(b))
	binary.LittleEndian.PutUint16(out[:2], uint16(len(b)))
	copy(out[2:], b)
	return out, nil
}

func (m *LogLine) Unmarshal(body []byte) error {
	if len(body) < 2 {
		return ErrShort
	}
	n := int(binary.LittleEndian.Uint16(body[:2]))
	if len(body) != 2+n || n > 1024 {
		return ErrShort
	}
	m.Text = string(body[2:])
	return nil
}

type HostKeyboard struct {
	Show bool
}

func (m HostKeyboard) Marshal() ([]byte, error) {
	v := byte(0)
	if m.Show {
		v = 1
	}
	return []byte{v}, nil
}

func (m *HostKeyboard) Unmarshal(body []byte) error {
	if len(body) < 1 {
		return ErrShort
	}
	m.Show = body[0] != 0
	return nil
}

func Encode(typ byte, body []byte) ([]byte, error) {
	plen := uint32(1 + len(body))
	if plen == 0 || plen > MaxPayload {
		return nil, ErrBadLen
	}
	out := make([]byte, 5+len(body))
	binary.LittleEndian.PutUint32(out[:4], plen)
	out[4] = typ
	copy(out[5:], body)
	return out, nil
}

func QualityParams(mode uint8) (fps int, maxW int) {
	switch mode {
	case QualityEco:
		return 15, 960
	case QualityFast:
		// Ниже разрешение, выше частота: на этой машине так кадр успевает
		// без очереди, и управление ближе к реальному времени.
		return 45, 960
	default:
		return 24, 1280
	}
}

func MapPointer(x, y uint16, screenW, screenH int) (px, py int) {
	if screenW <= 1 {
		px = 0
	} else {
		px = int(x) * (screenW - 1) / 65535
	}
	if screenH <= 1 {
		py = 0
	} else {
		py = int(y) * (screenH - 1) / 65535
	}
	return px, py
}

func FormatType(t byte) string {
	return fmt.Sprintf("type=%d", t)
}
