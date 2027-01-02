package ng

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/adler32"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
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
	loader  byte   // The same, the low byte of the version.
	model   string
	app     string
	boot    string
	opened  int
	frames  [][]byte
	parts   []string
	restart time.Time // When it reports its start.
	readAt  time.Time // The last frame 08.
	dead    bool      // It answers nothing.
	deaf    bool      // It does not answer PARK UP.
	holds   bool      // It keeps each packet back until the next one comes.
	held    []byte    // The packet that it keeps back.
	pulled  time.Time // When the cable goes out.

	reopen func()                   // At the second open.
	spoil  func()                   // Before the application starts.
	fault  func(number byte) string // "quiet", "refuse" or "damage" for a frame.
}

func (s *simRemote) open() (*Remote, error) {
	if s.opened++; s.opened == 2 && s.reopen != nil {
		s.reopen()
	}
	if !s.pulled.IsZero() && !time.Now().Before(s.pulled) { // The cable is in again, which starts both USB buffers again.
		s.pulled, s.holds, s.held = time.Time{}, false, nil
	}
	return &Remote{stream: s, family: Colour, log: &session.Log{}}, nil
}

func (s *simRemote) loaderMode() error { return nil }

func (s *simRemote) close() error { return nil }

func (s *simRemote) read(limit time.Duration) ([]byte, error) {
	if !s.pulled.IsZero() && !time.Now().Before(s.pulled) {
		return nil, ErrLost
	}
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
	if s.holds { // The older packet then replaces the newer one.
		if s.held == nil {
			s.held = bytes.Clone(p)
			return nil
		}
		p, s.held = s.held, nil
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
	if string(p) == "PARK DN\r\n" && time.Since(s.readAt) <= 2*time.Second {
		s.t.Error("the write starts in the read mode, and the remote restarts at the end of that mode")
	}
	reply, known := map[string]string{
		"DUMMY\n\r\n": "NAK\n\r",
		"GBOV\r\n":    "ACK\n\r" + s.boot + " OEM 35243\n\r",
		"GPID\r\n":    "ACK\n\r" + s.model + "\n\r",
		"GBLV\r\n":    "ACK\n\r5 \n\r",
		"GAPV\r\n":    "ACK\n\r" + s.app + "\n\r",
		"GVCF\r\n":    fmt.Sprintf("ACK\n\rCF_Location %d\n\rCurrent_CF_Size %d\n\rCF_MaximumSize 29491144\n\r", location, s.size),
		"PARK UP\r\n": "ACK\n\r",
		"PARK DN\r\n": "ACK\n\r",
	}[string(p)]
	if !known {
		s.t.Errorf("the remote got the command %q", p)
	}
	s.parts = []string{reply}
	if s.deaf && string(p) == "PARK UP\r\n" {
		s.parts = nil
	}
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
		hello := append([]byte{0, s.loader, 1, 0, 0}, "\x06M32C83"...)
		hello = append(append(hello, byte(len(s.build))), s.build...) //nolint:gosec // A short name.
		// The size is from the log of a real RU980.
		hello = binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(hello, s.start), 0x1c20000)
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
		s.readAt = time.Now()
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
	s := &simRemote{t: t, flash: make([]byte, 0x100000), size: size, start: simStart}
	s.is("RU980", "App. 3.8.17", "Boot V4.31", 0xaf, "RU980 Mar  6 2007 17:35:25")
	if size > 0 {
		unit := (size + 0x1ffff) &^ 0x1ffff
		copy(s.flash, bytes.Repeat([]byte{0xff}, unit))
		copy(s.flash, colourFile(size, 0x5a))
	}
	return s
}

// is makes the remote another one. The replies come from the original firmware.
func (s *simRemote) is(model, app, boot string, loader byte, build string) {
	s.model, s.app, s.boot, s.loader, s.build = model, app, boot, loader, build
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
		_, err = Restore(t.Context(), s.open, data, &session.Log{}, func(now Stage, _, _ int) {
			if now == Reconnecting && !s.deaf {
				s.pulled = time.Now().Add(10 * time.Second)
			}
		}, func(Target) (string, bool) { return path, path != "" })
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
		"RU980 in a TSU7000": {data: good, path: "old.bin", change: func(s *simRemote) {
			s.is("TSU7000", "App. 3.8.17", "Boot V4.31", 0xaf, "RU980 Mar  6 2007 17:35:25")
		}},
		"older boot loader": {data: good, path: "old.bin", change: func(s *simRemote) {
			s.is("TSU7000", "App. 3.8.17", "Boot V4.30", 0xae, "TSU7000 May 12 2006 13:35:49")
		}},
		"another address": {data: good, path: "old.bin", change: func(s *simRemote) { s.start = 0x1000000 }},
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

// A TSU7000 keeps its boot loader when it gets a newer application. A refusal of
// such a pair stops the owner, also when only Rescue can help.
func TestRestoreTakesEachTSU7000(t *testing.T) {
	for _, remote := range []struct {
		app, boot string
		loader    byte
		build     string
	}{
		{"App. 3.8.11", "Boot V4.30", 0xae, "TSU7000 Jul 28 2005 16:18:26"},
		{"App. 3.8.14", "Boot V4.30", 0xae, "TSU7000 Nov 14 2005 11:46:24"},
		{"App. 3.8.16", "Boot V4.30", 0xae, "TSU7000 Jul 28 2005 16:18:26"},
		{"App. 3.8.17", "Boot V4.31", 0xaf, "TSU7000 Mar  6 2007 17:24:33"},
	} {
		t.Run(remote.app, func(t *testing.T) {
			s := newSim(t, 12000)
			s.is("TSU7000", remote.app, remote.boot, remote.loader, remote.build)
			data := colourFile(9000, 0)
			if err := s.restore(t, data, filepath.Join(t.TempDir(), "old.bin")); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(s.flash[:len(data)], data) {
				t.Error("the remote does not hold the data")
			}
			s.restart = time.Time{}
			synctest.Test(t, func(t *testing.T) {
				r, _ := s.open()
				if err := r.Rescue(t.Context()); err != nil {
					t.Errorf("the rescue failed: %v", err)
				}
			})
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

// A good write that nobody can read back is not a failed one, because a new write
// erases a configuration that works. A read that gave other data stays a failure.
func TestRestoreCannotCompare(t *testing.T) {
	data := colourFile(9000, 0)
	for name, damaged := range map[string]bool{"good write": false, "first read is another": true} {
		t.Run(name, func(t *testing.T) {
			s := newSim(t, 12000)
			s.spoil = func() {
				s.deaf = !damaged
				if damaged {
					s.flash[5000] ^= 1
					s.fault = func(number byte) string { s.deaf = number == 0x08; return "" }
				}
			}
			err := s.restore(t, data, filepath.Join(t.TempDir(), "old.bin"))
			if got := errors.As(err, new(*UncertainError)); got != damaged {
				t.Errorf("the write failed: %t, with the error %v", got, err)
			}
			if got := errors.As(err, new(*UncomparedError)); got == damaged {
				t.Errorf("the write passed without a comparison: %t, with the error %v", got, err)
			}
		})
	}
}

// A remote that keeps commands back after its restart took the write, so the read
// must pass when the cable is in again. The form of the fault is from a log of a
// real RU980.
func TestRestoreComparesAfterNewConnection(t *testing.T) {
	s := newSim(t, 12000)
	s.spoil = func() { s.holds = true }
	if err := s.restore(t, colourFile(9000, 0), filepath.Join(t.TempDir(), "old.bin")); err != nil || s.holds {
		t.Errorf("the cable was not out: %t, and the error is %v", s.holds, err)
	}
}

// A PARK DN that the remote keeps back starts the write mode in the next session,
// and the commands of that session can hang the remote.
func TestRestoreKeepsParkFromHoldingRemote(t *testing.T) {
	s := newSim(t, 0) // Without a backup, PARK DN is the first command after the queries.
	s.holds = true
	err := s.restore(t, colourFile(9000, 0), filepath.Join(t.TempDir(), "old.bin"))
	if !errors.Is(err, ErrCable) || errors.As(err, new(*UncertainError)) || bytes.HasPrefix(s.held, []byte("PARK")) {
		t.Errorf("the remote holds %q, and the error is %v", s.held, err)
	}
}

// simGrey is a grey remote in memory. The form of its replies and its times come
// from recordings of the original firmware in an emulator. The data is ours.
type simGrey struct {
	t        *testing.T
	flash    []byte // From C00000, and more than the configuration can use.
	reported string // The size in GCFI, when it is not the real one.
	largest  int
	build    string // In the reply to 00.
	frames   [][]byte
	parts    []string

	asked   int // How often it got GCFI.
	changes int // The GCFI from which another configuration is there.

	loader, writes, summed, locked bool

	deaf  time.Time // Until then it hears nothing.
	last  time.Time // Of the last byte that it got.
	block []byte
	crc   uint16
	fault func(number byte) string // "quiet", "refuse", "damage" or "spoil" for a frame.
}

func (s *simGrey) open() (*Remote, error) {
	return &Remote{stream: s, family: Grey, log: &session.Log{}}, nil
}

func (s *simGrey) loaderMode() error { return nil }

func (s *simGrey) close() error { return nil }

func (s *simGrey) read(limit time.Duration) ([]byte, error) {
	if len(s.parts) == 0 {
		time.Sleep(limit)
		return nil, nil
	}
	part := s.parts[0]
	s.parts = s.parts[1:]
	return []byte(part), nil
}

// size follows the chain of the configuration, as the firmware does.
func (s *simGrey) size() int {
	if string(s.flash[:4]) != "PCCF" {
		return 0
	}
	at := int(binary.LittleEndian.Uint32(s.flash[0x3a:]))
	for next := s.flash[at:]; string(next[:4]) != "\xff\xff\xff\xff"; next = s.flash[at:] {
		at += int(binary.LittleEndian.Uint32(next))
	}
	return at
}

func (s *simGrey) erase(sectors int) {
	copy(s.flash, bytes.Repeat([]byte{0xff}, sectors<<16))
}

func (s *simGrey) write(p []byte) error {
	if s.loader && time.Now().After(s.deaf) && time.Since(s.last) > 430*time.Millisecond && time.Since(s.deaf) > 600*time.Millisecond {
		// It gave up, and starts again.
		if s.writes {
			s.erase(1)
		}
		s.loader, s.writes, s.locked = false, false, false
		if time.Since(s.last) < 3*time.Second {
			s.t.Errorf("the remote got a byte %v after the last one", time.Since(s.last))
		}
	}
	s.last = time.Now()
	if p[0] == 0x68 {
		s.frames = append(s.frames, bytes.Clone(p))
		if s.locked {
			s.t.Errorf("the remote got the frame %02X after an error", p[8])
		} else if s.loader && time.Now().After(s.deaf) {
			s.frame(bytes.Clone(p))
		}
		return nil
	}
	if s.loader {
		s.t.Errorf("the remote got %q in its loader", p)
	}
	if string(p) == "GCFI\r\n" {
		s.asked++
	}
	if s.changes > 0 && s.asked == s.changes {
		s.reported = "12002"
	}
	size := strconv.Itoa(s.size())
	if s.reported != "" {
		size = s.reported
	}
	reply, known := map[string]string{
		"DUMMY\n\r\n": "NAK\n\r",
		"GPID\r\n":    "ACK\n\rRU960\n\r",
		"GBLV\r\n":    "ACK\n\r4 \n\r",
		"GAPV\r\n":    "ACK\n\rApp. 3.9.8\n\r",
		"GCFI\r\n": "ACK\n\rCF_Version v02.00\n\rCF_Product_ID 0\n\rCF_OEM_ID 0\n\rCF_VersionString \"\"\n\rCF_Size 0\n\rCF_CreationDate 00/00/00\n\r" +
			"CF_CreationTime 00:00:00\n\rCF_MaximumSize " + strconv.Itoa(s.largest) + "\n\rCF_Location 12582912\n\rCurrent_CF_Size " + size + "\n\r",
		"ULCF\r\n": "ACK\n\r",
		"DLCF\r\n": "ACK\n\r",
	}[string(p)]
	if !known {
		s.t.Errorf("the remote got the command %q", p)
	}
	s.parts = []string{reply}
	switch string(p) {
	case "ULCF\r\n":
		s.loader = true
	case "DLCF\r\n":
		s.frames = append(s.frames, []byte("DLCF"))
		s.loader, s.writes, s.summed, s.block = true, true, false, nil
		sectors := (s.size() + 0xffff) >> 16
		if sectors == 0 {
			sectors = 33
		}
		s.erase(sectors)
		s.deaf = time.Now().Add(time.Duration(sectors) * 700 * time.Millisecond)
	}
	return nil
}

func (s *simGrey) frame(p []byte) {
	number, request := p[8], p[9:len(p)-2]
	fault := ""
	if s.fault != nil {
		fault = s.fault(number)
	}
	switch fault {
	case "quiet":
		s.locked = true
		return
	case "refuse":
		s.locked = true
		s.parts = []string{simGreyFrame(number, "\x02")}
		return
	case "damage":
		request[len(request)-1] ^= 0x01
	case "spoil":
		s.parts = []string{"\x90\x00"}
		return
	}
	word := func(at int) int { return int(binary.LittleEndian.Uint32(request[at:])) }
	if !s.writes && (number == 0x02 || number == 0x03 || number == 0x05 || number == 0x09 || number == 0x0a) {
		s.t.Errorf("the remote got the frame %02X without DLCF", number)
	}
	switch number {
	case 0x00:
		s.parts = []string{simGreyFrame(0, "\x00\xaf\x01\x00\x00\x06M16C80\x1a"+s.build+"\x00\x00\xc0\x00\xf0\x7f\x3f\x00")}
	case 0x09:
		s.parts = []string{simGreyFrame(9, "\xf0\xff\x00\x00BILZ")}
	case 0x02:
		s.block = append(s.block, request[4:]...)
		s.parts = []string{"\x90"}
	case 0x0a:
		s.program()
	case 0x05:
		if len(request) == 0 {
			s.crc = 0xffff
		} else {
			at := word(0) - greyStart
			for _, b := range s.flash[at : at+word(4)] {
				s.crc = crcGrey(s.crc, b)
			}
			s.summed = true
		}
		s.parts = []string{"\x90" + simGreyFrame(5, string(binary.LittleEndian.AppendUint16([]byte{0}, s.crc))+"\x00\x00"), "\x90"}
	case 0x03:
		s.writes = false
		s.parts = []string{"\x90"}
	case 0x0b:
		s.parts = []string{simGreyFrame(0x0b, "\xf0\xff\x00\x00ELR_")}
	case 0x0c:
		at := word(0) - greyStart
		packed := simPack(s.flash[at : at+word(4)])
		s.block = append(binary.LittleEndian.AppendUint32([]byte("????"), uint32(len(packed))), packed...) //nolint:gosec // At most one block.
		s.parts = []string{simGreyFrame(0x0c, "\x64\x00\x00\x00")}
	case 0x0d:
		at := word(0)
		s.parts = []string{simGreyFrame(0x0d, string(s.block[at:min(at+int(binary.LittleEndian.Uint16(request[4:])), len(s.block))]))}
	default:
		s.t.Errorf("the remote got the frame %02X", number)
	}
}

// program unpacks the block into the flash. The remote itself checks no address.
func (s *simGrey) program() {
	stream := s.block
	s.block = nil
	refuse := func(reason string) {
		s.t.Log(reason)
		s.locked = true
		s.parts = []string{simGreyFrame(0x0a, "\x02")}
	}
	at := int(binary.LittleEndian.Uint32(stream)) - greyStart
	if stream[8] != 0x68 || stream[9] != 0x81 {
		s.t.Errorf("the packed data starts with % x", stream[8:10])
	}
	content, err := io.ReadAll(flate.NewReader(bytes.NewReader(stream[10 : len(stream)-4])))
	if err != nil || adler32.Checksum(content) != binary.BigEndian.Uint32(stream[len(stream)-4:]) {
		refuse("the packed data is damaged")
		return
	}
	if at < 0 || at+len(content) > 0x210000 || len(content) > 0x4000 { // A copy from more than 16 KB before fails.
		s.t.Fatalf("a block of %#x bytes is at %#x", len(content), at)
	}
	if at == 0 && content[0] != 0xff && !s.summed {
		s.t.Error("the start of the configuration came before the check of the rest")
	}
	for i, b := range content {
		if s.flash[at+i] != 0xff && b != 0xff {
			refuse("the flash is not blank")
			return
		}
		s.flash[at+i] &= b
	}
	s.parts = []string{"\x90"}
}

// simGreyFrame packs a reply. The firmware adds all of it to the sum.
func simGreyFrame(number byte, data string) string {
	total := 0x80 + number
	for i := range len(data) {
		total += data[i]
	}
	high, low := byte(len(data)>>8), byte(len(data)) //nolint:gosec // The two halves of a small number.
	return string([]byte{0x68, high, high, low, low, 0x68, 0x80, 0, number}) + data + string([]byte{total, 0x16})
}

// simPack is the opposite of expand.
func simPack(data []byte) (packed []byte) {
	for len(data) > 0 {
		run := len(data) - len(bytes.TrimLeft(data, string(data[:1])))
		if b := data[0]; b >= 0x80 { // TrimLeft reads text.
			for run = 1; run < len(data) && data[run] == b; {
				run++
			}
		}
		packed = append(packed, data[:min(run, 3)]...)
		if more := run - 3; more > 0 || more == 0 && run < len(data) {
			long := more >> 8
			if run == len(data) && more&0xff == 0 {
				long-- // The end of the block counts as one.
			}
			packed = append(packed, byte(more)) //nolint:gosec // Modulo 256.
			packed = append(packed, bytes.Repeat(data[:1], long)...)
		}
		data = data[run:]
	}
	return packed
}

// greyFile returns a configuration of this size with the FF that Backup adds. It is
// the example of ngdata, and one more part after it.
func greyFile(t *testing.T, size int, seed byte) []byte {
	t.Helper()
	data, err := os.ReadFile("../ngdata/testdata/grey-example.bin")
	if err != nil {
		t.Fatal(err)
	}
	data = data[:len(data)-1]
	more := make([]byte, size-len(data))
	for i := range more {
		more[i] = byte(i^i>>8) ^ seed //nolint:gosec // Only a pattern.
	}
	binary.LittleEndian.PutUint32(more, uint32(len(more))) //nolint:gosec // A small number.
	return append(append(data, more...), 0xff)
}

func newGrey(t *testing.T, size int) *simGrey {
	s := &simGrey{t: t, flash: bytes.Repeat([]byte{0xff}, 0x210000), largest: 2162688, build: "RU960 Nov  3 2005 16:21:12"}
	if size > 0 {
		copy(s.flash, greyFile(t, size, 0x5a))
	}
	return s
}

// activeTimer makes the timer of the example active, which Convert does not support.
func activeTimer(data []byte) {
	data[binary.LittleEndian.Uint32(data[0x2e:])+2] = 1
}

func (s *simGrey) count(number byte) int {
	n := 0
	for _, frame := range s.frames {
		if string(frame) == "DLCF" && number == 0xd1 || len(frame) > 8 && frame[8] == number {
			n++
		}
	}
	return n
}

func (s *simGrey) restore(t *testing.T, data []byte, path string) (err error) {
	synctest.Test(t, func(t *testing.T) {
		_, err = Restore(t.Context(), s.open, data, &session.Log{}, func(Stage, int, int) {},
			func(Target) (string, bool) { return path, path != "" })
	})
	return err
}

// DLCF erases as much as the old configuration claims, also the calibration, and
// nothing brings the old one back into the remote. A wrong file can hang it.
func TestRestoreGreyRefusesBeforeErase(t *testing.T) {
	good := greyFile(t, 9000, 0)
	changed := func(at int, b byte) []byte {
		data := bytes.Clone(good)
		data[at] = b
		return data
	}
	for name, test := range map[string]struct {
		data   []byte
		change func(s *simGrey)
		no     bool // The person says no.
		want   error
	}{
		"other family":     {data: colourFile(9000, 0), want: ErrFamily},
		"cut file":         {data: good[:8000], want: ErrData},
		"longer file":      {data: append(bytes.Clone(good), 0xff), want: ErrData},
		"wrong part":       {data: changed(2078, 0), want: ErrData},
		"part of no bytes": {data: append(bytes.Clone(good[:9000]), 0, 0, 0, 0), want: ErrData},
		"offset outside":   {data: changed(0x24, 0xff), want: ErrData},
		"too large":        {data: greyFile(t, 2162685, 0), want: ErrTooLarge},
		"person says no":   {data: good, no: true, want: ErrDeclined},
		"changed remote":   {data: good, want: ErrChanged, change: func(s *simGrey) { s.changes = 3 }}, // The backup asks too.
		"changed later":    {data: good, want: ErrChanged, change: func(s *simGrey) { s.changes = 4 }},
		// Convert stops at the timer, which it does not know, before it finds the offset.
		"active timer and offset outside": {data: func() []byte {
			data := changed(0x45f, 0xff)
			activeTimer(data)
			return data
		}(), want: ErrData},
		// Restore would refuse these backups.
		"size too small": {data: good, change: func(s *simGrey) { s.reported = "1200" }},
		"damaged remote": {data: good, change: func(s *simGrey) { s.flash[0x45f] = 0xff }},
		"another build":  {data: good, change: func(s *simGrey) { s.build = "RU950 Nov  3 2005 16:21:12" }},
		"size -1":        {data: good, change: func(s *simGrey) { s.reported = "-1" }},
		"size too large": {data: good, change: func(s *simGrey) { s.reported = "3014656" }},
		"more memory":    {data: good, change: func(s *simGrey) { s.largest = 2359296 }},
	} {
		t.Run(name, func(t *testing.T) {
			s := newGrey(t, 12000)
			if test.change != nil {
				test.change(s)
			}
			path := filepath.Join(t.TempDir(), "old.bin")
			if test.no {
				path = ""
			}
			err := s.restore(t, test.data, path)
			if err == nil || test.want != nil && !errors.Is(err, test.want) || errors.As(err, new(*UncertainError)) {
				t.Errorf("the error is %v, not %v", err, test.want)
			}
			if s.count(0xd1) > 0 {
				t.Error("the remote erased its configuration")
			}
		})
	}
}

// The simulated remote fails the test for an address outside of the configuration,
// and for a valid start before the rest is complete.
func TestRestoreGreyWrites(t *testing.T) {
	for name, test := range map[string]struct {
		old, size int
		spoiled   bool // The first reply to 00 after the erase is damaged.
	}{
		"over a larger one":     {old: 0x20001, size: 9000},
		"over a smaller one":    {old: 9000, size: 0x18001},
		"empty, next sector":    {old: 0, size: 0x1fffd},
		"next sector is erased": {old: 0x20001, size: 0x10000},
		"largest":               {old: 9000, size: 2162684},
		"damaged answer":        {old: 9000, size: 9000, spoiled: true},
	} {
		t.Run(name, func(t *testing.T) {
			s := newGrey(t, test.old)
			spoiled := false
			s.fault = func(number byte) string {
				if test.spoiled && s.writes && number == 0 && !spoiled {
					spoiled = true
					return "spoil"
				}
				return ""
			}
			data := greyFile(t, test.size, 0)
			if err := s.restore(t, data, filepath.Join(t.TempDir(), "old.bin")); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(s.flash[:len(data)-1], data[:len(data)-1]) || len(bytes.Trim(s.flash[len(data)-1:], "\xff")) > 0 {
				t.Error("the remote does not hold the data, or other data follows it")
			}
			if a, b, c := s.count(0xd1), s.count(0x09), s.count(0x03); a != 1 || b != 1 || c != 1 {
				t.Errorf("the remote got DLCF %d times, 09 %d times and 03 %d times", a, b, c)
			}
		})
	}
}

// The backup from before a write is the only copy of what the remote had, so Restore
// must take it back, whatever it holds and wherever it ends.
func TestRestoreGreyTakesItsBackup(t *testing.T) {
	for name, change := range map[string]func(s *simGrey){
		"active timer": func(s *simGrey) { activeTimer(s.flash) },
		"full sector":  func(s *simGrey) { copy(s.flash, greyFile(t, 0x10000, 0x5a)) },
	} {
		t.Run(name, func(t *testing.T) {
			s := newGrey(t, 12000)
			change(s)
			old := bytes.Clone(s.flash)
			path := filepath.Join(t.TempDir(), "old.bin")
			if err := s.restore(t, greyFile(t, 9000, 0), path); err != nil {
				t.Fatal(err)
			}
			backup, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			again := newGrey(t, 0) // Each restore has its own clock.
			again.flash = s.flash
			if err := again.restore(t, backup, filepath.Join(t.TempDir(), "new.bin")); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(again.flash, old) {
				t.Error("the remote does not hold its old configuration")
			}
		})
	}
}

// After DLCF, each failure must say so. No frame that writes goes out again, and
// the remote must get no byte for 3 s, which the simulated one checks.
func TestRestoreGreyFailsAfterErase(t *testing.T) {
	const size = 0x10100 // Four blocks and a small one, then the first bytes.
	// spoil changes a byte in the remote before a frame of this number.
	spoil := func(want byte, at int) func(*simGrey) {
		return func(s *simGrey) {
			s.fault = func(number byte) string {
				if number == want {
					s.flash[at] = 0
				}
				return ""
			}
		}
	}
	nth := func(want byte, n int, fault string) func(*simGrey) {
		return func(s *simGrey) {
			s.fault = func(number byte) string {
				if number == want && s.count(want) == n {
					return fault
				}
				return ""
			}
		}
	}
	for name, change := range map[string]func(s *simGrey){
		"setup refused":  nth(0x09, 1, "refuse"),
		"piece quiet":    nth(0x02, 2, "quiet"),
		"damaged piece":  nth(0x02, 2, "damage"),
		"block refused":  nth(0x0a, 2, "refuse"),
		"block quiet":    nth(0x0a, 2, "quiet"),
		"start quiet":    nth(0x0a, 6, "quiet"),
		"check quiet":    nth(0x05, 2, "quiet"),
		"leave quiet":    nth(0x03, 1, "quiet"),
		"old data in it": spoil(0x02, 0x10010),
		"old data after": spoil(0x05, size),
		"another data":   spoil(0x03, 5000),
		"old data with the same sum": func(s *simGrey) { // As the sum of four FF bytes.
			s.fault = func(number byte) string {
				if number == 0x05 {
					copy(s.flash[size:], "\x00\x00\xe2\xf0")
				}
				if number == 0x03 {
					s.t.Error("the remote starts with old data after the configuration")
				}
				return ""
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newGrey(t, 12000)
			change(s)
			err := s.restore(t, greyFile(t, size, 0), filepath.Join(t.TempDir(), "old.bin"))
			var uncertain *UncertainError
			if !errors.As(err, &uncertain) || uncertain.Silent {
				t.Errorf("the error is %#v", err)
			}
			if a, b := s.count(0xd1), s.count(0x03); a != 1 || b > 1 {
				t.Errorf("the remote got DLCF %d times and 03 %d times", a, b)
			}
			if s.count(0x0a) > 6 {
				t.Errorf("the remote got %d blocks", s.count(0x0a))
			}
		})
	}
}

// The remote writes to each address that it gets, also over its firmware.
func TestWriteModeOfGreyRefusesOthers(t *testing.T) {
	s := &script{frame: func([]byte) []string { return nil }}
	r := &Remote{stream: s, family: Grey, log: &session.Log{}}
	r.write = writeMode{allowed: true, start: 0xc00000, end: 0xc02000}
	for number := range 256 {
		for _, data := range []string{"", "CF\x00", "\x00\x00\x00\x00\xed", "\x00\x00\xed\x00\x01\x00\x00\x00", "\x00\x00\xc0\x00\x01\x20\x00\x00"} {
			if err := r.sendFrame(byte(number), []byte(data)); err == nil && (data != "" || !slices.Contains([]int{0x00, 0x03, 0x05, 0x0b}, number)) && number != 0x0c {
				t.Errorf("the frame %02X with % x went out", number, data)
			}
		}
	}
	for _, at := range []int64{0xbfffff, 0xc01fff, 0xed0000} {
		if err := r.write.load(at, []byte("ab")); err == nil {
			t.Errorf("a block for %#x is accepted", at)
		}
	}
	for _, c := range []command{"BOOT", "SDAT 01 01 2026", "PARK DN"} {
		if err := r.send(c); err == nil {
			t.Errorf("%q went out", c)
		}
	}
}
