package document

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// reopen saves the document in memory and reads the result.
func reopen(t *testing.T, d *Document) *ccf.File {
	t.Helper()
	data, err := d.Encode()
	if err != nil {
		t.Fatal(err)
	}
	f, err := ccf.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// Delete a panel that a jump uses, and a device with a button that other buttons
// press, to catch a saved file with a dangling pointer. The undo must restore
// each link.
func TestDeleteUsedPart(t *testing.T) {
	original, err := os.ReadFile("../ccf/testdata/ru940-example.ccf")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		part func(tv *ccf.Device) Part
		uses []string // The controls with an action that needs the part.
	}{
		{"Main", func(tv *ccf.Device) Part { return Part{Device: idOf(tv), Panel: idOf(tv.FirstPanel)} }, []string{"Go to TV", "Watch DVD"}},
		{"DVD", func(tv *ccf.Device) Part { return Part{Device: idOf(tv.Next)} }, []string{"Power", "Watch DVD"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := openExample(t)
			same := func(when string) {
				t.Helper()
				if data, err := d.Encode(); err != nil || !bytes.Equal(data, original) {
					t.Errorf("%s, the file is not the original: %v", when, err)
				}
			}
			part := c.part(d.format.(*classic).file.Header.FirstDevice)
			uses := d.Uses(part)
			if len(uses) != len(c.uses) {
				t.Fatalf("the uses are %q, want one in each of %q", uses, c.uses)
			}
			for i, want := range c.uses {
				if !strings.Contains(uses[i], want) {
					t.Errorf("use %d is %q, want one in %q", i+1, uses[i], want)
				}
			}
			same("after Uses")
			if d.CanUndo() {
				t.Error("Uses is a step of the history")
			}

			if err := d.DeletePart(part); err != nil {
				t.Fatal(err)
			}
			saved := reopen(t, d)
			found, err := survey(saved)
			if err != nil {
				t.Fatal(err)
			}
			for record := range found.home {
				if nameOf(ID{record}) != nil && textOf(*nameOf(ID{record})) == c.name {
					t.Errorf("%s is still in the file", c.name)
				}
			}
			for _, o := range found.lists {
				for _, a := range o.list.Actions {
					var target any
					switch a.Type {
					case ccf.ActionButtonAlias:
						target = a.Button
					case ccf.ActionJump:
						target = a.Panel
					default:
						continue
					}
					if home := found.home[target]; home == nil || home != a.Device {
						t.Errorf("an action of %q has no target: %+v", textOf(o.button.Name), a)
					}
				}
			}

			d.Undo()
			same("after the undo")
		})
	}
}

// Edit the copy of a button with shared images to catch a change to the original.
// Power and Play share both images.
func TestEditCopiedButton(t *testing.T) {
	type content struct {
		name    string
		size    [2]uint16
		pixels  [4][]uint8
		actions []StepText
	}
	read := func(f *ccf.File, c ccf.Child) content {
		b := c.Button
		out := content{name: textOf(b.Name), size: [2]uint16{b.Width, b.Height}}
		for i, s := range b.States {
			if s.Icon != nil {
				pixels, err := s.Icon.Pixels()
				if err != nil {
					t.Fatal(err)
				}
				out.pixels[i] = pixels
			}
		}
		out.actions = (&classic{file: f}).stepTexts(idOf(&b.Actions))
		return out
	}
	d := openExample(t)
	before := reopen(t, d)
	power := read(before, before.Header.FirstDevice.FirstPanel.Children[0])
	play := read(before, before.Header.FirstDevice.Next.FirstPanel.Children[0])

	tv := d.format.(*classic).file.Header.FirstDevice
	d.Show(idOf(tv), idOf(tv.FirstPanel))
	d.SelectControl(0)
	if err := d.CopyPart(d.Part(), Slot{}); err != nil {
		t.Fatal(err)
	}
	copied := reopen(t, d)
	if got := read(copied, copied.Header.FirstDevice.FirstPanel.Children[1]); !reflect.DeepEqual(got, power) {
		t.Errorf("the copy is %+v, want %+v", got, power)
	}

	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewGray(image.Rect(0, 0, 10, 3))); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "new.png")
	if err := os.WriteFile(path, picture.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := d.Rename(d.Selected(), "Copy"); err != nil {
		t.Fatal(err)
	}
	d.Resize(d.Selected(), image.Pt(50, 60))
	use, err := d.ImportImage(d.Button(), false)(path)
	if err != nil {
		t.Fatal(err)
	}
	use()
	d.RemoveStep(d.Actions(), 0)

	after := reopen(t, d)
	panel := after.Header.FirstDevice.FirstPanel
	if got := read(after, panel.Children[1]); got.name != "Copy" || got.size != [2]uint16{50, 60} || len(got.actions) != 2 {
		t.Errorf("the edits did not reach the copy: %+v", got)
	}
	if got := read(after, panel.Children[0]); !reflect.DeepEqual(got, power) {
		t.Errorf("Power changed to %+v, want %+v", got, power)
	}
	if got := read(after, after.Header.FirstDevice.Next.FirstPanel.Children[0]); !reflect.DeepEqual(got, play) {
		t.Errorf("Play changed to %+v, want %+v", got, play)
	}
}

// Add frames inside frames to catch a file that saves, but that Load refuses.
func TestAddNestedFrames(t *testing.T) {
	d := openExample(t)
	added := 0
	for added < 2*maxNesting && d.AddPart(PartFrame) == nil {
		added++
	}
	if added < 2 || added == 2*maxNesting {
		t.Errorf("the document accepts %d frames", added)
	}
	if _, err := survey(reopen(t, d)); err != nil {
		t.Error(err)
	}
}

// TestCopyIntoFullFile catches a copy that makes a file too large to save.
func TestCopyIntoFullFile(t *testing.T) {
	c, err := Load("../pcf/testdata/ng-example.pcf")
	if err != nil {
		t.Fatal(err)
	}
	var d Document
	d.Open(c)
	d.Show(d.Device, ID{})
	if err := d.Rename(d.Device, strings.Repeat("x", 5<<20)); err != nil {
		t.Fatal(err)
	}
	copies := 0
	for copies < 3 && d.CopyPart(d.Part(), Slot{}) == nil {
		copies++
	}
	if copies < 1 || copies == 3 {
		t.Errorf("the document accepts %d copies", copies)
	}
	data, err := d.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if err := Save(data, filepath.Join(t.TempDir(), "full.pcf"), nil); err != nil {
		t.Error(err)
	}
}
