package document

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/panel"
)

// readImage converts a PNG file to the nearest colours of the screen, pixel for
// pixel. The background shows through transparent pixels, because an icon has
// none.
func readImage(path string, background uint8, inColor bool) (*ccf.Icon, error) {
	data, err := read(path)
	if large := tooLargeError(0); errors.As(err, &large) || errors.Is(err, ccf.ErrNotRegular) {
		return nil, fmt.Errorf("%w: %w", errNotPNG, err)
	}
	if err != nil {
		return nil, err
	}
	// A small file can hold a huge image, so check the size first.
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errNotPNG, err)
	}
	if config.Width > ccf.PanelWidth || config.Height > ccf.PanelHeight {
		return nil, fmt.Errorf("it has %d × %d pixels, and the screen has %d × %d. Use a smaller image", config.Width, config.Height, ccf.PanelWidth, ccf.PanelHeight)
	}
	source, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errNotPNG, err)
	}
	size, palette := image.Rect(0, 0, config.Width, config.Height), panel.Palette(inColor)
	newIcon := ccf.NewIcon
	var flat draw.Image = image.NewGray(size)
	if inColor {
		newIcon, flat = ccf.NewColorIcon, image.NewRGBA(size)
	}
	draw.Draw(flat, size, image.NewUniform(palette[background]), image.Point{}, draw.Src)
	draw.Draw(flat, size, source, source.Bounds().Min, draw.Over)
	pixels := make([]uint8, 0, size.Dx()*size.Dy())
	for y := range size.Dy() {
		for x := range size.Dx() {
			pixels = append(pixels, uint8(palette.Index(flat.At(x, y)))) //nolint:gosec // A palette has at most 256 colours.
		}
	}
	return newIcon(uint16(config.Width), uint16(config.Height), pixels), nil //nolint:gosec // The screen limits the size.
}
