package document

import (
	"testing"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// Change one colour of a button and save, to catch a change to the packed
// colours of its background or of the other states.
func TestChangeOneColour(t *testing.T) {
	d := openExample(t)
	tv := d.format.(*classic).file.Header.FirstDevice
	d.Show(idOf(tv), idOf(tv.FirstPanel))
	d.SelectControl(0)
	want := tv.FirstPanel.Children[0].Button.States
	ink := (want[ccf.ActiveSelected].Colors.Foreground() + 1) % 4
	want[ccf.ActiveSelected].Colors.Raw = want[ccf.ActiveSelected].Colors.Raw&^3 | uint32(ink)

	const pressed = 1
	d.SetColour(d.Selected(), pressed, true, int(ink))
	data, err := d.Encode()
	if err != nil {
		t.Fatal(err)
	}
	saved, err := ccf.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	for i, got := range saved.Header.FirstDevice.FirstPanel.Children[0].Button.States {
		if got.Colors != want[i].Colors {
			t.Errorf("state %d has the colours %#x, want %#x", i, got.Colors.Raw, want[i].Colors.Raw)
		}
	}
}
