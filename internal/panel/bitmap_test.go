package panel

import (
	"image"
	"slices"
	"testing"
)

// TestSymbols catches a symbol of the remote that draws as the box for a missing
// letter, in each size of both fonts.
func TestSymbols(t *testing.T) {
	const power = 0xa5
	for name, font := range map[string]struct {
		sizes []int
		faces labels
	}{
		"Classic": {[]int{8, 10, 12, 14, 16, 18}, labels{philips: classicFaces()}},
		"page":    {[]int{10, 12, 14, 16, 18, 20}, labels{philips: pageFaces()}}, // 8 has no symbols.
	} {
		for _, size := range font.sizes {
			drawn := func(r rune) []uint8 {
				dst := image.NewGray(image.Rect(0, 0, 40, 40))
				font.faces.draw(dst, dst.Rect, string(r), size, image.White, 1, 1)
				return dst.Pix
			}
			symbol := drawn(power)
			if slices.Equal(symbol, drawn(boxGlyph)) || slices.Equal(symbol, drawn(' ')) {
				t.Errorf("%s, %d points: the power symbol is not there", name, size)
			}
		}
	}
}
