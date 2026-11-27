//go:build linux

package ui

import (
	"image"
	"image/color"
	"image/draw"
	"os"
	"sync"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"ryadom/desktop/internal/appcore"
	"ryadom/desktop/internal/hidmap"
	"ryadom/desktop/internal/inputdev"
	"ryadom/desktop/internal/proto"
)

func Run() error {
	core := appcore.New()
	inputdev.Start(core.Log, core.Inputs)
	core.Log.Print("клиент «Рядом», Linux X11")

	X, err := xgb.NewConn()
	if err != nil {
		return err
	}
	setup := xproto.Setup(X)
	screen := setup.DefaultScreen(X)
	w, h := 1180, 800
	wid, err := xproto.NewWindowId(X)
	if err != nil {
		return err
	}
	_ = xproto.CreateWindowChecked(X, screen.RootDepth, wid, screen.Root,
		80, 60, uint16(w), uint16(h), 1,
		xproto.WindowClassInputOutput, screen.RootVisual,
		xproto.CwBackPixel|xproto.CwEventMask,
		[]uint32{
			0x1e1e1e,
			xproto.EventMaskExposure | xproto.EventMaskKeyPress | xproto.EventMaskKeyRelease |
				xproto.EventMaskButtonPress | xproto.EventMaskButtonRelease |
				xproto.EventMaskPointerMotion | xproto.EventMaskStructureNotify,
		}).Check()
	_ = xproto.ChangePropertyChecked(X, xproto.PropModeReplace, wid, xproto.AtomWmName,
		xproto.AtomString, 8, uint32(len("Рядом")), []byte("Рядом")).Check()
	xproto.MapWindow(X, wid)

	gc, _ := xproto.NewGcontextId(X)
	xproto.CreateGC(X, gc, xproto.Drawable(wid), xproto.GcForeground, []uint32{0xffffff})

	face := loadFace()
	fb := image.NewRGBA(image.Rect(0, 0, w, h))
	var mu sync.Mutex
	need := make(chan struct{}, 1)
	core.SetRepaint(func() {
		select {
		case need <- struct{}{}:
		default:
		}
	})

	layout := func() layoutLinux {
		return computeLayout(w, h)
	}

	drawAll := func() {
		mu.Lock()
		defer mu.Unlock()
		if fb.Bounds().Dx() != w || fb.Bounds().Dy() != h {
			fb = image.NewRGBA(image.Rect(0, 0, w, h))
		}
		paint(fb, core, face, layout())
		putImage(X, wid, gc, fb)
	}

	go func() {
		t := time.NewTicker(33 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-need:
				drawAll()
			case <-t.C:
				drawAll()
			}
		}
	}()

	buttons := uint8(0)
	for {
		ev, err := X.WaitForEvent()
		if err != nil {
			return err
		}
		if ev == nil {
			continue
		}
		switch e := ev.(type) {
		case xproto.ExposeEvent:
			drawAll()
		case xproto.ConfigureNotifyEvent:
			if int(e.Width) != w || int(e.Height) != h {
				w, h = int(e.Width), int(e.Height)
				drawAll()
			}
		case xproto.ButtonPressEvent, xproto.ButtonReleaseEvent:
			var x, y int16
			var btn byte
			pressed := false
			if p, ok := ev.(xproto.ButtonPressEvent); ok {
				x, y, btn, pressed = p.EventX, p.EventY, byte(p.Detail), true
			} else {
				p := ev.(xproto.ButtonReleaseEvent)
				x, y, btn = p.EventX, p.EventY, byte(p.Detail)
			}
			ly := layout()
			handleClick(core, ly, int(x), int(y), btn, pressed, &buttons)
		case xproto.MotionNotifyEvent:
			ly := layout()
			if ptIn(ly.video, int(e.EventX), int(e.EventY)) {
				nx, ny := normIn(ly.video, int(e.EventX), int(e.EventY))
				core.WindowPointer(nx, ny, buttons, 0)
			}
		case xproto.KeyPressEvent, xproto.KeyReleaseEvent:
			var code byte
			down := false
			if p, ok := ev.(xproto.KeyPressEvent); ok {
				code, down = byte(p.Detail), true
			} else {
				p := ev.(xproto.KeyReleaseEvent)
				code = byte(p.Detail)
			}
			evcode := uint16(code) - 8
			mod := hidmap.LinuxMod(evcode)
			hid := hidmap.LinuxEV(evcode)
			foc := core.Focus()
			if foc == "video" || foc == "" {
				if hid != 0 || mod != 0 {
					core.WindowKey(hid, down, mod)
				}
				continue
			}
			if !down {
				continue
			}
			if hid == hidmap.Backspace {
				core.BackspaceFocus()
				continue
			}
			if hid == hidmap.Enter && foc == "text" {
				core.SendTextField()
				continue
			}
			if hid == hidmap.Enter && foc == "pin" {
				core.ConnectPIN()
				continue
			}
			if hid == hidmap.Tab {
				cycleFocus(core)
				continue
			}
			if r := x11Rune(evcode, false); r != 0 {
				core.AppendFocus(r)
			}
		}
	}
}

type rect struct{ X, Y, W, H int }

type layoutLinux struct {
	addr, port, pin, conn rect
	pairs                 []rect
	pairLabels            []string
	video                 rect
	text, send, osk, mute rect
	qEco, qNorm, qFast    rect
	log                   rect
}

func computeLayout(w, h int) layoutLinux {
	if w < 400 {
		w = 400
	}
	if h < 400 {
		h = 400
	}
	l := layoutLinux{}
	x := 8
	row := func(ww int) rect {
		r := rect{x, 8, ww, 28}
		x += ww + 8
		return r
	}
	l.addr = row(220)
	l.port = row(90)
	l.pin = row(90)
	l.conn = row(130)
	l.qEco = row(50)
	l.qNorm = row(70)
	l.qFast = row(70)
	py := 42
	l.video = rect{8, 72, w - 16, h - 72 - 40 - 150}
	if l.video.H < 120 {
		l.video.H = 120
	}
	ty := l.video.Y + l.video.H + 8
	l.text = rect{8, ty, w - 520, 28}
	l.send = rect{l.text.X + l.text.W + 8, ty, 90, 28}
	l.osk = rect{l.send.X + l.send.W + 8, ty, 220, 28}
	l.mute = rect{l.osk.X + l.osk.W + 8, ty, 90, 28}
	l.log = rect{8, ty + 36, w - 16, h - ty - 44}
	_ = py
	return l
}

func fillPairs(l *layoutLinux, names []string) {
	x := 8
	l.pairs = nil
	l.pairLabels = names
	for i, n := range names {
		if i > 8 {
			break
		}
		ww := 16 + 8*len([]rune(n))
		if ww < 80 {
			ww = 80
		}
		if ww > 180 {
			ww = 180
		}
		l.pairs = append(l.pairs, rect{x, 42, ww, 24})
		x += ww + 6
	}
}

func paint(img *image.RGBA, core *appcore.Core, face font.Face, l layoutLinux) {
	draw.Draw(img, img.Bounds(), &image.Uniform{color.RGBA{30, 30, 30, 255}}, image.Point{}, draw.Src)
	fr, addr, port, pin, text, status, conn, mute, plist, cx, cy, foc := core.Snapshot()
	names := make([]string, len(plist))
	for i, p := range plist {
		if p.Name != "" {
			names[i] = p.Name
		} else {
			names[i] = p.Host
		}
	}
	fillPairs(&l, names)

	label := func(r rect, cap, val string, focusName string) {
		bg := color.RGBA{50, 50, 55, 255}
		if foc == focusName {
			bg = color.RGBA{70, 90, 120, 255}
		}
		fillR(img, r, bg)
		drawString(img, face, r.X+6, r.Y+18, cap+val, color.White)
	}
	btn := func(r rect, s string, hi bool) {
		bg := color.RGBA{60, 90, 70, 255}
		if hi {
			bg = color.RGBA{90, 130, 80, 255}
		}
		fillR(img, r, bg)
		drawString(img, face, r.X+8, r.Y+18, s, color.White)
	}

	cs := "Подключить"
	if conn {
		cs = "Отключить"
	}
	label(l.addr, "Адрес ", addr, "addr")
	label(l.port, "Порт ", port, "port")
	label(l.pin, "PIN ", pin, "pin")
	btn(l.conn, cs, conn)
	btn(l.qEco, "Эко", false)
	btn(l.qNorm, "Норм", false)
	btn(l.qFast, "Быстр", false)
	drawString(img, face, 8, 62, "Сопряжённые", color.RGBA{200, 200, 200, 255})
	for i, r := range l.pairs {
		btn(r, l.pairLabels[i], false)
	}

	fillR(img, l.video, color.RGBA{10, 10, 12, 255})
	if fr.RGB != nil && fr.W > 0 && fr.H > 0 {
		blitVideo(img, l.video, fr.W, fr.H, fr.RGB)
		drawCursor(img, l.video, cx, cy)
	} else {
		drawString(img, face, l.video.X+12, l.video.Y+24, "нет кадра", color.RGBA{160, 160, 160, 255})
	}

	label(l.text, "Текст ", text, "text")
	btn(l.send, "Отпр.", false)
	btn(l.osk, "Клавиатура компьютера", false)
	ms := "Звук"
	if mute {
		ms = "Тихо"
	}
	btn(l.mute, ms, mute)

	fillR(img, l.log, color.RGBA{20, 20, 22, 255})
	lines := core.Log.Lines()
	max := l.log.H / 16
	if len(lines) > max {
		lines = lines[len(lines)-max:]
	}
	for i, ln := range lines {
		drawString(img, face, l.log.X+6, l.log.Y+16+i*16, ln, color.RGBA{210, 210, 210, 255})
	}
	drawString(img, face, 8, l.video.Y-2, status, color.RGBA{180, 200, 180, 255})
}

func handleClick(core *appcore.Core, l layoutLinux, x, y int, btn byte, down bool, buttons *uint8) {
	if down && ptIn(l.addr, x, y) {
		core.SetField("focus", "addr")
		return
	}
	if down && ptIn(l.port, x, y) {
		core.SetField("focus", "port")
		return
	}
	if down && ptIn(l.pin, x, y) {
		core.SetField("focus", "pin")
		return
	}
	if down && ptIn(l.text, x, y) {
		core.SetField("focus", "text")
		return
	}
	if down && ptIn(l.conn, x, y) {
		if core.Sess.Connected() {
			core.Disconnect()
		} else {
			core.ConnectPIN()
		}
		return
	}
	if down && ptIn(l.send, x, y) {
		core.SendTextField()
		return
	}
	if down && ptIn(l.osk, x, y) {
		core.ToggleOSK()
		return
	}
	if down && ptIn(l.mute, x, y) {
		core.ToggleMute()
		return
	}
	if down && ptIn(l.qEco, x, y) {
		core.SetQuality(proto.QualityEco)
		return
	}
	if down && ptIn(l.qNorm, x, y) {
		core.SetQuality(proto.QualityNormal)
		return
	}
	if down && ptIn(l.qFast, x, y) {
		core.SetQuality(proto.QualityFast)
		return
	}
	fr, _, _, _, _, _, _, _, plist, _, _, _ := core.Snapshot()
	names := make([]string, len(plist))
	for i, p := range plist {
		names[i] = p.Name
		if names[i] == "" {
			names[i] = p.Host
		}
	}
	fillPairs(&l, names)
	if down {
		for i, r := range l.pairs {
			if ptIn(r, x, y) {
				core.ConnectPair(plist[i])
				return
			}
		}
	}
	if ptIn(l.video, x, y) {
		core.SetField("focus", "video")
		nx, ny := normIn(l.video, x, y)
		var bit uint8
		switch btn {
		case 1:
			bit = 1
		case 3:
			bit = 2
		case 2:
			bit = 4
		case 4:
			core.WindowPointer(nx, ny, *buttons, 1)
			return
		case 5:
			core.WindowPointer(nx, ny, *buttons, -1)
			return
		}
		if down {
			*buttons |= bit
		} else {
			*buttons &^= bit
		}
		_ = fr
		core.WindowPointer(nx, ny, *buttons, 0)
	}
}

func cycleFocus(core *appcore.Core) {
	order := []string{"addr", "port", "pin", "text", "video"}
	cur := core.Focus()
	for i, n := range order {
		if n == cur {
			core.SetField("focus", order[(i+1)%len(order)])
			return
		}
	}
	core.SetField("focus", "addr")
}

func ptIn(r rect, x, y int) bool {
	return x >= r.X && y >= r.Y && x < r.X+r.W && y < r.Y+r.H
}

func normIn(r rect, x, y int) (uint16, uint16) {
	if r.W <= 1 || r.H <= 1 {
		return 0, 0
	}
	nx := (x - r.X) * 65535 / (r.W - 1)
	ny := (y - r.Y) * 65535 / (r.H - 1)
	return hidmap.ClampU16(nx), hidmap.ClampU16(ny)
}

func fillR(img *image.RGBA, r rect, c color.RGBA) {
	draw.Draw(img, image.Rect(r.X, r.Y, r.X+r.W, r.Y+r.H), &image.Uniform{c}, image.Point{}, draw.Src)
}

func blitVideo(dst *image.RGBA, r rect, vw, vh int, rgb []byte) {
	if vw <= 0 || vh <= 0 || len(rgb) < vw*vh*3 {
		return
	}
	for y := 0; y < r.H; y++ {
		sy := y * vh / r.H
		for x := 0; x < r.W; x++ {
			sx := x * vw / r.W
			i := (sy*vw + sx) * 3
			p := dst.PixOffset(r.X+x, r.Y+y)
			dst.Pix[p] = rgb[i]
			dst.Pix[p+1] = rgb[i+1]
			dst.Pix[p+2] = rgb[i+2]
			dst.Pix[p+3] = 255
		}
	}
}

func drawCursor(dst *image.RGBA, r rect, nx, ny uint16) {
	x := r.X + int(nx)*r.W/65535
	y := r.Y + int(ny)*r.H/65535
	c := color.RGBA{255, 80, 40, 255}
	for i := 0; i < 12; i++ {
		setP(dst, x+i, y, c)
		setP(dst, x, y+i, c)
		setP(dst, x+i, y+i, c)
	}
}

func setP(img *image.RGBA, x, y int, c color.RGBA) {
	if !image.Pt(x, y).In(img.Bounds()) {
		return
	}
	i := img.PixOffset(x, y)
	img.Pix[i] = c.R
	img.Pix[i+1] = c.G
	img.Pix[i+2] = c.B
	img.Pix[i+3] = 255
}

func drawString(img *image.RGBA, face font.Face, x, y int, s string, c color.Color) {
	d := &font.Drawer{Dst: img, Src: image.NewUniform(c), Face: face, Dot: fixed.P(x, y)}
	d.DrawString(s)
}

func loadFace() font.Face {
	paths := []string{
		"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
		"/usr/share/fonts/truetype/liberation/LiberationSans-Regular.ttf",
		"/usr/share/fonts/truetype/freefont/FreeSans.ttf",
		"/usr/share/fonts/TTF/DejaVuSans.ttf",
	}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		f, err := opentype.Parse(b)
		if err != nil {
			continue
		}
		face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 13, DPI: 96})
		if err == nil {
			return face
		}
	}
	return basicfont.Face7x13
}

func putImage(X *xgb.Conn, wid xproto.Window, gc xproto.Gcontext, img *image.RGBA) {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	// BGRA for typical 24/32 TrueColor little-endian
	rowBytes := w * 4
	maxRows := 8
	if maxRows < 1 {
		maxRows = 1
	}
	for y := 0; y < h; y += maxRows {
		rows := maxRows
		if y+rows > h {
			rows = h - y
		}
		data := make([]byte, rows*rowBytes)
		for ry := 0; ry < rows; ry++ {
			src := img.Pix[(y+ry)*img.Stride : (y+ry)*img.Stride+w*4]
			dst := data[ry*rowBytes:]
			for x := 0; x < w; x++ {
				dst[x*4+0] = src[x*4+2]
				dst[x*4+1] = src[x*4+1]
				dst[x*4+2] = src[x*4+0]
				dst[x*4+3] = 0
			}
		}
		xproto.PutImage(X, xproto.ImageFormatZPixmap, xproto.Drawable(wid), gc,
			uint16(w), uint16(rows), 0, int16(y), 0, 24, data)
	}
}

func x11Rune(evcode uint16, shift bool) rune {
	m := map[uint16]rune{
		16: 'q', 17: 'w', 18: 'e', 19: 'r', 20: 't', 21: 'y', 22: 'u', 23: 'i', 24: 'o', 25: 'p',
		30: 'a', 31: 's', 32: 'd', 33: 'f', 34: 'g', 35: 'h', 36: 'j', 37: 'k', 38: 'l',
		44: 'z', 45: 'x', 46: 'c', 47: 'v', 48: 'b', 49: 'n', 50: 'm',
		2: '1', 3: '2', 4: '3', 5: '4', 6: '5', 7: '6', 8: '7', 9: '8', 10: '9', 11: '0',
		57: ' ', 12: '-', 13: '=', 52: '.', 51: ',',
	}
	return m[evcode]
}
