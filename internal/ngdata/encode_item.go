package ngdata

import (
	"bytes"
	"crypto/sha256"
	"image"
	"image/color"
	"slices"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/archive"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

func (e *encoder) item(i *pcf.Item) spot {
	if at, ok := e.spots[i]; ok {
		return at
	}
	if i.Kind == pcf.ItemFrame {
		return e.frame(i)
	}
	mark := map[string]byte{pcf.ItemButton: buttonMark, pcf.ItemPanel: panelMark, pcf.ItemStatus: statusMark}[i.Kind]
	layouts := colourLayouts
	if e.grey {
		layouts = greyLayouts
	}
	l, content := layouts[mark], i.Element.Child(i.Kind)
	r, links := make(record, l.size), map[int]any{}
	across, down, _ := strings.Cut(value(i.Element, "TextAlignment"), " ")
	column, row := slices.Index(horizontal, across), slices.Index(vertical, down)
	if column < 0 || row < 0 {
		e.refuse("an unknown value in TextAlignment")
		return spot{}
	}
	r[0], r[1] = byte(column<<3|row<<5)|bit(i.System, 0x80), mark //nolint:gosec // Both are at most 2.
	r[l.font] = byte(e.choice(content, "Font", fonts...))         //nolint:gosec // The list is short.
	if mark == panelMark {
		e.place(r, l.place+4, l.place+6, l.place, l.place+2, content)
	} else {
		e.place(r, l.place, l.place+2, l.place+4, l.place+6, content)
	}
	e.setColours(r, l.colours, i.TextColor.Value, i.BGColor.Value)
	if i.System {
		r.set16(l.target, e.number(content, "GID", 16, 16))
	}
	if i.SystemObject.Value != "" {
		e.named++
	}

	var images []any // Their table follows the item.
	switch i.Kind {
	case pcf.ItemPanel:
		if len(i.Bitmaps) > 0 {
			links[l.image] = e.picture(i.Bitmaps[0], e.clearing(i.Bitmaps[0]))
		}
		links[l.label] = e.text(i.Label)
	case pcf.ItemStatus:
		for _, b := range i.Bitmaps {
			images = append(images, e.picture(b, e.clearing(b)))
		}
		if len(images) > 0xff {
			e.refuse("a status field with more than 255 images")
		}
		for number, name := range statuses {
			if name == i.Status {
				r.set16(l.function, number)
			}
		}
	case pcf.ItemButton:
		e.setColours(r, 2, i.TextColorPressed.Value, i.BGColorPressed.Value)
		r[l.function] = byte(e.number(content, "UDP_FunctionID", 16, 8)) //nolint:gosec // The number of bits limits it.
		links[l.label] = e.text(i.Label)
		normal, pressed := e.clearing(i.BitmapNormal), e.clearing(i.BitmapPressed)
		if !e.grey { // The colour editor has one transparency for the two images.
			if i.BitmapNormal.Target == nil {
				normal.mode = "AlphaTransparency"
			}
			if normal.mode == "NoTransparency" && i.BitmapPressed.Target != nil {
				normal = pressed
			}
			pressed = normal
		}
		images = []any{e.picture(i.BitmapNormal, normal), e.picture(i.BitmapPressed, pressed)}
		if list := target(e, i.ActionList); !i.System {
			links[l.target] = e.list(i.ActionList)
		} else if list != nil && len(list.Actions) > 0 {
			e.refuse("a button with a system function and actions")
		}
	}
	if len(images) > 0 {
		r[l.count] = byte(len(images)) //nolint:gosec // The check above limits it.
		links[l.image] = spot{itemBlock, len(e.blocks[itemBlock]) + l.size}
	}
	e.spots[i] = e.put(itemBlock, r, links)
	e.table(itemBlock, images)
	return e.spots[i]
}

// frame adds a frame after its items, and their table after it. The converter gives each
// frame the whole screen.
func (e *encoder) frame(i *pcf.Item) spot {
	if len(i.Element.Children) > 1 {
		e.refuse("a frame with an unknown setting")
	}
	var list []any
	for _, r := range i.Items {
		if r := target(e, r); r != nil && e.err == nil {
			list = append(list, e.item(r))
		}
	}
	// The converter keeps only 8 bits of a larger number, and so loses items.
	if len(list) > 0xff {
		e.refuse("a frame with more than 255 items")
	}
	r, links := make(record, frameSize), map[int]any{}
	r[1], r[0x0e] = frameMark, byte(len(list)) //nolint:gosec // The check above limits it.
	r.set16(6, screenHeight)
	r.set16(8, screenWidth)
	if len(list) > 0 {
		links[0x10] = spot{itemBlock, len(e.blocks[itemBlock]) + frameSize}
	}
	e.spots[i] = e.put(itemBlock, r, links)
	e.table(itemBlock, list)
	return e.spots[i]
}

// setColours fills in two colours that follow each other.
func (e *encoder) setColours(r record, at int, list ...pcf.Color) {
	for i, c := range list {
		switch {
		case !e.grey:
			copy(r[at+4*i:], []byte{c.R, c.G, c.B})
		case c.R%17 != 0 || c.G != c.R || c.B != c.R:
			e.refuse("a colour that is not one of the 16 greys")
		default:
			r[at+i] = c.R / 17
		}
	}
}

// shade is a pixel of an image.
type shade = color.NRGBA

// greys returns a palette of evenly spaced greys from black to white.
func greys(count int) []shade {
	list := make([]shade, count)
	for i := range list {
		v := uint8(i * 0xff / (count - 1)) //nolint:gosec // At most 255.
		list[i] = shade{R: v, G: v, B: v, A: 0xff}
	}
	return list
}

const pngStart = "\x89PNG"

// clearing tells which pixels of an image are transparent.
type clearing struct {
	mode  string
	level int // For TransparentColorIndex.
}

func (e *encoder) clearing(ref pcf.Ref[pcf.Bitmap]) clearing {
	b := target(e, ref)
	if b == nil {
		return clearing{}
	}
	c := clearing{mode: b.Transparency}
	if c.mode == "TransparentColorIndex" {
		c.level = e.number(b.Element, c.mode, 10, 4)
	}
	return c
}

// look is an image file, as its member or its sum, with a transparency.
type look struct {
	file any
	clearing
}

// picture adds an image. The editors merge the images with an equal file and an equal
// transparency.
func (e *encoder) picture(ref pcf.Ref[pcf.Bitmap], c clearing) spot {
	b := target(e, ref)
	if b == nil || e.err != nil {
		return spot{}
	}
	if b.Member == nil {
		e.refuse("an image that Prontosaurus cannot read")
		return spot{}
	}
	at, ok := e.images[look{b.Member, c}] // Most images have many users, and need no new sum.
	if !ok {
		same := look{sha256.Sum256(b.Member.Data), c}
		if at, ok = e.images[same]; !ok {
			at = e.pixmap(b, c)
			e.images[same] = at
		}
		e.images[look{b.Member, c}] = at
	}
	e.spots[b] = at
	return at
}

// pixmap adds the data of an image. The form with the fewest bits that holds its colours
// is the choice of the Philips converter.
func (e *encoder) pixmap(b *pcf.Bitmap, c clearing) spot {
	// The colour editor does not use the alpha setting for a BMP image,
	// but does not merge the image with one without it.
	if !e.grey && c.mode == "AlphaTransparency" && !bytes.HasPrefix(b.Member.Data, []byte(pngStart)) {
		c.mode = "NoTransparency"
	}
	img, err := b.Image()
	if err != nil {
		e.refuse("an image that Prontosaurus cannot read")
		return spot{}
	}
	size, alpha := img.Bounds().Size(), c.mode == "AlphaTransparency"
	// Many records can share one image file. The last term is for the headers.
	if e.pixels += 4*size.X*size.Y + 2048; e.pixels > archive.MaxTotalSize-archive.MaxXMLSize {
		e.refuse("too many or too large images")
		return spot{}
	}
	pixels, solid := make([]shade, 0, size.X*size.Y), true
	for y := range size.Y {
		for x := range size.X {
			c := color.NRGBAModel.Convert(img.At(img.Bounds().Min.X+x, img.Bounds().Min.Y+y)).(color.NRGBA)
			pixels, solid = append(pixels, c), solid && c.A == 0xff
		}
	}
	corner := c.mode == "UpperLeftTransparency"
	// The converter keeps the alpha values of a PNG image also with these settings.
	kept := !e.grey && (corner || c.mode == "NoTransparency") && bytes.HasPrefix(b.Member.Data, []byte(pngStart))
	alpha = alpha || kept
	if !solid && !alpha || alpha && e.grey {
		e.refuse("an image with an unknown transparency")
		return spot{}
	}

	if kept {
		img = nil // The palette has the order of the pixels.
	}
	palette, indexes := reduce(img, pixels)
	reduced := false
	hidden := -1 // The transparent level of the 16 greys.
	if c.mode == "TransparentColorIndex" {
		if !e.grey {
			e.refuse("an image with an unknown transparency")
			return spot{}
		}
		hidden = c.level
	}
	bits := 0
	for _, form := range []int{1, 2, 4} {
		set := greys(1 << form)
		if form == 4 && e.grey {
			// These images have the transparent grey as a number, and not as the corner.
			if corner {
				hidden = nearest(set, pixels[0])
			}
			indexes, reduced = dither(pixels, size, hidden, corner)
			palette, bits, corner = set, form, false
			break
		}
		if kept { // Only an image without a visible pixel gets the whole set.
			for i := range set {
				set[i].A = 0
			}
		}
		if alpha && !kept || palette == nil || len(palette) > len(set) || slices.ContainsFunc(palette, func(c shade) bool { return !slices.Contains(set, c) }) {
			continue
		}
		renumber(indexes, palette, set)
		palette = set
		if !kept {
			bits = form
		}
		break
	}
	switch {
	case bits > 0:
	case len(palette) == 0 && alpha:
		bits = 24
	case len(palette) == 0:
		bits = 16
	case alpha:
		bits = 8
	default:
		bits = 1
		for len(palette) > 1<<bits {
			bits *= 2
		}
	}

	var stride int
	var rows record
	if bits <= 8 {
		stride = (size.X*bits + 7) / 8
		rows = make(record, stride*size.Y)
		for i, c := range indexes {
			x, y := i%size.X, i/size.X
			rows[y*stride+x*bits/8] |= c << (8 - bits - x*bits%8)
		}
	} else {
		stride = (size.X*bits/8 + 3) &^ 3
		rows = make(record, stride*size.Y)
		for i, c := range pixels {
			at := i/size.X*stride + i%size.X*bits/8
			rows.set16(at, int(c.R>>3)<<11|int(c.G>>2)<<5|int(c.B>>3))
			if alpha {
				rows[at+2] = c.A
			}
			reduced = reduced || c.R&7 != 0 || c.G&3 != 0 || c.B&7 != 0
		}
	}
	flags, clear := 0, 0
	if alpha {
		flags = alphaPixels
	}
	switch {
	case corner && bits > 8:
		flags, clear = flags|cornerClear, rows.u16(0)
	case corner:
		flags, clear = flags|cornerClear, int(indexes[0])+1
	case kept:
	case alpha && bits == 8:
		clear = 0xffff
	case alpha:
		clear = 1
	case hidden >= 0:
		clear = slices.Index(palette, greys(16)[hidden]) + 1
	}
	if reduced {
		e.reduced++
	}

	r := make(record, 20, 20+4*len(palette)+len(rows))
	total := 20 + 4*len(palette) + len(rows)
	for i, value := range []int{0x1800, (total+1)&^1 - 4, 0x4d42, 100, size.X, size.Y, stride, bits | flags, len(palette), clear} {
		r.set16(2*i, value)
	}
	for _, c := range palette {
		if !alpha {
			c.A = 0
		}
		r = append(r, c.R, c.G, c.B, c.A)
	}
	return e.put(imageBlock, append(r, rows...), nil)
}

// reduce returns the palette of an image with at most 256 colours, and the index of
// each pixel. The colours have the order of the palette in the file, or that of the
// pixels. An image with more colours has no palette.
func reduce(img image.Image, pixels []shade) ([]shade, []uint8) {
	numbers, palette := map[shade]uint8{}, []shade{}
	indexes := make([]uint8, len(pixels))
	for i, c := range pixels {
		n, ok := numbers[c]
		if !ok {
			if len(palette) == 256 {
				return nil, nil
			}
			n = uint8(len(palette)) //nolint:gosec // The check above limits it.
			numbers[c], palette = n, append(palette, c)
		}
		indexes[i] = n
	}
	stored, ok := img.(*image.Paletted)
	if !ok {
		return palette, indexes
	}
	var sorted []shade
	for _, c := range stored.Palette {
		c := color.NRGBAModel.Convert(c).(color.NRGBA)
		if slices.Contains(palette, c) && !slices.Contains(sorted, c) {
			sorted = append(sorted, c)
		}
	}
	renumber(indexes, palette, sorted)
	return sorted, indexes
}

// renumber changes the indexes of one palette to those of another with the same colours.
func renumber(indexes []uint8, from, to []shade) {
	var numbers [256]uint8
	for i, c := range from {
		numbers[i] = uint8(slices.Index(to, c)) //nolint:gosec // At most 255.
	}
	for i, n := range indexes {
		indexes[i] = numbers[n]
	}
}

// nearest returns the place of the grey that is closest to a colour.
func nearest(greys []shade, c shade) int {
	best, least := 0, 1<<31-1
	for i, grey := range greys {
		r, g, b := int(c.R)-int(grey.R), int(c.G)-int(grey.G), int(c.B)-int(grey.B)
		if d := r*r + g*g + b*b; d < least {
			best, least = i, d
		}
	}
	return best
}

// dither returns the grey level of each pixel, and whether a pixel has another colour
// than its level. A pixel gets a part of the error of its neighbours, with the numbers of
// the Philips converter. hidden is the transparent level, or -1. The pixels of the
// transparent colour, which is that of the corner or that of the level, get it, and
// no other pixel does.
func dither(pixels []shade, size image.Point, hidden int, corner bool) ([]uint8, bool) {
	set, reduced := greys(16), false
	var clear shade
	if corner {
		clear = pixels[0]
	} else if hidden >= 0 {
		clear = set[hidden]
	}
	levels, errs := make([]uint8, len(pixels)), make([]int, len(pixels)+size.X+1)
	for i, c := range pixels {
		if c == clear {
			levels[i] = uint8(hidden) //nolint:gosec // At most 15.
			continue
		}
		v := int(c.R)*0x4d + int(c.G)*0x97 + int(c.B)*0x1c + errs[i]
		level := min(max((v+0x87f)/0x1100, 0), 15)
		if level == hidden {
			level ^= 1
		}
		levels[i] = uint8(level) //nolint:gosec // At most 15.
		reduced = reduced || c != set[level]
		rest := (v - level*0x1100) / 4
		x := i % size.X
		if x < size.X-1 {
			errs[i+1] += rest
			errs[i+size.X+1] += rest
		}
		if x > 0 {
			errs[i+size.X-1] += rest
		}
		errs[i+size.X] += rest
	}
	return levels, reduced
}
