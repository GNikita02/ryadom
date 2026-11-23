package video

// NAL types used by the host.
const (
	NALSlice = 1
	NALIDR   = 5
	NALSEI   = 6
	NALSPS   = 7
	NALPPS   = 8
	NALAUD   = 9
)

type nal struct {
	sc  int
	raw []byte
}

func (n nal) typ() int {
	if len(n.raw) <= n.sc {
		return 0
	}
	return int(n.raw[n.sc] & 0x1f)
}

func (n nal) annexB4() []byte {
	payload := n.raw[n.sc:]
	out := make([]byte, 4+len(payload))
	out[3] = 1
	copy(out[4:], payload)
	return out
}

// SplitAccessUnits returns complete Annex-B access units from a buffer
// of complete NALs. Start codes of 3 or 4 bytes are accepted; output
// always uses 4-byte start codes. An AU starts at AUD (type 9) or the
// first NAL and ends before the next AUD.
func SplitAccessUnits(buf []byte) [][]byte {
	nals := splitNALs(buf)
	if len(nals) == 0 {
		return nil
	}
	var aus [][]byte
	start := 0
	for i, n := range nals {
		if i > 0 && n.typ() == NALAUD {
			aus = append(aus, joinNALs(nals[start:i]))
			start = i
		}
	}
	aus = append(aus, joinNALs(nals[start:]))
	return aus
}

func FirstVCLType(au []byte) int {
	for _, n := range splitNALs(au) {
		t := n.typ()
		if t == NALSlice || t == NALIDR {
			return t
		}
	}
	return 0
}

func HasNAL(au []byte, typ int) bool {
	for _, n := range splitNALs(au) {
		if n.typ() == typ {
			return true
		}
	}
	return false
}

func splitNALs(buf []byte) []nal {
	var out []nal
	i := 0
	for i < len(buf) {
		off, sc := findStart(buf, i)
		if off < 0 {
			break
		}
		next, _ := findStart(buf, off+sc)
		if next < 0 {
			if completeNAL(buf[off:], sc) {
				out = append(out, nal{sc: sc, raw: buf[off:]})
			}
			break
		}
		out = append(out, nal{sc: sc, raw: buf[off:next]})
		i = next
	}
	return out
}

func findStart(b []byte, from int) (off int, sc int) {
	for i := from; i+2 < len(b); i++ {
		if i+3 < len(b) && b[i] == 0 && b[i+1] == 0 && b[i+2] == 0 && b[i+3] == 1 {
			return i, 4
		}
		if b[i] == 0 && b[i+1] == 0 && b[i+2] == 1 {
			return i, 3
		}
	}
	return -1, 0
}

func completeNAL(n []byte, sc int) bool {
	return len(n) > sc
}

func joinNALs(parts []nal) []byte {
	n := 0
	for _, p := range parts {
		n += 4 + len(p.raw) - p.sc
	}
	out := make([]byte, 0, n)
	for _, p := range parts {
		out = append(out, p.annexB4()...)
	}
	return out
}

// AUAssembler collects bytes from ffmpeg stdout and emits one access unit
// per burst that contains a VCL NAL and no leftover partial NAL.
type AUAssembler struct {
	buf []byte
}

func (a *AUAssembler) Push(p []byte) {
	a.buf = append(a.buf, p...)
}

func (a *AUAssembler) Ready() bool {
	if !a.completeNALs() {
		return false
	}
	for _, n := range splitNALs(a.buf) {
		t := n.typ()
		if t == NALSlice || t == NALIDR {
			return true
		}
	}
	return false
}

// Pop returns the access unit that ended when the next AUD began.
func (a *AUAssembler) Pop() ([]byte, bool) {
	nals := splitNALs(a.buf)
	second := -1
	seen := 0
	for i, n := range nals {
		if n.typ() != NALAUD {
			continue
		}
		seen++
		if seen == 2 {
			second = i
			break
		}
	}
	if second < 0 {
		return nil, false
	}
	au := joinNALs(nals[:second])
	rest := joinNALs(nals[second:])
	a.buf = append(a.buf[:0], rest...)
	return au, true
}

func (a *AUAssembler) Take() []byte {
	if len(a.buf) == 0 {
		return nil
	}
	out := joinNALs(splitNALs(a.buf))
	a.buf = a.buf[:0]
	return out
}

func (a *AUAssembler) completeNALs() bool {
	if len(a.buf) == 0 {
		return false
	}
	i := 0
	last := -1
	for {
		off, sc := findStart(a.buf, i)
		if off < 0 {
			tail := a.buf[i:]
			if len(tail) == 0 {
				return last >= 0
			}
			if isStartPrefix(tail) {
				return false
			}
			return false
		}
		if off != i {
			return false
		}
		next, _ := findStart(a.buf, off+sc)
		if next < 0 {
			return completeNAL(a.buf[off:], sc)
		}
		last = off
		i = next
	}
}

func isStartPrefix(t []byte) bool {
	if len(t) > 3 {
		return false
	}
	for _, b := range t {
		if b != 0 {
			return false
		}
	}
	return true
}

func (a *AUAssembler) Tail() []byte {
	return a.buf
}
