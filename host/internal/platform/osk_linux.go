//go:build !windows

package platform

import (
	"fmt"
	"os/exec"
	"sync"
	"time"
)

var (
	oskMu   sync.Mutex
	oskCmd  *exec.Cmd
	oskKind string
)

func ShowOSK() error {
	oskMu.Lock()
	defer oskMu.Unlock()
	if oskCmd != nil && oskCmd.Process != nil {
		return nil
	}
	for _, name := range []string{"wvkbd-mobintl", "onboard"} {
		bin, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		cmd := exec.Command(bin)
		if err := cmd.Start(); err != nil {
			continue
		}
		oskCmd = cmd
		oskKind = "proc"
		go func() { _ = cmd.Wait() }()
		return nil
	}
	if tryBusctl("call", "--user", "org.gnome.Shell", "/org/gnome/Shell", "org.gnome.Shell", "Eval", "s", "Main.keyboard.show();") {
		oskKind = "gnome-eval"
		return nil
	}
	if tryBusctl("call", "--user", "sm.puri.OSK0", "/sm/puri/OSK0", "sm.puri.OSK0", "SetVisible", "b", "true") {
		oskKind = "phosh"
		return nil
	}
	if tryBusctl("call", "--user", "org.gnome.Caribou.Keyboard", "/org/gnome/Caribou/Keyboard", "org.gnome.Caribou.Keyboard", "Show") {
		oskKind = "caribou"
		return nil
	}
	return fmt.Errorf("экранная клавиатура: нет wvkbd-mobintl, onboard и подходящего dbus")
}

func HideOSK() error {
	oskMu.Lock()
	defer oskMu.Unlock()
	if oskCmd != nil && oskCmd.Process != nil {
		_ = oskCmd.Process.Kill()
		oskCmd = nil
		oskKind = ""
		return nil
	}
	switch oskKind {
	case "gnome-eval":
		_ = tryBusctl("call", "--user", "org.gnome.Shell", "/org/gnome/Shell", "org.gnome.Shell", "Eval", "s", "Main.keyboard.hide();")
	case "phosh":
		_ = tryBusctl("call", "--user", "sm.puri.OSK0", "/sm/puri/OSK0", "sm.puri.OSK0", "SetVisible", "b", "false")
	case "caribou":
		_ = tryBusctl("call", "--user", "org.gnome.Caribou.Keyboard", "/org/gnome/Caribou/Keyboard", "org.gnome.Caribou.Keyboard", "Hide")
	}
	oskKind = ""
	return nil
}

func tryBusctl(args ...string) bool {
	if _, err := exec.LookPath("busctl"); err != nil {
		return false
	}
	cmd := exec.Command("busctl", args...)
	cmd.Stdout = nil
	cmd.Stderr = nil
	done := make(chan error, 1)
	go func() { done <- cmd.Run() }()
	select {
	case err := <-done:
		return err == nil
	case <-time.After(800 * time.Millisecond):
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		return false
	}
}
