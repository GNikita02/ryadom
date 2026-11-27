//go:build windows

package ui

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"ryadom/desktop/internal/appcore"
	"ryadom/desktop/internal/hidmap"
	"ryadom/desktop/internal/inputdev"
	"ryadom/desktop/internal/proto"
)

var (
	user32                   = windows.NewLazySystemDLL("user32.dll")
	gdi32                    = windows.NewLazySystemDLL("gdi32.dll")
	procRegisterClassExW     = user32.NewProc("RegisterClassExW")
	procCreateWindowExW      = user32.NewProc("CreateWindowExW")
	procShowWindow           = user32.NewProc("ShowWindow")
	procUpdateWindow         = user32.NewProc("UpdateWindow")
	procGetMessageW          = user32.NewProc("GetMessageW")
	procTranslateMessage     = user32.NewProc("TranslateMessage")
	procDispatchMessageW     = user32.NewProc("DispatchMessageW")
	procDefWindowProcW       = user32.NewProc("DefWindowProcW")
	procPostQuitMessage      = user32.NewProc("PostQuitMessage")
	procGetClientRect        = user32.NewProc("GetClientRect")
	procInvalidateRect       = user32.NewProc("InvalidateRect")
	procBeginPaint           = user32.NewProc("BeginPaint")
	procEndPaint             = user32.NewProc("EndPaint")
	procSetWindowTextW       = user32.NewProc("SetWindowTextW")
	procGetWindowTextW       = user32.NewProc("GetWindowTextW")
	procGetWindowTextLengthW = user32.NewProc("GetWindowTextLengthW")
	procSendMessageW         = user32.NewProc("SendMessageW")
	procMoveWindow           = user32.NewProc("MoveWindow")
	procGetDlgCtrlID         = user32.NewProc("GetDlgCtrlID")
	procStretchDIBits        = gdi32.NewProc("StretchDIBits")
	procSetBkMode            = gdi32.NewProc("SetBkMode")
	procSetTextColor         = gdi32.NewProc("SetTextColor")
	procTextOutW             = gdi32.NewProc("TextOutW")
	procCreateSolidBrush     = gdi32.NewProc("CreateSolidBrush")
	procFillRect             = user32.NewProc("FillRect")
	procGetWindowLongPtrW    = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW    = user32.NewProc("SetWindowLongPtrW")
	procCallWindowProcW      = user32.NewProc("CallWindowProcW")
)

const (
	wsOverlappedWindow = 0x00CF0000
	wsVisible          = 0x10000000
	wsChild            = 0x40000000
	wsBorder           = 0x00800000
	wsVScroll          = 0x00200000
	wsTabstop          = 0x00010000
	ssNotify     = 0x00000100
	gwlpWndProc  = ^uintptr(3) // GWLP_WNDPROC = -4
	cwUseDefault = 0x80000000
	wmDestroy          = 0x0002
	wmSize             = 0x0005
	wmPaint            = 0x000F
	wmCommand          = 0x0111
	wmLButtonDown      = 0x0201
	wmLButtonUp        = 0x0202
	wmRButtonDown      = 0x0204
	wmRButtonUp        = 0x0205
	wmMouseMove        = 0x0200
	wmMouseWheel       = 0x020A
	wmKeyDown          = 0x0100
	wmKeyUp            = 0x0101
	wmChar             = 0x0102
	wmInput            = 0x00FF
	bnClicked          = 0
	swShow             = 5
	srcCopy            = 0x00CC0020
	dibRGB             = 0
	idAddr             = 101
	idPort             = 102
	idPIN              = 103
	idConn             = 104
	idList             = 105
	idText             = 106
	idSend             = 107
	idOSK              = 108
	idMute             = 109
	idLog              = 110
	idEco              = 111
	idNorm             = 112
	idFast             = 113
	idVideo            = 200
)

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   windows.Handle
	Icon       windows.Handle
	Cursor     windows.Handle
	Background windows.Handle
	MenuName   *uint16
	ClassName  *uint16
	IconSm     windows.Handle
}

type rectW struct{ Left, Top, Right, Bottom int32 }

type paintstruct struct {
	Hdc       windows.Handle
	Erase     int32
	Rc        rectW
	Restore   int32
	IncUpdate int32
	Reserved  [32]byte
}

type bitmapinfo struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type msg struct {
	Hwnd    windows.HWND
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      struct{ X, Y int32 }
}

var (
	gcore                                                             *appcore.Core
	hwndMain                                                          windows.HWND
	hAddr, hPort, hPIN, hConn, hList, hText, hSend, hOSK, hMute, hLog windows.HWND
	hEco, hNorm, hFast, hVideo                                        windows.HWND
	buttons                                                           uint8
	videoOldProc                                                      uintptr
)

func utf16ptr(s string) *uint16 {
	p, _ := windows.UTF16PtrFromString(s)
	return p
}

func createCtl(class, title string, style uint32, x, y, w, h int, parent windows.HWND, id int) windows.HWND {
	r, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(utf16ptr(class))),
		uintptr(unsafe.Pointer(utf16ptr(title))),
		uintptr(style|wsChild|wsVisible),
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		uintptr(parent),
		uintptr(id),
		0, 0,
	)
	return windows.HWND(r)
}

func Run() error {
	gcore = appcore.New()
	gcore.Log.Print("клиент «Рядом», Windows")
	cls := utf16ptr("RyadomDesktop")
	wc := wndClassEx{
		Size:      uint32(unsafe.Sizeof(wndClassEx{})),
		WndProc:   syscall.NewCallback(wndProc),
		ClassName: cls,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	r, _, err := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(utf16ptr("Рядом"))),
		wsOverlappedWindow|wsVisible,
		cwUseDefault, cwUseDefault, 1200, 820,
		0, 0, 0, 0,
	)
	if r == 0 {
		return err
	}
	hwndMain = windows.HWND(r)
	styleEdit := uint32(wsBorder | wsTabstop)
	hAddr = createCtl("EDIT", "127.0.0.1", styleEdit, 70, 8, 200, 24, hwndMain, idAddr)
	hPort = createCtl("EDIT", "49500", styleEdit, 320, 8, 70, 24, hwndMain, idPort)
	hPIN = createCtl("EDIT", "", styleEdit, 430, 8, 80, 24, hwndMain, idPIN)
	hConn = createCtl("BUTTON", "Подключить", wsTabstop, 530, 8, 120, 26, hwndMain, idConn)
	hEco = createCtl("BUTTON", "Эко", wsTabstop, 660, 8, 50, 26, hwndMain, idEco)
	hNorm = createCtl("BUTTON", "Норм", wsTabstop, 714, 8, 60, 26, hwndMain, idNorm)
	hFast = createCtl("BUTTON", "Быстр", wsTabstop, 778, 8, 60, 26, hwndMain, idFast)
	hList = createCtl("LISTBOX", "", wsBorder|wsVScroll, 8, 40, 240, 80, hwndMain, idList)
	hText = createCtl("EDIT", "", styleEdit, 8, 700, 400, 24, hwndMain, idText)
	hSend = createCtl("BUTTON", "Отпр.", wsTabstop, 416, 700, 70, 26, hwndMain, idSend)
	hOSK = createCtl("BUTTON", "Клавиатура компьютера", wsTabstop, 494, 700, 230, 26, hwndMain, idOSK)
	hMute = createCtl("BUTTON", "Звук", wsTabstop, 732, 700, 70, 26, hwndMain, idMute)
	hLog = createCtl("EDIT", "", styleEdit|wsVScroll|0x0004|0x0080, 8, 732, 1160, 50, hwndMain, idLog) // multiline readonly
	hVideo = createCtl("STATIC", "", ssNotify, 8, 72, 900, 400, hwndMain, idVideo)
	old, _, _ := procGetWindowLongPtrW.Call(uintptr(hVideo), gwlpWndProc)
	videoOldProc = old
	procSetWindowLongPtrW.Call(uintptr(hVideo), gwlpWndProc, syscall.NewCallback(videoProc))
	layoutWindows()

	inputdev.Register(hwndMain, gcore.Log)
	gcore.SetRepaint(func() {
		procInvalidateRect.Call(uintptr(hVideo), 0, 0)
		refreshExtras()
	})
	refreshExtras()

	procShowWindow.Call(uintptr(hwndMain), swShow)
	procUpdateWindow.Call(uintptr(hwndMain))

	var m msg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	return nil
}

func refreshExtras() {
	_, _, _, _, _, _, conn, mute, plist, _, _, _ := gcore.Snapshot()
	if conn {
		procSetWindowTextW.Call(uintptr(hConn), uintptr(unsafe.Pointer(utf16ptr("Отключить"))))
	} else {
		procSetWindowTextW.Call(uintptr(hConn), uintptr(unsafe.Pointer(utf16ptr("Подключить"))))
	}
	if mute {
		procSetWindowTextW.Call(uintptr(hMute), uintptr(unsafe.Pointer(utf16ptr("Тихо"))))
	} else {
		procSetWindowTextW.Call(uintptr(hMute), uintptr(unsafe.Pointer(utf16ptr("Звук"))))
	}
	procSendMessageW.Call(uintptr(hList), 0x0184, 0, 0) // LB_RESETCONTENT
	for _, p := range plist {
		name := p.Name
		if name == "" {
			name = p.Host
		}
		u, _ := windows.UTF16FromString(name)
		procSendMessageW.Call(uintptr(hList), 0x0180, 0, uintptr(unsafe.Pointer(&u[0]))) // LB_ADDSTRING
	}
	log := gcore.Log.Text()
	procSetWindowTextW.Call(uintptr(hLog), uintptr(unsafe.Pointer(utf16ptr(log))))
}

func getText(h windows.HWND) string {
	n, _, _ := procGetWindowTextLengthW.Call(uintptr(h))
	buf := make([]uint16, n+1)
	procGetWindowTextW.Call(uintptr(h), uintptr(unsafe.Pointer(&buf[0])), n+1)
	return windows.UTF16ToString(buf)
}

func wndProc(hwnd windows.HWND, msg uint32, wparam, lparam uintptr) uintptr {
	switch msg {
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	case wmSize:
		layoutWindows()
		return 0
	case wmInput:
		inputdev.HandleWMInput(lparam, gcore.Inputs)
		return 0
	case wmCommand:
		id := uint16(wparam)
		notify := uint16(wparam >> 16)
		if notify == bnClicked {
			switch id {
			case idConn:
				syncFields()
				if gcore.Sess.Connected() {
					gcore.Disconnect()
				} else {
					gcore.ConnectPIN()
				}
			case idSend:
				gcore.SetField("text", getText(hText))
				gcore.SendTextField()
				procSetWindowTextW.Call(uintptr(hText), uintptr(unsafe.Pointer(utf16ptr(""))))
			case idOSK:
				gcore.ToggleOSK()
			case idMute:
				gcore.ToggleMute()
			case idEco:
				gcore.SetQuality(proto.QualityEco)
			case idNorm:
				gcore.SetQuality(proto.QualityNormal)
			case idFast:
				gcore.SetQuality(proto.QualityFast)
			}
		}
		if id == idList && notify == 2 { // LBN_DBLCLK; also treat selchange 1
			idx, _, _ := procSendMessageW.Call(uintptr(hList), 0x0188, 0, 0) // LB_GETCURSEL
			plist := gcore.Pairs.All()
			if int(idx) >= 0 && int(idx) < len(plist) {
				gcore.ConnectPair(plist[int(idx)])
			}
		}
		if id == idList && notify == 1 {
			idx, _, _ := procSendMessageW.Call(uintptr(hList), 0x0188, 0, 0)
			plist := gcore.Pairs.All()
			if int(idx) >= 0 && int(idx) < len(plist) {
				gcore.ConnectPair(plist[int(idx)])
			}
		}
		return 0
	case wmKeyDown, wmKeyUp:
		vk := uint16(wparam)
		down := msg == wmKeyDown
		if hidmap.WinMod(vk) != 0 || hidmap.WinVK(vk) != 0 {
			foc := getFocusEdit()
			if foc == "" {
				gcore.WindowKey(hidmap.WinVK(vk), down, hidmap.WinMod(vk))
			}
		}
		r, _, _ := procDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wparam, lparam)
		return r
	}
	r, _, _ := procDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wparam, lparam)
	return r
}

func layoutWindows() {
	if hwndMain == 0 {
		return
	}
	var rc rectW
	procGetClientRect.Call(uintptr(hwndMain), uintptr(unsafe.Pointer(&rc)))
	cw, ch := int(rc.Right), int(rc.Bottom)
	if cw < 200 || ch < 200 {
		return
	}
	top := 40
	pair := 28
	textH := 32
	logH := 56
	vy := top + pair
	vh := ch - vy - textH - logH
	if vh < 80 {
		vh = 80
	}
	vw := cw - 16
	procMoveWindow.Call(uintptr(hList), 8, uintptr(top), uintptr(cw-16), uintptr(pair-4), 1)
	procMoveWindow.Call(uintptr(hVideo), 8, uintptr(vy), uintptr(vw), uintptr(vh), 1)
	ty := vy + vh + 4
	procMoveWindow.Call(uintptr(hText), 8, uintptr(ty), uintptr(cw-520), 28, 1)
	procMoveWindow.Call(uintptr(hSend), uintptr(cw-504), uintptr(ty), 70, 26, 1)
	procMoveWindow.Call(uintptr(hOSK), uintptr(cw-426), uintptr(ty), 230, 26, 1)
	procMoveWindow.Call(uintptr(hMute), uintptr(cw-188), uintptr(ty), 70, 26, 1)
	procMoveWindow.Call(uintptr(hLog), 8, uintptr(ty+textH), uintptr(cw-16), uintptr(logH-8), 1)
	procInvalidateRect.Call(uintptr(hVideo), 0, 0)
}

func videoProc(hwnd windows.HWND, msg uint32, wparam, lparam uintptr) uintptr {
	switch msg {
	case wmPaint:
		var ps paintstruct
		hdc, _, _ := procBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		paintVideo(hdc)
		procEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		return 0
	case wmLButtonDown, wmLButtonUp, wmRButtonDown, wmRButtonUp, wmMouseMove, wmMouseWheel:
		handleVideoPointer(msg, wparam, lparam)
		return 0
	}
	r, _, _ := procCallWindowProcW.Call(videoOldProc, uintptr(hwnd), uintptr(msg), wparam, lparam)
	return r
}

func handleVideoPointer(msg uint32, wparam, lparam uintptr) {
	x := int(int16(lparam))
	y := int(int16(lparam >> 16))
	var rc rectW
	procGetClientRect.Call(uintptr(hVideo), uintptr(unsafe.Pointer(&rc)))
	w, h := int(rc.Right), int(rc.Bottom)
	if msg == wmMouseWheel {
		// колесо: lParam — экран, не клиент видео; оставляем последнюю точку курсора
		wheel := int16(-1)
		if int16(wparam>>16) > 0 {
			wheel = 1
		}
		_, _, _, _, _, _, _, _, _, cx, cy, _ := gcore.Snapshot()
		gcore.SetField("focus", "video")
		gcore.WindowPointer(cx, cy, buttons, wheel)
		return
	}
	nx, ny, ok := hidmap.NormInRect(x, y, w, h)
	if !ok {
		return
	}
	if msg == wmLButtonDown {
		buttons |= 1
	}
	if msg == wmLButtonUp {
		buttons &^= 1
	}
	if msg == wmRButtonDown {
		buttons |= 2
	}
	if msg == wmRButtonUp {
		buttons &^= 2
	}
	gcore.SetField("focus", "video")
	gcore.WindowPointer(nx, ny, buttons, 0)
}

func getFocusEdit() string {
	return ""
}

func syncFields() {
	gcore.SetField("addr", getText(hAddr))
	gcore.SetField("port", getText(hPort))
	gcore.SetField("pin", getText(hPIN))
}

func paintVideo(hdc uintptr) {
	fr, _, _, _, _, _, _, _, _, cx, cy, _ := gcore.Snapshot()
	var rc rectW
	procGetClientRect.Call(uintptr(hVideo), uintptr(unsafe.Pointer(&rc)))
	brush, _, _ := procCreateSolidBrush.Call(0x0c0c0c)
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), brush)
	if fr.RGB != nil && fr.W > 0 && fr.H > 0 {
		// RGB -> BGR bottom-up DIB
		stride := (fr.W*3 + 3) & ^3
		dib := make([]byte, stride*fr.H)
		for y := 0; y < fr.H; y++ {
			dsty := fr.H - 1 - y
			for x := 0; x < fr.W; x++ {
				i := (y*fr.W + x) * 3
				d := dsty*stride + x*3
				dib[d] = fr.RGB[i+2]
				dib[d+1] = fr.RGB[i+1]
				dib[d+2] = fr.RGB[i]
			}
		}
		bi := bitmapinfo{Size: 40, Width: int32(fr.W), Height: int32(fr.H), Planes: 1, BitCount: 24}
		procStretchDIBits.Call(
			hdc,
			0, 0, uintptr(rc.Right), uintptr(rc.Bottom),
			0, 0, uintptr(fr.W), uintptr(fr.H),
			uintptr(unsafe.Pointer(&dib[0])),
			uintptr(unsafe.Pointer(&bi)),
			dibRGB, srcCopy,
		)
		px := int(cx) * int(rc.Right) / 65535
		py := int(cy) * int(rc.Bottom) / 65535
		_ = px
		_ = py
		u, _ := windows.UTF16FromString("▲")
		procSetBkMode.Call(hdc, 1)
		procSetTextColor.Call(hdc, 0x2850FF)
		procTextOutW.Call(hdc, uintptr(px), uintptr(py), uintptr(unsafe.Pointer(&u[0])), 1)
	}
}
