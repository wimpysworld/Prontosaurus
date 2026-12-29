package classic

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"syscall"
	"time"

	"go.bug.st/serial"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// sim is a simulated remote on a serial port in memory. Its replies, their
// order and their delays come from the captures in M. Majoor's specification.
// The line numbers in its methods are those of the text form of pronto.pdf.
// Where the specification says nothing, the comment says so.
//
// A sim has no goroutine. It works out each output when it gets an input, and
// Read waits for the time of that output. A test runs it in a synctest bubble.
type sim struct {
	serial.Port // Nil, so that an unexpected call fails the test.

	file []byte
	code string // The capability code as text, such as 0x20001.

	// Faults.
	size        int    // The size to report, when it is not that of the file.
	silent      bool   // No answer to any wake signal, only the noise.
	noAnswer    bool   // No answer to a break.
	noBreak     bool   // The port cannot send a break.
	noise       string // Comes before each answer to a wake signal.
	replyNoise  string // Comes before each reply.
	late        string // Comes once, before the first reply after a damaged block.
	blockNoise  string // Comes before block 1.
	cut         int    // The number of bytes to remove from the end of a reply.
	damaged     int    // The number of uploads with a damaged block 3.
	repeat      bool   // Sends block 3 twice.
	loseACK     bool   // Misses the ACK of block 3, and sends it again.
	repeatLast  bool   // Takes the first NAK for one of the last block.
	noSecondEOT bool   // Says nothing after the NAK.
	extra       int    // The number of bytes to send after the file.
	unplug      int    // The port is lost instead of this block.

	// What the test can check.
	breaks, uploads int
	idle            bool // The remote is not in an upload.

	ready    bool
	answered time.Time // When the last answer to a wake signal ends.
	line     []byte
	blocks   [][]byte
	current  int // The index of the block that waits for its ACK.
	lost     bool
	timeout  time.Duration
	free     time.Time // When the line has sent the queue.
	queue    []output
}

type output struct {
	at   time.Time
	data []byte
}

func newSim(file []byte, code uint32) *sim {
	return &sim{file: file, code: fmt.Sprintf("0x%x", code), idle: true, timeout: pollTime}
}

// emit sends data after a delay, at the speed of the line.
func (s *sim) emit(delay time.Duration, data ...byte) {
	if s.free.Before(time.Now()) {
		s.free = time.Now()
	}
	s.free = s.free.Add(delay + time.Duration(len(data))*10*time.Second/115200)
	s.queue = append(s.queue, output{s.free, data})
}

func (s *sim) Read(p []byte) (int, error) {
	wait := s.timeout
	if len(s.queue) > 0 {
		wait = min(wait, time.Until(s.queue[0].at))
	}
	time.Sleep(wait)
	if s.lost {
		return 0, syscall.EIO
	}
	if len(s.queue) == 0 || time.Now().Before(s.queue[0].at) {
		return 0, nil
	}
	n := copy(p, s.queue[0].data)
	if s.queue[0].data = s.queue[0].data[n:]; len(s.queue[0].data) == 0 {
		s.queue = s.queue[1:]
	}
	return n, nil
}

func (s *sim) ResetInputBuffer() error {
	if s.lost {
		return syscall.EIO
	}
	for len(s.queue) > 0 && !time.Now().Before(s.queue[0].at) {
		s.queue = s.queue[1:]
	}
	return nil
}

// Break is the 00 in lines 57 to 64, and the answer takes 515 ms.
func (s *sim) Break(d time.Duration) error {
	s.breaks++
	if s.noBreak {
		return syscall.ENOTTY
	}
	time.Sleep(d)
	if !s.noAnswer {
		s.wake()
	}
	return nil
}

func (s *sim) wake() {
	if s.silent {
		s.emit(515*time.Millisecond, []byte(s.noise)...)
		return
	}
	s.ready = true
	s.line = nil
	s.emit(515*time.Millisecond, []byte(s.noise+"!")...)
	s.answered = s.free
}

func (s *sim) Write(p []byte) (int, error) {
	if s.lost {
		return 0, syscall.EIO
	}
	for _, b := range p {
		switch {
		case !s.idle:
			s.transfer(b)
		case b == can: // Tonto sends five of them before each command, for one answer.
			if !time.Now().Before(s.answered) {
				s.wake()
			}
		case !s.ready: // Each command needs its own wake signal.
		case b == '\r':
			s.command(string(s.line))
			s.line = nil
		default:
			s.line = append(s.line, b)
		}
	}
	return len(p), nil
}

func (s *sim) command(command string) {
	s.ready = false
	size := s.size
	if size == 0 {
		size = len(s.file)
	}
	var reply string
	delay := 21 * time.Millisecond // Lines 90 and 104.
	switch command {
	case "q ccf": // Lines 73 to 78.
		reply = fmt.Sprintf("0 %d 20001206 231247\r\n", size)
	case "cap ccf": // Lines 94 to 97.
		reply = fmt.Sprintf("cap:%s %s\r\n", s.code, s.code)
	case "possible ccf": // Lines 108 to 111, and line 118 for the delay.
		reply = fmt.Sprintf("capable:%s\r\n", s.code)
		delay = 31 * time.Millisecond
	case "ul ccf": // Lines 166 to 171. The first block comes after the C.
		s.uploads++
		s.idle = false
		s.current = -1
		s.split()
		return
	default: // The specification does not show a reply to an unknown command.
		return
	}
	if s.uploads > 0 && s.late != "" {
		reply, s.late = s.late+reply, ""
	}
	s.emit(delay, []byte(s.replyNoise+reply[:len(reply)-s.cut])...)
}

// split makes the blocks. Line 167 shows blocks of 1024 bytes. No source shows
// the end of a long upload, so the use of 128 bytes there comes from Tonto. The
// value of the padding is unknown, so this one is not zero.
func (s *sim) split() {
	s.blocks = nil
	data := append(bytes.Clone(s.file), make([]byte, s.extra)...)
	for number := byte(1); len(data) > 0; number++ {
		kind, size := byte(stx), 1024
		if len(data) < size {
			kind, size = soh, 128
		}
		block := bytes.Repeat([]byte{0x1a}, size)
		data = data[copy(block, data):]
		packet := append([]byte{kind, number, ^number}, block...)
		s.blocks = append(s.blocks, binary.BigEndian.AppendUint16(packet, ccf.CRC16(block)))
	}
}

// transfer is the end of the exchange in lines 202 to 220 and 473 to 504.
func (s *sim) transfer(b byte) {
	last := len(s.blocks) - 1
	switch {
	case b == can: // Lines 506 to 511.
		s.idle, s.queue = true, nil
	case b == start && s.current < 0:
		s.emit(0, []byte(s.blockNoise)...)
		s.send(0)
	case b == ack && s.current == 2 && s.loseACK:
		s.loseACK = false
		s.emit(time.Second, s.blocks[2]...)
	case b == ack && s.current == 3 && s.repeat: // The ACK of the second copy.
		s.repeat = false
	case b == ack && s.current > last: // Lines 219, 220 and 504.
		s.idle = true
	case b == ack:
		s.send(s.current + 1)
	case b == nak && s.current > last && s.repeatLast:
		s.repeatLast = false
		s.current = last
		s.emit(2*time.Millisecond, s.blocks[last]...)
	case b == nak && s.current > last && !s.noSecondEOT: // Lines 499 to 503.
		s.emit(2*time.Millisecond, eot)
	}
	// Line 260: the remote ignores a NAK for a block.
}

func (s *sim) send(index int) {
	s.current = index
	switch {
	case s.unplug > 0 && index+1 == s.unplug:
		s.lost = true
	case index == len(s.blocks): // Lines 219 and 498.
		s.emit(2*time.Millisecond, eot)
	case index == 2 && s.damaged > 0:
		s.damaged--
		packet := bytes.Clone(s.blocks[index])
		packet[50] ^= 0x10
		s.emit(2*time.Millisecond, packet...)
	default:
		s.emit(2*time.Millisecond, s.blocks[index]...)
		if index == 2 && s.repeat {
			s.emit(2*time.Millisecond, s.blocks[index]...)
		}
	}
}
