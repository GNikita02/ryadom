package logbuf

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

type Buf struct {
	mu    sync.Mutex
	lines []string
	max   int
	hook  func()
}

func New(max int) *Buf {
	if max < 20 {
		max = 80
	}
	return &Buf{max: max}
}

func (b *Buf) SetHook(fn func()) {
	b.mu.Lock()
	b.hook = fn
	b.mu.Unlock()
}

func (b *Buf) Print(format string, args ...any) {
	s := fmt.Sprintf(format, args...)
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return
	}
	line := time.Now().Format("15:04:05") + " " + s
	fmt.Fprintln(os.Stdout, line)
	b.mu.Lock()
	b.lines = append(b.lines, line)
	if len(b.lines) > b.max {
		b.lines = append([]string(nil), b.lines[len(b.lines)-b.max:]...)
	}
	h := b.hook
	b.mu.Unlock()
	if h != nil {
		h()
	}
}

func (b *Buf) Text() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.Join(b.lines, "\n")
}

func (b *Buf) Lines() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]string, len(b.lines))
	copy(out, b.lines)
	return out
}
