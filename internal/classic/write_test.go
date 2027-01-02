package classic

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

func noStage(Stage, int, int) {}

func yes(Target) bool { return true }

// backUpTo answers the question of Write with a yes and this path.
func backUpTo(path string) func(Target) (string, bool) {
	return func(Target) (string, bool) { return path, true }
}

// withoutFirstPosition sets offset 16 to 0, as in a published upload.
func withoutFirstPosition(data []byte) []byte {
	clear(data[16:20])
	end := len(data) - 2
	binary.BigEndian.PutUint16(data[end:], ccf.CRC16(data[:end]))
	return data
}

// TestWriteModels catches a model that gets a file for another code, or one that
// is larger than its memory.
func TestWriteModels(t *testing.T) {
	grey, color := example(t, "ru940-example.ccf"), example(t, "ru970-example.ccf")
	sized := func(data []byte, size int) []byte { return extend(bytes.Clone(data), size-len(data)) }
	noTimers := bytes.Clone(grey)
	noTimers[39], noTimers[37] = 1, 0
	// The header without timers has no word at 60, so the next two words move there.
	short := newFile(t, ccf.CapabilityTSU2000, 0)
	copy(short[60:], short[64:72])
	short[47] = 60
	for _, test := range []struct {
		name string
		data []byte
		want []Model
	}{
		{"0x20001", sized(grey, 380*1024), []Model{TS1000, RU890, RU940}},
		{"0x20001 above 380 KiB", sized(grey, 380*1024+1), []Model{RU940}},
		{"0x20001 above 1404 KiB", sized(grey, 1404*1024+1), nil},
		{"0x60001", newFile(t, ccf.CapabilityTSU2000, 0), []Model{TSU2000}},
		{"0x60001 above 940 KiB", newFile(t, ccf.CapabilityTSU2000, 940*1024), nil},
		{"0x60301", sized(color, 5667*1024), []Model{RU970, TSU6000}},
		{"0x60301 above 5667 KiB", sized(color, 5667*1024+1), []Model{TSU6000}},
		{"0x60001 without timers", extend(short, 0), nil},
		{"0x1", withoutFirstPosition(noTimers), nil},
	} {
		got, err := WriteModels(test.data)
		if !slices.Equal(got, test.want) || (err == nil) != (test.want != nil) {
			t.Errorf("%s: got %v (%v), want %v", test.name, got, err, test.want)
		}
	}
}

// TestWrite catches a file that changes on its way to the remote, a wrong block
// number after block 255, a wrong question, a harmless variation that gives the
// owner a false alarm, and a read of the remote that the owner did not ask for.
func TestWrite(t *testing.T) {
	grey, color := example(t, "ru940-example.ccf"), example(t, "ru970-example.ccf")
	large := extend(bytes.Clone(grey), 310*1024)
	for _, test := range []struct {
		name   string
		model  Model
		code   uint32
		data   []byte
		backup bool
		set    func(s *sim)
	}{
		{"RU940 with 311 KiB", RU940, ccf.CapabilityGrey, large, true, func(*sim) {}},
		{"TSU2000", TSU2000, ccf.CapabilityTSU2000, newFile(t, ccf.CapabilityTSU2000, 3000), true, func(*sim) {}},
		{"RU970 with 0 at offset 16", RU970, ccf.CapabilityColor, withoutFirstPosition(bytes.Clone(color)), true, func(*sim) {}},
		{"NAK for a block", RU970, ccf.CapabilityColor, color, true, func(s *sim) { s.refuse = 3 }},
		{"late answer before the request", RU970, ccf.CapabilityColor, color, true, func(s *sim) { s.requestNoise = "!" }},
		{"second request", RU970, ccf.CapabilityColor, color, true, func(s *sim) { s.requestNoise = "C" }},
		{"changed on the remote before the question", RU970, ccf.CapabilityColor, color, true, func(s *sim) { s.dirty = true }},
		{"without a backup", RU970, ccf.CapabilityColor, color, false, func(*sim) {}},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				old := newFile(t, test.code, 500)
				s := newSim(old, test.code)
				test.set(s)
				dirty := s.dirty
				path := filepath.Join(t.TempDir(), "backup.ccf")
				log := &Log{}
				r := &Remote{port: s, log: log}
				var stages []Stage
				var sent int
				var asked Target
				status, err := r.Write(t.Context(), test.data, test.model, func(stage Stage, done, _ int) {
					if stages = append(stages, stage); stage == Sending {
						sent = done
					}
				}, func(target Target) (string, bool) {
					asked = target
					if !test.backup {
						return "", true
					}
					return path, true
				})
				if err != nil {
					t.Fatalf("%v\n%s", err, log)
				}
				if !bytes.Equal(s.file, test.data) || s.downloads != 1 {
					t.Errorf("the remote has %d bytes after %d commands, and they differ from the %d bytes of the file", len(s.file), s.downloads, len(test.data))
				}
				want := []Stage{Checking, Confirming, Checking, Sending, Restarting}
				uploads := 0
				if test.backup {
					want = []Stage{Checking, Confirming, Checking, BackingUp, Checking, Sending, Restarting}
					uploads = 1
					if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, old) {
						t.Errorf("the backup differs from the old configuration (%v)", err)
					}
				}
				if s.uploads != uploads {
					t.Errorf("the remote sent its configuration %d times, want %d", s.uploads, uploads)
				}
				if want := (Target{test.model, test.code, Status{dirty, len(old), "20001206", "231247"}, len(test.data)}); asked != want {
					t.Errorf("the question has %+v, want %+v", asked, want)
				}
				if want := (Status{false, len(test.data), "20001206", "231247"}); status != want {
					t.Errorf("the new status is %+v, want %+v", status, want)
				}
				if got := slices.Compact(stages); !slices.Equal(got, want) || sent != len(test.data) {
					t.Errorf("the stages are %v, and the last progress is %d bytes", got, sent)
				}
				checkLog(t, log.String(), filepath.Dir(path), test.data)
				checkLog(t, log.String(), filepath.Dir(path), []byte("RU890 V1.0"))
			})
		})
	}
}

// TestWriteRefused catches a write command after a failed check, with a backup and
// without one.
func TestWriteRefused(t *testing.T) {
	color := example(t, "ru970-example.ccf")
	for _, test := range []struct {
		name  string
		model Model
		data  []byte
		want  error // Nil when there is no error value for it.
		saves bool  // The fault is in the backup.
		// set changes the remote before the write. It gets the path of the backup.
		set func(t *testing.T, s *sim, path string)
		// confirm runs during the question. Nil says yes.
		confirm func(s *sim, cancel func()) bool
	}{
		{name: "model of another code", model: RU940, data: color},
		{name: "too large", model: RU970, data: extend(bytes.Clone(color), 5667*1024)},
		{name: "file with a wrong checksum", model: RU970, data: append(bytes.Clone(color[:len(color)-1]), ^color[len(color)-1])},
		{name: "remote of another code", model: RU970, data: color, want: ErrModel, set: func(_ *testing.T, s *sim, _ string) { s.code = "0x20001" }},
		{name: "existing backup path", model: RU970, data: color, want: fs.ErrExist, saves: true, set: func(t *testing.T, _ *sim, path string) {
			if err := os.WriteFile(path, []byte("the edited file"), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "file at the backup path during the read", model: RU970, data: color, want: fs.ErrExist, saves: true, set: func(t *testing.T, s *sim, path string) {
			s.onCommand = func(command string) {
				if command != "ul ccf" {
					return
				}
				if err := os.WriteFile(path, []byte("the edited file"), 0o600); err != nil {
					t.Error(err)
				}
			}
		}},
		{name: "backup for a larger model", model: RU970, data: color, saves: true, set: func(t *testing.T, s *sim, _ string) {
			s.file = newFile(t, ccf.CapabilityColor, 5667*1024)
		}},
		{name: "change on the remote after the backup", model: RU970, data: color, want: ErrChanged, saves: true, set: func(_ *testing.T, s *sim, _ string) {
			s.onCommand = func(command string) { s.dirty = s.dirty || command == "q ccf" && s.uploads == 1 }
		}},
		{name: "another remote after the confirmation", model: RU970, data: color, want: ErrChanged, confirm: func(s *sim, _ func()) bool {
			s.file = s.file[1:]
			return true
		}},
		{name: "another code after the confirmation", model: RU970, data: color, want: ErrModel, confirm: func(s *sim, _ func()) bool {
			s.code = "0x60001"
			return true
		}},
		{name: "change on the remote during the question", model: RU970, data: color, want: ErrChanged, confirm: func(s *sim, _ func()) bool {
			s.dirty = true
			return true
		}},
		{name: "declined", model: RU970, data: color, want: ErrDeclined, confirm: func(*sim, func()) bool { return false }},
		{name: "cancelled during the question", model: RU970, data: color, want: context.Canceled, confirm: func(_ *sim, cancel func()) bool {
			cancel()
			return true
		}},
	} {
		for _, backup := range []bool{true, false} {
			if test.saves && !backup {
				continue
			}
			t.Run(fmt.Sprintf("%s, backup %t", test.name, backup), func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					s := newSim(newFile(t, ccf.CapabilityColor, 500), ccf.CapabilityColor)
					path := filepath.Join(t.TempDir(), "backup.ccf")
					if test.set != nil {
						test.set(t, s, path)
					}
					ctx, cancel := context.WithCancel(t.Context())
					defer cancel()
					log := &Log{}
					r := &Remote{port: s, log: log}
					_, err := r.Write(ctx, test.data, test.model, noStage, func(Target) (string, bool) {
						yes := test.confirm == nil || test.confirm(s, cancel)
						if !backup {
							return "", yes
						}
						return path, yes
					})
					var uncertain *UncertainError
					if err == nil || errors.As(err, &uncertain) || test.want != nil && !errors.Is(err, test.want) {
						t.Errorf("the error is %v", err)
					}
					if s.downloads != 0 {
						t.Errorf("the write command went out %d times", s.downloads)
					}
					if got, err := os.ReadFile(path); errors.Is(test.want, fs.ErrExist) && string(got) != "the edited file" {
						t.Errorf("the edited file was replaced (%v)", err)
					}
					checkLog(t, log.String(), filepath.Dir(path), test.data)
				})
			})
		}
	}
}

// TestWriteUncertain catches a failure after the write command that looks like a
// success or like no change, a second write command, and a cancellation that
// leaves half a configuration. The last part catches a Restore or a SendAgain that
// needs a readable configuration in the remote.
func TestWriteUncertain(t *testing.T) {
	color := example(t, "ru970-example.ccf")
	for _, test := range []struct {
		name string
		set  func(s *sim)
		want error
		log  string
	}{
		{"lost ACK", func(s *sim) { s.mute = 3 }, errTimeout, "sent 2048 of 6090 bytes"},
		{"disconnect", func(s *sim) { s.unplugAt = 3 }, ErrLost, "sent 2048 of 6090 bytes"},
		{"silence after the end mark", func(s *sim) { s.silentEnd = true }, errTimeout, "sent 6090 of 6090 bytes"},
		{"restart without the text", func(s *sim) { s.noText = true }, errTimeout, `restart "_APP,440000[11],App V4.85 `},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				old := newFile(t, ccf.CapabilityColor, 500)
				s := newSim(old, ccf.CapabilityColor)
				test.set(s)
				path := filepath.Join(t.TempDir(), "backup.ccf")
				log := &Log{}
				_, err := (&Remote{port: s, log: log}).Write(t.Context(), color, RU970, noStage, backUpTo(path))
				var uncertain *UncertainError
				if !errors.As(err, &uncertain) || uncertain.Backup != path || !errors.Is(err, test.want) {
					t.Errorf("the error is %v", err)
				}
				if s.downloads != 1 {
					t.Errorf("the write command went out %d times", s.downloads)
				}
				if !strings.Contains(log.String(), test.log) {
					t.Errorf("the log does not hold %q:\n%s", test.log, log)
				}
				checkLog(t, log.String(), filepath.Dir(path), color)

				s = newSim(nil, ccf.CapabilityColor)
				s.damagedState = true
				if _, err := (&Remote{port: s, log: log}).Restore(t.Context(), RU970, path, noStage, yes); err != nil {
					t.Fatalf("restore: %v\n%s", err, log)
				}
				if !bytes.Equal(s.file, old) || s.downloads != 1 {
					t.Errorf("after %d commands, the remote does not have the backup", s.downloads)
				}

				s = newSim(nil, ccf.CapabilityColor)
				s.damagedState = true
				if _, err := (&Remote{port: s, log: log}).SendAgain(t.Context(), color, RU970, noStage, yes); err != nil {
					t.Fatalf("send again: %v\n%s", err, log)
				}
				if !bytes.Equal(s.file, color) || s.downloads != 1 {
					t.Errorf("after %d commands, the remote does not have the file", s.downloads)
				}
			})
		})
	}
}

// TestWriteCancelledLate catches a cancellation that leaves half a configuration
// in the remote.
func TestWriteCancelledLate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		color := example(t, "ru970-example.ccf")
		s := newSim(newFile(t, ccf.CapabilityColor, 500), ccf.CapabilityColor)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		log := &Log{}
		_, err := (&Remote{port: s, log: log}).Write(ctx, color, RU970, func(stage Stage, done, _ int) {
			if stage == Sending && done > 0 {
				cancel()
			}
		}, backUpTo(filepath.Join(t.TempDir(), "backup.ccf")))
		if err != nil || !bytes.Equal(s.file, color) {
			t.Errorf("the error is %v, and the log is:\n%s", err, log)
		}
	})
}

// TestRestoreRefused catches a write command to another remote, without a
// confirmation, or with a damaged backup.
func TestRestoreRefused(t *testing.T) {
	color := example(t, "ru970-example.ccf")
	damaged := bytes.Clone(color)
	damaged[100] ^= 1
	for _, test := range []struct {
		name    string
		file    []byte
		code    uint32
		want    error // Nil when there is no error value for it.
		confirm func(s *sim) bool
	}{
		{"damaged backup", damaged, ccf.CapabilityColor, nil, func(*sim) bool { return true }},
		{"remote of another code", color, ccf.CapabilityGrey, ErrModel, func(*sim) bool { return true }},
		{"another code after the confirmation", color, ccf.CapabilityColor, ErrModel, func(s *sim) bool {
			s.code = "0x20001"
			return true
		}},
		{"declined", color, ccf.CapabilityColor, ErrDeclined, func(*sim) bool { return false }},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "backup.ccf")
				if err := os.WriteFile(path, test.file, 0o600); err != nil {
					t.Fatal(err)
				}
				s := newSim(nil, test.code)
				_, err := (&Remote{port: s, log: &Log{}}).Restore(t.Context(), RU970, path, noStage, func(Target) bool { return test.confirm(s) })
				if err == nil || test.want != nil && !errors.Is(err, test.want) || s.downloads != 0 {
					t.Errorf("the error is %v, and the write command went out %d times", err, s.downloads)
				}
			})
		})
	}
}
