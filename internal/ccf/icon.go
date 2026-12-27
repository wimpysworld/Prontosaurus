package ccf

// Bits of Icon.Type.
const (
	iconColor      = 0x0001
	iconFourLevels = 0x0100
	iconCompressed = 0x8000
)

// Compressed reports whether Data is run-length encoded.
func (i *Icon) Compressed() bool { return i.Type&iconCompressed != 0 }

// Pixels returns one level per pixel, from 0 (black) to 3 (white), row by row.
func (i *Icon) Pixels() ([]uint8, error) {
	fourLevels := i.Type&iconFourLevels != 0
	if i.Type&iconColor != 0 || (i.Compressed() && !fourLevels) {
		return nil, i.fail("type", int64(i.Type), "unsupported image type")
	}
	var pixels []uint8
	switch {
	case i.Compressed():
		pixels = i.unpackRuns()
	case fourLevels:
		pixels = i.unpackRows((int(i.Width)+7)/8*2, 2, [4]uint8{0, 1, 2, 3})
	default:
		// The bit meaning is unresolved: ccf-schema.txt says that 1 is the
		// foreground, and Tonto draws 1 as the background. This follows the
		// schema.
		foreground, background := uint8(i.Type>>9&3), uint8(i.Type>>11&3)
		pixels = i.unpackRows((int(i.Width)+7)/8, 1, [4]uint8{background, foreground})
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
