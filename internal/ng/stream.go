package ng

import (
	"fmt"
	"time"
)

// stream carries bytes to and from a remote. Only Remote.send and
// Remote.sendFrame write to it.
type stream interface {
	// write sends all bytes of p, or fails.
	write(p []byte) error
	// read returns the next bytes, in parts of any size. When nothing comes
	// before the limit, it returns no bytes and no error, and not earlier.
	read(limit time.Duration) ([]byte, error)
	// loaderMode sets the connection of a grey remote for the frames of a read. A
	// colour remote has no such setting.
	loaderMode() error
	close() error
}

const (
	reportSize = 32 // Of an input or an output report of a grey remote.
	reportData = 30 // The most data in a report.
)

// textMode is the feature report of a grey remote for text: 19200 baud as a
// little-endian number, then 8 data bits without parity.
var textMode = [5]byte{0x00, 0x4b, 0x00, 0x00, 0x03}

// loaderModes are the feature reports for the frames of a read, in their order:
// 57600 baud with 8 data bits, first without parity and then with odd parity.
var loaderModes = [2][5]byte{{0x00, 0xe1, 0x00, 0x00, 0x03}, {0x00, 0xe1, 0x00, 0x00, 0x33}}

// packReport returns an output report with at most reportData bytes. The first
// byte is the number 0, which tells Linux that the reports have no number. The
// report is after it: a zero, the count, the data and the padding.
func packReport(data []byte) [1 + reportSize]byte {
	var report [1 + reportSize]byte
	report[2] = byte(copy(report[3:], data)) //nolint:gosec // At most reportData.
	return report
}

// unpackReport returns the data of an input report. The bytes after the count
// can hold old data.
func unpackReport(report []byte) ([]byte, error) {
	if len(report) != reportSize {
		return nil, fmt.Errorf("ng: a report has %d bytes, not %d", len(report), reportSize)
	}
	count := int(report[1])
	if count > reportData {
		return nil, fmt.Errorf("ng: a report claims %d bytes of data, and the limit is %d", count, reportData)
	}
	return report[2 : 2+count], nil
}
