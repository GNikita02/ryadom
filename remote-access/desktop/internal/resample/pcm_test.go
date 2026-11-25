package resample

import "testing"

func TestSameRate(t *testing.T) {
	in := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	out := Stereo16(in, 48000, 48000)
	if len(out) != len(in) {
		t.Fatal(len(out))
	}
}

func TestDown(t *testing.T) {
	in := make([]byte, 3840)
	out := Stereo16(in, 48000, 44100)
	want := 3840 / 4 * 44100 / 48000 * 4
	if len(out) != want {
		t.Fatalf("%d want %d", len(out), want)
	}
}
