package ui

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"ryadom/host/internal/logx"
	"ryadom/host/internal/session"
)

var UsedTerminal bool

func formatPIN(pin string) string {
	if len(pin) == 6 {
		return pin[:3] + " " + pin[3:]
	}
	return pin
}

func formatStatus(st session.Status) string {
	client := st.Client
	if client == "" {
		client = "нет подключения"
	}
	addrs := strings.Join(st.Addrs, ", ")
	if addrs == "" {
		addrs = "—"
	}
	return fmt.Sprintf("%s\n%s : %d\nPIN %s\n%s\nэкран %d из %d\n%d fps  %dx%d",
		st.Hostname, addrs, st.Port, formatPIN(st.PIN), client, st.Display, st.DisplayN, st.FPS, st.EncW, st.EncH)
}

func formatLogs(st session.Status) string {
	lines := st.Logs
	if len(lines) == 0 {
		lines = logx.Recent(15)
	}
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n")
}

func runTerminal(srv *session.Server) {
	printSt := func(st session.Status) {
		fmt.Print("\033[2J\033[H")
		fmt.Println("Рядом")
		fmt.Println(formatStatus(st))
		if logs := formatLogs(st); logs != "" {
			fmt.Println()
			fmt.Println(logs)
		}
		fmt.Println("Enter — остановить")
	}
	srv.OnStatus = func(st session.Status) { printSt(st) }
	printSt(srv.StatusSnapshot())
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	srv.Stop()
}
