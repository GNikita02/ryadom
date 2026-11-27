package hidmap

import "testing"

func TestASCII(t *testing.T) {
	if FromASCIILetterDigit('a') != 0x04 {
		t.Fatal()
	}
	if FromASCIILetterDigit('0') != 0x27 {
		t.Fatal()
	}
	if FromASCIILetterDigit('я') != 0 {
		t.Fatal("cyrillic must not be HID")
	}
}

func TestLinuxEV(t *testing.T) {
	if LinuxEV(30) != 0x04 {
		t.Fatal()
	}
	if LinuxEV(28) != Enter {
		t.Fatal()
	}
	if LinuxMod(29) != ModCtrl {
		t.Fatal()
	}
}

func TestNormInRect(t *testing.T) {
	if _, _, ok := NormInRect(-1, 0, 100, 50); ok {
		t.Fatal("outside")
	}
	if _, _, ok := NormInRect(100, 0, 100, 50); ok {
		t.Fatal("edge")
	}
	nx, ny, ok := NormInRect(0, 0, 100, 50)
	if !ok || nx != 0 || ny != 0 {
		t.Fatalf("%d %d %v", nx, ny, ok)
	}
	nx, ny, ok = NormInRect(99, 49, 100, 50)
	if !ok || nx != 65535 || ny != 65535 {
		t.Fatalf("%d %d %v", nx, ny, ok)
	}
}

func TestWinVK(t *testing.T) {
	if WinVK(0x41) != 0x04 {
		t.Fatal()
	}
	if WinVK(0x0D) != Enter {
		t.Fatal()
	}
	if WinMod(0x11) != ModCtrl {
		t.Fatal()
	}
}
