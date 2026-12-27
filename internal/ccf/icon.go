package ccf

// Bits of Icon.Type.
const (
	iconColor      = 0x0001
	iconFourLevels = 0x0100
	iconCompressed = 0x8000

	iconIndexed = 0x0701 // The type with 256 colours.
	iconUnknown = 0x1f00 // One real file has it, without data.
)

// NewIcon returns an uncompressed image with four levels. pixels has the form
// that Pixels returns, and Validate limits the size.
func NewIcon(width, height uint16, pixels []uint8) *Icon {
	w := int(width)
	stride := (w + 7) / 8 * 2
	data := make([]byte, stride*int(height))
	for i, level := range pixels {
		x, y := i%w, i/w
		data[y*stride+x/4] |= (level & 3) << (6 - x%4*2)
	}
	return &Icon{Width: width, Height: height, Type: iconFourLevels, Data: data}
}

// NewColorIcon returns an image with 256 colours. pixels has one index for each
// pixel, row by row, and Validate limits the size.
func NewColorIcon(width, height uint16, pixels []uint8) *Icon {
	// ProntoEdit starts each icon at an even offset.
	data := append(make([]byte, 0, len(pixels)+1), pixels...)
	return &Icon{Width: width, Height: height, Type: iconIndexed, Data: data[:len(data)+len(data)%2]}
}

// HasColor reports whether the pixels are indexes of the 256 colours. A colour
// file can hold grey images too.
func (i *Icon) HasColor() bool { return i.Type == iconIndexed }

// Supported reports whether Pixels knows the type of the image.
func (i *Icon) Supported() bool {
	switch {
	case i.HasColor():
		return true
	case i.Type&iconColor != 0, i.Type == iconUnknown:
		return false
	}
	return !i.Compressed() || i.Type&iconFourLevels != 0
}

// Compressed reports whether Data is run-length encoded.
func (i *Icon) Compressed() bool { return i.Type&iconCompressed != 0 }

// Pixels returns one value per pixel, row by row: a level from 0 (black) to 3
// (white), or an index when the image has color. Do not modify the result.
func (i *Icon) Pixels() ([]uint8, error) {
	fourLevels := i.Type&iconFourLevels != 0
	if !i.Supported() {
		return nil, i.fail("type", int64(i.Type), "unsupported image type")
	}
	var pixels []uint8
	switch {
	case i.HasColor():
		// Many files have more bytes after the last row. Rows have no padding.
		if total := int(i.Width) * int(i.Height); total <= len(i.Data) {
			pixels = i.Data[:total:total]
		}
	case i.Compressed():
		pixels = i.unpackRuns()
	case fourLevels:
		pixels = i.unpackRows((int(i.Width)+7)/8*2, 2, [4]uint8{0, 1, 2, 3})
	default:
		// Tonto draws a set bit as the background. ccf-schema.txt says the
		// opposite, but then the drawings of a real layout are negatives.
		foreground, background := uint8(i.Type>>9&3), uint8(i.Type>>11&3)
		pixels = i.unpackRows((int(i.Width)+7)/8, 1, [4]uint8{foreground, background})
	}
	if int64(len(pixels)) != int64(i.Width)*int64(i.Height) {
		return nil, i.fail("size", int64(i.Length), "too little data for the width and height")
	}
	return pixels, nil
}

func (i *Icon) fail(field string, value int64, reason string) error {
	offset := i.Offset
	if field == "type" {
		offset += 6
	}
	return &FormatError{Offset: offset, Record: "icon", Field: field, Value: value, Reason: reason}
}

// unpackRows returns nil when Data is too short.
func (i *Icon) unpackRows(stride, bits int, levels [4]uint8) []uint8 {
	width, height := int(i.Width), int(i.Height)
	if int64(stride)*int64(height) > int64(len(i.Data)) {
		return nil
	}
	pixels := make([]uint8, 0, width*height)
	perByte := 8 / bits
	for y := range height {
		row := i.Data[y*stride:]
		for x := range width {
			shift := 8 - bits - x%perByte*bits
			pixels = append(pixels, levels[row[x/perByte]>>shift&(1<<bits-1)])
		}
	}
	return pixels
}

// unpackRuns grows the result from Data, because a hostile width and height
// can ask for 4 GiB.
func (i *Icon) unpackRuns() []uint8 {
	total := int64(i.Width) * int64(i.Height)
	var pixels []uint8
	for _, b := range i.Data {
		if b&0x80 != 0 {
			for range b>>2&0x1f + 4 {
				pixels = append(pixels, b&3)
			}
		} else {
			pixels = append(pixels, b>>4&3, b>>2&3, b&3)
		}
		if int64(len(pixels)) >= total {
			return pixels[:total]
		}
	}
	return pixels
}
