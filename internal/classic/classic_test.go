package classic

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

func example(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "ccf", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// newFile makes a configuration with this many unused bytes before its checksum.
func newFile(t *testing.T, code uint32, unused int) []byte {
	t.Helper()
	data, err := ccf.New(code)
	if err != nil {
		t.Fatal(err)
	}
	return extend(data, unused)
}

// extend adds unused bytes before the checksum of a configuration.
func extend(data []byte, unused int) []byte {
	data = append(data[:len(data)-2], make([]byte, unused)...)
	end := uint32(len(data)) //nolint:gosec // The tests need small files.
	binary.BigEndian.PutUint32(data[16:], end)
	binary.BigEndian.PutUint32(data[40:], end)
	return binary.BigEndian.AppendUint16(data, ccf.CRC16(data))
}

// checkLog fails when the log holds a text from the configuration, or the
// directory of the copy.
func checkLog(t *testing.T, log, dir string, file []byte) {
	t.Helper()
	if strings.Contains(log, dir) {
		t.Errorf("the log holds the directory of the copy:\n%s", log)
	}
	for _, text := range regexp.MustCompile(`[ -~]{5,}`).FindAll(file, -1) {
		if strings.Contains(log, string(text)) {
			t.Errorf("the log holds %q from the configuration:\n%s", text, log)
		}
	}
}

// TestBackup catches a backup that differs from the configuration in the
// remote, a wrong block number after block 255, and a log that leaks content.
func TestBackup(t *testing.T) {
	for _, test := range []struct {
		name string
		code uint32
		file []byte
	}{
		{"0x20001", ccf.CapabilityGrey, example(t, "ru940-example.ccf")},
		{"0x60001", ccf.CapabilityTSU2000, newFile(t, ccf.CapabilityTSU2000, 3000)},
		{"0x60301", ccf.CapabilityColor, example(t, "ru970-example.ccf")},
		{"0x1 with 300 blocks", 1, newFile(t, 1, 300*1024)},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "backup.ccf")
				log := &Log{}
				r := &Remote{port: newSim(test.file, test.code), log: log}
				id, err := r.Identify(t.Context())
				if err != nil {
					t.Fatalf("%v\n%s", err, log)
				}
				want := Status{false, len(test.file), "20001206", "231247"}
				if id.Status != want || !slices.Equal(id.Capabilities, []uint32{test.code, test.code}) || id.Possible != test.code {
					t.Errorf("the identity is %+v", id)
				}
				var done, total int
				if err := r.Backup(t.Context(), path, func(d, n int) { done, total = d, n }); err != nil {
					t.Fatalf("%v\n%s", err, log)
				}
				if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, test.file) {
					t.Errorf("the copy has %d bytes and differs from the %d bytes in the remote (%v)", len(got), len(test.file), err)
				}
				if done != len(test.file) || total != len(test.file) {
					t.Errorf("the last progress is %d of %d", done, total)
				}
				checkLog(t, log.String(), filepath.Dir(path), test.file)
			})
		})
	}
}

// TestBackupHarmlessFault catches a variation that needlessly ends a session
// with a real remote, or that changes the copy.
func TestBackupHarmlessFault(t *testing.T) {
	file := example(t, "ru970-example.ccf")
	for _, test := range []struct {
		name    string
		set     func(s *sim)
		breaks  int // One for each of the two commands, unless bytes woke the remote.
		uploads int
	}{
		{"no answer to a break", func(s *sim) { s.noAnswer = true }, 1, 1},
		{"no break on the port", func(s *sim) { s.noBreak = true }, 1, 1},
		{"noise before the answer", func(s *sim) { s.noise = "\x00\xff\xf0" }, 2, 1},
		{"echo of the command", func(s *sim) { s.replyNoise = "q ccf\r" }, 2, 1},
		{"late answer and empty line", func(s *sim) { s.replyNoise = "!\r\n\r\n" }, 2, 1},
		{"noise before block 1", func(s *sim) { s.blockNoise = "ul ccf\r\n!" }, 2, 1},
		{"damaged block, then a good try", func(s *sim) { s.damaged = 1 }, 4, 2},
		{"damaged block without a break on the port", func(s *sim) { s.noBreak, s.damaged = true, 1 }, 1, 2},
		{"late text from the configuration after a damaged block", func(s *sim) { s.damaged, s.late = 1, string(regexp.MustCompile(`[ -~]{5,}`).Find(file))+"\n" }, 5, 2},
		{"repeated block", func(s *sim) { s.repeat = true }, 2, 1},
		{"lost confirmation", func(s *sim) { s.loseACK = true }, 2, 1},
		{"repeated last block after the end mark", func(s *sim) { s.repeatLast = true }, 2, 1},
		{"silence after the end mark", func(s *sim) { s.noSecondEOT = true }, 2, 1},
		{"reported size too large", func(s *sim) { s.size = len(file) + 2 }, 2, 1},
		{"reported size too small", func(s *sim) { s.size = len(file) - 2 }, 2, 1},
		{"1023 extra bytes", func(s *sim) { s.size = 5*1024 + 8*128 - 1023 }, 2, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := newSim(file, ccf.CapabilityColor)
				test.set(s)
				path := filepath.Join(t.TempDir(), "backup.ccf")
				log := &Log{}
				r := &Remote{port: s, log: log}
				if err := r.Backup(t.Context(), path, nil); err != nil {
					t.Fatalf("%v\n%s", err, log)
				}
				if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, file) {
					t.Errorf("the copy differs from the configuration in the remote (%v)", err)
				}
				if s.breaks != test.breaks || s.uploads != test.uploads {
					t.Errorf("got %d breaks and %d uploads, want %d and %d\n%s", s.breaks, s.uploads, test.breaks, test.uploads, log)
				}
				checkLog(t, log.String(), filepath.Dir(path), file)
			})
		})
	}
}

// TestBackupWithoutChecksum catches a copy that no program can open, because the
// remote leaves out the checksum. The size, the header and the missing checksum
// are those of a real RU940.
func TestBackupWithoutChecksum(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		file := example(t, "ru940-example.ccf")
		end := len(file) - 2
		binary.BigEndian.PutUint32(file[16:], 0)
		binary.BigEndian.PutUint16(file[end:], ccf.CRC16(file[:end]))
		path := filepath.Join(t.TempDir(), "backup.ccf")
		log := &Log{}
		r := &Remote{port: newSim(file[:end], ccf.CapabilityGrey), log: log}
		if err := r.Backup(t.Context(), path, nil); err != nil {
			t.Fatalf("%v\n%s", err, log)
		}
		if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, file) {
			t.Errorf("the copy has %d bytes and differs from the configuration with its checksum (%v)", len(got), err)
		}
		checkLog(t, log.String(), filepath.Dir(path), file)
	})
}

// TestBackupFailure catches a failed transfer that replaces an older backup,
// that leaves the remote in an upload, or that gives the person a wrong cause.
func TestBackupFailure(t *testing.T) {
	file := example(t, "ru970-example.ccf")
	for _, test := range []struct {
		name string
		set  func(s *sim)
		want error  // Nil when there is no error value for it.
		log  string // The log must explain the failure.
	}{
		{"no answer", func(s *sim) { s.silent = true }, ErrNoAnswer, "no answer to five 0x18 bytes"},
		{"disconnect", func(s *sim) { s.unplug = 4 }, ErrLost, "received 3072 bytes"},
		{"cancellation", func(*sim) {}, context.Canceled, "cancelled the transfer"},
		{"cut reply", func(s *sim) { s.cut = 4 }, errTimeout, `the reply has no end: "0 6090 20001206 2312"`},
		{"damage in each try", func(s *sim) { s.damaged = backupTries }, nil, "block 3 is damaged"},
		{"too much data", func(s *sim) { s.extra = 2048 }, nil, "more than 7113 bytes"},
		{"too little data", func(s *sim) { s.size = 9000; s.file = s.file[:4096] }, nil, "sent 4096 of 9000 bytes"},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := newSim(file, ccf.CapabilityColor)
				test.set(s)
				dir := t.TempDir()
				path := filepath.Join(dir, "backup.ccf")
				old := []byte("the older backup")
				if err := os.WriteFile(path, old, 0o600); err != nil {
					t.Fatal(err)
				}
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				log := &Log{}
				r := &Remote{port: s, log: log}
				err := r.Backup(ctx, path, func(done, _ int) {
					if errors.Is(test.want, context.Canceled) && done == 2048 {
						cancel()
					}
				})
				if err == nil || test.want != nil && !errors.Is(err, test.want) {
					t.Errorf("the error is %v", err)
				}
				if !strings.Contains(log.String(), test.log) {
					t.Errorf("the log does not hold %q:\n%s", test.log, log)
				}
				if !s.idle && !s.lost {
					t.Error("the remote is still in an upload")
				}
				if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, old) {
					t.Errorf("the older backup is now %q (%v)", got, err)
				}
				if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
					t.Errorf("got %d files, want 1 (%v)", len(entries), err)
				}
				checkLog(t, log.String(), dir, file)
			})
		})
	}
}

// TestWakeOnlyNoise catches a wrong port or speed that the person sees as a
// remote without an answer.
func TestWakeOnlyNoise(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newSim(nil, 0)
		s.silent, s.noise = true, "x\xfe"
		log := &Log{}
		_, err := (&Remote{port: s, log: log}).Identify(t.Context())
		if err == nil || errors.Is(err, ErrNoAnswer) || !strings.Contains(log.String(), "but no answer of a Classic remote") {
			t.Errorf("the error is %v, and the log is:\n%s", err, log)
		}
	})
}

// TestBackupUnreadable catches the loss of a complete copy that ccf cannot
// read, and one that replaces an older file. The first device of this copy
// names itself as the next one.
func TestBackupUnreadable(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		file := example(t, "ru940-example.ccf")
		const device = 1725 // Starts with its next pointer.
		binary.BigEndian.PutUint32(file[device:], device)
		end := len(file) - 2
		binary.BigEndian.PutUint16(file[end:], ccf.CRC16(file[:end]))
		dir := t.TempDir()
		path := filepath.Join(dir, "backup.ccf")
		log := &Log{}
		r := &Remote{port: newSim(file, ccf.CapabilityGrey), log: log}
		for _, name := range []string{"backup.ccf", "backup 2.ccf", "backup 3.ccf"} {
			// A replaced file would lose this mark.
			for _, e := range []string{"backup.ccf", "backup 2.ccf"} {
				if _, err := os.Stat(filepath.Join(dir, e)); err == nil && e != name {
					if err := os.WriteFile(filepath.Join(dir, e), []byte("older"), 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}
			err := r.Backup(t.Context(), path, nil)
			var unreadable *UnreadableError
			if !errors.As(err, &unreadable) || unreadable.Path != filepath.Join(dir, name) {
				t.Fatalf("the error is %v, want a copy in %s", err, name)
			}
			if got, err := os.ReadFile(unreadable.Path); err != nil || !bytes.Equal(got, file) {
				t.Errorf("%s differs from the configuration in the remote (%v)", name, err)
			}
		}
		for _, name := range []string{"backup.ccf", "backup 2.ccf"} {
			if got, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(got) != "older" {
				t.Errorf("%s was replaced (%v)", name, err)
			}
		}
		if !strings.Contains(log.String(), "offset 1725, ") {
			t.Errorf("the log does not name the failed check:\n%s", log)
		}
		checkLog(t, log.String(), dir, file)
	})
}

// TestBackupUnknownData catches the loss of data that a remote sends after the
// end of the file in the header.
func TestBackupUnknownData(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := append(example(t, "ru970-example.ccf"), bytes.Repeat([]byte{7}, 128)...)
		path := filepath.Join(t.TempDir(), "backup.ccf")
		err := (&Remote{port: newSim(data, ccf.CapabilityColor), log: &Log{}}).Backup(t.Context(), path, nil)
		if unreadable := new(UnreadableError); !errors.As(err, &unreadable) {
			t.Errorf("the error is %v", err)
		}
		if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, data) {
			t.Errorf("the copy has %d bytes, want %d (%v)", len(got), len(data), err)
		}
	})
}

// TestOpenError catches a wrong instruction to the person when a port does not
// open. The paths are ordinary files.
func TestOpenError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{path, path + "-missing"} {
		if _, err := Open(name, &Log{}); !errors.Is(err, ErrNoPort) {
			t.Errorf("%s: the error is %v", name, err)
		}
	}
	if os.Geteuid() == 0 || runtime.GOOS == "windows" {
		return // An administrator can open any file.
	}
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	var permission *PermissionError
	if _, err := Open(path, &Log{}); !errors.As(err, &permission) || permission.Port != path {
		t.Errorf("the error is %v", err)
	}
}

// TestPorts catches a missing adapter, an empty ttyS place in the list, and a
// serial number in a name.
func TestPorts(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for name, text := range map[string]string{
		"sys/tty0/dev": "", "sys/ttyS0/type": "4\n", "sys/ttyS1/type": "0\n",
		"sys/ttyUSB0/dev": "", "sys/ttyUSB1/dev": "", "sys/ttyACM0/dev": "",
		"devices/pnp/id": "", "devices/usb1/idVendor": "1d6b\n", "devices/usb1/product": "Host Controller\n",
		"devices/usb1/1-1/idVendor": "0403\n", "devices/usb1/1-1/manufacturer": "FTDI\n",
		"devices/usb1/1-1/product": "FT232R USB UART\n", "devices/usb1/1-1/serial": "A900ABCD\n",
		"devices/usb1/1-1/1-1:1.0/ttyUSB0/port_number": "0\n",
		"devices/usb1/1-2/idVendor":                    "067b\n", "devices/usb1/1-2/manufacturer": "Prolific\n",
		"devices/usb1/1-2/product": "Prolific USB-Serial Controller\n", "devices/usb1/1-2/1-2:1.0/ttyUSB1/port_number": "0\n",
		"devices/usb1/1-3/idVendor": "1a86\n", "devices/usb1/1-3/1-3:1.0/bInterfaceClass": "02\n",
		"dev/cu.Bluetooth-Incoming-Port": "", "dev/cu.debug-console": "", "dev/cu.wlan-debug": "",
		"dev/cu.PL2303-1410": "", "dev/cu.usbserial-1420": "", "dev/tty.usbserial-1420": "",
	} {
		write(name, text)
	}
	for port, device := range map[string]string{
		"ttyS0": "pnp", "ttyS1": "pnp", "ttyUSB0": "usb1/1-1/1-1:1.0/ttyUSB0",
		"ttyUSB1": "usb1/1-2/1-2:1.0/ttyUSB1", "ttyACM0": "usb1/1-3/1-3:1.0",
	} {
		if err := os.Symlink(filepath.Join(root, "devices", device), filepath.Join(root, "sys", port, "device")); err != nil {
			t.Fatal(err)
		}
	}

	got, err := linuxPorts(filepath.Join(root, "sys"), "/dev")
	want := []Port{
		{"/dev/ttyACM0", ""},
		{"/dev/ttyUSB0", "FTDI FT232R USB UART"},
		{"/dev/ttyUSB1", "Prolific USB-Serial Controller"},
		{"/dev/ttyS0", ""},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Linux: got %v (%v)\nwant %v", got, err, want)
	}
	dev := filepath.Join(root, "dev")
	got, err = macPorts(dev)
	want = []Port{{filepath.Join(dev, "cu.usbserial-1420"), ""}, {filepath.Join(dev, "cu.PL2303-1410"), ""}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("macOS: got %v (%v)\nwant %v", got, err, want)
	}
	if _, err := linuxPorts(filepath.Join(root, "missing"), "/dev"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing directory gives %v", err)
	}
}
