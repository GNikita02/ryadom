//go:build linux

package audioplay

import (
	"io"
	"os/exec"
	"sync"

	"ryadom/desktop/internal/logbuf"
	"ryadom/desktop/internal/resample"
)

type Player struct {
	Log *logbuf.Buf

	mu     sync.Mutex
	mute   bool
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	rate   int
	failed bool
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
	p.stopLocked()
	p.mu.Unlock()
}

func (p *Player) stopLocked() {
	if p.stdin != nil {
		_ = p.stdin.Close()
		p.stdin = nil
	}
	if p.cmd != nil {
		_ = p.cmd.Process.Kill()
		_ = p.cmd.Wait()
		p.cmd = nil
	}
}

func (p *Player) Play(pcm []byte, rate uint32, ch uint8) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.mute || p.failed || len(pcm) == 0 {
		return
	}
	if p.cmd == nil {
		if err := p.startLocked(int(rate)); err != nil {
			if err2 := p.startLocked(44100); err2 != nil {
				p.failed = true
				if p.Log != nil {
					p.Log.Print("звук недоступен: %v; запасной 44100: %v (видео продолжается)", err, err2)
				}
				return
			}
			p.rate = 44100
			if p.Log != nil {
				p.Log.Print("звук: запасной paplay/ffmpeg 44100 Гц")
			}
		} else {
			p.rate = int(rate)
			if p.rate == 0 {
				p.rate = 48000
			}
			if p.Log != nil {
				p.Log.Print("звук: устройство Pulse/PipeWire, %d Гц stereo s16le", p.rate)
			}
		}
	}
	out := pcm
	srcRate := int(rate)
	if srcRate == 0 {
		srcRate = 48000
	}
	if p.rate != srcRate {
		out = resample.Stereo16(pcm, srcRate, p.rate)
	}
	if p.stdin != nil {
		_, _ = p.stdin.Write(out)
	}
}

func (p *Player) startLocked(rate int) error {
	try := [][]string{
		{"paplay", "--raw", "--format=s16le", "--rate=" + itoa(rate), "--channels=2"},
		{"ffmpeg", "-hide_banner", "-loglevel", "error", "-f", "s16le", "-ar", itoa(rate), "-ac", "2", "-i", "pipe:0", "-f", "pulse", "default"},
	}
	var last error
	for _, args := range try {
		if _, err := exec.LookPath(args[0]); err != nil {
			last = err
			continue
		}
		cmd := exec.Command(args[0], args[1:]...)
		in, err := cmd.StdinPipe()
		if err != nil {
			last = err
			continue
		}
		if err := cmd.Start(); err != nil {
			last = err
			continue
		}
		p.cmd = cmd
		p.stdin = in
		return nil
	}
	if last == nil {
		last = errNoPlayer
	}
	return last
}

var errNoPlayer = errString("нет paplay и ffmpeg")

type errString string

func (e errString) Error() string { return string(e) }

func itoa(n int) string {
	if n <= 0 {
		return "48000"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}
