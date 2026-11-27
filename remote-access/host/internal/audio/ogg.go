package audio

import (
	"encoding/binary"
	"errors"
	"io"
)

var errOgg = errors.New("ogg: повреждённая страница")

type oggDemux struct {
	r    io.Reader
	pend [][]byte
}

func (d *oggDemux) next() ([]byte, error) {
	for {
		if len(d.pend) > 0 {
			p := d.pend[0]
			d.pend = d.pend[1:]
			if skipOpusHeader(p) {
				continue
			}
			return p, nil
		}
		pkts, err := readOggPage(d.r)
		if err != nil {
			return nil, err
		}
		d.pend = pkts
	}
}

func skipOpusHeader(p []byte) bool {
	return len(p) >= 8 && (string(p[:8]) == "OpusHead" || string(p[:8]) == "OpusTags")
}

func readOggPage(r io.Reader) ([][]byte, error) {
	var hdr [27]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, err
	}
	if string(hdr[:4]) != "OggS" {
		return nil, errOgg
	}
	nseg := int(hdr[26])
	segs := make([]byte, nseg)
	if _, err := io.ReadFull(r, segs); err != nil {
		return nil, err
	}
	bodyLen := 0
	for _, s := range segs {
		bodyLen += int(s)
	}
	body := make([]byte, bodyLen)
	if _, err := io.ReadFull(r, body); err != nil {
		return nil, err
	}
	var pkts [][]byte
	off := 0
	var cur []byte
	for _, s := range segs {
		n := int(s)
		cur = append(cur, body[off:off+n]...)
		off += n
		if n < 255 {
			pkts = append(pkts, cur)
			cur = nil
		}
	}
	if len(cur) > 0 {
		pkts = append(pkts, cur)
	}
	_ = binary.LittleEndian.Uint32(hdr[18:22])
	return pkts, nil
}
