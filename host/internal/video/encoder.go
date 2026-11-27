package video

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"time"

	"ryadom/host/internal/ffbin"
)

type Encoder struct {
	W, H, FPS int
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	stdout    *os.File
	stdoutW   *os.File
	asm       AUAssembler
	first     bool
}

func (e *Encoder) Close() {
	if e.stdin != nil {
		_ = e.stdin.Close()
		e.stdin = nil
	}
	if e.cmd != nil && e.cmd.Process != nil {
		_ = e.cmd.Process.Kill()
		_, _ = e.cmd.Process.Wait()
		e.cmd = nil
	}
	if e.stdout != nil {
		_ = e.stdout.Close()
		e.stdout = nil
	}
	if e.stdoutW != nil {
		_ = e.stdoutW.Close()
		e.stdoutW = nil
	}
	e.asm = AUAssembler{}
}

func even(n int) int {
	if n < 2 {
		return 2
	}
	return n &^ 1
}

func (e *Encoder) Restart(w, h, fps int) error {
	e.Close()
	w, h = even(w), even(h)
	if fps < 1 {
		fps = 1
	}
	r, wpipe, err := os.Pipe()
	if err != nil {
		return err
	}
	cmd := exec.Command(ffbin.Path(),
		"-hide_banner", "-loglevel", "error",
		"-f", "rawvideo", "-pix_fmt", "rgb24",
		"-s", fmt.Sprintf("%dx%d", w, h),
		"-framerate", strconv.Itoa(fps),
		"-i", "pipe:0",
		"-an",
		"-c:v", "libx264", "-preset", "ultrafast", "-tune", "zerolatency",
		"-profile:v", "baseline",
		"-pix_fmt", "yuv420p", "-threads", "1",
		"-bf", "0", "-g", strconv.Itoa(fps), "-keyint_min", strconv.Itoa(fps),
		"-x264-params", "repeat-headers=1:aud=1:bframes=0:sync-lookahead=0:rc-lookahead=0:sliced-threads=0:nal-hrd=none",
		"-flags", "low_delay", "-flush_packets", "1", "-muxdelay", "0", "-muxpreload", "0",
		"-f", "h264", "pipe:1",
	)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		_ = r.Close()
		_ = wpipe.Close()
		return err
	}
	cmd.Stdout = wpipe
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = r.Close()
		_ = wpipe.Close()
		return err
	}
	_ = wpipe.Close()
	e.cmd = cmd
	e.stdin = stdin
	e.stdout = r
	e.stdoutW = nil
	e.W, e.H, e.FPS = w, h, fps
	e.first = true
	e.asm = AUAssembler{}
	return nil
}

func (e *Encoder) Running() bool { return e.cmd != nil }

func (e *Encoder) Ensure(w, h, fps int, force bool) error {
	w, h = even(w), even(h)
	if force || e.cmd == nil || e.W != w || e.H != h || e.FPS != fps {
		return e.Restart(w, h, fps)
	}
	return nil
}

func (e *Encoder) EncodeRGB(rgb []byte) (au []byte, idr bool, err error) {
	need := e.W * e.H * 3
	if len(rgb) != need {
		return nil, false, fmt.Errorf("rgb size %d want %d", len(rgb), need)
	}
	if _, err = e.stdin.Write(rgb); err != nil {
		return nil, false, err
	}
	au, err = e.readAU()
	if err != nil {
		return nil, false, err
	}
	idr = e.first || FirstVCLType(au) == NALIDR || HasNAL(au, NALIDR)
	e.first = false
	return au, idr, nil
}

func (e *Encoder) readAU() ([]byte, error) {
	tmp := make([]byte, 64*1024)
	for {
		_ = e.stdout.SetReadDeadline(time.Now().Add(8 * time.Second))
		n, err := e.stdout.Read(tmp)
		if n > 0 {
			e.asm.Push(tmp[:n])
		}
		if err != nil && !isTimeout(err) {
			if err == io.EOF && e.asm.Ready() {
				return e.asm.Take(), nil
			}
			return nil, err
		}
		if e.asm.Ready() {
			_ = e.stdout.SetReadDeadline(time.Now().Add(20 * time.Millisecond))
			n2, err2 := e.stdout.Read(tmp)
			if n2 > 0 {
				e.asm.Push(tmp[:n2])
				continue
			}
			if err2 != nil && !isTimeout(err2) && err2 != io.EOF {
				return nil, err2
			}
			return e.asm.Take(), nil
		}
	}
}

func isTimeout(err error) bool {
	if err == nil {
		return false
	}
	nerr, ok := err.(interface{ Timeout() bool })
	return ok && nerr.Timeout()
}
