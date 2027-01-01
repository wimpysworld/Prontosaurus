package panel

import (
	_ "embed"
	"encoding/binary"
	"image"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

// The pixels of the Philips screen font. philips/make.py writes both files.
var (
	//go:embed philips/classic.fnt
	classicFont []byte
	//go:embed philips/page.fnt
	pageFont []byte

	classicFaces = sync.OnceValue(func() map[int]font.Face { return bitmaps(classicFont) })
	pageFaces    = sync.OnceValue(func() map[int]font.Face { return bitmaps(pageFont) })
)

const (
	firstGlyph = 0x1e
	boxGlyph   = 0x1f // The box for a missing letter.
)

// bitmap is a font with its letters and symbols at the codes of the remote.
type bitmap struct {
	ascent, height int
	glyphs         []*image.Alpha
}

// bitmaps reads Windows 2.0 font resources, by their size in points.
func bitmaps(data []byte) map[int]font.Face {
	faces := map[int]font.Face{}
	le := binary.LittleEndian
	for len(data) > 0 {
		size := le.Uint32(data[2:])
		f := data[:size]
		data = data[size:]
		b := &bitmap{ascent: int(le.Uint16(f[74:])), height: int(le.Uint16(f[88:]))}
		for code := firstGlyph; code <= 0xff; code++ {
			entry := f[118+4*(code-firstGlyph):]
			width, at := int(le.Uint16(entry)), int(le.Uint16(entry[2:]))
			glyph := image.NewAlpha(image.Rect(0, 0, width, b.height))
			for x := range width {
				for y := range b.height { // A column of 8 pixels follows the one before it.
					if f[at+x/8*b.height+y]>>(7-x%8)&1 == 1 {
						glyph.Pix[glyph.PixOffset(x, y)] = 0xff
					}
				}
			}
			b.glyphs = append(b.glyphs, glyph)
		}
		// Philips gives the page font 1 point less than a file and its editor do.
		faces[int(le.Uint16(f[68:])+1)&^1] = b
	}
	return faces
}

func (b *bitmap) glyph(r rune) *image.Alpha {
	if r < firstGlyph || r > 0xff {
		r = boxGlyph
	}
	return b.glyphs[r-firstGlyph]
}

func (b *bitmap) Glyph(dot fixed.Point26_6, r rune) (image.Rectangle, image.Image, image.Point, fixed.Int26_6, bool) {
	g := b.glyph(r)
	corner := image.Pt(dot.X.Floor(), dot.Y.Floor()-b.ascent)
	return g.Rect.Add(corner), g, image.Point{}, fixed.I(g.Rect.Dx()), true
}

func (b *bitmap) GlyphBounds(r rune) (fixed.Rectangle26_6, fixed.Int26_6, bool) {
	width := b.glyph(r).Rect.Dx()
	return fixed.R(0, -b.ascent, width, b.height-b.ascent), fixed.I(width), true
}

func (b *bitmap) GlyphAdvance(r rune) (fixed.Int26_6, bool) {
	return fixed.I(b.glyph(r).Rect.Dx()), true
}

func (b *bitmap) Metrics() font.Metrics {
	return font.Metrics{Height: fixed.I(b.height), Ascent: fixed.I(b.ascent), Descent: fixed.I(b.height - b.ascent)}
}

func (b *bitmap) Kern(rune, rune) fixed.Int26_6 { return 0 }
func (b *bitmap) Close() error                  { return nil }
