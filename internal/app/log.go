package app

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

// Logger writes to app.log and remembers the latest lines for diagnostics.
type Logger struct {
	mu    sync.Mutex
	f     *os.File
	lines []string
}

// OpenLog starts a log file, keeping one previous file of up to a few MB.
func OpenLog(path string) *Logger {
	if st, err := os.Stat(path); err == nil && st.Size() > 3<<20 {
		os.Remove(path + ".old")
		os.Rename(path, path+".old")
	}
	f, _ := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	return &Logger{f: f}
}

// Printf adds a line.
func (l *Logger) Printf(format string, args ...any) { l.Line(fmt.Sprintf(format, args...)) }

// Line adds a line.
func (l *Logger) Line(s string) {
	s = time.Now().Format("2006-01-02 15:04:05.000 ") + s
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, s)
	if len(l.lines) > 400 {
		l.lines = l.lines[len(l.lines)-300:]
	}
	if l.f != nil {
		l.f.WriteString(s + "\n")
	}
	if os.Getenv("WR_VERBOSE") != "" {
		fmt.Println(s)
	}
}

// Recent returns the latest lines.
func (l *Logger) Recent(n int) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.lines[max(0, len(l.lines)-n):], "\n")
}
