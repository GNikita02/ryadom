//go:build !windows

package audio

import (
	"bytes"
	"io"
	"os/exec"
	"testing"

	"ryadom/host/internal/ffbin"
)

func TestMonitorReadsFrame(t *testing.T) {
	dev, err := MonitorDevice()
	if err != nil {
		t.Skip(err)
	}
	cap, err := Start(dev)
	if err != nil {
		t.Fatal(err)
	}
	defer cap.Close()
	pkt, err := cap.Read()
	if err != nil {
		t.Fatal(err)
	}
	if len(pkt) == 0 {
		t.Fatal("empty")
	}
	if cap.Codec() == CodecPCM && len(pkt) != FrameBytes {
		t.Fatalf("pcm %d", len(pkt))
	}
}

func TestOggDemuxOnePacket(t *testing.T) {
	page := buildOggPage([]byte("hello"))
	d := &oggDemux{r: bytes.NewReader(page)}
	got, err := d.next()
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "hello" {
		t.Fatalf("%q", got)
	}
}

func TestOggSkipsOpusHead(t *testing.T) {
	head := append([]byte("OpusHead"), 1, 2)
	audio := []byte{0xFC, 0xFF}
	buf := append(buildOggPage(head), buildOggPage(audio)...)
	d := &oggDemux{r: bytes.NewReader(buf)}
	got, err := d.next()
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(audio) {
		t.Fatalf("%q", got)
	}
}

func TestFfmpegOpusOnePacket(t *testing.T) {
	if !hasLibOpus() {
		t.Skip("no libopus")
	}
	args := []string{"-hide_banner", "-loglevel", "error", "-f", "s16le", "-ar", "48000", "-ac", "2", "-i", "pipe:0"}
	args = append(args, opusOutArgs()...)
	cmd := exec.Command(ffbin.Path(), args...)
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	silence := make([]byte, FrameBytes*4)
	if _, err := in.Write(silence); err != nil {
		t.Fatal(err)
	}
	_ = in.Close()
	d := &oggDemux{r: out}
	pkt, err := d.next()
	if err != nil {
		t.Fatal(err)
	}
	if len(pkt) == 0 || skipOpusHeader(pkt) {
		t.Fatalf("bad packet %d", len(pkt))
	}
}

func TestOpusPageHoldsOneFrame(t *testing.T) {
	if !hasLibOpus() {
		t.Skip("no libopus")
	}
	args := []string{"-hide_banner", "-loglevel", "error", "-f", "s16le", "-ar", "48000", "-ac", "2", "-i", "pipe:0"}
	args = append(args, opusOutArgs()...)
	cmd := exec.Command(ffbin.Path(), args...)
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	if _, err := in.Write(make([]byte, FrameBytes*8)); err != nil {
		t.Fatal(err)
	}
	_ = in.Close()
	audio := 0
	for {
		pkts, err := readOggPage(out)
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, p := range pkts {
			if !skipOpusHeader(p) {
				n++
			}
		}
		if n > 1 {
			t.Fatalf("ogg page has %d audio packets", n)
		}
		audio += n
	}
	if audio < 5 {
		t.Fatalf("audio packets %d", audio)
	}
}

func buildOggPage(pkt []byte) []byte {
	nseg := 1
	if len(pkt) > 255 {
		nseg = (len(pkt) + 254) / 255
	}
	h := make([]byte, 27+nseg+len(pkt))
	copy(h, "OggS")
	h[26] = byte(nseg)
	off := 27
	left := len(pkt)
	for i := 0; i < nseg; i++ {
		n := 255
		if left < 255 {
			n = left
		}
		h[off] = byte(n)
		off++
		left -= n
	}
	copy(h[off:], pkt)
	return h
}
