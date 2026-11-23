//go:build !windows

package platform

import (
	"os"
	"testing"
)

func TestRuneToKeysym(t *testing.T) {
	cases := []struct {
		r    rune
		want uint32
	}{
		{'a', 0x61},
		{'A', 0x41},
		{' ', 0x20},
		{'ф', 0x06c6},
		{'Ф', 0x06e6},
		{'ё', 0x06a3},
		{'Ё', 0x06b3},
		{'я', 0x06d1},
	}
	for _, tc := range cases {
		got := uint32(runeToKeysym(tc.r))
		if got != tc.want {
			t.Errorf("%q: got %#x want %#x", tc.r, got, tc.want)
		}
	}
	if runeToKeysym('☺') != 0 {
		t.Fatal("unmapped rune should not invent a keysym")
	}
}

func TestBetterHitPrefersCurrentGroup(t *testing.T) {
	home := keyHit{group: 1, level: 1}
	other := keyHit{group: 0, level: 0}
	if !betterHit(home, other, 1) {
		t.Fatal("current group should win over a lower level in another group")
	}
	if betterHit(other, home, 1) {
		t.Fatal("other group should not replace the current one")
	}
}

func TestKeymapHasLatinAndCyrillic(t *testing.T) {
	if os.Getenv("DISPLAY") == "" {
		t.Skip("no display")
	}
	x, err := OpenX11()
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	want := []struct {
		r     rune
		group int
		level int
	}{
		{'a', 0, 0},
		{'A', 0, 1},
		{'ф', 1, 0},
		{'Ф', 1, 1},
		{'ё', 1, 0},
		{'1', 0, 0},
	}
	for _, tc := range want {
		hit, ok := x.findHit(runeToKeysym(tc.r), 0)
		if !ok {
			t.Errorf("%q is not on the keymap", string(tc.r))
			continue
		}
		if hit.group != tc.group || hit.level != tc.level {
			t.Errorf("%q group=%d level=%d, want group=%d level=%d", string(tc.r), hit.group, hit.level, tc.group, tc.level)
		}
	}
}
