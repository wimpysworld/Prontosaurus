package classic

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sync"
	"time"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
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

// add writes one line with the time since the first line.
func (l *Log) add(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if l.start.IsZero() {
		l.start = now
	}
	l.lines = fmt.Appendf(l.lines, "%8d ms  ", now.Sub(l.start).Milliseconds())
	l.lines = append(fmt.Appendf(l.lines, format, args...), '\n')
}

// quote returns the start of a reply. For bytes that are not a line of text it
// returns only their number, because they can come from a configuration.
func quote(reply []byte) string {
	const limit = 64
	for _, b := range reply {
		if (b < ' ' && b != '\r') || b > '~' {
			return fmt.Sprintf("(%d bytes that are not text)", len(reply))
		}
	}
	if len(reply) > limit {
		return fmt.Sprintf("%q and %d more bytes", reply[:limit], len(reply)-limit)
	}
	return fmt.Sprintf("%q", reply)
}

// saveFault describes an error of WriteChecked without the path, because a path
// can hold the name of the person.
func saveFault(err error) string {
	var path *fs.PathError
	var link *os.LinkError
	switch {
	case errors.As(err, &path):
		return fmt.Sprintf("%s: %v", path.Op, path.Err)
	case errors.As(err, &link):
		return fmt.Sprintf("%s: %v", link.Op, link.Err)
	}
	for _, known := range []error{ccf.ErrCopy, ccf.ErrReadOnly, ccf.ErrNotRegular} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	return fmt.Sprintf("an error of the type %T", err)
}

// copyFault describes an error of a configuration without the name of a record,
// because that name is content.
func copyFault(err error) string {
	var format *ccf.FormatError
	if errors.As(err, &format) {
		return fmt.Sprintf("offset %d, %s is %d: %s", format.Offset, format.Field, format.Value, format.Reason)
	}
	var invalid *ccf.ValidationError
	if errors.As(err, &invalid) {
		return fmt.Sprintf("it has %d faults", len(invalid.Faults))
	}
	return err.Error()
}
