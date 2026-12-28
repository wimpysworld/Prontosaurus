// Package panel draws a panel as the remote shows it, in native pixels.
package panel

import (
	"image"
	"image/color"
	"strings"

	"golang.org/x/image/font"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
	"github.com/wimpysworld/Prontosaurus/internal/xcf"
)

// Limit is the number of controls that Place returns at most. A frame can have
// several parents, so a small hostile file can place one button billions of
// times.
const Limit = 2048

// Bounds is the screen of every remote with a CCF file.
var Bounds = image.Rect(0, 0, ccf.PanelWidth, ccf.PanelHeight)

// Control is one appearance of a frame or a button. The same Child appears
// more than once when its frame has several parents.
type Control struct {
	Child   *ccf.Child      // Nil in any file that is not Classic.
	Item    *pcf.Item       // Nil in any file that is not of the Pronto NG family.
	Part    *xcf.Item       // Nil in any file that is not Professional.
	Firm    *xcf.Key        // A firm key of a Professional file, or nil. Its Part is nil.
	Bounds  image.Rectangle // In panel coordinates.
	Visible image.Rectangle // The part of Bounds inside every container.
	Depth   int             // The number of frames around it in the list. Always 0 for an Item and a firm key.
}

// Place lists the controls of a panel from the bottom to the top. Each frame
// comes before its children.
func Place(p *ccf.Panel) []Control {
	var placed []Control
	var walk func(children []ccf.Child, origin image.Point, clip image.Rectangle, depth int)
	walk = func(children []ccf.Child, origin image.Point, clip image.Rectangle, depth int) {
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
			placed = append(placed, Control{Child: child, Bounds: bounds, Visible: visible, Depth: depth})
			if child.Frame != nil {
				walk(child.Frame.Children, at, visible, depth+1)
			}
		}
	}
	walk(p.Children, image.Point{}, Bounds, 0)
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

// Draw returns the screen with the controls from Place. pressed takes an index in
// controls.
func Draw(controls []Control, pressed func(i int) bool, inColor bool) *image.Paletted {
	d := drawer{
		screen: image.NewPaletted(Bounds, Palette(inColor)), inColor: inColor,
		pixels: map[*ccf.Icon][]uint8{}, labels: labels{faces: map[int]font.Face{}}, nearest: nearest{},
	}
	const white = 3
	if inColor {
		d.fill(Bounds, greysInColors[white])
	} else {
		d.fill(Bounds, white)
	}
	for i, c := range controls {
		if c.Visible.Empty() {
			continue
		}
		if f := c.Child.Frame; f != nil {
			d.control(c, f.Icon, f.Colors, f.Name, f.Font)
		} else {
			b := c.Child.Button
			state := b.States[State(b, pressed(i))]
			d.control(c, state.Icon, state.Colors, b.Name, b.Font)
		}
	}
	return d.screen
}

type drawer struct {
	screen  *image.Paletted
	inColor bool
	pixels  map[*ccf.Icon][]uint8
	labels  labels
	nearest nearest
}

// nearest remembers the place of a colour in the palette. A label has few
// colours, and a search for each of its pixels makes a drag slow.
type nearest map[color.RGBA64]uint8

// cached is a screen that finds its colours in nearest first.
type cached struct {
	*image.Paletted
	nearest nearest
}

func (s cached) SetRGBA64(x, y int, c color.RGBA64) {
	if !image.Pt(x, y).In(s.Rect) {
		return
	}
	if index, ok := s.nearest[c]; ok {
		s.SetColorIndex(x, y, index)
		return
	}
	s.Paletted.SetRGBA64(x, y, c)
	s.nearest[c] = s.ColorIndexAt(x, y)
}

func (d *drawer) control(c Control, icon *ccf.Icon, colors ccf.Color, name *ccf.String, font uint8) {
	d.fill(c.Visible, colors.Background())
	if icon != nil {
		d.icon(c, icon)
	}
	if points := Points(font); name != nil && points > 0 {
		clip := cached{d.screen.SubImage(c.Visible).(*image.Paletted), d.nearest}
		d.labels.draw(clip, c.Bounds, strings.Map(symbol, name.Text()), points, d.screen.Palette[colors.Foreground()], 1, 1)
	}
}

func (d *drawer) fill(r image.Rectangle, index uint8) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		row := d.screen.Pix[d.screen.PixOffset(r.Min.X, y):][:r.Dx()]
		for x := range row {
			row[x] = index
		}
	}
}

// icon draws an image from the top left corner. An image that cannot be read
// leaves the background, and the properties show the reason.
func (d *drawer) icon(c Control, icon *ccf.Icon) {
	pixels, ok := d.pixels[icon]
	if !ok {
		pixels, _ = Pixels(icon, d.inColor)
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
