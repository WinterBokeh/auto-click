// Package applog 提供带级别、带时间戳的简单日志输出。
package applog

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

type Level int

const (
	Debug Level = iota
	Info
	Warn
	Error
)

var levelNames = map[Level]string{
	Debug: "DEBUG",
	Info:  "INFO",
	Warn:  "WARN",
	Error: "ERROR",
}

// Logger 的零值不可用，请通过 New 创建。
type Logger struct {
	mu    sync.Mutex
	level Level
	out   io.Writer
	err   io.Writer
}

func New(level string) *Logger {
	l := &Logger{level: parseLevel(level), out: os.Stdout, err: os.Stderr}
	return l
}

func parseLevel(s string) Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return Debug
	case "warn", "warning":
		return Warn
	case "error":
		return Error
	default:
		return Info
	}
}

func (l *Logger) Enabled(lv Level) bool { return lv >= l.level }

func (l *Logger) Debugf(format string, args ...any) { l.logf(Debug, format, args...) }
func (l *Logger) Infof(format string, args ...any)  { l.logf(Info, format, args...) }
func (l *Logger) Warnf(format string, args ...any)  { l.logf(Warn, format, args...) }
func (l *Logger) Errorf(format string, args ...any) { l.logf(Error, format, args...) }

func (l *Logger) logf(lv Level, format string, args ...any) {
	if l == nil || !l.Enabled(lv) {
		return
	}
	w := l.out
	if lv >= Warn {
		w = l.err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	fmt.Fprintf(w, "%s [%s] %s\n", time.Now().Format("15:04:05.000"), levelNames[lv], fmt.Sprintf(format, args...))
}
