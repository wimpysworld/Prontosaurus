package panel

import (
	"image"
	"image/color"
	"image/draw"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// dpi makes the labels as wide as the font of the remote on average.
const dpi = 100

// labelFont is for the sizes and the models that the Philips screen font lacks.
var labelFont = sync.OnceValue(func() *opentype.Font {
	f, err := opentype.Parse(gobold.TTF)
	if err != nil {
		panic(err) // The font is part of the program.
	}
	return f
})

// symbol replaces the characters that are pictures on the remote, such as a
// clock or a sun, with the box for a missing letter. Latin-1 has unrelated
// signs there.
func symbol(r rune) rune {
	if r >= 0x80 && r < 0xc0 {
		return '\uffff'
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
