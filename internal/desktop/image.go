package desktop

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/panel"
)

// readImage converts a PNG file to the nearest levels of the screen, pixel for
// pixel. The level background shows through transparent pixels, because an
// icon has none.
func readImage(path string, background uint8) (*ccf.Icon, error) {
	data, err := read(path)
	if err != nil {
		return nil, err
	}
	// A small file can hold a huge image, so check the size first.
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("it is not a valid PNG image (%w)", err)
	}
	if config.Width > ccf.PanelWidth || config.Height > ccf.PanelHeight {
		return nil, fmt.Errorf("it has %d x %d pixels, and the screen of the remote has %d x %d", config.Width, config.Height, ccf.PanelWidth, ccf.PanelHeight)
	}
	source, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("it is not a valid PNG image (%w)", err)
	}
	grey := image.NewGray(image.Rect(0, 0, config.Width, config.Height))
	draw.Draw(grey, grey.Rect, image.NewUniform(panel.Greys[background]), image.Point{}, draw.Src)
	draw.Draw(grey, grey.Rect, source, source.Bounds().Min, draw.Over)
	pixels := make([]uint8, len(grey.Pix))
	for i, y := range grey.Pix {
		pixels[i] = uint8(panel.Greys.Index(color.Gray{Y: y})) //nolint:gosec // There are four levels.
	}
	return ccf.NewIcon(uint16(config.Width), uint16(config.Height), pixels), nil //nolint:gosec // The screen limits the size.
}
