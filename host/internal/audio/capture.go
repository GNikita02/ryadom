package audio

import (
	"io"
	"os/exec"

	"ryadom/host/internal/ffbin"
	"ryadom/host/internal/logx"
)

const (
	Rate         = 48000
	Channels     = 2
	FrameSamples = 960
	FrameBytes   = FrameSamples * Channels * 2
)

type Capture struct {
	cmd   *exec.Cmd
	out   io.ReadCloser
	codec uint8
	ogg   *oggDemux
}

func Start(device string) (*Capture, error) {
	if opusAllowed() {
		c, err := start(device, true)
		if err == nil {
			logx.Line("аудио: Opus 48 kbit/s, 20 мс")
			return c, nil
		}
		banOpus(err)
	}
	c, err := start(device, false)
	if err != nil {
		return nil, err
	}
	logx.Line("аудио: PCM s16le 48 кГц стерео")
	return c, nil
}

func start(device string, opus bool) (*Capture, error) {
	args := captureInput(device)
	if opus {
		args = append(args, opusOutArgs()...)
	} else {
		args = append(args, pcmOutArgs()...)
	}
	cmd := exec.Command(ffbin.Path(), args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	c := &Capture{cmd: cmd, out: stdout, codec: CodecPCM}
	if opus {
		c.codec = CodecOpus
		c.ogg = &oggDemux{r: stdout}
	}
	return c, nil
}

func (c *Capture) Codec() uint8 {
	if c == nil {
		return CodecPCM
	}
	return c.codec
}

func (c *Capture) Read() ([]byte, error) {
	if c.codec == CodecOpus && c.ogg != nil {
		return c.ogg.next()
	}
	buf := make([]byte, FrameBytes)
	_, err := io.ReadFull(c.out, buf)
	return buf, err
}

func (c *Capture) Close() {
	if c == nil || c.cmd == nil || c.cmd.Process == nil {
		return
	}
	_ = c.cmd.Process.Kill()
	_ = c.cmd.Wait()
	c.cmd = nil
}
