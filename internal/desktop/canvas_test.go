package desktop

import (
	"image"
	"os"
	"testing"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/panel"
)

// Select a nested button after zoom to catch edits targeting the wrong object.
// The positions come from ru940-example.expected.txt: the frames at 8,60 and
// 12,40 and Mute at 5,7 with a size of 70x30.
func TestSelectNestedButtonAfterZoom(t *testing.T) {
	data, err := os.ReadFile("../ccf/testdata/ru940-example.ccf")
	if err != nil {
		t.Fatal(err)
	}
	file, err := ccf.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	controls := panel.Place(file.Header.FirstDevice.FirstPanel)
	origin := image.Pt(300, 41)
	for _, pixel := range []int{1, 5} {
		for _, c := range []struct {
			x, y, offset int // offset is a device pixel in the native pixel.
			want         string
		}{
			{25, 107, 0, "Mute"},
			{94, 136, pixel - 1, "Mute"},
			{24, 107, pixel - 1, "Inner"},
			{95, 136, 0, "Inner"},
			{94, 137, 0, "Inner"},
			{19, 100, pixel - 1, "Keys"},
		} {
			at := origin.Add(image.Pt(c.x*pixel+c.offset, c.y*pixel+c.offset))
			got := "nothing"
			if i := controlAt(controls, at, origin, pixel); i >= 0 {
				if child := controls[i].Child; child.Button != nil {
					got = child.Button.Name.Text()
				} else {
					got = child.Frame.Name.Text()
				}
			}
			if got != c.want {
				t.Errorf("at %d,%d with %d device pixels: got %s, want %s", c.x, c.y, pixel, got, c.want)
			}
		}
	}
}
