package pcf

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"regexp"
	"slices"

	"golang.org/x/image/bmp"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// maxImageSide allows for more than the screen, because real iPronto files have
// images of 1024x768.
const maxImageSide = 1024

// commentForm also accepts the line ends of Windows, and no line end after the
// version, as the samples of the vendor editors have them.
var commentForm = regexp.MustCompile(`^Type:(\d{3,4})\r?\nVersion:(\d{3}\.\d{3})(?:\r?\n)?$`)

// types are the TSU3000, RU950, TSU7000, RU980, TSU3500, RU960, TSU7500 and
// RU990, in this order.
var types = []string{"003", "005", "007", "008", "011", "012", "013", "014"}

// parseComment accepts the variants that real files have.
func parseComment(comment string) (Variant, error) {
	if comment == "" {
		return Variant{}, fmt.Errorf("%w: pcf: the archive has no comment, so its variant is unknown", ccf.ErrOtherFile)
	}
	match := commentForm.FindStringSubmatch(comment)
	if match == nil {
		return Variant{}, fmt.Errorf("%w: pcf: the archive comment %q is not a Pronto NG variant", ccf.ErrOtherFile, comment)
	}
	v := Variant{Type: match[1], Version: match[2]}
	if v.Family() != NG {
		return v, nil
	}
	switch v.Version {
	case "003.000", "003.001":
		if slices.Contains(types, v.Type) {
			return v, nil
		}
	case "002.000":
		if v.Type == "003" {
			return v, nil
		}
	case "001.000":
		if v.Type == "003" || v.Type == "005" {
			return v, nil
		}
	}
	return Variant{}, fmt.Errorf("%w: pcf: the variant in the archive comment %q is not supported", ccf.ErrUnsupported, comment)
}

var pngStart, jpegStart = []byte("\x89PNG"), []byte("\xff\xd8")

// Image decodes the pixels as stored, without the transparency mode.
func (b *Bitmap) Image() (image.Image, error) {
	switch {
	case b.Member == nil && b.FileName.Value == "": // A new record has no name yet.
		return nil, errors.New("the image record has no file name")
	case b.Member == nil:
		return nil, fmt.Errorf("the image file %.100q is not in the archive", b.FileName.Value)
	case b.Member.Err != nil:
		return nil, fmt.Errorf("the image file %.100q is damaged: %w", b.FileName.Value, b.Member.Err)
	}
	data := b.Member.Data
	decodeConfig, decode := bmp.DecodeConfig, bmp.Decode
	switch {
	case bytes.HasPrefix(data, pngStart):
		decodeConfig, decode = png.DecodeConfig, png.Decode
	case bytes.HasPrefix(data, jpegStart):
		decodeConfig, decode = jpeg.DecodeConfig, jpeg.Decode
	}
	config, err := decodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("the image file %.100q cannot be read: %w", b.FileName.Value, err)
	}
	if w, h := config.Width, config.Height; w < 1 || h < 1 || w > maxImageSide || h > maxImageSide {
		return nil, fmt.Errorf("the image file %.100q is %dx%d, and the limit is %dx%d", b.FileName.Value, w, h, maxImageSide, maxImageSide)
	}
	img, err := decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("the image file %.100q cannot be read: %w", b.FileName.Value, err)
	}
	return img, nil
}
