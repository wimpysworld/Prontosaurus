package document

import (
	"bytes"
	"image"
	"slices"
	"testing"
)

// Move a selection that holds a frame and one of its buttons to catch a button
// that moves twice.
func TestMoveFrameWithItsButton(t *testing.T) {
	d := openExample(t)
	original, err := d.Encode()
	if err != nil {
		t.Fatal(err)
	}
	devices, _ := d.Devices()
	tv := devices[slices.IndexFunc(devices, func(id ID) bool { return d.Name(id) == "TV" })]
	panels, _ := d.Panels(tv)
	d.Show(tv, panels[0])

	places := func() (screen, stored [3]image.Point) {
		for n, name := range [3]string{"Keys", "Inner", "Mute"} {
			i := slices.IndexFunc(d.records(d.SelectedControls()), func(id ID) bool { return d.Name(id) == name })
			if i < 0 {
				t.Fatalf("%s is not selected", name)
			}
			c := d.Controls[d.SelectedControls()[i]]
			screen[n] = c.Bounds.Min
			stored[n], _ = d.Bounds(recordOf(c))
		}
		return screen, stored
	}
	d.SelectControls([]int{3, 1, 2}) // Power is first on the panel.
	screen, stored := places()
	by := image.Pt(5, -20)
	if err := d.MoveBy(by); err != nil {
		t.Fatal(err)
	}
	after, kept := places()
	for n := range screen {
		if after[n] != screen[n].Add(by) {
			t.Errorf("control %d is at %v on the screen, want %v", n, after[n], screen[n].Add(by))
		}
	}
	if kept[1] != stored[1] || kept[2] != stored[2] {
		t.Errorf("the stored positions in the frame are %v, want %v", kept[1:], stored[1:])
	}

	d.Undo()
	if data, err := d.Encode(); err != nil || !bytes.Equal(data, original) || d.CanUndo() {
		t.Errorf("one undo does not give the original file: %v", err)
	}
}
