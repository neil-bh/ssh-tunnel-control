package monitor

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

// Logger appends every event to tunnel-go.log. Rotated at start-up when it grows past 2 MB.
type Logger struct {
	path string
	mu   sync.Mutex
}

func NewLogger(path string) *Logger {
	if fi, err := os.Stat(path); err == nil && fi.Size() > 2<<20 {
		if data, err := os.ReadFile(path); err == nil {
			lines := strings.Split(string(data), "\n")
			if len(lines) > 2000 {
				lines = lines[len(lines)-2000:]
			}
			_ = os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644)
		}
	}
	return &Logger{path: path}
}

func (l *Logger) Log(level, msg string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	f, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "[%s] [%s] %s\n", time.Now().Format("2006-01-02 15:04:05"), level, msg)
}

// tailLines returns the last n lines of a text file, oldest first. Missing files give nil.
func tailLines(path string, n int) []string {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	lines := splitLines(string(data))
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}

func splitLines(s string) []string {
	var out []string
	for _, line := range strings.Split(strings.TrimSpace(s), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}
