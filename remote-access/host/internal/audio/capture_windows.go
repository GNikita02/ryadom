//go:build windows

package audio

import (
	"os/exec"
	"strings"

	"ryadom/host/internal/ffbin"
)

func MonitorDevice() (string, error) {
	cmd := exec.Command(ffbin.Path(), "-hide_banner", "-list_devices", "true", "-f", "wasapi", "-i", "dummy")
	out, _ := cmd.CombinedOutput()
	first, speaker := "", ""
	for _, line := range strings.Split(string(out), "\n") {
		if !strings.Contains(line, "(output)") && !strings.Contains(line, "(render)") {
			continue
		}
		name := quotedDevice(line)
		if name == "" {
			continue
		}
		if first == "" {
			first = name
		}
		low := strings.ToLower(name)
		if strings.Contains(low, "speaker") || strings.Contains(low, "динамик") || strings.Contains(low, "output") {
			speaker = name
		}
	}
	if speaker != "" {
		return speaker, nil
	}
	if first != "" {
		return first, nil
	}
	return "default", nil
}

func quotedDevice(line string) string {
	i := strings.Index(line, "\"")
	if i < 0 {
		return ""
	}
	rest := line[i+1:]
	j := strings.Index(rest, "\"")
	if j < 0 {
		return ""
	}
	return rest[:j]
}

func captureArgs(device string) []string {
	if device == "" {
		device = "default"
	}
	return []string{
		"-hide_banner", "-loglevel", "error",
		"-fflags", "nobuffer",
		"-f", "wasapi",
		"-loopback", "1",
		"-i", device,
		"-ac", "2", "-ar", "48000",
		"-f", "s16le", "pipe:1",
	}
}
