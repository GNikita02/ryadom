//go:build !windows && cgo

package ui

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"ryadom/host/internal/session"
)

func Run(srv *session.Server) {
	if err := runFyne(srv); err != nil {
		UsedTerminal = true
		runTerminal(srv)
	}
}

func runFyne(srv *session.Server) (err error) {
	defer func() {
		if rec := recover(); rec != nil {
			err = fmt.Errorf("fyne: %v", rec)
		}
	}()
	a := app.New()
	w := a.NewWindow("Рядом")
	hostL := widget.NewLabel("")
	addrL := widget.NewLabel("")
	pinL := widget.NewLabel("")
	pinL.TextStyle = fyne.TextStyle{Bold: true}
	clientL := widget.NewLabel("")
	statL := widget.NewLabel("")
	logL := widget.NewLabel("")
	logL.Wrapping = fyne.TextWrapWord
	apply := func(st session.Status) {
		hostL.SetText(st.Hostname)
		addrs := stringsJoin(st.Addrs)
		addrL.SetText(fmt.Sprintf("%s  порт %d", addrs, st.Port))
		pinL.SetText(formatPIN(st.PIN))
		if st.Client == "" {
			clientL.SetText("нет подключения")
		} else {
			clientL.SetText(st.Client)
		}
		statL.SetText(fmt.Sprintf("экран %d из %d    %d fps  %d×%d", st.Display, st.DisplayN, st.FPS, st.EncW, st.EncH))
		logL.SetText(formatLogs(st))
	}
	srv.OnStatus = func(st session.Status) {
		fyne.Do(func() { apply(st) })
	}
	apply(srv.StatusSnapshot())
	stop := widget.NewButton("Остановить", func() {
		srv.Stop()
		a.Quit()
	})
	w.SetContent(container.NewVBox(hostL, addrL, pinL, clientL, statL, logL, stop))
	w.Resize(fyne.NewSize(420, 420))
	w.SetOnClosed(func() { srv.Stop() })
	w.ShowAndRun()
	return nil
}

func stringsJoin(addrs []string) string {
	if len(addrs) == 0 {
		return "—"
	}
	out := addrs[0]
	for _, a := range addrs[1:] {
		out += ", " + a
	}
	return out
}
