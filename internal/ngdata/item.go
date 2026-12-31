package ngdata

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"

	"golang.org/x/image/bmp"

	"github.com/wimpysworld/Prontosaurus/internal/archive"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

// The marks of the items.
const (
	panelMark   = 0x20
	statusMark  = 0x2c
	buttonMark  = 0x30
	frameMark   = 0x74
	deletedMark = 0x8c
)

const (
	frameSize                 = 0x14
	screenWidth, screenHeight = 240, 320
)

// layout holds the offsets in an item. The colours of a pressed button are at 2.
type layout struct {
	size     int
	colours  int // Of the text and the background. Grey has 1 byte for each, and colour 4.
	place    int // Height, width, y and x, and for a panel y, x, height and width.
	font     int
	count    int // Of the images, or 0 when image is the only one and not a table.
	image    int
	label    int
	target   int // The action list or the system function.
	function int // In the code database, and for a status field its type.
}

var (
	greyLayouts = map[byte]layout{
		buttonMark: {0x1e, 0x04, 0x06, 0x0e, 0x0f, 0x10, 0x14, 0x18, 0x1c},
		panelMark:  {0x18, 0x04, 0x06, 0x02, 0, 0x0e, 0x12, 0x16, 0},
		statusMark: {0x1c, 0x04, 0x06, 0x02, 0x0e, 0x10, 0x14, 0x1a, 0x18},
	}
	colourLayouts = map[byte]layout{
		buttonMark: {0x2a, 0x0a, 0x12, 0x1a, 0x1b, 0x1c, 0x20, 0x24, 0x28},
		panelMark:  {0x1e, 0x04, 0x0c, 0x02, 0, 0x14, 0x18, 0x1c, 0},
		statusMark: {0x22, 0x04, 0x0c, 0x02, 0x14, 0x16, 0x1a, 0x20, 0x1e},
	}
	fonts      = []string{"STANDARD 8", "STANDARD 10", "STANDARD 12", "STANDARD 14", "STANDARD 16", "NONE 0"}
	horizontal = []string{"CENTER", "LEFT", "RIGHT"}
	vertical   = []string{"CENTER", "TOP", "BOTTOM"}
	statuses   = map[int]string{
		0x01: "TIMESTATUS", 0x02: "DATESTATUS", 0x07: "BATTERYLEVELSTATUS",
		0x13: "PAGENUMBERSTATUS", 0x14: "MODULENAMESTATUS", 0x1d: "ACTIONPLAYSTATUS",
	}
)

func (c *converter) item(at uint32) string {
	mark := c.record(at, 2)[1]
	if mark == frameMark {
		return c.frame(at)
	}
	layouts := colourLayouts
	if c.grey {
		layouts = greyLayouts
	}
	l, ok := layouts[mark]
	if !ok {
		switch mark {
		case deletedMark:
			c.refuse("a deleted item")
		default:
			c.refuse("an item of an unknown kind")
		}
		return ""
	}
	r := c.record(at, l.size)
	flags, font := r[0], int(r[l.font])
	across, down := int(flags>>3&3), int(flags>>5&3)
	switch {
	case flags&3 != 0:
		c.refuse("a button with several states")
		return ""
	case flags&4 != 0:
		c.refuse("a hidden item")
		return ""
	case across == 3 || down == 3 || font >= len(fonts):
		c.refuse("an item with an unknown alignment or font")
		return ""
	}
	height, width, y, x := r.s16(l.place), r.s16(l.place+2), r.s16(l.place+4), r.s16(l.place+6)
	if mark == panelMark {
		height, width, y, x = y, x, height, width
	}
	if width < 0 || height < 0 {
		c.damaged("the size of an item is below 0")
	}
	text := fmt.Sprintf("<Position>%d %d</Position>\n<Dimension>%d %d</Dimension>\n", x, y, width, height) +
		c.colours(r, l.colours, "TextColor", "BGColor")
	if mark == buttonMark {
		text += c.colours(r, 2, "TextColorPressed", "BGColorPressed")
	}
	text += "<Font>" + fonts[font] + "</Font>\n"

	kind, system := pcf.ItemPanel, flags&0x80 != 0
	switch mark {
	case panelMark:
		text += c.optional("Bitmap", bitmaps, r.u32(l.image)) + c.optional("Label", texts, r.u32(l.label))
	case buttonMark:
		kind = pcf.ItemButton
		images := c.table(r.u32(l.image), int(r[l.count]))
		if len(images) > 2 {
			c.refuse("a button with several states")
			return ""
		}
		for i, at := range images {
			text += c.optional([]string{"BitmapNormal", "BitmapPressed"}[i], bitmaps, at)
		}
		text += c.optional("Label", texts, r.u32(l.label)) + function(int(r[l.function]), system)
		if !system {
			text += c.optional("ActionList", lists, r.u32(l.target))
		}
	case statusMark:
		kind = pcf.ItemStatus
		status := statuses[r.u16(l.function)]
		if status == "" || !system || r.u32(l.label) != 0 {
			c.refuse("a status field of an unknown kind")
			return ""
		}
		text = "<" + status + "/>" + text + c.refs("Bitmap", bitmaps, c.table(r.u32(l.image), int(r[l.count])))
	}
	if system {
		text += fmt.Sprintf("<GID>%x</GID>\n", r.u16(l.target))
	}
	return fmt.Sprintf("<%s>%s</%[1]s>\n<TextAlignment>%[3]s %[4]s</TextAlignment>\n<SystemObject></SystemObject>\n",
		kind, text, horizontal[across], vertical[down])
}

// frame leaves out the position and the size, because no real PCF file has them in a frame.
func (c *converter) frame(at uint32) string {
	r := c.record(at, frameSize)
	if r[0] != 0 || r.u32(2) != 0 || r.u16(6) != screenHeight || r.u16(8) != screenWidth || r.u32(0x0a) != 0 || r[0x0f] != 0 {
		c.refuse("a frame with an unknown setting")
	}
	return "<FRAME>\n" + c.refs("Item", items, c.table(r.u32(0x10), int(r[0x0e]))) + "</FRAME>\n"
}

// colours returns two colours that follow each other.
func (c *converter) colours(r record, at int, elements ...string) string {
	text := ""
	for i, name := range elements {
		var red, green, blue byte
		if c.grey {
			level := r[at+i]
			if level > 15 {
				c.damaged("a grey level is above 15")
				return ""
			}
			red, green, blue = level*17, level*17, level*17
		} else {
			value := r[at+4*i:]
			if value[3] != 0 {
				c.refuse("an unknown colour")
			}
			red, green, blue = value[0], value[1], value[2]
		}
		text += fmt.Sprintf("<%s>%d %d %d</%[1]s>\n", name, red, green, blue)
	}
	return text
}

// The form of an image: the number of bits of a pixel, and flags.
const (
	pixelBits   = 0x1f
	cornerClear = 0x40 // The colour of the first pixel is transparent.
	alphaPixels = 0x80
)

const maxImageSide = 1024 // The limit of package pcf.

func (c *converter) bitmap(at uint32) string {
	r := c.record(at, 20)
	width, height, stride, form, count, clear := r.u16(8), r.u16(10), r.u16(12), r.u16(14), r.u16(16), r.u16(18)
	size := 20 + 4*count + stride*height
	bits := form & pixelBits
	switch {
	case c.err != nil:
		return ""
	case r.u16(0) != 0x1800 || r.u16(4) != 0x4d42 || r.u16(6) != 100 || r.u16(2) != ((size+1)&^1-4)&0xffff,
		width < 1 || height < 1 || width > maxImageSide || height > maxImageSide || stride < (width*bits+7)/8:
		c.damaged("an image is not correct")
		return ""
	}

	mode, extension := "<NoTransparency/>", "bmp"
	indexed := bits == 1 || bits == 2 || bits == 4 || bits == 8
	switch flags := form &^ pixelBits; {
	case c.grey && !indexed, !indexed && bits != 16 && bits != 24, (bits == 24) != (!indexed && flags&alphaPixels != 0), indexed == (count == 0):
		c.refuse("an image of an unknown form")
		return ""
	case indexed && count > 1<<bits:
		c.damaged("an image is not correct")
		return ""
	case flags == 0 && clear == 0:
	case flags == cornerClear:
		mode = "<UpperLeftTransparency/>"
	case flags == cornerClear|alphaPixels && !c.grey && (!indexed || clear > 0 && clear <= count):
		mode, extension = "<UpperLeftTransparency/>", "png"
	case flags == alphaPixels && !c.grey:
		extension = "png"
		if clear != 0 {
			mode = "<AlphaTransparency/>"
		}
	case flags == 0 && c.grey && clear <= count:
		// A PCF file for a grey remote has one of the 16 greys here, and no palette index.
		level := c.record(at+16+4*uint32(clear), 4)[0] //nolint:gosec // It has 16 bits.
		if level%17 != 0 {
			c.refuse("an image with an unknown transparency")
		}
		mode = fmt.Sprintf("<TransparentColorIndex>%d</TransparentColorIndex>", level/17)
	default:
		c.refuse("an image with an unknown transparency")
		return ""
	}

	// Many large images can share their bytes. The last term is for the headers.
	if c.pixels += 4*width*height + 2048; c.pixels > archive.MaxTotalSize-archive.MaxXMLSize || len(c.images) == archive.MaxMembers-1 {
		c.fail(errors.New("the images of the configuration are too many or too large"))
	}
	data := c.bytes(at, size)
	if data == nil {
		return ""
	}
	img := c.pixelsOf(data[20:], image.Rect(0, 0, width, height), stride, bits, count, extension == "png")
	if img == nil {
		c.damaged("an image is not correct")
		return ""
	}
	var out bytes.Buffer
	encode := bmp.Encode
	if extension == "png" {
		encode = png.Encode
	}
	if err := encode(&out, img); err != nil {
		c.fail(err)
	}
	name := fmt.Sprintf("Bitmap_id%d.%s", c.ids[place{bitmaps, at}], extension)
	c.images = append(c.images, &pcf.Member{Name: "Bitmaps/" + name, Data: out.Bytes()})
	return `<FileName>.\Bitmaps\` + name + "</FileName>\n" + mode + "\n"
}

// pixelsOf returns the image of a palette with count colours and the rows after it,
// or nil when a pixel has a colour outside the palette.
func (c *converter) pixelsOf(data record, r image.Rectangle, stride, bits, count int, alpha bool) image.Image {
	var palette color.Palette
	for i := range count {
		p := data[4*i:][:4]
		if c.grey { // Only the first byte has a known meaning.
			p = []byte{p[0], p[0], p[0], 0}
		}
		if !alpha {
			p = []byte{p[0], p[1], p[2], 255}
		}
		palette = append(palette, color.NRGBA{p[0], p[1], p[2], p[3]})
	}
	indexes, full := image.NewPaletted(r, palette), image.NewNRGBA(r)
	for y := range r.Max.Y {
		row := data[4*count+y*stride:]
		for x := range r.Max.X {
			if count > 0 {
				index := row[x*bits/8] >> (8 - bits - x*bits%8) & (1<<bits - 1)
				if int(index) >= count {
					return nil
				}
				indexes.SetColorIndex(x, y, index)
				full.Set(x, y, palette[index])
				continue
			}
			value := row.u16(x * bits / 8)
			solid := color.NRGBA{uint8(value >> 8 & 0xf8), uint8(value >> 3 & 0xfc), uint8(value << 3 & 0xf8), 255} //nolint:gosec // The masks limit them.
			if alpha {
				solid.A = row[x*3+2]
			}
			full.SetNRGBA(x, y, solid)
		}
	}
	if count > 0 && !alpha {
		return indexes // It keeps the indexes and the small size.
	}
	return full
}
