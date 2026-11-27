//go:build windows

package platform

import (
	"fmt"
	"os"
	"os/exec"
	"sync"
	"syscall"

	"golang.org/x/sys/windows"
)

var (
	oskMu  sync.Mutex
	oskCmd *exec.Cmd
)

func ShowOSK() error {
	oskMu.Lock()
	defer oskMu.Unlock()
	if oskCmd != nil && oskCmd.Process != nil {
		return nil
	}
	candidates := []string{
		`C:\Windows\System32\osk.exe`,
		`C:\Windows\System32\tabtip.exe`,
	}
	for _, path := range candidates {
		if _, err := os.Stat(path); err != nil {
			continue
		}
		cmd := exec.Command(path)
		cmd.SysProcAttr = &syscall.SysProcAttr{
			HideWindow:    false,
			CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.DETACHED_PROCESS,
		}
		if err := cmd.Start(); err != nil {
			continue
		}
		oskCmd = cmd
		go func() { _ = cmd.Wait() }()
		return nil
	}
	return fmt.Errorf("не удалось запустить osk.exe или tabtip.exe")
}

func HideOSK() error {
	oskMu.Lock()
	defer oskMu.Unlock()
	if oskCmd == nil || oskCmd.Process == nil {
		return nil
	}
	_ = oskCmd.Process.Kill()
	oskCmd = nil
	return nil
}
