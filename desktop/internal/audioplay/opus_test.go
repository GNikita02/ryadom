package audioplay

import (
	"bytes"
	"os/exec"
	"testing"
)

func TestOggPageMagic(t *testing.T) {
	var buf bytes.Buffer
	if err := writeOggPage(&buf, 1, 0, 0, 0x02, opusHead()); err != nil {
		t.Fatal(err)
	}
	p := buf.Bytes()
	if string(p[:4]) != "OggS" {
		t.Fatal(p[:4])
	}
	if p[5] != 0x02 {
		t.Fatalf("bos %d", p[5])
	}
	if bytes.Index(p, []byte("OpusHead")) < 0 {
		t.Fatal("no OpusHead")
	}
}

func TestOpusDecodeSilence(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip(err)
	}
	d, err := startOpusDec()
	if err != nil {
		t.Skip(err)
	}
	defer d.close()
	var pcm []byte
	var err2 error
	for i := 0; i < 4; i++ {
		pcm, err2 = d.decode([]byte{0xFC})
		if err2 == nil && len(pcm) >= 4 {
			break
		}
	}
	if err2 != nil {
		t.Fatal(err2)
	}
	if len(pcm) < 4 || len(pcm)%2 != 0 {
		t.Fatalf("len %d", len(pcm))
	}
}
