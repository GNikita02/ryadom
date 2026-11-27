package audioplay

import (
	"encoding/binary"
	"io"
)

var oggTable = func() [256]uint32 {
	var t [256]uint32
	for i := 0; i < 256; i++ {
		r := uint32(i << 24)
		for j := 0; j < 8; j++ {
			if r&0x80000000 != 0 {
				r = (r << 1) ^ 0x04c11db7
			} else {
				r <<= 1
			}
		}
		t[i] = r
	}
	return t
}()

func writeOggPage(w io.Writer, serial, seq uint32, granule uint64, headerType byte, pkt []byte) error {
	nseg := 1
	if len(pkt) > 0 {
		nseg = (len(pkt) + 254) / 255
	}
	page := make([]byte, 27+nseg+len(pkt))
	copy(page[0:4], "OggS")
	page[4] = 0
	page[5] = headerType
	binary.LittleEndian.PutUint64(page[6:14], granule)
	binary.LittleEndian.PutUint32(page[14:18], serial)
	binary.LittleEndian.PutUint32(page[18:22], seq)
	page[26] = byte(nseg)
	off := 27
	left := len(pkt)
	for i := 0; i < nseg; i++ {
		n := 255
		if left < 255 {
			n = left
		}
		page[off] = byte(n)
		off++
		left -= n
	}
	copy(page[off:], pkt)
	var sum uint32
	for _, b := range page {
		sum = oggTable[byte(sum>>24)^b] ^ (sum << 8)
	}
	binary.LittleEndian.PutUint32(page[22:26], sum)
	_, err := w.Write(page)
	return err
}

func opusHead() []byte {
	h := make([]byte, 19)
	copy(h, "OpusHead")
	h[8] = 1
	h[9] = 2
	binary.LittleEndian.PutUint16(h[10:12], 312)
	binary.LittleEndian.PutUint32(h[12:16], 48000)
	return h
}

func opusTags() []byte {
	t := make([]byte, 16)
	copy(t, "OpusTags")
	return t
}
