package audio

import (
	"os/exec"
	"strings"
	"sync"

	"ryadom/host/internal/ffbin"
	"ryadom/host/internal/logx"
)

const (
	CodecPCM  uint8 = 0
	CodecOpus uint8 = 1
)

var (
	opusOnce   sync.Once
	opusOK     bool
	opusBanned bool
	opusMu     sync.Mutex
)

func hasLibOpus() bool {
	opusOnce.Do(func() {
		cmd := exec.Command(ffbin.Path(), "-hide_banner", "-encoders")
		out, err := cmd.CombinedOutput()
		if err != nil && len(out) == 0 {
			logx.Line("аудио: ffmpeg -encoders: %v, PCM", err)
			return
		}
		for _, line := range strings.Split(string(out), "\n") {
			f := strings.Fields(line)
			if len(f) < 2 {
				continue
			}
			name := f[1]
			if name == "libopus" || name == "opus" {
				opusOK = true
				return
			}
		}
		logx.Line("аудио: в ffmpeg нет libopus, PCM")
	})
	return opusOK
}

func opusAllowed() bool {
	opusMu.Lock()
	defer opusMu.Unlock()
	return hasLibOpus() && !opusBanned
}

func banOpus(reason error) {
	opusMu.Lock()
	defer opusMu.Unlock()
	if opusBanned {
		return
	}
	opusBanned = true
	logx.Line("аудио: Opus недоступен (%v), дальше PCM", reason)
}

func opusOutArgs() []string {
	return []string{
		"-c:a", "libopus",
		"-application", "lowdelay",
		"-frame_duration", "20",
		"-vbr", "off",
		"-b:a", "48k",
		"-flush_packets", "1",
		"-muxdelay", "0", "-muxpreload", "0",
		// Default ogg page is about one second (50 frames). The client then
		// plays a short burst and waits, which is the stutter.
		"-page_duration", "20000",
		"-f", "ogg",
		"pipe:1",
	}
}

func pcmOutArgs() []string {
	return []string{"-f", "s16le", "pipe:1"}
}
