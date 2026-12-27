package panel

import (
	"errors"
	"image/color"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// Greys holds the four levels of a grey screen, as Tonto shows them.
var Greys = color.Palette{color.Gray{Y: 0}, color.Gray{Y: 80}, color.Gray{Y: 176}, color.Gray{Y: 255}}

// greysInColors holds the index in Colors of each level in Greys.
var greysInColors = [4]uint8{0, 251, 245, 215}

// Colors holds the 256 colours of a colour screen. A configuration has no
// palette, so the values are those in the table of Tonto's CCFColor.java. No
// Philips source confirms the indexes from 216.
var Colors = func() color.Palette {
	p := make(color.Palette, 0, 256)
	for i := range 6 * 6 * 6 {
		p = append(p, rgb(i%6*51, i/6%6*51, i/36*51))
	}
	for _, c := range [24]int{
		0xc0d0f0, 0x90b0f0, 0x7090d0, 0x5070d0, 0x3060e0, 0x4050e0, 0x2040c0, 0x2030b0,
		0xa0a0d0, 0x7070a0, 0x505090, 0x304090, 0x303080, 0x202070, 0x101070, 0x101050,
		0xd0b0d0, 0xb090b0, 0x908090, 0xa080a0, 0x908090, 0x907090, 0x807080, 0x806080,
	} {
		p = append(p, rgb(c>>16, c>>8, c))
	}
	for i := range 16 {
		y := min(255, 256-16*i)
		p = append(p, rgb(y, y, y))
	}
	return p
}()

func rgb(r, g, b int) color.RGBA {
	return color.RGBA{uint8(r & 0xff), uint8(g & 0xff), uint8(b & 0xff), 255}
}

// Palette returns the palette of a screen.
func Palette(inColor bool) color.Palette {
	if inColor {
		return Colors
	}
	return Greys
}

// Pixels returns the image as indexes in the palette of the screen. Do not
// modify the result.
func Pixels(icon *ccf.Icon, inColor bool) ([]uint8, error) {
	if icon.HasColor() && !inColor {
		return nil, errors.New("the image has colours, and the remote has none")
	}
	pixels, err := icon.Pixels()
	if inColor && !icon.HasColor() {
		for i, level := range pixels {
			pixels[i] = greysInColors[level]
		}
	}
	return pixels, err
}
