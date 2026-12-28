package panel

import (
	"image"
	"image/color"
	"image/draw"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

// PageBounds is the screen of every Pronto NG remote.
var PageBounds = image.Rect(0, 0, 240, 320)

// PlacePage lists the items of a page from the bottom to the top. A frame only
// groups items, so it has no place of its own. Real pages also list the items of
// a frame themselves, so an item appears once, at its place in the page list.
func PlacePage(p *pcf.Page) []Control {
	var placed []Control
	onPage, seen := map[*pcf.Item]bool{}, map[*pcf.Item]bool{}
	for _, r := range p.Items {
		onPage[r.Target] = true
	}
	visits := 0 // A frame can have several parents here too.
	var walk func(items []pcf.Ref[pcf.Item], framed bool)
	walk = func(items []pcf.Ref[pcf.Item], framed bool) {
		for _, r := range items {
			if visits++; visits > Limit {
				return
			}
			i := r.Target
			switch {
			case i == nil || i.Kind == "":
			case i.Kind == pcf.ItemFrame:
				walk(i.Items, true)
			case seen[i] || framed && onPage[i]:
			default:
				seen[i] = true
				at, size := i.Position.Value, i.Size.Value
				bounds := image.Rect(at.X, at.Y, at.X+size.Width, at.Y+size.Height)
				placed = append(placed, Control{Item: i, Bounds: bounds, Visible: bounds.Intersect(PageBounds)})
			}
		}
	}
	walk(p.Items, false)
	return placed
}

// Images holds the images of a page between two calls of DrawPage. A nil image
// cannot be read.
type Images map[*pcf.Bitmap]image.Image

// DrawPage returns the screen with the controls from PlacePage. No source says
// how a remote draws. In real files an image has the size of its control, and
// its transparent parts show the page. The background shows outside the image.
func DrawPage(controls []Control, pressed bool, images Images) *image.RGBA {
	screen := image.NewRGBA(PageBounds)
	draw.Draw(screen, PageBounds, image.White, image.Point{}, draw.Src)
	text := labels{}
	for _, c := range controls {
		if c.Visible.Empty() {
			continue
		}
		i := c.Item
		ink, background, bitmap := i.TextColor.Value, i.BGColor.Value, i.BitmapNormal.Target
		if len(i.Bitmaps) > 0 {
			bitmap = i.Bitmaps[0].Target
		}
		if pressed && i.Kind == pcf.ItemButton {
			ink, background = i.TextColorPressed.Value, i.BGColorPressed.Value
			if i.BitmapPressed.Target != nil {
				bitmap = i.BitmapPressed.Target
			}
		}
		clip := screen.SubImage(c.Visible).(*image.RGBA)
		covered := image.Rectangle{Min: c.Bounds.Min, Max: c.Bounds.Min}
		if img := images.get(bitmap); img != nil {
			covered.Max = c.Bounds.Min.Add(img.Bounds().Size())
			draw.Draw(clip, covered, img, img.Bounds().Min, draw.Over)
		}
		right, below := c.Bounds, c.Bounds
		right.Min.X, below.Min.Y, below.Max.X = covered.Max.X, covered.Max.Y, min(covered.Max.X, c.Bounds.Max.X)
		for _, r := range []image.Rectangle{right, below} {
			if r.Min.X < r.Max.X && r.Min.Y < r.Max.Y {
				draw.Draw(clip, r, image.NewUniform(opaque(background)), image.Point{}, draw.Src)
			}
		}
		if font := i.Font.Value; font.Size > 0 && i.Label.Target != nil {
			label := strings.ReplaceAll(i.Label.Target.Text(), "\r\n", "\n")
			horizontal, vertical, _ := strings.Cut(i.TextAlignment.Value, " ")
			text.draw(clip, c.Bounds, label, font.Size, opaque(ink), side(horizontal), side(vertical))
		}
	}
	return screen
}

func opaque(c pcf.Color) color.RGBA { return color.RGBA{c.R, c.G, c.B, 255} }

// side returns the part of the free space before the text, in halves.
func side(alignment string) int {
	switch alignment {
	case "LEFT", "TOP":
		return 0
	case "RIGHT", "BOTTOM":
		return 2
	}
	return 1
}

func (m Images) get(b *pcf.Bitmap) image.Image {
	if b == nil {
		return nil
	}
	img, ok := m[b]
	if !ok {
		if stored, err := b.Image(); err == nil {
			img = transparent(stored, b)
		}
		m[b] = img
	}
	return img
}

// transparent applies the transparency mode of an image. The names of the modes
// are the only source for what they do.
func transparent(img image.Image, b *pcf.Bitmap) image.Image {
	r := img.Bounds()
	hidden := func(int, int) bool { return false }
	switch b.Transparency {
	case "UpperLeftTransparency":
		corner := img.At(r.Min.X, r.Min.Y)
		hidden = func(x, y int) bool { return img.At(x, y) == corner }
	case "TransparentColorIndex":
		p, ok := img.(*image.Paletted)
		if !ok {
			return img // Real files have the index on images without a palette too.
		}
		hidden = func(x, y int) bool { return int(p.ColorIndexAt(x, y)) == b.TransparentColorIndex.Value }
	case "NoTransparency":
	default:
		return img
	}
	out := image.NewNRGBA(r)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if !hidden(x, y) {
				c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
				if b.Transparency == "NoTransparency" {
					c.A = 255
				}
				out.SetNRGBA(x, y, c)
			}
		}
	}
	return out
}
