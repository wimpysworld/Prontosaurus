package document

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/wimpysworld/Prontosaurus/internal/gallery"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

// A ProntoNEO and an iPronto file are an ng too. These values differ from those of
// a Pronto NG file.

const (
	neoMaxActions = 250
	neoMaxLabel   = 100
	// The file stores each vertical position with this many pixels more.
	neoTop = 21
	// No gallery item has these screens, so the document refuses each of them.
	neoScreen     gallery.Screen = "4 greys and 100 × 129 pixels"
	iprontoScreen gallery.Screen = "24-bit colour and larger pages"
)

var errNEOCode = errors.New("Prontosaurus cannot write a new infrared code in this kind of file yet") //nolint:staticcheck // It starts with a name.

var neoFonts = []pcf.Font{{Name: "STANDARD", Size: 8}, {Name: "STANDARD", Size: 10}, {Name: "STANDARD", Size: 12}}

var iprontoFonts = append(slices.Clone(pageFonts), pcf.Font{Name: "STANDARD", Size: 18}, pcf.Font{Name: "STANDARD", Size: 20})

var neoGreys = color.Palette{
	color.RGBA{0, 0, 0, 255}, color.RGBA{0x55, 0x55, 0x55, 255}, color.RGBA{0xaa, 0xaa, 0xaa, 255}, color.RGBA{255, 255, 255, 255},
}

// neoKeyNames holds the names of the hard keys by their number in an action.
var neoKeyNames = map[int]string{
	1: "Backlight", 2: "Page up", 3: "Page down", 4: "Mode", 5: "Middle left", 6: "Middle right", 7: "Device",
	8: "Volume up", 9: "Volume down", 10: "Channel up", 11: "Channel down",
	12: "Cursor up", 13: "Cursor down", 14: "Cursor left", 15: "Cursor right", 16: "OK", 17: "Mute", 18: "f key",
}

// rc3200KeyNames holds the names that differ on the RC3200.
var rc3200KeyNames = map[int]string{18: "Exit", 19: "Menu", 20: "Status"}

// iprontoKeyNames holds the names of all the hard keys of an iPronto. Its key 12 is
// another one than that of the other remotes.
var iprontoKeyNames = map[int]string{8: "Volume up", 9: "Volume down", 10: "Channel up", 11: "Channel down", 12: "Mute"}

// neo reports whether the file has the dialect of a ProntoNEO, also for an iPronto.
func (f *ng) neo() bool     { return f.file.Variant.Family() == pcf.NEO || f.ipronto() }
func (f *ng) ipronto() bool { return f.file.Variant.Family() == pcf.IPronto }

// full says why a ProntoNEO file cannot hold the last edit, or returns nil. After a
// deletion, an action can still name a button that is not on a page.
func (f *ng) full() error {
	if !f.neo() {
		return nil
	}
	return f.file.Full()
}

// area returns the screen, and greys the number of its greys, or 0 for colour.
func (f *ng) area() image.Rectangle {
	size := f.file.PageSize()
	if f.pro41() {
		size = f.pro41Size()
	}
	return image.Rect(0, 0, size.Width, size.Height)
}

func (f *ng) greys() int {
	switch {
	case f.ipronto():
		return 0
	case f.neo():
		return len(neoGreys)
	case f.file.Variant.Grey():
		return len(pageGreys)
	}
	return 0
}

func (f *ng) keyName(id int) string {
	switch {
	case f.pro41():
		return pro41KeyName(id)
	case !f.neo():
		return keyNames[id]
	case f.ipronto():
		return iprontoKeyNames[id]
	case f.file.Variant.Type == "001" && rc3200KeyNames[id] != "":
		return rc3200KeyNames[id]
	}
	return neoKeyNames[id]
}

func (f *ng) newBitmap(img image.Image) (*pcf.Bitmap, error) {
	switch {
	case f.ipronto():
		return pcf.NewIProntoBitmap(img)
	case f.neo():
		return pcf.NewNEOBitmap(img)
	}
	return pcf.NewBitmap(img, f.file.Variant.Grey())
}

// imageLimit is the size of the largest new image.
func (f *ng) imageLimit() image.Point {
	limit := f.area().Size()
	if f.ipronto() {
		limit.X++ // The images of the vendor editor for a full page have one more pixel.
	}
	return limit
}

// CannotAddDevice says why AddPart cannot add a device to the open file, or
// returns an empty string.
func (d *Document) CannotAddDevice() string {
	if f, ok := d.format.(*ng); ok {
		return f.file.CannotAddDevice()
	}
	return ""
}

// neoStep changes a step so that the document only moves, copies or deletes it. It
// does so for the infrared codes of version 4.1 too.
// The function of a database code is in the record of its button or key.
func neoStep(s Step) Step {
	switch s.page.Kind {
	case pcf.ActionIRCode:
		s.Kind = -1
	case pcf.ActionDatabaseCode:
		s.page.Kind = pcf.ActionDeviceCode
	}
	return s
}

// checkNEOLabel refuses a label that the remote cannot show. Its font has no
// character for the end of a line, and no real file has one.
func checkNEOLabel(raw []byte) error {
	switch {
	case slices.Contains(raw, '\n'):
		return errors.New("a label of this remote can have only one line")
	case len(raw) > neoMaxLabel:
		return fmt.Errorf("a label of this remote can have only %d characters", neoMaxLabel)
	}
	return nil
}

func (f *ng) isFull(list ID) bool { return f.neo() && len(pageSteps(list)) >= neoMaxActions }

// maxPlace is the highest position. The file must hold it in 16 bits.
func (f *ng) maxPlace() int {
	if f.file.Variant.Family() == pcf.NEO {
		return math.MaxInt16 - neoTop
	}
	return math.MaxInt16
}
