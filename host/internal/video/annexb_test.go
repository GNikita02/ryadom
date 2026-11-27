package video

import (
	"bytes"
	"testing"
)

func makeNAL(typ byte, payload ...byte) []byte {
	out := []byte{0, 0, 0, 1, typ}
	return append(out, payload...)
}

func TestSplitAUDSPSPPSIDR(t *testing.T) {
	buf := bytes.Join([][]byte{
		makeNAL(NALAUD, 0x10),
		makeNAL(NALSPS, 0x42, 0xc0),
		makeNAL(NALPPS, 0xce),
		makeNAL(NALIDR, 0x88, 0x00),
	}, nil)
	aus := SplitAccessUnits(buf)
	if len(aus) != 1 {
		t.Fatalf("aus %d", len(aus))
	}
	if FirstVCLType(aus[0]) != NALIDR {
		t.Fatalf("vcl %d", FirstVCLType(aus[0]))
	}
	if !HasNAL(aus[0], NALSPS) || !HasNAL(aus[0], NALPPS) {
		t.Fatal("missing sps/pps")
	}
}

func TestSplitTwoAUs(t *testing.T) {
	au1 := bytes.Join([][]byte{
		makeNAL(NALAUD, 0x10),
		makeNAL(NALSPS, 1),
		makeNAL(NALPPS, 2),
		makeNAL(NALIDR, 3),
	}, nil)
	au2 := bytes.Join([][]byte{
		makeNAL(NALAUD, 0x10),
		makeNAL(NALSlice, 4),
	}, nil)
	aus := SplitAccessUnits(append(append([]byte{}, au1...), au2...))
	if len(aus) != 2 {
		t.Fatalf("aus %d", len(aus))
	}
	if FirstVCLType(aus[0]) != NALIDR {
		t.Fatal(FirstVCLType(aus[0]))
	}
	if FirstVCLType(aus[1]) != NALSlice {
		t.Fatal(FirstVCLType(aus[1]))
	}
}

func TestAssemblerHoldsPartialAU(t *testing.T) {
	var a AUAssembler
	au1 := bytes.Join([][]byte{
		makeNAL(NALAUD, 0x10),
		makeNAL(NALIDR, 0x88),
	}, nil)
	a.Push(au1)
	if _, ok := a.Pop(); ok {
		t.Fatal("emitted before the next AUD")
	}
	a.Push([]byte{0, 0, 0, 1, NALAUD, 0x10, 0, 0, 0, 1, NALSlice})
	got, ok := a.Pop()
	if !ok {
		t.Fatal("first AU not released")
	}
	if FirstVCLType(got) != NALIDR {
		t.Fatalf("vcl %d", FirstVCLType(got))
	}
	if _, ok := a.Pop(); ok {
		t.Fatal("partial P-frame emitted")
	}
}
