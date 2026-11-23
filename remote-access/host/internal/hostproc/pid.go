package hostproc

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"ryadom/host/internal/identity"
)

func pidPath() (string, error) {
	dir, err := identity.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "host.pid"), nil
}

func WritePID() error {
	path, err := pidPath()
	if err != nil {
		return err
	}
	return os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())+"\n"), 0o600)
}

func RemovePID() {
	path, err := pidPath()
	if err != nil {
		return
	}
	_ = os.Remove(path)
}

func ReadPID() (int, error) {
	path, err := pidPath()
	if err != nil {
		return 0, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	s := strings.TrimSpace(string(b))
	pid, err := strconv.Atoi(s)
	if err != nil || pid <= 0 {
		return 0, fmt.Errorf("плохой pid-файл %s", path)
	}
	return pid, nil
}

func Stop() error {
	pid, err := ReadPID()
	if err != nil {
		return err
	}
	if err := killPID(pid); err != nil {
		return err
	}
	RemovePID()
	return nil
}

func Headless() bool {
	return os.Getenv("RYADOM_HEADLESS") == "1"
}

func childArgs() []string {
	out := make([]string, 0, len(os.Args))
	for _, a := range os.Args[1:] {
		if a == "--background" || a == "-background" {
			continue
		}
		out = append(out, a)
	}
	return out
}
