// Package panel draws a panel as the RU940 shows it, in native pixels.
package panel

import (
	"image"
	"image/color"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// Limit is the number of controls that Place returns at most. A frame can have
// several parents, so a small hostile file can place one button billions of
// times.
const Limit = 2048

// Bounds is the screen of the RU940.
var Bounds = image.Rect(0, 0, ccf.PanelWidth, ccf.PanelHeight)

// Greys holds the four levels of the screen, as Tonto shows them.
var Greys = color.Palette{color.Gray{Y: 0}, color.Gray{Y: 80}, color.Gray{Y: 176}, color.Gray{Y: 255}}

// Control is one appearance of a frame or a button. The same Child appears
// more than once when its frame has several parents.
type Control struct {
	Child   *ccf.Child
	Bounds  image.Rectangle // In panel coordinates.
	Visible image.Rectangle // The part of Bounds inside every container.
}

// Place lists the controls of a panel from the bottom to the top. Each frame
// comes before its children.
func Place(p *ccf.Panel) []Control {
	var placed []Control
	var walk func(children []ccf.Child, origin image.Point, clip image.Rectangle)
	walk = func(children []ccf.Child, origin image.Point, clip image.Rectangle) {
		for i := range children {
			child := &children[i]
			if len(placed) == Limit {
				return
			}
			if child.Frame == nil && child.Button == nil {
				continue
			}
			at := origin.Add(image.Pt(int(child.X), int(child.Y)))
			bounds := image.Rectangle{Min: at, Max: at.Add(size(child))}
			visible := bounds.Intersect(clip)
			placed = append(placed, Control{child, bounds, visible})
			if child.Frame != nil {
				walk(child.Frame.Children, at, visible)
			}
		}
	}
	walk(p.Children, image.Point{}, Bounds)
	return placed
}

// size returns the size on the screen. An image overrides the stored size.
func size(child *ccf.Child) image.Point {
	var icon *ccf.Icon
	var width, height uint16
	if f := child.Frame; f != nil {
		icon, width, height = f.Icon, f.Width, f.Height
	} else {
		b := child.Button
		icon, width, height = b.States[State(b, false)].Icon, b.Width, b.Height
	}
	if icon != nil {
		width, height = icon.Width, icon.Height
	}
	return image.Pt(int(width), int(height))
}

// State returns the index in b.States that the screen shows.
func State(b *ccf.Button, pressed bool) int {
	active := b.Actions != nil && len(b.Actions.Actions) > 0
	switch {
	case active && pressed:
		return ccf.ActiveSelected
	case active:
		return ccf.ActiveUnselected
	case pressed:
		return ccf.InactiveSelected
	}
	return ccf.InactiveUnselected
}

// At returns the index of the topmost control at a point, or -1.
func At(controls []Control, p image.Point) int {
	for i := len(controls) - 1; i >= 0; i-- {
		if p.In(controls[i].Visible) {
			return i
		}
	}
	return -1
}

// Points returns the size of a stored font, or 0 when the label is hidden.
func Points(font uint8) int {
	switch {
	case font == 0:
		return 0
	case font <= 6:
		return 6 + 2*int(font)
	}
	return 8 // As Tonto does for an unknown size.
}

// Draw returns the screen with the controls from Place. Each pixel is a level
// from 0 (black) to 3 (white).
func Draw(controls []Control, pressed bool) *image.Paletted {
	d := drawer{screen: image.NewPaletted(Bounds, Greys), pixels: map[*ccf.Icon][]uint8{}, labels: labels{}}
	d.fill(Bounds, 3)
	for _, c := range controls {
		if c.Visible.Empty() {
			continue
		}
		if f := c.Child.Frame; f != nil {
			d.control(c, f.Icon, f.Colors, f.Name, f.Font)
		} else {
			b := c.Child.Button
			state := b.States[State(b, pressed)]
			d.control(c, state.Icon, state.Colors, b.Name, b.Font)
		}
	}
	return d.screen
}

type drawer struct {
	screen *image.Paletted
	pixels map[*ccf.Icon][]uint8
	labels labels
}

func (d *drawer) control(c Control, icon *ccf.Icon, colors ccf.Color, name *ccf.String, font uint8) {
	d.fill(c.Visible, colors.Background())
	if icon != nil {
		d.icon(c, icon)
	}
	if points := Points(font); name != nil && points > 0 {
		clip := d.screen.SubImage(c.Visible).(*image.Paletted)
		d.labels.draw(clip, c.Bounds, name.Text(), points, Greys[colors.Foreground()])
	}
}

func (d *drawer) fill(r image.Rectangle, level uint8) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		row := d.screen.Pix[d.screen.PixOffset(r.Min.X, y):][:r.Dx()]
		for x := range row {
			row[x] = level
		}
	}
}

// icon draws an image from the top left corner. An image that cannot be read
// leaves the background, and the properties show the reason.
func (d *drawer) icon(c Control, icon *ccf.Icon) {
	pixels, ok := d.pixels[icon]
	if !ok {
		pixels, _ = icon.Pixels()
		d.pixels[icon] = pixels
	}
	if pixels == nil {
		return
	}
	width := int(icon.Width)
	r := image.Rect(0, 0, width, int(icon.Height)).Add(c.Bounds.Min).Intersect(c.Visible)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		from := (y-c.Bounds.Min.Y)*width - c.Bounds.Min.X
		copy(d.screen.Pix[d.screen.PixOffset(r.Min.X, y):], pixels[from+r.Min.X:from+r.Max.X])
	}
}
