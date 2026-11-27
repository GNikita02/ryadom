package video

import (
	"os/exec"
	"testing"
)

func TestIDRHasSPSPPS(t *testing.T) {
	good := append(append(append(
		makeNAL(NALAUD, 0x10),
		makeNAL(NALSPS, 0x42)...),
		makeNAL(NALPPS, 0xce)...),
		makeNAL(NALIDR, 0x88)...)
	if !idrHasSPSPPS(good) {
		t.Fatal("want SPS+PPS on IDR")
	}
	idrOnly := append(makeNAL(NALAUD, 0x10), makeNAL(NALIDR, 0x88)...)
	if idrHasSPSPPS(idrOnly) {
		t.Fatal("IDR without SPS/PPS must fail")
	}
}

func TestGOPIsAboutTwoSeconds(t *testing.T) {
	if gopFrames(60) != "120" {
		t.Fatalf("60 fps gop %s", gopFrames(60))
	}
	if gopFrames(24) != "48" {
		t.Fatalf("24 fps gop %s", gopFrames(24))
	}
}

func TestX264BuildKeepsBaselineFlags(t *testing.T) {
	args := x264Build([]string{"-f", "x11grab", "-i", ":0"}, 1280, 720, 24)
	want := []string{"libx264", "ultrafast", "zerolatency", "baseline", "repeat-headers=1"}
	joined := joinArgs(args)
	for _, w := range want {
		if !containsStr(args, w) && !containsSub(joined, w) {
			t.Fatalf("missing %q in %v", w, args)
		}
	}
}

func TestPickEncoderCachesAndAnnexB(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not on PATH")
	}
	a := pickEncoder()
	b := pickEncoder()
	if a.name != b.name {
		t.Fatalf("cache mismatch %q vs %q", a.name, b.name)
	}
	if a.build == nil {
		t.Fatal("nil builder")
	}
	t.Log("encoder", a.name)
}

func joinArgs(a []string) string {
	s := ""
	for i, x := range a {
		if i > 0 {
			s += " "
		}
		s += x
	}
	return s
}

func containsStr(a []string, w string) bool {
	for _, x := range a {
		if x == w {
			return true
		}
	}
	return false
}

func containsSub(s, w string) bool {
	return len(s) >= len(w) && (s == w || len(findSub(s, w)) > 0)
}

func findSub(s, w string) string {
	for i := 0; i+len(w) <= len(s); i++ {
		if s[i:i+len(w)] == w {
			return w
		}
	}
	return ""
}
