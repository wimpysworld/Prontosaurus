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
	dirty       bool   // The configuration changed after its last upload.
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
	onCommand   func(command string)

	// Faults of a download, which is a write of the remote.
	damagedState bool   // Only the capability commands and a download work.
	requestNoise string // Comes before the C.
	refuse       int    // Sends one NAK for this block.
	mute         int    // Sends no ACK for this block.
	unplugAt     int    // The port is lost after this block.
	silentEnd    bool   // No answer to an EOT.
	noText       bool   // The restart does not name the new configuration.

	// What the test can check.
	breaks, uploads int
	downloads       int
	idle            bool // The remote is not in an upload.

	ready    bool
	answered time.Time // When the last answer to a wake signal ends.
	line     []byte
	blocks   [][]byte
	incoming *incoming // Nil when there is no download.
	current  int       // The index of the block that waits for its ACK.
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
		case s.incoming != nil:
			s.receive(b)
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
	if s.onCommand != nil {
		s.onCommand(command)
	}
	if s.damagedState && (command == "q ccf" || command == "ul ccf") {
		return
	}
	size, dirty := s.size, 0
	if s.dirty {
		dirty = 1
	}
	if size == 0 {
		size = len(s.file)
	}
	var reply string
	delay := 21 * time.Millisecond // Lines 90 and 104.
	switch command {
	case "q ccf": // Lines 73 to 78.
		reply = fmt.Sprintf("%d %d 20001206 231247\r\n", dirty, size)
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
	case "dl ccf": // Lines 135 and 136, and line 306 for the delay.
		s.downloads++
		s.incoming = &incoming{next: 1}
		s.emit(28*time.Millisecond, []byte(s.requestNoise+"C")...)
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
		s.idle, s.dirty = true, false // Lines 81 and 82.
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

// incoming is a download in progress.
type incoming struct {
	packet, data []byte
	next         byte
	blocks, ends int
}

// receive is the side of the remote in lines 475 to 504. The delays come from
// lines 307 to 309.
func (s *sim) receive(b byte) {
	in := s.incoming
	if len(in.packet) == 0 {
		switch b {
		case can:
			s.incoming = nil
			return
		case eot:
			if in.ends++; s.silentEnd {
				return
			}
			if in.ends == 1 {
				s.emit(15*time.Millisecond, nak)
				return
			}
			s.emit(2*time.Millisecond, ack)
			s.incoming = nil
			s.restart(in.data)
			return
		}
	}
	in.packet = append(in.packet, b)
	size := 128
	if in.packet[0] == stx {
		size = 1024
	}
	if len(in.packet) < 3+size+2 {
		return
	}
	packet, block := in.packet, in.packet[3:3+size]
	in.packet = nil
	if packet[1] != in.next || packet[2] != ^in.next || ccf.CRC16(block) != binary.BigEndian.Uint16(packet[3+size:]) || in.blocks+1 == s.refuse {
		s.refuse = 0
		s.emit(15*time.Millisecond, nak)
		return
	}
	in.data = append(in.data, block...)
	in.next++
	in.blocks++
	if in.blocks != s.mute {
		s.emit(27*time.Millisecond, ack)
	}
	s.lost = in.blocks == s.unplugAt
}

// restart is a short form of the text in lines 357 to 450, with the delays of
// lines 455 to 469. Its end is in lines 147 to 157, and only a download has the
// line "freshly loaded CCF".
func (s *sim) restart(data []byte) {
	s.file = data[:binary.BigEndian.Uint32(data[40:])+2]
	loaded := "freshly loaded CCF\n\rupdating aliases... done\n\r"
	if s.noText {
		loaded = ""
	}
	s.emit(105*time.Millisecond, []byte("\n\r\n\rBooting...")...)
	s.emit(2006*time.Millisecond, []byte("\n\rBOOT,400000[00],V1.3.2 AMD          ,10/13/1999,08:34:25,CRC OK\n\r20\n\r")...)
	s.emit(508*time.Millisecond, []byte("PSOS,404000[02],V1.0                ,03/17/2000,12:53:50,CRC OK\n\r30\n\r")...)
	s.emit(4416*time.Millisecond, []byte("_APP,440000[11],App V4.85           ,03/17/2000,12:55:00,CRC OK\n\r40\n\r")...)
	s.emit(170*time.Millisecond, []byte("_CCF,RU890 V1.0 [01/12/2001 12:10]\n\r"+loaded)...)
	s.emit(3312*time.Millisecond, '!')
}
