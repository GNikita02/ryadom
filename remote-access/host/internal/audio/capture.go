package audio

import (
	"io"
	"os/exec"

	"ryadom/host/internal/ffbin"
)

const (
	Rate         = 48000
	Channels     = 2
	FrameSamples = 960
	FrameBytes   = FrameSamples * Channels * 2
)

type Capture struct {
	cmd *exec.Cmd
	out io.ReadCloser
}

func Start(device string) (*Capture, error) {
	cmd := exec.Command(ffbin.Path(), captureArgs(device)...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &Capture{cmd: cmd, out: stdout}, nil
}

func (c *Capture) Read(buf []byte) error {
	_, err := io.ReadFull(c.out, buf)
	return err
}

func (c *Capture) Close() {
	if c == nil || c.cmd == nil || c.cmd.Process == nil {
		return
	}
	_ = c.cmd.Process.Kill()
	_ = c.cmd.Wait()
	c.cmd = nil
}
