package panel

import (
	"bytes"
	_ "embed"
	"image"
	"image/color"
	"image/draw"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// dpi is the density that the Philips editors draw with.
const dpi = 96

// maestro is the font of the Professional remotes. The other ones use it for the
// sizes that their own font lacks.
//
//go:embed philips/ProntoMaestro.ttf
var maestro []byte

var labelFont = sync.OnceValue(func() *opentype.Font {
	f, err := opentype.Parse(maestro)
	if err != nil {
		panic(err) // The font is part of the program.
	}
	return f
})

// symbol returns the place of a code of the Philips screen font in maestro. Most
// codes after the ASCII letters are symbols, and Latin-1 has other signs there.
func symbol(r rune) rune {
	if r >= 0x7f && r <= 0xff {
		return 0xf000 + r
	}
	return r
}

// labels holds the faces by their size. philips has the sizes of the Philips
// screen font. With pixels, a size is in pixels and not in points.
type labels struct {
	philips, faces map[int]font.Face
	pixels         bool
}

func (l labels) face(size int) font.Face {
	if face := l.philips[size]; face != nil {
		return face
	}
	if l.faces[size] == nil {
		options := opentype.FaceOptions{Size: float64(size), DPI: dpi, Hinting: font.HintingFull}
		if l.pixels {
			options.DPI = 72
		}
		face, err := opentype.NewFace(labelFont(), &options)
		if err != nil {
			panic(err) // NewFace has no failing case.
		}
		l.faces[size] = face
	}
	return l.faces[size]
}

// Letters is the way that a kind of remote draws its labels.
type Letters int

// The kinds of letters.
const (
	ClassicLetters Letters = iota
	PageLetters
	ProfessionalLetters // Their size is in pixels and not in points.
)

func (l Letters) labels() labels {
	faces := map[int]font.Face{}
	switch l {
	case ClassicLetters:
		return labels{philips: classicFaces(), faces: faces}
	case PageLetters:
		return labels{philips: pageFaces(), faces: faces}
	}
	return labels{faces: faces, pixels: true}
}

// Draw puts a label in the middle of an image.
func (l Letters) Draw(dst draw.Image, label string, size int, ink color.Color) {
	l.labels().draw(dst, dst.Bounds(), label, size, ink, 1, 1)
}

// Symbol returns the picture of a code in the Philips screen font, or nil when the
// font does not have the code or the size. Do not modify it.
func (l Letters) Symbol(code rune, size int) *image.Alpha {
	b, ok := l.labels().philips[size].(*bitmap)
	if !ok {
		return nil
	}
	glyph := b.glyph(code)
	if bytes.Equal(glyph.Pix, b.glyph(boxGlyph).Pix) || !bytes.Contains(glyph.Pix, []byte{0xff}) {
		return nil
	}
	return glyph
}

// draw places each line. The part of the free space before the text is in
// halves, so 1 is the centre. A long line is cut and never wraps.
func (l labels) draw(dst draw.Image, bounds image.Rectangle, label string, size int, ink color.Color, horizontal, vertical int) {
	face := l.face(size)
	if l.philips != nil && l.philips[size] == nil {
		label = strings.Map(symbol, label)
	}
	m := face.Metrics()
	height := (m.Ascent + m.Descent).Ceil()
	lines := strings.Split(label, "\n")
	y := bounds.Min.Y + (bounds.Dy()-height*len(lines))*vertical/2 + m.Ascent.Ceil()
	// A palette in dst turns soft edges into its nearest colour.
	d := font.Drawer{Dst: dst, Src: image.NewUniform(ink), Face: face}
	for _, line := range lines {
		width := d.MeasureString(line).Ceil()
		d.Dot = fixed.P(bounds.Min.X+(bounds.Dx()-width)*horizontal/2, y)
		d.DrawString(line)
		y += height
	}
}
