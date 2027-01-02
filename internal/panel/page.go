package panel

import (
	"image"
	"image/color"
	"image/draw"
	"strings"

	"golang.org/x/image/font"

	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

// PageBounds is the screen of every Pronto NG remote.
var PageBounds = image.Rect(0, 0, 240, 320)

// PlacePage lists the items of a page from the bottom to the top. A frame only
// groups items, so it has no place of its own. Real pages also list the items of
// a frame themselves, so an item appears once, at its place in the page list.
func PlacePage(p *pcf.Page, area image.Rectangle) []Control {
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
				bounds := i.Bounds()
				placed = append(placed, Control{Item: i, Bounds: bounds, Visible: bounds.Intersect(area)})
			}
		}
	}
	walk(p.Items, false)
	return placed
}

// Images holds the images of a page between two calls of DrawPage. A nil image
// cannot be read.
type Images map[look]image.Image

// look is an image with the transparency that a control gives it.
type look struct {
	bitmap       *pcf.Bitmap
	transparency string
}

// DrawPage returns the screen with the controls from PlacePage. No source says
// how a remote draws. In real files an image has the size of its control, and
// its transparent parts show the page. The background shows outside the image.
// The result has only the greys of the remote. When greys is 0, it has 65536
// colours, or each 24-bit colour with deep. pressed takes an index in controls.
func DrawPage(controls []Control, pressed func(i int) bool, images Images, area image.Rectangle, greys int, deep bool) *image.RGBA {
	screen := image.NewRGBA(area)
	draw.Draw(screen, area, image.White, image.Point{}, draw.Src)
	text := labels{philips: pageFaces(), faces: map[int]font.Face{}}
	for n, c := range controls {
		if c.Visible.Empty() {
			continue
		}
		i := c.Item
		ink, background, bitmap := i.TextColor.Value, i.BGColor.Value, i.BitmapNormal.Target
		if len(i.Bitmaps) > 0 {
			bitmap = i.Bitmaps[0].Target
		}
		if pressed(n) && i.Kind == pcf.ItemButton {
			ink, background = i.TextColorPressed.Value, i.BGColorPressed.Value
			if i.BitmapPressed.Target != nil {
				bitmap = i.BitmapPressed.Target
			}
		}
		transparency := ""
		if bitmap != nil {
			transparency = bitmap.Transparency
			if i.Kind == pcf.ItemButton && greys == 0 && !deep {
				transparency = i.Transparency()
			}
		}
		clip := screen.SubImage(c.Visible).(*image.RGBA)
		covered := image.Rectangle{Min: c.Bounds.Min, Max: c.Bounds.Min}
		if img := images.get(look{bitmap, transparency}, greys > 0); img != nil {
			covered.Max = c.Bounds.Min.Add(img.Bounds().Size())
			draw.Draw(clip, covered, img, img.Bounds().Min, draw.Over)
		}
		right, below := c.Bounds, c.Bounds
		right.Min.X, below.Min.Y, below.Max.X = covered.Max.X, covered.Max.Y, min(covered.Max.X, c.Bounds.Max.X)
		for _, r := range []image.Rectangle{right, below} {
			if !i.NoFill && r.Min.X < r.Max.X && r.Min.Y < r.Max.Y {
				draw.Draw(clip, r, image.NewUniform(opaque(background)), image.Point{}, draw.Src)
			}
		}
		if f := i.Font.Value; f.Size > 0 && i.Label.Target != nil {
			label := strings.ReplaceAll(i.Label.Target.Text(), "\r\n", "\n")
			horizontal, vertical, _ := strings.Cut(i.TextAlignment.Value, " ")
			text.draw(clip, c.Bounds, label, f.Size, opaque(ink), side(horizontal), side(vertical))
		}
	}
	if deep {
		return screen
	}
	for i := 0; i < len(screen.Pix); i += 4 {
		p := screen.Pix[i : i+3 : i+3]
		if greys > 0 {
			step := 255 / (greys - 1)
			y := color.GrayModel.Convert(color.RGBA{p[0], p[1], p[2], 255}).(color.Gray).Y
			y = uint8((int(y) + step/2) / step * step) //nolint:gosec // At most 255.
			p[0], p[1], p[2] = y, y, y
			continue
		}
		p[0], p[1], p[2] = p[0]&0xf8|p[0]>>5, p[1]&0xfc|p[1]>>6, p[2]&0xf8|p[2]>>5
	}
	return screen
}

func opaque(c pcf.Color) color.RGBA { return color.RGBA{c.R, c.G, c.B, 255} }

// side returns the part of the free space before the text, in halves.
func side(alignment string) int {
	switch alignment {
	case "LEFT", "TOP", "Left", "Top":
		return 0
	case "RIGHT", "BOTTOM", "Right", "Bottom":
		return 2
	}
	return 1
}

func (m Images) get(l look, grey bool) image.Image {
	if l.bitmap == nil {
		return nil
	}
	img, ok := m[l]
	if !ok {
		if stored, err := l.bitmap.Image(); err == nil {
			img = transparent(stored, l, grey)
		}
		m[l] = img
	}
	return img
}

// Picture returns an image of a Pronto NG file with its transparent pixels.
func Picture(b *pcf.Bitmap, grey bool) (image.Image, error) {
	img, err := b.Image()
	if err != nil {
		return nil, err
	}
	return transparent(img, look{b, b.Transparency}, grey), nil
}

// transparent applies the transparency mode of an image. The names of the modes
// are the only source for what most of them do. In the real files for a grey
// remote, TransparentColorIndex is one of the 16 greys and not a palette index.
func transparent(img image.Image, l look, grey bool) image.Image {
	r := img.Bounds()
	hidden := func(int, int) bool { return false }
	switch l.transparency {
	case "UpperLeftTransparency":
		corner := img.At(r.Min.X, r.Min.Y)
		hidden = func(x, y int) bool { return img.At(x, y) == corner }
	case "TransparentColorIndex":
		if grey {
			level := uint32(l.bitmap.TransparentColorIndex.Value) * 17 * 0x101 //nolint:gosec // A value outside 0 to 15 is no grey.
			hidden = func(x, y int) bool {
				r, g, b, _ := img.At(x, y).RGBA()
				return r == level && g == level && b == level
			}
			break
		}
		p, ok := img.(*image.Paletted)
		if !ok {
			return img // Real files have the index on images without a palette too.
		}
		hidden = func(x, y int) bool { return int(p.ColorIndexAt(x, y)) == l.bitmap.TransparentColorIndex.Value }
	case "NoTransparency":
	default:
		return img
	}
	out := image.NewNRGBA(r)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if !hidden(x, y) {
				c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
				c.A = 255 // The remote does not use the alpha values with these modes.
				out.SetNRGBA(x, y, c)
			}
		}
	}
	return out
}
