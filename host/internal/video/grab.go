package video

import (
	"fmt"
	"image"
	"io"
	"os"
	"os/exec"
	"time"

	"ryadom/host/internal/ffbin"
)

// Stream is an ffmpeg x11grab encode. Frames come out as soon as the encoder
// finishes them, without a separate screenshot and scale step in Go.
type Stream struct {
	Rect     image.Rectangle
	FPS      int
	MaxW     int
	W        int
	H        int
	cmd      *exec.Cmd
	stdout   *os.File
	asm      AUAssembler
	deadline time.Duration
}

func StartStream(rect image.Rectangle, maxW, fps int) (*Stream, error) {
	if rect.Dx() < 2 || rect.Dy() < 2 {
		return nil, fmt.Errorf("bad grab rect")
	}
	if fps < 1 {
		fps = 1
	}
	dw, dh := evenSize(rect.Dx(), rect.Dy(), maxW)
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(ffbin.Path(), grabArgs(rect, dw, dh, fps)...)
	cmd.Stdout = w
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		_ = r.Close()
		_ = w.Close()
		return nil, err
	}
	_ = w.Close()
	return &Stream{
		Rect: rect, FPS: fps, MaxW: maxW, W: dw, H: dh,
		cmd: cmd, stdout: r, deadline: 2 * time.Millisecond,
	}, nil
}

func (g *Stream) Close() {
	if g == nil {
		return
	}
	if g.cmd != nil && g.cmd.Process != nil {
		_ = g.cmd.Process.Kill()
		_, _ = g.cmd.Process.Wait()
		g.cmd = nil
	}
	if g.stdout != nil {
		_ = g.stdout.Close()
		g.stdout = nil
	}
}

func (g *Stream) ReadAU() ([]byte, error) {
	if g == nil || g.stdout == nil {
		return nil, io.EOF
	}
	tmp := make([]byte, 256*1024)
	for {
		if au, ok := g.asm.Pop(); ok {
			return au, nil
		}
		_ = g.stdout.SetReadDeadline(time.Now().Add(g.deadline))
		n, err := g.stdout.Read(tmp)
		if n > 0 {
			g.asm.Push(tmp[:n])
			continue
		}
		if err == nil {
			continue
		}
		if isTimeout(err) {
			// A NAL is finished only when the next start code arrives.
			// Flushing on this timeout sent a cut-off P-frame; the picture
			// then smeared until the next IDR.
			continue
		}
		return nil, err
	}
}

func evenSize(sw, sh, maxW int) (int, int) {
	dw, dh := sw, sh
	if maxW > 0 && dw > maxW {
		dh = dh * maxW / dw
		dw = maxW
	}
	dw, dh = even(dw), even(dh)
	if dw < 2 {
		dw = 2
	}
	if dh < 2 {
		dh = 2
	}
	return dw, dh
}
