package video

import (
	"hash/fnv"
	"image"
	"image/color"

	"github.com/kbinani/screenshot"
	"golang.org/x/image/draw"
)

type Capture struct {
	lastHash  uint64
	haveHash  bool
	unchanged int
	idle      bool
}

func PrimaryBounds() (image.Rectangle, error) {
	n := screenshot.NumActiveDisplays()
	if n < 1 {
		return image.Rectangle{}, errNoDisplay
	}
	return screenshot.GetDisplayBounds(0), nil
}

var errNoDisplay = errString("no display")

type errString string

func (e errString) Error() string { return string(e) }

func Grab(bounds image.Rectangle) (*image.RGBA, error) {
	if bounds.Dx() < 1 || bounds.Dy() < 1 {
		return nil, errNoDisplay
	}
	return screenshot.CaptureRect(bounds)
}

func GrabPrimary() (*image.RGBA, error) {
	b, err := PrimaryBounds()
	if err != nil {
		return nil, err
	}
	return Grab(b)
}

func ScaleRGB(src image.Image, maxW int) (rgb []byte, w, h int) {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw < 1 || sh < 1 {
		return nil, 2, 2
	}
	dw, dh := sw, sh
	if dw > maxW {
		dh = dh * maxW / dw
		dw = maxW
	}
	dw, dh = even(dw), even(dh)
	if dw < 2 {
		dw = 2
	}
	if dh < 2 {
		dh = 2
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, sb, draw.Src, nil)
	rgb = rgbaToRGB24(dst)
	return rgb, dw, dh
}

func rgbaToRGB24(src *image.RGBA) []byte {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	out := make([]byte, w*h*3)
	i := 0
	for y := 0; y < h; y++ {
		off := src.PixOffset(0, y)
		row := src.Pix[off : off+w*4]
		for x := 0; x < w; x++ {
			out[i] = row[x*4+0]
			out[i+1] = row[x*4+1]
			out[i+2] = row[x*4+2]
			i += 3
		}
	}
	return out
}

func RGBHash(rgb []byte) uint64 {
	h := fnv.New64a()
	_, _ = h.Write(rgb)
	return h.Sum64()
}

func (c *Capture) Note(hash uint64) (changed bool) {
	if c.haveHash && hash == c.lastHash {
		c.unchanged++
		if c.unchanged >= 8 {
			c.idle = true
		}
		return false
	}
	c.lastHash = hash
	c.haveHash = true
	c.unchanged = 0
	c.idle = false
	return true
}

func (c *Capture) Idle() bool { return c.idle }

func (c *Capture) ResetIdle() {
	c.unchanged = 0
	c.idle = false
}

func (c *Capture) Reset() {
	c.lastHash = 0
	c.haveHash = false
	c.unchanged = 0
	c.idle = false
}

// RGBFromColor is used by tests.
func RGBFromColor(w, h int, col color.RGBA) []byte {
	out := make([]byte, w*h*3)
	for i := 0; i < len(out); i += 3 {
		out[i] = col.R
		out[i+1] = col.G
		out[i+2] = col.B
	}
	return out
}
