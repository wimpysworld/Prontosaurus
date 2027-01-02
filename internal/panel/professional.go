package panel

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"strings"

	"golang.org/x/image/bmp"
	scale "golang.org/x/image/draw"
	"golang.org/x/image/font"

	"github.com/wimpysworld/Prontosaurus/internal/xcf"
)

// PlaceProfessional lists the controls of a page from the bottom to the top. A
// group comes before its items and covers all of them, because the file stores
// no place for it. The firm keys of the activity are on each of its pages.
func PlaceProfessional(a *xcf.Activity, p *xcf.Page, area image.Rectangle) []Control {
	var placed []Control
	add := func(c Control) {
		c.Visible = c.Bounds.Intersect(area)
		placed = append(placed, c)
	}
	var walk func(items []*xcf.Item, depth int)
	walk = func(items []*xcf.Item, depth int) {
		for _, i := range items {
			if len(placed) == Limit {
				return
			}
			if i.Kind == "" {
				continue
			}
			add(Control{Part: i, Bounds: ItemBounds(i), Depth: depth})
			walk(i.Items, depth+1)
		}
	}
	walk(p.Items, 0)
	for _, k := range a.Keys {
		if k.Kind == xcf.KeyFirm && len(placed) < Limit {
			add(Control{Firm: k, Bounds: lookBounds(&k.Look)})
		}
	}
	return placed
}

func lookBounds(l *xcf.Look) image.Rectangle {
	at := image.Point(l.Position.Value)
	return image.Rectangle{Min: at, Max: at.Add(image.Pt(l.Size.Value.Width, l.Size.Value.Height))}
}

// ItemBounds returns the place of an item on the page. Rectangle.Union would leave
// out an item without a width or a height.
func ItemBounds(i *xcf.Item) image.Rectangle {
	if i.Kind != xcf.ItemGroup {
		return lookBounds(&i.Look)
	}
	var all image.Rectangle
	first := true
	for _, c := range i.Items {
		if c.Kind == "" || c.Kind == xcf.ItemGroup && len(c.Items) == 0 {
			continue
		}
		r := ItemBounds(c)
		if first {
			all, first = r, false
			continue
		}
		all.Min = image.Pt(min(all.Min.X, r.Min.X), min(all.Min.Y, r.Min.Y))
		all.Max = image.Pt(max(all.Max.X, r.Max.X), max(all.Max.Y, r.Max.Y))
	}
	return all
}

// Pictures holds the images of a page between two calls of DrawProfessional. A nil
// image cannot be read, or is above the limit of get.
type Pictures map[*xcf.Image]image.Image

func (m Pictures) get(i *xcf.Image) image.Image {
	// All images of the largest real file have 25 million pixels together. A pixel
	// needs up to 8 bytes, so a small file could otherwise fill the memory.
	const most = 32 << 20
	if i == nil {
		return nil
	}
	img, ok := m[i]
	if !ok {
		pixels := 0
		for _, other := range m {
			if other != nil {
				size := other.Bounds().Size()
				pixels += size.X * size.Y
			}
		}
		if pixels < most {
			img, _ = ProfessionalPicture(i)
		}
		m[i] = img
	}
	return img
}

// DrawProfessional returns the screen with the controls from PlaceProfessional. No
// source says how a remote draws. In real files, an image often has another size
// than its control and the same proportions, so it gets the size of the control.
// Its transparent parts show the page, because the colour behind them is mostly
// the one that the vendor editor gives to a new control. The activity can be nil.
// pressed takes an index in controls.
func DrawProfessional(a *xcf.Activity, controls []Control, pressed func(i int) bool, images Pictures, area image.Rectangle) *image.RGBA {
	screen := image.NewRGBA(area)
	draw.Draw(screen, area, image.White, image.Point{}, draw.Src)
	if a != nil {
		if img := images.get(a.Background.Target); img != nil {
			place := image.Rectangle{Max: img.Bounds().Size()}
			if a.Element.Child("StretchBackground") != nil {
				place = area
			}
			stretch(screen, place, img)
		}
	}
	text := labels{faces: map[int]font.Face{}, pixels: true}
	for n, c := range controls {
		if c.Visible.Empty() || c.Part != nil && c.Part.Kind == xcf.ItemGroup {
			continue
		}
		var l *xcf.Look
		var normal *xcf.Image
		if c.Firm != nil {
			l = &c.Firm.Look
		} else {
			l, normal = &c.Part.Look, c.Part.DefaultImage.Target
		}
		if normal == nil && len(l.Images) > 0 {
			normal = l.Images[0].Target
		}
		background := l.Background.Value
		if pressed(n) && (c.Firm != nil || c.Part.Kind == xcf.ItemButton) {
			background = l.BackgroundPressed.Value
			if l.Pressed.Target != nil {
				normal = l.Pressed.Target
			}
		}
		clip := screen.SubImage(c.Visible).(*image.RGBA)
		if img := images.get(normal); img != nil {
			stretch(clip, c.Bounds, img)
		} else if !l.Transparent {
			draw.Draw(clip, c.Visible, image.NewUniform(solid(background)), image.Point{}, draw.Src)
		}
		label := l.Label.Text.Value
		if l.Label.UsesSymbol.Value {
			label = strings.TrimSpace(l.Label.Symbol.Value)
		}
		if label != "" {
			vertical, horizontal, _ := strings.Cut(l.Label.Alignment.Value, " ")
			text.draw(clip, c.Bounds, label, LetterSize(l.Label.FontSize.Value), solid(l.Label.Color.Value), side(horizontal), side(vertical))
		}
	}
	return screen
}

func solid(c xcf.Color) color.RGBA { return color.RGBA{c.R, c.G, c.B, 255} }

// LetterSize returns the height of the letters. The vendor editor draws the size
// 0 at 8, and 255 is its largest one.
func LetterSize(stored int) int {
	if stored <= 0 {
		return 8
	}
	return min(stored, 255)
}

func stretch(dst draw.Image, place image.Rectangle, img image.Image) {
	if place.Size() == img.Bounds().Size() {
		draw.Draw(dst, place, img, img.Bounds().Min, draw.Over)
		return
	}
	scale.ApproxBiLinear.Scale(dst, place, img, img.Bounds(), draw.Over, nil)
}

// Resize returns an image in the size of its control, as a remote shows it.
func Resize(img image.Image, size image.Point) image.Image {
	if size == img.Bounds().Size() || size.X < 1 || size.Y < 1 {
		return img
	}
	resized := image.NewRGBA(image.Rectangle{Max: size})
	stretch(resized, resized.Rect, img)
	return resized
}

// ProfessionalPicture reads an image of a Professional file.
func ProfessionalPicture(i *xcf.Image) (image.Image, error) {
	const longest = 2048 // The largest one in real files has 640 pixels.
	switch {
	case i.Member == nil:
		return nil, errors.New("the image is not in the file")
	case i.Member.Err != nil:
		return nil, errors.New("the image is damaged")
	}
	data := i.Member.Data
	decodeConfig, decode := bmp.DecodeConfig, bmp.Decode
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG")):
		decodeConfig, decode = png.DecodeConfig, png.Decode
	case bytes.HasPrefix(data, []byte("\xff\xd8")):
		decodeConfig, decode = jpeg.DecodeConfig, jpeg.Decode
	}
	config, err := decodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("the image cannot be read: %w", err)
	}
	if w, h := config.Width, config.Height; w < 1 || h < 1 || w > longest || h > longest {
		return nil, fmt.Errorf("the image has %d × %d pixels, and the limit is %d × %d", w, h, longest, longest)
	}
	img, err := decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("the image cannot be read: %w", err)
	}
	return img, nil
}
