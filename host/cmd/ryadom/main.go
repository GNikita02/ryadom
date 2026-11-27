package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"ryadom/host/internal/hostproc"
	"ryadom/host/internal/logx"
	"ryadom/host/internal/session"
	"ryadom/host/internal/ui"
)

func main() {
	background := flag.Bool("background", false, "запуск без окна")
	stop := flag.Bool("stop", false, "остановить процесс из pid-файла")
	flag.Parse()

	if *stop {
		if err := hostproc.Stop(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if *background {
		if err := hostproc.Detach(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}

	if err := logx.Open(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer logx.Close()

	srv, err := session.New()
	if err != nil {
		logx.Line("ошибка запуска: %v", err)
		os.Exit(1)
	}
	if err := srv.Listen(); err != nil {
		logx.Line("не удалось слушать порт: %v", err)
		os.Exit(1)
	}
	if err := hostproc.WritePID(); err != nil {
		logx.Line("pid-файл: %v", err)
	}
	defer hostproc.RemovePID()

	srv.Start()
	if hostproc.Headless() {
		waitSignals(srv)
		return
	}
	ui.Run(srv)
}

func waitSignals(srv *session.Server) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	<-ch
	srv.Stop()
}
