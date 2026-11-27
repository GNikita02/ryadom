//go:build windows

package ui

import (
	"golang.org/x/sys/windows"

	"ryadom/host/internal/session"
)

func Run(srv *session.Server) {
	UsedTerminal = true
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	kernel.NewProc("SetConsoleOutputCP").Call(65001)
	kernel.NewProc("SetConsoleCP").Call(65001)
	runTerminal(srv)
}
