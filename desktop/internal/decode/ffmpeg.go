package decode

import (
	"fmt"
	"io"
	"os/exec"
	"sync"

	"ryadom/desktop/internal/logbuf"
)

type Decoder struct {
	Log *logbuf.Buf

	mu     sync.Mutex
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
	w, h   int
	miss   bool
}

func (d *Decoder) Size() (int, int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.w, d.h
}

func (d *Decoder) SetGeometry(w, h int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if w <= 0 || h <= 0 {
		return
	}
	if d.w == w && d.h == h && d.cmd != nil {
		return
	}
	d.stopLocked()
	d.w, d.h = w, h
	if err := d.startLocked(); err != nil && d.Log != nil {
		d.Log.Print("ffmpeg: %v", err)
	}
}

func (d *Decoder) Close() {
	d.mu.Lock()
	d.stopLocked()
	d.w, d.h = 0, 0
	d.mu.Unlock()
}

func (d *Decoder) stopLocked() {
	if d.stdin != nil {
		_ = d.stdin.Close()
		d.stdin = nil
	}
	if d.cmd != nil {
		_ = d.cmd.Process.Kill()
		_ = d.cmd.Wait()
		d.cmd = nil
	}
	d.stdout = nil
}

func (d *Decoder) startLocked() error {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		d.miss = true
		return fmt.Errorf("не найден в PATH, видео не декодируется")
	}
	d.miss = false
	cmd := exec.Command("ffmpeg",
		"-hide_banner", "-loglevel", "error",
		"-fflags", "nobuffer",
		"-f", "h264", "-i", "pipe:0",
		"-pix_fmt", "rgb24", "-f", "rawvideo", "pipe:1",
	)
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		return err
	}
	d.cmd = cmd
	d.stdin = in
	d.stdout = out
	if d.Log != nil {
		d.Log.Print("ffmpeg запущен для %dx%d", d.w, d.h)
	}
	return nil
}

func (d *Decoder) Push(annex []byte) []byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.w == 0 || d.h == 0 || d.stdin == nil || d.stdout == nil {
		return nil
	}
	if _, err := d.stdin.Write(annex); err != nil {
		if d.Log != nil {
			d.Log.Print("ffmpeg stdin: %v", err)
		}
		d.stopLocked()
		return nil
	}
	need := d.w * d.h * 3
	buf := make([]byte, need)
	if _, err := io.ReadFull(d.stdout, buf); err != nil {
		if d.Log != nil {
			d.Log.Print("ffmpeg stdout: %v", err)
		}
		d.stopLocked()
		return nil
	}
	return buf
}
