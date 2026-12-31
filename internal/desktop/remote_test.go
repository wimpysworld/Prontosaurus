package desktop

import (
	"image"
	"testing"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/panel"
)

// Hit test of a button shape: a click selects the wrong key where two shapes meet.
// The left and the right key of the RU940 are a half disc with a gap of 3 native
// pixels in the middle. Their rectangles also hold a part of the body.
func TestKeyShape(t *testing.T) {
	corner := image.Pt(37, 11)
	for _, pixel := range []int{1, 3} {
		var keys []remoteKey
		for _, p := range panel.GreyRemote.Keys {
			keys = append(keys, remoteKey{shape: p.Shape, bounds: scaled(p.Shape.Bounds(), corner, pixel), sign: p.Sign})
			keys[len(keys)-1].ID = p.ID
		}
		for _, c := range []struct{ x, y, want int }{
			{186, 460, ccf.KeyLeft},
			{188, 460, -1}, // The gap.
			{189, 460, -1},
			{191, 460, ccf.KeyRight},
			{130, 445, ccf.KeyLeft},
			{130, 480, -1}, // The body beside the curve.
			{247, 445, ccf.KeyRight},
			{247, 480, -1},
			{344, 162, -1}, // Between the two channel keys.
			{344, 157, ccf.KeyChannelUp},
			{344, 166, ccf.KeyChannelDown},
			{357, 131, -1}, // The corner of the rectangle of a round key.
		} {
			at := corner.Add(image.Pt(c.x*pixel, c.y*pixel))
			got := -1
			if i := keyAt(keys, at, corner, pixel); i >= 0 {
				got = keys[i].ID
			}
			if got != c.want {
				t.Errorf("at %d,%d with %d device pixels: got key %d, want %d", c.x, c.y, pixel, got, c.want)
			}
		}
	}
}
