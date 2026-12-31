package ng

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/wimpysworld/Prontosaurus/internal/session"
)

const simStart = 0x1004000

// simRemote is a colour remote in memory. The form of its replies and its times
// come from recordings of the original firmware in an emulator. The data is ours.
type simRemote struct {
	t       *testing.T
	flash   []byte // From simStart.
	size    int    // Of the configuration. The remote is empty with 0.
	start   uint32 // In the reply to 00.
	build   string // The same.
	opened  int
	frames  [][]byte
	parts   []string
	restart time.Time // When it reports its start.
	dead    bool      // It answers nothing.

	reopen func()                   // At the second open.
	spoil  func()                   // Before the application starts.
	fault  func(number byte) string // "quiet", "refuse" or "damage" for a frame.
}

func (s *simRemote) open() (*Remote, error) {
	if s.opened++; s.opened == 2 && s.reopen != nil {
		s.reopen()
	}
	return &Remote{stream: s, family: Colour, log: &session.Log{}}, nil
}

func (s *simRemote) loaderMode() error { return nil }

func (s *simRemote) close() error { return nil }

func (s *simRemote) read(limit time.Duration) ([]byte, error) {
	if len(s.parts) == 0 && !s.restart.IsZero() && time.Until(s.restart) <= limit {
		time.Sleep(time.Until(s.restart))
		s.begin()
	}
	if len(s.parts) == 0 {
		time.Sleep(limit)
		return nil, nil
	}
	part := s.parts[0]
	s.parts = s.parts[1:]
	return []byte(part), nil
}

// begin starts the application. It hangs on zeros after the data.
func (s *simRemote) begin() {
	s.restart = time.Time{}
	if s.dead {
		return
	}
	if s.spoil != nil {
		s.spoil()
	}
	if s.flash[0x37] != 0xfd {
		s.size = 0
		s.parts = []string{"Device Started - NOK\n\r"}
		return
	}
	s.size = int(binary.LittleEndian.Uint32(s.flash[0x2d:]))
	if next := (s.size + 1) &^ 1; bytes.Equal(s.flash[next:next+4], make([]byte, 4)) {
		s.dead = true
		return
	}
	s.parts = []string{"Device Started", " - OK\n\r"}
}

func (s *simRemote) write(p []byte) error {
	if s.dead {
		return nil
	}
	if !s.restart.IsZero() && p[0] != 0x68 {
		s.t.Errorf("the remote got %q during its restart", p)
	}
	if p[0] == 0x68 {
		s.frame(bytes.Clone(p))
		return nil
	}
	location := uint32(simStart)
	if s.size == 0 {
		location = 0x1000000 // An empty remote reports this one after its first start.
	}
	reply, known := map[string]string{
		"DUMMY\n\r\n": "NAK\n\r",
		"GBOV\r\n":    "ACK\n\rBoot V4.31 OEM 35243\n\r",
		"GPID\r\n":    "ACK\n\rRU980\n\r",
		"GBLV\r\n":    "ACK\n\r5 \n\r",
		"GAPV\r\n":    "ACK\n\rApp. 3.8.17\n\r",
		"GVCF\r\n":    fmt.Sprintf("ACK\n\rCF_Location %d\n\rCurrent_CF_Size %d\n\rCF_MaximumSize 29491144\n\r", location, s.size),
		"PARK UP\r\n": "ACK\n\r",
		"PARK DN\r\n": "ACK\n\r",
	}[string(p)]
	if !known {
		s.t.Errorf("the remote got the command %q", p)
	}
	s.parts = []string{reply}
	return nil
}

func (s *simRemote) frame(p []byte) {
	s.frames = append(s.frames, p)
	number, request := p[8], p[9:len(p)-2]
	if !s.restart.IsZero() && s.frames[len(s.frames)-2][8] == 0x13 {
		s.t.Errorf("the remote got the frame %02X after 13", number)
	}
	fault := ""
	if s.fault != nil {
		fault = s.fault(number)
	}
	if number != 0x08 {
		s.restart = time.Now().Add(4700 * time.Millisecond)
	}
	if number == 0x00 {
		s.restart = time.Time{}
	}
	at := 0
	if len(request) >= 4 {
		at = int(binary.LittleEndian.Uint32(request)) - simStart
	}
	switch fault {
	case "quiet":
		return
	case "refuse":
		s.parts = []string{simFrame(number, "\x02")}
		return
	case "damage":
		request[len(request)-1] ^= 0x01
	}
	switch number {
	case 0x00:
		hello := []byte("\x00\xaf\x01\x00\x00\x06M32C83\x1a" + s.build)
		hello = binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(hello, s.start), 0x1d00000)
		s.parts = []string{simFrame(0, string(hello))}
	case 0x0e: // It erases complete units of 128 KB.
		end := at + int(binary.LittleEndian.Uint32(request[4:]))
		for i := at &^ 0x1ffff; i < (end+0x1ffff)&^0x1ffff; i++ {
			s.flash[i] = 0xff
		}
		s.parts = []string{"\x90", simFrame(4, "")}
	case 0x02:
		copy(s.flash[at:], request[4:])
		s.parts = []string{"\x90"}
	case 0x05:
		if len(request) == 0 {
			s.parts = []string{"\x90", simFrame(5, "\x00\xff\xff\x00\x00")}
			return
		}
		crc := uint16(0xffff)
		for _, b := range s.flash[:at+int(binary.LittleEndian.Uint32(request[4:]))] {
			crc = crc16(crc, b)
		}
		s.parts = []string{"\x90" + simFrame(5, string(binary.LittleEndian.AppendUint16([]byte{0}, crc))+"\x00\x00")}
	case 0x13:
		s.flash[0x37] &= 0xfd
		s.parts = []string{"\x90"}
	case 0x08:
		count := int(binary.LittleEndian.Uint16(request[4:]))
		s.parts = []string{simFrame(8, "\x00"+string(request)+string(s.flash[at:at+count]))}
	default:
		s.t.Errorf("the remote got the frame %02X", number)
	}
}

// simFrame packs a reply. The firmware does not add the data to the sum.
func simFrame(number byte, data string) string {
	high, low, total := byte(len(data)>>8), byte(len(data)), 0x80+number //nolint:gosec // The two halves of a small number.
	if len(data) == 1 {
		total += data[0]
	}
	return string([]byte{0x68, high, high, low, low, 0x68, 0x80, 0, number}) + data + string([]byte{total, 0x16})
}

// colourFile returns a configuration with a correct header, as Backup saves it.
func colourFile(size int, seed byte) []byte {
	data := make([]byte, size)
	for i := range data {
		data[i] = byte(i^i>>8) ^ seed //nolint:gosec // Only a pattern.
	}
	copy(data, "SEGHEAD\xf1CF1\xff\xff\xff\xff\xb6")
	data[0x2c], data[0x37] = 56, 0xfd
	binary.LittleEndian.PutUint32(data[0x2d:], uint32(size)) //nolint:gosec // A small number.
	total := uint16(0)
	for _, b := range data[:0x35] {
		total += uint16(b)
	}
	binary.LittleEndian.PutUint16(data[0x35:], total)
	copy(data[0x38:], "PCCF\x00\x00\x00\x00\x00\x03")
	binary.LittleEndian.PutUint32(data[0x72:], uint32(size-56)) //nolint:gosec // See above.
	binary.LittleEndian.PutUint32(data[0x8c:], uint32(size-56)) //nolint:gosec // See above.
	return data
}

// newSim returns a remote with a configuration of this size, or an empty one. Old
// zeros follow it, as an older and larger configuration can leave them.
func newSim(t *testing.T, size int) *simRemote {
	s := &simRemote{t: t, flash: make([]byte, 0x100000), size: size, start: simStart, build: "RU980 Mar  6 2007 17:35:25"}
	if size > 0 {
		unit := (size + 0x1ffff) &^ 0x1ffff
		copy(s.flash, bytes.Repeat([]byte{0xff}, unit))
		copy(s.flash, colourFile(size, 0x5a))
	}
	return s
}

func (s *simRemote) count(number byte) int {
	n := 0
	for _, frame := range s.frames {
		if frame[8] == number {
			n++
		}
	}
	return n
}

func (s *simRemote) restore(t *testing.T, data []byte, path string) (err error) {
	synctest.Test(t, func(t *testing.T) {
		_, err = Restore(t.Context(), s.open, data, &session.Log{}, func(Stage, int, int) {},
			func(Target) (string, bool) { return path, path != "" })
	})
	return err
}

// An erase after a check that failed destroys a configuration for nothing.
func TestRestoreRefusesBeforeErase(t *testing.T) {
	good := colourFile(9000, 0)
	damaged := bytes.Clone(good)
	damaged[0x20] ^= 1
	for name, test := range map[string]struct {
		data   []byte
		change func(s *simRemote)
		path   string // Of the backup. It is empty when the person says no.
		want   error  // It is nil for an error without a name.
	}{
		"other family":     {data: []byte("PCCF\x00\x00\x00\x00\x00\x02" + strings.Repeat("a", 9000)), path: "old.bin", want: ErrFamily},
		"damaged header":   {data: damaged, path: "old.bin", want: ErrData},
		"cut file":         {data: good[:8000], path: "old.bin", want: ErrData},
		"too large":        {data: colourFile(16_000_001, 0), path: "old.bin", want: ErrTooLarge},
		"person says no":   {data: good, want: ErrDeclined},
		"no backup":        {data: good, path: "missing/old.bin", want: ErrSave},
		"unknown data":     {data: good, path: "old.bin", change: func(s *simRemote) { s.flash[0] = 'X' }},
		"changed remote":   {data: good, path: "old.bin", want: ErrChanged, change: func(s *simRemote) { s.reopen = func() { s.size += 2 } }},
		"boot loader":      {data: good, path: "old.bin", change: func(s *simRemote) { s.start = 0 }},
		"empty, in loader": {data: good, path: "old.bin", change: func(s *simRemote) { s.start, s.size = 0, 0 }},
		"another build":    {data: good, path: "old.bin", change: func(s *simRemote) { s.build = "RU990 Mar  6 2007 17:35:25" }},
		"another address":  {data: good, path: "old.bin", change: func(s *simRemote) { s.start = 0x1000000 }},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSim(t, 12000)
			if test.change != nil {
				test.change(s)
			}
			path := test.path
			if path != "" {
				path = filepath.Join(t.TempDir(), path)
			}
			err := s.restore(t, test.data, path)
			if err == nil || test.want != nil && !errors.Is(err, test.want) || errors.As(err, new(*UncertainError)) {
				t.Errorf("the error is %v, not %v", err, test.want)
			}
			if s.count(0x0e)+s.count(0x02) > 0 {
				t.Errorf("the remote got %d frames that erase and %d that write", s.count(0x0e), s.count(0x02))
			}
		})
	}
	t.Run("rescue in loader", func(t *testing.T) {
		s := newSim(t, 12000)
		s.start = 0
		synctest.Test(t, func(t *testing.T) {
			r, _ := s.open()
			if err := r.Rescue(t.Context()); err == nil || s.count(0x0e) > 0 {
				t.Errorf("the remote got %d frames that erase, and the error is %v", s.count(0x0e), err)
			}
		})
	})
}

// A wrong frame, address or size can erase the infrared database or hang the
// remote. The remote itself checks none of them.
func TestRestoreSendsOnlyKnownFrames(t *testing.T) {
	for name, test := range map[string]struct{ old, size int }{
		"over a larger one":          {0x90001, 0x1fffe},
		"end of a unit, empty":       {0, 0x1fffe},
		"end of a unit, smaller one": {12000, 0x20000},
		"last frame fills a packet":  {12000, 4049},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSim(t, test.old)
			data := colourFile(test.size, 0)
			if err := s.restore(t, data, filepath.Join(t.TempDir(), "old.bin")); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(s.flash[:len(data)], data) {
				t.Error("the remote does not hold the data")
			}
			erased, written := simStart, simStart
			for _, frame := range s.frames {
				number, request := frame[8], frame[9:len(frame)-2]
				if len(frame)%64 == 0 {
					t.Errorf("the frame %02X has %d bytes", number, len(frame))
				}
				address, size := 0, 0
				if len(request) >= 8 {
					address, size = int(binary.LittleEndian.Uint32(request)), int(binary.LittleEndian.Uint32(request[4:]))
				}
				switch number {
				case 0x0e:
					if address != erased || size < 1 || size > 0x80000 || written > simStart {
						t.Errorf("an erase of %#x bytes at %#x comes after %#x", size, address, erased)
					}
					erased += size
				case 0x02:
					address = int(binary.LittleEndian.Uint32(request))
					if address != written || len(request) > 4004 {
						t.Errorf("a write of %d bytes at %#x comes after %#x", len(request)-4, address, written)
					}
					if address == simStart && request[4+0x37] != 0xff {
						t.Error("the data already has the mark of a valid configuration")
					}
					written += len(request) - 4
				case 0x05:
					if len(request) > 0 && (address < simStart || size < 1 || size > 0xfffc || address+size > simStart+len(data)) {
						t.Errorf("a check of %#x bytes is at %#x", size, address)
					}
				case 0x13:
					if string(request) != "CF\x00" {
						t.Errorf("the frame 13 has % x", request)
					}
				}
			}
			if want := simStart + max(test.old, len(data)+4); erased != want {
				t.Errorf("the erase ends at %#x, not at %#x", erased, want)
			}
		})
	}
}

// After the first erase, each failure must say so, and must send no frame again.
func TestRestoreFailsAfterErase(t *testing.T) {
	data := colourFile(9000, 0)
	// nth gives a fault to one frame of this number.
	nth := func(want byte, n int, fault string) func(*simRemote) {
		return func(s *simRemote) {
			s.fault = func(number byte) string {
				if number == want && s.count(want) == n {
					return fault
				}
				return ""
			}
		}
	}
	for name, test := range map[string]struct {
		change func(s *simRemote)
		silent bool
	}{
		"erase refused":   {change: nth(0x0e, 1, "refuse")},
		"erase quiet":     {change: nth(0x0e, 1, "quiet")},
		"write refused":   {change: nth(0x02, 2, "refuse")},
		"write quiet":     {change: nth(0x02, 2, "quiet")},
		"damaged data":    {change: nth(0x02, 2, "damage")},
		"finish refused":  {change: nth(0x13, 1, "refuse")},
		"nothing more":    {silent: true, change: func(s *simRemote) { s.fault = func(number byte) string { s.dead = number == 0x02; return "" } }},
		"start fails":     {change: func(s *simRemote) { s.spoil = func() { s.flash[0x37] = 0xff } }},
		"read is another": {change: func(s *simRemote) { s.spoil = func() { s.flash[5000] ^= 1 } }},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSim(t, 12000)
			test.change(s)
			err := s.restore(t, data, filepath.Join(t.TempDir(), "old.bin"))
			var uncertain *UncertainError
			if !errors.As(err, &uncertain) || uncertain.Silent != test.silent {
				t.Errorf("the error is %#v", err)
			}
			var writes []string
			for _, frame := range s.frames {
				if frame[8] == 0x02 || frame[8] == 0x0e || frame[8] == 0x13 {
					writes = append(writes, string(frame))
				}
			}
			slices.Sort(writes)
			if n := len(writes); n != len(slices.Compact(writes)) {
				t.Errorf("one of %d frames went out again", n)
			}
		})
	}
}
