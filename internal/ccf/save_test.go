package ccf

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestSaveLongerLabel catches a stale offset, a split shared record and an
// unrelated change after a label moves later records.
func TestSaveLongerLabel(t *testing.T) {
	const label = "Play the disc from the start"
	f := decodeExample(t)
	path := filepath.Join(t.TempDir(), "copy.ccf")
	if err := f.Save(path, nil); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, f.data) {
		t.Errorf("an unchanged copy differs from the source (%v)", err)
	}

	play := f.Header.FirstDevice.Next.FirstPanel.Children[0].Button
	play.Name = &String{Raw: []byte(label)}
	if err := f.Save(path, nil); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	want := string(readTestdata(t, "ru940-example.expected.txt"))
	want = strings.Replace(want, `name="Play"`, `name="`+label+`"`, 1)
	if got, want := withoutOffsets(dump(saved, data)), withoutOffsets(want); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// TestSaveNoFirstCRCPos catches a refusal of a file with 0 as the first CRC
// position, as an RU890 can send it, and a save that changes the 0.
func TestSaveNoFirstCRCPos(t *testing.T) {
	data := readTestdata(t, "ru940-example.ccf")
	clear(data[firstCRCPos : firstCRCPos+4])
	end := len(data) - crcSize
	binary.BigEndian.PutUint16(data[end:], CRC16(data[:end]))
	f, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if f.ComputeCRC() != f.StoredCRC {
		t.Errorf("the computed CRC is 0x%04x, not 0x%04x", f.ComputeCRC(), f.StoredCRC)
	}
	if got, err := f.encode(); err != nil || !bytes.Equal(got, data) {
		t.Errorf("an unchanged file differs from the source (%v)", err)
	}
}

// TestSaveMixedRoutes catches the loss of an extender ID, and of any other
// route, channel, colour or image, when a person edits a colour file.
func TestSaveMixedRoutes(t *testing.T) {
	original := readTestdata(t, "ru970-example.ccf")
	f, err := Decode(original)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := f.Encode(); err != nil || !bytes.Equal(got, original) {
		t.Errorf("an unchanged copy differs from the source (%v)", err)
	}

	projector := f.Header.FirstDevice.Next
	projector.FirstPanel.Children[0].Button.Name = &String{Raw: []byte("Switch the lamp on")}
	projector.RFExtender = 4
	path := filepath.Join(t.TempDir(), "copy.ccf")
	if err := f.Save(path, nil); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	want := string(readTestdata(t, "ru970-example.expected.txt"))
	want = strings.Replace(want, `size=63x31 name="Lamp on"`, `size=63x31 name="Switch the lamp on"`, 1)
	want = regexp.MustCompile(`(name="Projector".*rfExtender=)1`).ReplaceAllString(want, "${1}4")
	if got, want := withoutOffsets(dump(saved, data)), withoutOffsets(want); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// TestSaveOtherGreyForms catches a header of the wrong size after an edit of an
// file without timers, and a lost or doubled prefix, which damages every infrared code of
// a TSU2000 file.
func TestSaveOtherGreyForms(t *testing.T) {
	const label = "Play the disc from the start"
	example := string(readTestdata(t, "ru940-example.expected.txt"))
	example = strings.Replace(example, `name="Play"`, `name="`+label+`"`, 1)
	for _, form := range []struct {
		name  string
		first int // The offset of the first record.
		set   func(f *File)
		want  func(dump string) string
	}{
		{"early", 70, func(f *File) {
			f.Header.Capability, f.Header.attrPos, f.Header.ReservedTail = earlyCapability, plainHeaderAttrPos, make([]byte, 2)
		}, func(dump string) string {
			return strings.NewReplacer("capability=0x00020001 attrPos=64", "capability=0x00000001 attrPos=60", "timers=true", "timers=false").Replace(dump)
		}},
		{"UDB without timers", 70, func(f *File) {
			f.Header.Capability, f.Header.attrPos, f.Header.ReservedTail = CapabilityTSU2000, plainHeaderAttrPos, make([]byte, 2)
		}, func(dump string) string {
			return strings.NewReplacer("capability=0x00020001 attrPos=64", "capability=0x00060001 attrPos=60", "udb=false", "udb=true", "bytes=152 code=", "bytes=158 code=0000 0000 0000 ").Replace(dump)
		}},
		{"UDB", 76, func(f *File) {
			f.Header.Capability = CapabilityTSU2000
			f.Header.FirstDevice.Next.FirstPanel.Children[0].Button.Actions.Actions[0].IRCode.Prefix = []byte{1, 2, 3, 4, 5, 6}
		}, func(dump string) string {
			dump = strings.NewReplacer("capability=0x00020001", "capability=0x00060001", "udb=false", "udb=true", "bytes=152 code=", "bytes=158 code=0000 0000 0000 ").Replace(dump)
			return regexp.MustCompile(`(ir IRCode#4@.* code=)0000 0000 0000`).ReplaceAllString(dump, "${1}0102 0304 0506")
		}},
	} {
		t.Run(form.name, func(t *testing.T) {
			f := decodeExample(t)
			form.set(f)
			data, err := f.Encode()
			if err != nil {
				t.Fatal(err)
			}
			if f, err = Decode(data); err != nil {
				t.Fatal(err)
			}
			f.Header.FirstDevice.Next.FirstPanel.Children[0].Button.Name = &String{Raw: []byte(label)}
			if data, err = f.Encode(); err != nil {
				t.Fatal(err)
			}
			saved, err := Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if !saved.starts[form.first] {
				t.Errorf("no record starts at %d, and the header has %d bytes", form.first, saved.Header.Length)
			}
			if got, want := withoutOffsets(dump(saved, data)), withoutOffsets(form.want(example)); got != want {
				t.Errorf("got:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

// withoutOffsets removes the values that move with the records. The object
// numbers stay, and they repeat only for a shared object.
func withoutOffsets(dump string) string {
	dump = regexp.MustCompile(`(?m)^(file|crc|header models).*\n`).ReplaceAllString(dump, "")
	return regexp.MustCompile(`(#\d+)@\d+`).ReplaceAllString(dump, "$1")
}

// TestSaveInvalidEdit catches a failed save that damages the previous file.
func TestSaveInvalidEdit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "existing.ccf")
	previous := []byte("previous content")
	if err := os.WriteFile(path, previous, 0o600); err != nil {
		t.Fatal(err)
	}
	f := decodeExample(t)
	f.Header.FirstDevice.Next.FirstPanel.Children = nil
	if err := f.Save(path, nil); err == nil {
		t.Fatal("a file with a dangling alias was saved")
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, previous) {
		t.Errorf("the previous file is now %q (%v)", got, err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Errorf("got %d files, want 1 (%v)", len(entries), err)
	}
}

// TestSaveAfterOutsideChange catches a save that overwrites the work of another
// program.
func TestSaveAfterOutsideChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shared.ccf")
	outside := []byte("the work of another program")
	if err := os.WriteFile(path, outside, 0o600); err != nil {
		t.Fatal(err)
	}
	f := decodeExample(t)
	if err := f.Save(path, f.data); !errors.Is(err, ErrChanged) {
		t.Errorf("got the error %v", err)
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, outside) {
		t.Errorf("the file is now %q (%v)", got, err)
	}
}

// TestSaveReadOnlyFile catches a save that replaces a file that the person
// protected.
func TestSaveReadOnlyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "protected.ccf")
	protected := []byte("protected content")
	if err := os.WriteFile(path, protected, 0o400); err != nil {
		t.Fatal(err)
	}
	if err := decodeExample(t).Save(path, nil); !errors.Is(err, ErrReadOnly) {
		t.Errorf("got the error %v", err)
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, protected) {
		t.Errorf("the file is now %q (%v)", got, err)
	}
}
