//go:build !windows && !cgo

package ui

import "ryadom/host/internal/session"

func Run(srv *session.Server) {
	UsedTerminal = true
	runTerminal(srv)
}
