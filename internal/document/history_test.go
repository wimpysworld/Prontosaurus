package document

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// Undo a series of mixed edits to catch an inverse that leaves the file
// different from the original. A Pronto NG file changes some records in their
// place, and only when they have one user, so this visits every list.
func TestUndoMixedEdits(t *testing.T) {
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewGray(image.Rect(0, 0, 10, 3))); err != nil {
		t.Fatal(err)
	}
	picturePath := filepath.Join(t.TempDir(), "new.png")
	if err := os.WriteFile(picturePath, picture.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	const hex = "0000 006D 0001 0000 0010 0020"

	for _, path := range []string{
		"../ccf/testdata/ru940-example.ccf", "../ccf/testdata/ru970-example.ccf", "../pcf/testdata/ng-example.pcf",
	} {
		t.Run(filepath.Base(path), func(t *testing.T) {
			original, err := os.ReadFile(path) //nolint:gosec // The test has the path.
			if err != nil {
				t.Fatal(err)
			}
			c, err := Load(path)
			if err != nil {
				t.Fatal(err)
			}
			var d Document
			d.Open(c)
			encode := func() []byte {
				t.Helper()
				data, err := d.Encode()
				if err != nil {
					t.Fatal(err)
				}
				return data
			}
			if !bytes.Equal(encode(), original) {
				t.Fatal("the file changed before an edit")
			}

			var from, to []Selection
			step := func(edit func()) {
				before, edits := d.Selection, d.Edits
				edit()
				if d.Edits != edits {
					from, to = append(from, before), append(to, d.Selection)
				}
			}
			ok := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			_, classicFile := d.format.(*classic)
			editList := func() {
				list := d.Actions()
				if list.IsZero() || d.HasSystemFunction() {
					return
				}
				if len(d.Steps(list)) > 0 {
					step(func() { d.SetStep(list, 0, NewStep(KindWait)) })
					if classicFile {
						step(func() { ok(d.SetCommand(list, 0, NewStep(KindIRCode), hex)) })
					}
				}
				step(func() { d.InsertStep(list, 0, NewStep(KindWait)) })
				if last := len(d.Steps(list)) - 1; last > 0 {
					step(func() { d.MoveStep(list, 0, last) })
				}
				step(func() { d.RemoveStep(list, 0) })
			}
			editButton := func(control, button ID) {
				at, size := d.Bounds(control)
				step(func() { ok(d.Rename(button, d.Name(button)+"x")) })
				step(func() {
					d.Drag(control, at.Add(image.Pt(1, 0)))
					d.Drag(control, at.Add(image.Pt(1, 1)))
				})
				step(func() { d.Resize(control, size.Sub(image.Pt(1, 2))) })
				if classicFile {
					use, err := d.ImportImage(button, false)(picturePath)
					ok(err)
					step(use)
					step(func() { d.RemoveImage(button, false) })
					step(func() { d.RemoveImage(button, true) })
				}
				editList()
			}
			for _, r := range d.Rows {
				if !r.Selectable() {
					continue
				}
				d.Show(r.Device, r.Panel)
				for i := range d.Controls {
					d.SelectControl(i)
					if button := d.Button(); !button.IsZero() {
						editButton(d.Selected(), button)
					}
				}
				if device := d.ShownDevice(); !device.IsZero() {
					if r, ok := d.Radio(device); ok {
						step(func() { d.SetRadioExtender(device, r.Extender%16+1) })
					}
					for i := range 1 + len(d.HardKeys()) {
						d.SelectList(i)
						editList()
					}
				}
			}
			edited := encode()
			if bytes.Equal(edited, original) {
				t.Fatal("the edits did not change the file")
			}

			for i := len(from) - 1; i >= 0; i-- {
				d.Undo()
				if !reflect.DeepEqual(d.Selection, from[i]) {
					t.Fatalf("undo of edit %d selects %+v, want %+v", i, d.Selection, from[i])
				}
			}
			if d.CanUndo() || d.Changed {
				t.Errorf("after every undo: CanUndo is %t and Changed is %t", d.CanUndo(), d.Changed)
			}
			if !bytes.Equal(encode(), original) {
				t.Error("undo of every edit does not give the original file")
			}
			for i := range to {
				d.Redo()
				if !reflect.DeepEqual(d.Selection, to[i]) {
					t.Fatalf("redo of edit %d selects %+v, want %+v", i, d.Selection, to[i])
				}
			}
			if d.CanRedo() || !bytes.Equal(encode(), edited) {
				t.Error("redo of every edit does not give the edited file")
			}
		})
	}
}

// Undo past a save to catch a changed marker that hides unsaved work.
func TestUndoPastSave(t *testing.T) {
	d := openExample(t)
	devices, _ := d.Devices()
	panels, _ := d.Panels(devices[1])
	buttons, _ := d.Buttons(panels[0])
	rename := func(name string) {
		t.Helper()
		if err := d.Rename(buttons[0], name); err != nil {
			t.Fatal(err)
		}
	}
	changed := func(when string, want bool) {
		t.Helper()
		if d.Changed != want {
			t.Errorf("%s: Changed is %t, want %t", when, d.Changed, want)
		}
	}
	rename("A")
	rename("B")
	d.Saved(d.Path, d.Edits, nil)
	changed("after the save", false)
	d.Undo()
	changed("after an undo past the save", true)
	d.Redo()
	changed("after a redo to the save", false)
	d.Undo()
	rename("C") // The history has the length that it had at the save.
	changed("after another edit", true)
	if d.CanRedo() {
		t.Error("the new edit did not remove the redo steps")
	}
}
