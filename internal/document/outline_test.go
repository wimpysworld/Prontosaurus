package document

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"slices"
	"testing"

	"github.com/wimpysworld/Prontosaurus/internal/xcf"
)

// Button places of a Professional file: a drawn button selects another button
// than the one that the file has for its identifier. A new file has each key.
// The test changes the type in its archive comment, and in that of the version
// 4.1 example, because an RC9001 file has only that version.
func TestProfessionalKeyPlaces(t *testing.T) {
	names := map[string]string{ // By the sign of a drawn key.
		"power": "Power", "up": "Page up", "down": "Page down", "plus": "Volume up", "minus": "Volume down",
		"pgup": "Channel up", "pgdn": "Channel down", "mute": "Mute", "menu": "Menu", "home": "Home",
		"book": "Guide", "info": "Info", "undo": "Back", "tup": "Cursor up", "tdown": "Cursor down",
		"tleft": "Cursor left", "tright": "Cursor right", "dotc": "OK",
	}
	modern, err := xcf.New("9800")
	if err != nil {
		t.Fatal(err)
	}
	old, err := os.ReadFile("../pcf/testdata/pro41-example.xcf")
	if err != nil {
		t.Fatal(err)
	}
	// retyped returns a file with another type. The comment is at the end of an
	// archive, after its length, and it starts with the type.
	retyped := func(data []byte, from, to string) []byte {
		at := bytes.LastIndex(data, []byte("Type:"+from))
		out := slices.Concat(data[:at], []byte("Type:"+to), data[at+len("Type:"+from):])
		binary.LittleEndian.PutUint16(out[at-2:], uint16(len(out)-at)) //nolint:gosec // A comment is short.
		return out
	}
	for _, c := range []struct {
		typ  string
		data []byte
	}{
		{"9300", retyped(modern, "9800", "9300")},
		{"9400", retyped(modern, "9800", "9400")},
		{"9600", retyped(modern, "9800", "9600")},
		{"9800", modern},
		{"TSW9500", retyped(modern, "9800", "TSW9500")},
		{"9001", retyped(old, "9600", "9001")},
	} {
		t.Run(c.typ, func(t *testing.T) {
			file, err := start(c.data)
			if err != nil {
				t.Fatal(err)
			}
			var d Document
			d.Open(file)
			places, keys, selected := d.Outline().Keys, d.HardKeys(), 0
			for _, place := range places {
				want := names[place.Sign]
				if place.Sign == "bar" { // The firm keys count from the left.
					number := 1
					for _, other := range places {
						if other.Sign == "bar" && other.Shape.Bounds().Min.X < place.Shape.Bounds().Min.X {
							number++
						}
					}
					want = fmt.Sprintf("Firm key %d", number)
				}
				// The canvas finds the key of a place in the same way.
				i := slices.IndexFunc(keys, func(k HardKey) bool { return k.ID == place.ID })
				if i < 0 {
					if c.typ != "9001" {
						t.Errorf("the file has no key %d for %q", place.ID, want)
					}
					continue
				}
				d.SelectList(keys[i].List)
				if got, _ := d.Key(); got.ID != place.ID || got.Name != want {
					t.Errorf("the drawn key %q selects key %d, %q", want, got.ID, got.Name)
				}
				selected++
			}
			if selected == 0 {
				t.Error("the drawing has no key of the file")
			}
		})
	}
}
