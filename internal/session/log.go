// Package session records what happens between the computer and a remote.
package session

import (
	"fmt"
	"sync"
	"time"
)

// Log records a session for a report: commands, replies, times and counts, but
// never the content of a configuration. The zero value is ready to use, and a
// Log is safe for concurrent use.
type Log struct {
	mu    sync.Mutex
	start time.Time
	lines []byte
}

// String returns the text of the log.
func (l *Log) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return string(l.lines)
}

// Add writes one line with the time since the first line.
func (l *Log) Add(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if l.start.IsZero() {
		l.start = now
	}
	l.lines = fmt.Appendf(l.lines, "%8d ms  ", now.Sub(l.start).Milliseconds())
	l.lines = append(fmt.Appendf(l.lines, format, args...), '\n')
}
