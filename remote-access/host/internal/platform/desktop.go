package platform

import (
	"image"
	"net"

	"github.com/kbinani/screenshot"
	"ryadom/host/internal/proto"
)

type Input interface {
	Pointer(p proto.Pointer, screenW, screenH, originX, originY int) error
	Key(k proto.Key) error
	PasteText(s string) error
	Close()
}

type ScreenSize struct {
	W, H int
}

func PrimarySize() (ScreenSize, error) {
	n := screenshot.NumActiveDisplays()
	if n < 1 {
		return ScreenSize{}, errNoDisplay
	}
	b := screenshot.GetDisplayBounds(0)
	return ScreenSize{W: b.Dx(), H: b.Dy()}, nil
}

func PrimaryRect() image.Rectangle {
	return screenshot.GetDisplayBounds(0)
}

func DisplayBounds() []image.Rectangle {
	n := screenshot.NumActiveDisplays()
	out := make([]image.Rectangle, 0, n)
	for i := 0; i < n; i++ {
		b := screenshot.GetDisplayBounds(i)
		if b.Dx() > 0 && b.Dy() > 0 {
			out = append(out, b)
		}
	}
	return out
}

var errNoDisplay = errString("no display")

type errString string

func (e errString) Error() string { return string(e) }

func LANIPv4() []string {
	var out []string
	ifaces, err := net.Interfaces()
	if err != nil {
		return out
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok || ipn.IP == nil {
				continue
			}
			ip := ipn.IP.To4()
			if ip == nil || ip.IsLoopback() {
				continue
			}
			out = append(out, ip.String())
		}
	}
	return out
}
