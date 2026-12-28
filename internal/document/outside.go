package document

import (
	"image"
	"image/draw"
	"slices"

	"github.com/wimpysworld/Prontosaurus/internal/panel"
)

// crosses reports whether a control is on the screen and outside it.
func crosses(c panel.Control, screen image.Rectangle) bool {
	return c.Bounds.Overlaps(screen) && !c.Bounds.In(screen)
}

// Outside returns the controls that cross the edge of the screen, with what is in
// them, and their places. The image is nil when there is none, and its bounds are on
// the panel. It goes no further than one screen from the edge, because a file can
// have a control of any size.
func (d *Document) Outside() (out *image.RGBA, places []image.Rectangle) {
	screen := d.Screen.Rect
	if !slices.ContainsFunc(d.Controls, func(c panel.Control) bool { return crosses(c, screen) }) {
		return nil, nil
	}
	size := screen.Size()
	most := image.Rectangle{Min: screen.Min.Sub(size), Max: screen.Max.Add(size)}
	// Visible becomes what the containers leave of a control without the edge.
	controls, reach := slices.Clone(d.Controls), image.Rectangle{}
	clips := []image.Rectangle{most}
	inside := -1 // The depth of the control around the present one that crosses.
	for i := range controls {
		c := &controls[i]
		clips = clips[:c.Depth+1]
		c.Visible = c.Bounds.Intersect(clips[c.Depth])
		clips = append(clips, c.Visible)
		if inside >= 0 && c.Depth > inside {
			continue
		}
		inside = -1
		if !crosses(*c, screen) {
			c.Visible = image.Rectangle{}
			continue
		}
		inside, reach = c.Depth, reach.Union(c.Visible)
		if !c.Visible.In(screen) { // Its frame can cut that part off.
			places = append(places, c.Bounds.Intersect(most))
		}
	}

	out = image.NewRGBA(reach)
	for _, by := range []image.Point{{-1, -1}, {0, -1}, {1, -1}, {-1, 0}, {1, 0}, {-1, 1}, {0, 1}, {1, 1}} {
		by.X, by.Y = by.X*size.X, by.Y*size.Y
		// The panel draws only its screen, so the controls move there.
		moved, seen := slices.Clone(controls), false
		for i := range moved {
			c := &moved[i]
			c.Bounds, c.Visible = c.Bounds.Sub(by), c.Visible.Sub(by).Intersect(screen)
			seen = seen || !c.Visible.Empty()
		}
		if !seen {
			continue
		}
		part := d.format.draw(d.Shown, moved, d.shownPressed)
		for _, c := range moved {
			draw.Draw(out, c.Visible.Add(by), part, c.Visible.Min, draw.Src)
		}
	}
	return out, places
}
