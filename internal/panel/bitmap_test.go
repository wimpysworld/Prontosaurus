package panel

import (
	"image"
	"slices"
	"testing"

	"golang.org/x/image/font"
)

// TestSymbols catches a symbol of the remote that draws as the box for a missing
// letter, in each size of both fonts.
func TestSymbols(t *testing.T) {
	for name, faces := range map[string]map[int]font.Face{"Classic": classicFaces(), "page": pageFaces()} {
		for size := range faces {
			if name == "page" && size == 8 {
				continue // It has no symbols.
			}
			drawn := func(r rune) []uint8 {
				dst := image.NewGray(image.Rect(0, 0, 60, 60))
				labels{philips: faces}.draw(dst, dst.Rect, string(r), size, image.White, 1, 1)
				return dst.Pix
			}
			box, blank := drawn(boxGlyph), drawn(' ')
			for code := rune(0x7f); code <= 0xfd; code++ {
				if got := drawn(code); slices.Equal(got, box) || slices.Equal(got, blank) {
					t.Errorf("%s, %d points: the symbol %#x is not there", name, size, code)
				}
			}
		}
	}
}
