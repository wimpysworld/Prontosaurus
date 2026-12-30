package ng

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/wimpysworld/Prontosaurus/internal/session"
)

// loader answers the frames of a read as the analysis of the firmware tells. It
// knows only the frames that a read needs.
type loader struct {
	t       *testing.T
	family  Family
	data    []byte // The configuration.
	damage  bool   // Change a byte in the second read.
	started int    // The number of reads that started.
	stream  []byte // The packed block of a grey remote.
	hello   string // The reply to 00, when it is not that of an RU950.
}

func (l *loader) answer(frame []byte) []string {
	number, request, reply := frame[8], frame[9:len(frame)-2], []byte(nil)
	first := false // The first data of a read.
	switch number {
	case 0x00:
		reply = []byte("\x00\xaf\x01\x00\x00\x06M16C80\x1aRU950 Jan 01 2004 00:00:00\x00\x00\xc0\x00\x00\x00\x40\x00")
		if l.hello != "" {
			reply = []byte(l.hello)
		}
	case 0x0b:
		reply = []byte("\xf0\xff\x00\x00ELR_")
	case 0x0c:
		at := binary.LittleEndian.Uint32(request) - 0xc00000
		size := binary.LittleEndian.Uint32(request[4:])
		first = at == 0
		// The data has no run of three, so its packed form is the same.
		l.stream = append(binary.LittleEndian.AppendUint32([]byte("????"), size), l.data[at:at+size]...)
		reply = []byte{100, 0, 0, 0}
	case 0x0d:
		at := int(binary.LittleEndian.Uint32(request))
		reply = l.stream[at:min(at+int(binary.LittleEndian.Uint16(request[4:])), len(l.stream))]
	case 0x08:
		at := binary.LittleEndian.Uint32(request) - 4096
		first = at == 0
		reply = append(append([]byte{0}, request...), l.data[at:at+uint32(binary.LittleEndian.Uint16(request[4:]))]...)
	default:
		l.t.Errorf("the remote got the frame % x", frame)
	}
	if first {
		l.started++
	}
	high, low := byte(len(reply)>>8), byte(len(reply)) //nolint:gosec // The two halves of a small number.
	sent := append([]byte{0x68, high, high, low, low, 0x68, 0x80, 0, number}, reply...)
	summed := sent[6:]
	if l.family == Colour && len(reply) > 1 {
		summed = sent[6:9]
	}
	total := byte(0)
	for _, b := range summed {
		total += b
	}
	if l.damage && l.started == 2 && (number == 0x0d || number == 0x08) {
		sent[len(sent)-1] ^= 1
		l.damage = false
	}
	var parts []string
	for part := range slices.Chunk(append(sent, total, 0x16), 30) {
		parts = append(parts, string(part))
	}
	if l.family == Colour && (len(sent)+2)%64 == 0 {
		// A real RU980 damaged the reply after one of 384 bytes. No capture shows
		// the bytes, so these are ours.
		parts = append(parts, "\x00\x00")
	}
	return parts
}

// A partial, damaged or strange copy must never replace a good file, and a
// firmware that nobody analysed must not get the command that starts the read.
func TestBackup(t *testing.T) {
	const sizeGrey, sizeColour = 0xfff0 + 201, 8366
	content := make([]byte, sizeGrey)
	for i := range content {
		content[i] = byte(i ^ i>>8) //nolint:gosec // Only a pattern.
	}
	content[sizeGrey-1] = 0xff
	for _, test := range []struct {
		family           Family
		data             []byte
		start            string // Of a known configuration.
		version, begin   string
		framesOfOneRead  int
		other            string // Another firmware.
		damaged          error
		framesTillDamage int
	}{
		// 00 and 0B, then for each read two 0C, 547 0D for the first block and two
		// for the second one. The damaged frame is the last one.
		{Grey, content, "PCCF12345\x02", "App. 3.9.12", "ULCF\r\n", 2 + 547 + 2, "App. 3.9.11", errFrame, 2 + 551 + 2},
		// 00, then four 08 for each read: a last part of 366 bytes would fill the
		// last packet of its reply. Only the comparison finds the damage.
		{Colour, content[:sizeColour], "SEGHEAD", "App. 3.8.17", "PARK UP\r\n", 4, "App. 3.8.1", ErrDiffer, 1 + 4 + 4},
	} {
		contact := 2
		if test.family == Colour {
			contact = 1
		}
		for name, version := range map[string]string{
			"good": test.version, "damaged": test.version, "other": test.other, "strange": test.version, "late": test.version, "stopped": test.version,
		} {
			t.Run(test.family.String()+" "+name, func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "copy.bin")
				if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
					t.Fatal(err)
				}
				data := slices.Concat([]byte(test.start), test.data[len(test.start):])
				if name == "strange" {
					data = test.data
				}
				first := path + ".unknown"
				if err := os.WriteFile(first, []byte("first"), 0o600); err != nil {
					t.Fatal(err)
				}
				l := &loader{t: t, family: test.family, data: data, damage: name == "damaged"}
				s := &script{frame: l.answer, replies: map[string][]string{
					"DUMMY\n\r\n": {"NAK\n\r"},
					"GBOV\r\n":    {"ACK\n\rBoot V4.31 35243\n\r"},
					"GPID\r\n":    {"ACK\n\r", map[Family]string{Grey: "RU960", Colour: "RU980"}[test.family] + "\n\r"},
					"GBLV\r\n":    {"ACK\n\r2 \n\r"},
					"GAPV\r\n":    {"ACK\n\r" + version + "\n\r"},
					"GCFI\r\n":    {strings.Repeat("a 1\n\r", 10) + "Current_CF_Size 65720\n\r"},
					"GVCF\r\n":    {"ACK\n\r4096\n\r8366\n\r8310\n\r"}, // A full remote.
					test.begin:    {"ACK\n\r"},
				}}
				if name == "late" { // The size reply stops before its end.
					s.pause = 150 * time.Millisecond
					s.replies["GCFI\r\n"] = []string{"a 1\n\rCF_VersionString \"a", " text of the owner\"\n\r"}
					s.replies["GVCF\r\n"] = []string{"ACK\n\r40", "96\n\r8366\n\r8310\n\r"}
				}
				var id *Identity
				var err error
				done, total := 0, 0
				synctest.Test(t, func(t *testing.T) {
					ctx, cancel := context.WithCancel(t.Context())
					defer cancel()
					id, err = (&Remote{s, test.family, &session.Log{}}).Backup(ctx, path, func(d, all int) {
						if done, total = d, all; name == "stopped" && d == all {
							cancel() // After the last byte.
						}
					})
				})
				saved, readErr := os.ReadFile(path)
				if readErr != nil {
					t.Fatal(readErr)
				}
				frames := 0
				for _, sent := range s.sent {
					if sent[0] == 0x68 {
						frames++
					}
				}
				switch name {
				case "good":
					if err != nil || id == nil || !bytes.Equal(saved, data) || done == 0 || done != total {
						t.Errorf("the backup has %d bytes and the error %v, after the progress %d of %d", len(saved), err, done, total)
					}
					if want := contact + 2*test.framesOfOneRead; frames != want {
						t.Errorf("the remote got %d frames, not %d", frames, want)
					}
				case "damaged":
					if !errors.Is(err, test.damaged) || !errors.Is(err, ErrStopped) || string(saved) != "old" {
						t.Errorf("the file has %d bytes, and the error is %v", len(saved), err)
					}
					if frames != test.framesTillDamage {
						t.Errorf("the remote got %d frames, not %d", frames, test.framesTillDamage)
					}
				case "strange":
					var refusal *FormError
					if !errors.As(err, &refusal) {
						t.Fatalf("the error is %v", err)
					}
					copied, _ := os.ReadFile(refusal.Path)
					before, _ := os.ReadFile(first)
					if string(before) != "first" || string(saved) != "old" || !bytes.Equal(copied, data) {
						t.Errorf("the files have %d, %d and %d bytes", len(before), len(saved), len(copied))
					}
				case "stopped":
					if !errors.Is(err, context.Canceled) || string(saved) != "old" {
						t.Errorf("the file has %d bytes, and the error is %v", len(saved), err)
					}
				case "late":
					// The rest of the size reply must not become the reply to GAPV.
					if err == nil || string(saved) != "old" || frames > 0 || slices.Contains(s.sent, "GAPV\r\n") {
						t.Errorf("the remote got %q, and the error is %v", s.sent, err)
					}
				case "other":
					var refusal *VersionError
					if !errors.As(err, &refusal) || errors.Is(err, ErrStopped) || string(saved) != "old" || frames > 0 || slices.Contains(s.sent, test.begin) {
						t.Errorf("the remote got %q, and the error is %v", s.sent, err)
					}
				}
			})
		}
	}
}

// A read of analysed firmware must not stop at a check for the reply of another
// model or version. A boot loader that belongs to other firmware must not get the
// command that starts the read.
// The replies come from the firmware in the Philips updaters.
func TestBackupOtherFirmware(t *testing.T) {
	const (
		tsu   = "\x06M16C80\x1cTSU3000 Mar  7 2005 01:52:43\x00\x00\xc0\x00\xf0\x7f\x3f\x00"
		start = "PCCF12345\x02"
	)
	for name, test := range map[string]struct {
		family             Family
		model, app, boot   string
		hello, data, begin string
		good               bool
	}{
		"TSU":               {Grey, "TSU3000", "App. 3.9.12", "", "\x00\xaf\x01\x00\x00" + tsu, start + "abc\xff", "ULCF\r\n", true},
		"grey 3.6.7":        {Grey, "TSU3000", "App. 3.6.7", "", "\x00\xa7\x01\x00\x00" + tsu, start + "abc\xff", "ULCF\r\n", true},
		"colour 3.4.16":     {Colour, "RU980", "App. 3.4.16", "Boot V4.21", "\x00\xa5\x01\x00\x00", "SEGHEAD" + strings.Repeat("ab", 40), "PARK UP\r\n", true},
		"other boot":        {Colour, "RU980", "App. 3.4.16", "Boot V4.31", "\x00\xaf\x01\x00\x00", "SEGHEAD" + strings.Repeat("ab", 40), "PARK UP\r\n", false},
		"boot not analysed": {Colour, "RU980", "App. 3.8.17", "Boot V4.30", "\x00\xae\x01\x00\x00", "SEGHEAD" + strings.Repeat("ab", 40), "PARK UP\r\n", false},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "copy.bin")
			l := &loader{t: t, family: test.family, data: []byte(test.data), hello: test.hello}
			s := &script{frame: l.answer, replies: map[string][]string{
				"DUMMY\n\r\n": {"NAK\n\r"},
				"GBOV\r\n":    {"ACK\n\r" + test.boot + " OEM 35243\n\r"},
				"GPID\r\n":    {"ACK\n\r" + test.model + "\n\r"},
				"GBLV\r\n":    {"ACK\n\r4 \n\r"},
				"GAPV\r\n":    {"ACK\n\r" + test.app + "\n\r"},
				"GCFI\r\n":    {strings.Repeat("a 1\n\r", 10) + fmt.Sprintf("Current_CF_Size %d\n\r", len(test.data)-1)},
				"GVCF\r\n":    {fmt.Sprintf("ACK\n\r4096\n\r%d\n\r9000\n\r", len(test.data))},
				test.begin:    {"ACK\n\r"},
			}}
			var err error
			synctest.Test(t, func(t *testing.T) {
				_, err = (&Remote{s, test.family, &session.Log{}}).Backup(t.Context(), path, func(int, int) {})
			})
			if test.good {
				if saved, failed := os.ReadFile(path); err != nil || failed != nil || string(saved) != test.data {
					t.Errorf("the backup has %d bytes and the error %v", len(saved), err)
				}
				return
			}
			var refusal *VersionError
			if !errors.As(err, &refusal) || slices.Contains(s.sent, test.begin) {
				t.Errorf("the remote got %q, and the error is %v", s.sent, err)
			}
		})
	}
}

// A wrong length of a run would put wrong data into each copy, and both reads
// would agree. The vectors come from the machine code of the encoder.
func TestExpand(t *testing.T) {
	for _, test := range []struct {
		run         int
		middle, end string // Without and with the end of the block after the run.
	}{
		{3, "AAA\x00y", "AAA"},
		{4, "AAA\x01y", "AAA\x01"},
		{258, "AAA\xffy", "AAA\xff"},
		{259, "AAA\x00Ay", "AAA\x00"},
		{260, "AAA\x01Ay", "AAA\x01A"},
		{515, "AAA\x00AAy", "AAA\x00A"},
	} {
		for packed, want := range map[string]string{
			"x" + test.middle: "x" + strings.Repeat("A", test.run) + "y",
			"x" + test.end:    "x" + strings.Repeat("A", test.run),
		} {
			if block, err := expand([]byte(packed), len(want)); err != nil || string(block) != want {
				t.Errorf("a run of %d, packed as %q, gives %d bytes and the error %v", test.run, packed, len(block), err)
			}
			if _, err := expand([]byte(packed), len(want)-1); err == nil {
				t.Errorf("%q gives more than the requested size", packed)
			}
		}
	}
}
