//go:build windows

package audioplay

import (
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
	"ryadom/desktop/internal/logbuf"
	"ryadom/desktop/internal/resample"
)

const (
	wavePoolSize = 8
	whdrDone     = 0x00000001
)

var (
	winmm             = windows.NewLazySystemDLL("winmm.dll")
	procWaveOutOpen   = winmm.NewProc("waveOutOpen")
	procWaveOutWrite  = winmm.NewProc("waveOutWrite")
	procWaveOutPrep   = winmm.NewProc("waveOutPrepareHeader")
	procWaveOutUnprep = winmm.NewProc("waveOutUnprepareHeader")
	procWaveOutReset  = winmm.NewProc("waveOutReset")
	procWaveOutClose  = winmm.NewProc("waveOutClose")
)

type wavefmt struct {
	FormatTag      uint16
	Channels       uint16
	SamplesPerSec  uint32
	AvgBytesPerSec uint32
	BlockAlign     uint16
	BitsPerSample  uint16
	CbSize         uint16
}

type wavehdr struct {
	Data          *byte
	BufferLength  uint32
	BytesRecorded uint32
	User          uintptr
	Flags         uint32
	Loops         uint32
	Next          uintptr
	Reserved      uintptr
}

type waveSlot struct {
	hdr      wavehdr
	buf      []byte
	prepared bool
}

type Player struct {
	Log *logbuf.Buf

	mu     sync.Mutex
	mute   bool
	h      windows.Handle
	rate   int
	failed bool
	slots  [wavePoolSize]waveSlot
}

func (p *Player) SetMute(m bool) {
	p.mu.Lock()
	p.mute = m
	p.mu.Unlock()
}

func (p *Player) Mute() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.mute
}

func (p *Player) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.h == 0 {
		return
	}
	procWaveOutReset.Call(uintptr(p.h))
	for i := range p.slots {
		p.unprep(i)
	}
	procWaveOutClose.Call(uintptr(p.h))
	p.h = 0
}

func (p *Player) unprep(i int) {
	s := &p.slots[i]
	if !s.prepared || p.h == 0 {
		s.prepared = false
		return
	}
	procWaveOutUnprep.Call(uintptr(p.h), uintptr(unsafe.Pointer(&s.hdr)), unsafe.Sizeof(s.hdr))
	s.prepared = false
}

func (p *Player) reclaim() {
	for i := range p.slots {
		s := &p.slots[i]
		if s.prepared && s.hdr.Flags&whdrDone != 0 {
			p.unprep(i)
		}
	}
}

func (p *Player) Play(pcm []byte, rate uint32, ch uint8) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.mute || p.failed || len(pcm) == 0 {
		return
	}
	srcRate := int(rate)
	if srcRate == 0 {
		srcRate = 48000
	}
	if p.h == 0 {
		if err := p.open(srcRate); err != nil {
			if err2 := p.open(44100); err2 != nil {
				p.failed = true
				if p.Log != nil {
					p.Log.Print("звук недоступен: %v; 44100: %v (видео продолжается)", err, err2)
				}
				return
			}
			p.rate = 44100
			if p.Log != nil {
				p.Log.Print("звук: waveOut запасной 44100 Гц, пул %d заголовков", wavePoolSize)
			}
		} else {
			p.rate = srcRate
			if p.Log != nil {
				p.Log.Print("звук: waveOut %d Гц stereo s16le, пул %d заголовков", p.rate, wavePoolSize)
			}
		}
	}
	out := pcm
	if p.rate != srcRate {
		out = resample.Stereo16(pcm, srcRate, p.rate)
	}
	p.reclaim()
	idx := -1
	for i := range p.slots {
		if !p.slots[i].prepared {
			idx = i
			break
		}
	}
	if idx < 0 {
		// нет свободного слота — отбрасываем чанк, видео не блокируем
		return
	}
	s := &p.slots[idx]
	s.buf = append(s.buf[:0], out...)
	s.hdr = wavehdr{
		Data:         &s.buf[0],
		BufferLength: uint32(len(s.buf)),
	}
	r, _, _ := procWaveOutPrep.Call(uintptr(p.h), uintptr(unsafe.Pointer(&s.hdr)), unsafe.Sizeof(s.hdr))
	if r != 0 {
		return
	}
	s.prepared = true
	if wr, _, _ := procWaveOutWrite.Call(uintptr(p.h), uintptr(unsafe.Pointer(&s.hdr)), unsafe.Sizeof(s.hdr)); wr != 0 {
		p.unprep(idx)
	}
}

func (p *Player) open(rate int) error {
	fmt := wavefmt{
		FormatTag:      1,
		Channels:       2,
		SamplesPerSec:  uint32(rate),
		AvgBytesPerSec: uint32(rate * 4),
		BlockAlign:     4,
		BitsPerSample:  16,
	}
	var h windows.Handle
	r, _, err := procWaveOutOpen.Call(uintptr(unsafe.Pointer(&h)), ^uintptr(0), uintptr(unsafe.Pointer(&fmt)), 0, 0, 0)
	if r != 0 {
		return err
	}
	p.h = h
	return nil
}
