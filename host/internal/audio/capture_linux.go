//go:build !windows

package audio

import (
	"fmt"
	"os/exec"
	"strings"

	"ryadom/host/internal/ffbin"
)

func MonitorDevice() (string, error) {
	cmd := exec.Command(ffbin.Path(), "-hide_banner", "-sources", "pulse")
	out, err := cmd.CombinedOutput()
	analog, any := "", ""
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		line = strings.TrimPrefix(line, "*")
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "Auto-detected") {
			continue
		}
		name := line
		if i := strings.IndexAny(name, " \t"); i > 0 {
			name = name[:i]
		}
		if !strings.HasSuffix(name, ".monitor") {
			continue
		}
		if any == "" {
			any = name
		}
		if strings.Contains(name, "analog-stereo.monitor") {
			analog = name
		}
	}
	if analog != "" {
		return analog, nil
	}
	if any != "" {
		return any, nil
	}
	if err != nil {
		return "", err
	}
	return "", fmt.Errorf("no pulse monitor")
}

func captureInput(device string) []string {
	return []string{
		"-hide_banner", "-loglevel", "error",
		"-fflags", "nobuffer",
		"-f", "pulse", "-fragment_size", "3840", "-i", device,
		"-ac", "2", "-ar", "48000",
	}
}
