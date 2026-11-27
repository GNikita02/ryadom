package audioplay

import (
	"fmt"
	"io"
	"os/exec"
	"sync"
	"time"
)

const pcmFrame = 960 * 2 * 2

type opusJob struct {
	pkt []byte
	cb  func([]byte)
}

var (
	opusOnce sync.Once
	opusQ    chan opusJob
)

// SubmitOpus decodes one raw Opus packet on a worker and calls cb with s16le stereo 48 kHz.
// The caller is not blocked on ffmpeg. Late packets are dropped.
func SubmitOpus(pkt []byte, cb func([]byte)) {
	if len(pkt) == 0 || cb == nil {
		return
	}
	opusOnce.Do(func() {
		opusQ = make(chan opusJob, 4)
		go opusWorker()
	})
	cp := append([]byte(nil), pkt...)
	select {
	case opusQ <- opusJob{pkt: cp, cb: cb}:
	default:
		select {
		case <-opusQ:
		default:
		}
		select {
		case opusQ <- opusJob{pkt: cp, cb: cb}:
		default:
		}
	}
}

func opusWorker() {
	var d *opusDec
	for job := range opusQ {
		if d == nil {
			n, err := startOpusDec()
			if err != nil {
				continue
			}
			d = n
		}
		pcm, err := d.decode(job.pkt)
		if err != nil {
			d.close()
			d = nil
			continue
		}
		if len(pcm) > 0 {
			job.cb(pcm)
		}
	}
}

type opusDec struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	stdout  io.ReadCloser
	serial  uint32
	seq     uint32
	granule uint64
}

func startOpusDec() (*opusDec, error) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return nil, err
	}
	cmd := exec.Command("ffmpeg",
		"-hide_banner", "-loglevel", "error",
		"-fflags", "nobuffer",
		"-flags", "low_delay",
		"-f", "ogg", "-i", "pipe:0",
		"-f", "s16le", "-ac", "2", "-ar", "48000",
		"pipe:1",
	)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	d := &opusDec{cmd: cmd, stdin: in, stdout: out, serial: 1}
	if err := writeOggPage(in, d.serial, d.seq, 0, 0x02, opusHead()); err != nil {
		d.close()
		return nil, err
	}
	d.seq++
	if err := writeOggPage(in, d.serial, d.seq, 0, 0, opusTags()); err != nil {
		d.close()
		return nil, err
	}
	d.seq++
	return d, nil
}

func (d *opusDec) decode(pkt []byte) ([]byte, error) {
	d.granule += 960
	if err := writeOggPage(d.stdin, d.serial, d.seq, d.granule, 0, pkt); err != nil {
		return nil, err
	}
	d.seq++
	wait := 2 * time.Second
	if d.seq > 5 {
		wait = 250 * time.Millisecond
	}
	if f, ok := d.stdout.(interface{ SetReadDeadline(time.Time) error }); ok {
		_ = f.SetReadDeadline(time.Now().Add(wait))
		defer func() { _ = f.SetReadDeadline(time.Time{}) }()
	}
	buf := make([]byte, pcmFrame)
	n, err := io.ReadFull(d.stdout, buf)
	if n > 0 && (err == nil || err == io.ErrUnexpectedEOF) {
		return buf[:n], nil
	}
	if err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("opus: пустой кадр")
}

func (d *opusDec) close() {
	if d.stdin != nil {
		_ = d.stdin.Close()
	}
	if d.cmd != nil && d.cmd.Process != nil {
		_ = d.cmd.Process.Kill()
		_ = d.cmd.Wait()
	}
	d.cmd = nil
}
