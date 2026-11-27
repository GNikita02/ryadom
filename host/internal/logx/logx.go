package logx

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"ryadom/host/internal/identity"
)

const ringMax = 200

type hookFn func(line string)

var (
	mu    sync.Mutex
	file  *os.File
	ring  []string
	hooks []hookFn
)

func Open() error {
	dir, err := identity.Dir()
	if err != nil {
		return err
	}
	path := filepath.Join(dir, "host.log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	mu.Lock()
	if file != nil {
		_ = file.Close()
	}
	file = f
	mu.Unlock()
	return nil
}

func Close() {
	mu.Lock()
	defer mu.Unlock()
	if file != nil {
		_ = file.Close()
		file = nil
	}
}

func AddHook(fn hookFn) {
	if fn == nil {
		return
	}
	mu.Lock()
	hooks = append(hooks, fn)
	mu.Unlock()
}

func Line(format string, args ...any) {
	text := fmt.Sprintf(format, args...)
	if text == "" {
		return
	}
	stamp := time.Now().Format("2006-01-02 15:04:05")
	line := stamp + " " + text
	fmt.Fprintln(os.Stderr, line)

	mu.Lock()
	if file != nil {
		_, _ = fmt.Fprintln(file, line)
	}
	ring = append(ring, line)
	if len(ring) > ringMax {
		ring = ring[len(ring)-ringMax:]
	}
	hs := append([]hookFn(nil), hooks...)
	mu.Unlock()

	for _, h := range hs {
		h(line)
	}
}

func Recent(n int) []string {
	if n <= 0 {
		return nil
	}
	mu.Lock()
	defer mu.Unlock()
	if len(ring) == 0 {
		return nil
	}
	if n > len(ring) {
		n = len(ring)
	}
	out := make([]string, n)
	copy(out, ring[len(ring)-n:])
	return out
}
