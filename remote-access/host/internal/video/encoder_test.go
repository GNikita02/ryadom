package video

import (
	"os/exec"
	"testing"
)

func TestEncoderTwoFrames(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not on PATH")
	}
	var e Encoder
	if err := e.Restart(64, 64, 10); err != nil {
		t.Fatal(err)
	}
	defer e.Close()

	red := solid(64, 64, 255, 0, 0)
	blue := solid(64, 64, 0, 0, 255)
	au1, _, err := e.EncodeRGB(red)
	if err != nil {
		t.Fatal(err)
	}
	if len(au1) == 0 {
		t.Fatal("empty first AU")
	}
	if !HasNAL(au1, NALSPS) || !HasNAL(au1, NALIDR) {
		t.Fatalf("first AU missing SPS/IDR, types=%v", nalTypes(au1))
	}
	au2, _, err := e.EncodeRGB(blue)
	if err != nil {
		t.Fatal(err)
	}
	if len(au2) == 0 {
		t.Fatal("empty second AU")
	}
}

func solid(w, h int, r, g, b byte) []byte {
	out := make([]byte, w*h*3)
	for i := 0; i < len(out); i += 3 {
		out[i] = r
		out[i+1] = g
		out[i+2] = b
	}
	return out
}

func nalTypes(au []byte) []int {
	var ts []int
	for _, n := range splitNALs(au) {
		ts = append(ts, n.typ())
	}
	return ts
}
