//go:build unix

package hostproc

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

func Detach() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, childArgs()...)
	cmd.Env = append(os.Environ(), "RYADOM_HEADLESS=1")
	cmd.Stdout = nil
	cmd.Stderr = nil
	cmd.Stdin = nil
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
		Setsid:  true,
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("фоновый запуск: %w", err)
	}
	_ = cmd.Process.Release()
	return nil
}

func killPID(pid int) error {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	if err := proc.Signal(syscall.SIGTERM); err != nil {
		return err
	}
	return nil
}
