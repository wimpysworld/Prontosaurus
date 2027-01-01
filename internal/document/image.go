package document

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"syscall"

	"golang.org/x/image/bmp"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/panel"
)

// openImage reads a PNG or a BMP file that is not larger than the limit.
func openImage(path string, limit image.Point) (image.Image, error) {
	data, err := readImageFile(path)
	if err != nil {
		return nil, err
	}
	return decodeImage(data, limit)
}

func readImageFile(path string) ([]byte, error) {
	data, err := ccf.ReadRegular(path, maxFile+1)
	if errors.Is(err, syscall.EISDIR) || errors.Is(err, ccf.ErrNotRegular) {
		return nil, fmt.Errorf("%w: %w", errNotImage, err)
	}
	if err != nil {
		return nil, reason(err)
	}
	return data, nil
}

// decodeImage reads an image. The data has at most one byte more than maxFile.
func decodeImage(data []byte, limit image.Point) (image.Image, error) {
	decodeConfig, decode := png.DecodeConfig, png.Decode
	if bytes.HasPrefix(data, []byte("BM")) {
		decodeConfig, decode = bmp.DecodeConfig, bmp.Decode
	}
	// A small file can hold a huge image, so check the size first. The start of a
	// large file has it too.
	config, err := decodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errNotImage, err)
	}
	if config.Width < 1 || config.Height < 1 {
		return nil, fmt.Errorf("%w: it has no pixels", errNotImage)
	}
	if err := fits(image.Pt(config.Width, config.Height), limit); err != nil {
		return nil, err
	}
	if len(data) > maxFile {
		return nil, fmt.Errorf("the image file is larger than %d MiB. Save the image in a smaller file", maxFile>>20)
	}
	img, err := decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errNotImage, err)
	}
	return img, nil
}

// fits returns why an image is too large for a screen, or nil.
func fits(size, screen image.Point) error {
	if size.X > screen.X || size.Y > screen.Y {
		return fmt.Errorf("it has %d × %d pixels, and the screen has %d × %d. Use a smaller image", size.X, size.Y, screen.X, screen.Y)
	}
	return nil
}

// newIcon converts an image to the nearest colours of the screen, pixel for
// pixel. The background shows through transparent pixels, because an icon has
// none.
func newIcon(source image.Image, background uint8, inColor bool) *ccf.Icon {
	size, palette := image.Rectangle{Max: source.Bounds().Size()}, panel.Palette(inColor)
	icon := ccf.NewIcon
	var flat draw.Image = image.NewGray(size)
	if inColor {
		icon, flat = ccf.NewColorIcon, image.NewRGBA(size)
	}
	draw.Draw(flat, size, image.NewUniform(palette[background]), image.Point{}, draw.Src)
	draw.Draw(flat, size, source, source.Bounds().Min, draw.Over)
	pixels := make([]uint8, 0, size.Dx()*size.Dy())
	for y := range size.Dy() {
		for x := range size.Dx() {
			pixels = append(pixels, uint8(palette.Index(flat.At(x, y)))) //nolint:gosec // A palette has at most 256 colours.
		}
	}
	return icon(uint16(size.Dx()), uint16(size.Dy()), pixels) //nolint:gosec // The screen limits the size.
}

// writeImage writes a PNG file.
func writeImage(path string, img image.Image) error {
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return err
	}
	return reason(ccf.WriteChecked(path, out.Bytes(), nil, func(data []byte) error {
		_, err := png.Decode(bytes.NewReader(data))
		return err
	}))
}
