package document

import "testing"

// Change a shared width and undo it to catch an edit that reaches only one of
// the controls.
func TestSetSharedWidth(t *testing.T) {
	d := openExample(t)
	tv := d.format.(*classic).file.Header.FirstDevice
	d.Show(idOf(tv), idOf(tv.FirstPanel))
	d.SelectControls([]int{0, 1})
	controls := d.records(d.SelectedControls())
	if len(controls) != 2 {
		t.Fatalf("%d controls are selected, want 2", len(controls))
	}
	widths := func() (w [2]int) {
		for i, control := range controls {
			_, size := d.Bounds(control)
			w[i] = size.X
		}
		return w
	}
	before := widths()
	if _, same := d.Shared(AxisWidth); same || before[0] == before[1] {
		t.Fatalf("the widths are %v, want two different ones", before)
	}

	const width = 33
	if err := d.SetShared(AxisWidth, width); err != nil {
		t.Fatal(err)
	}
	if got := widths(); got != [2]int{width, width} {
		t.Errorf("the widths are %v, want %d for both", got, width)
	}
	if n, same := d.Shared(AxisWidth); n != width || !same {
		t.Errorf("the shared width is %d, %t", n, same)
	}

	d.Undo()
	if got := widths(); got != before || d.CanUndo() {
		t.Errorf("after one undo the widths are %v, want %v", got, before)
	}
	if n := len(d.SelectedControls()); n != 2 {
		t.Errorf("after the undo %d controls are selected, want 2", n)
	}
}
