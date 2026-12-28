package document

import (
	"cmp"
	"fmt"
	"image/color"
	"slices"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/panel"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

// looks is the part of format for the font, the colours and the alignment of a
// control. Only states accepts any ID. The other methods need a control with
// states, and Document checks the state and the index of a choice.
type looks interface {
	states(control ID) []string // Nil when the look cannot change.
	fonts() []string
	font(control ID) (int, string) // An index in fonts, or -1, and the name.
	setFont(control ID, i int) changes
	palette() color.Palette
	// colour also returns the index in the palette, or -1. An ink is the colour of
	// the text, and the other colour is the background.
	colour(control ID, state int, ink bool) (int, color.Color)
	setColour(control ID, state int, ink bool, i int) changes
	alignments() []string // Nil when the format stores none.
	alignment(control ID) (int, string)
	setAlignment(control ID, i int) changes
}

// States returns the names of the looks of a control. A frame or a panel has
// one, without a name. It returns nil when the look cannot change, and each
// other method for a look then returns nothing or changes nothing.
func (d *Document) States(control ID) []string {
	if d.format == nil || d.ReadOnly() != "" {
		return nil
	}
	return d.format.states(control)
}

// Fonts returns the names of the fonts that a control can have.
func (d *Document) Fonts() []string { return d.format.fonts() }

// Font returns the name of the font of a control, and its index in Fonts. The
// index is -1 for a stored font that is not there.
func (d *Document) Font(control ID) (int, string) {
	if len(d.States(control)) == 0 {
		return -1, ""
	}
	return d.format.font(control)
}

// SetFont gives a control a font from Fonts.
func (d *Document) SetFont(control ID, i int) {
	if len(d.States(control)) > 0 && i >= 0 && i < len(d.Fonts()) {
		d.changedLook("Changed the font of", control, d.format.setFont(control, i))
	}
}

// Palette returns the colours that a control can have. Do not modify it.
func (d *Document) Palette() color.Palette { return d.format.palette() }

// ColourNames returns the name of each colour in Palette.
func (d *Document) ColourNames() []string {
	names := make([]string, len(d.Palette()))
	for i := range names {
		switch {
		case len(names) > 16:
			names[i] = fmt.Sprintf("Colour %d", i)
		case len(names) == len(greyNames):
			names[i] = greyNames[i]
		case i == 0:
			names[i] = "Black"
		case i == len(names)-1:
			names[i] = "White"
		default:
			names[i] = fmt.Sprintf("Grey %d", i)
		}
	}
	return names
}

var greyNames = [4]string{"Black", "Dark grey", "Light grey", "White"}

// Colour returns the colour of the text or of the background in one of States.
// The index in Palette is -1 for a stored colour that is not there. The colour is
// nil when there is no such state.
func (d *Document) Colour(control ID, state int, ink bool) (int, color.Color) {
	if state < 0 || state >= len(d.States(control)) {
		return -1, nil
	}
	return d.format.colour(control, state, ink)
}

// SetColour changes one colour of one state to a colour from Palette.
func (d *Document) SetColour(control ID, state int, ink bool, i int) {
	if state < 0 || state >= len(d.States(control)) || i < 0 || i >= len(d.Palette()) {
		return
	}
	verb := "Changed the background of"
	if ink {
		verb = "Changed the text colour of"
	}
	d.changedLook(verb, control, d.format.setColour(control, state, ink, i))
}

// Alignments returns the names of the places for the text, or nil when the
// format stores none.
func (d *Document) Alignments() []string { return d.format.alignments() }

// Alignment returns the name of the alignment of a control, and its index in
// Alignments. The index is -1 for a stored value that is not there.
func (d *Document) Alignment(control ID) (int, string) {
	if len(d.States(control)) == 0 {
		return -1, ""
	}
	return d.format.alignment(control)
}

// SetAlignment gives the text of a control a place from Alignments.
func (d *Document) SetAlignment(control ID, i int) {
	if len(d.States(control)) > 0 && i >= 0 && i < len(d.Alignments()) {
		d.changedLook("Changed the alignment of", control, d.format.setAlignment(control, i))
	}
}

func (d *Document) changedLook(verb string, control ID, undo changes) {
	if len(undo) > 0 {
		d.edited(d.Selection, d.Selection, undo)
		d.Message = d.said(verb, Part{Control: control})
	}
}

// replace changes a value, and returns nothing when it has the new one already.
func replace[T comparable](p *T, value T) changes {
	if *p == value {
		return nil
	}
	undo := changes{keep(p)}
	*p = value
	return undo
}

// states puts the two states that the screen shows now first.
func (f *classic) states(control ID) []string {
	c, ok := control.record.(*ccf.Child)
	switch {
	case !ok:
		return nil
	case c.Frame != nil:
		return []string{""}
	case panel.State(c.Button, false) == ccf.ActiveUnselected:
		return []string{"Normal", "Pressed", "Normal, no actions", "Pressed, no actions"}
	}
	return []string{"Normal", "Pressed", "Normal, with actions", "Pressed, with actions"}
}

func (f *classic) fonts() []string {
	return []string{"None", "8 points", "10 points", "12 points", "14 points", "16 points", "18 points"}
}

func fontOf(control ID) *uint8 {
	c := control.record.(*ccf.Child)
	if c.Frame != nil {
		return &c.Frame.Font
	}
	return &c.Button.Font
}

func (f *classic) font(control ID) (int, string) {
	names := f.fonts()
	if i := int(*fontOf(control)); i < len(names) {
		return i, names[i]
	}
	return -1, "Unknown, shown at 8 points" // As panel.Points does.
}

func (f *classic) setFont(control ID, i int) changes {
	return replace(fontOf(control), uint8(i)) //nolint:gosec // The list of fonts limits it.
}

func (f *classic) palette() color.Palette { return panel.Palette(f.file.HasColor()) }

// colorsOf returns the field with the colours of one of the states.
func colorsOf(control ID, state int) *ccf.Color {
	c := control.record.(*ccf.Child)
	if c.Frame != nil {
		return &c.Frame.Colors
	}
	i := panel.State(c.Button, state%2 == 1)
	if state >= 2 {
		i ^= ccf.ActiveUnselected // The same state with or without actions.
	}
	return &c.Button.States[i].Colors
}

func (f *classic) colour(control ID, state int, ink bool) (int, color.Color) {
	c := colorsOf(control, state)
	i := c.Background()
	if ink {
		i = c.Foreground()
	}
	return int(i), f.palette()[i]
}

// setColour keeps the bits of the other colour, because the three copies of the
// background can differ in a file. A new background goes in all three.
func (f *classic) setColour(control ID, state int, ink bool, i int) changes {
	if old, _ := f.colour(control, state, ink); old == i {
		return nil
	}
	c := colorsOf(control, state)
	raw, value := c.Raw, uint32(i) //nolint:gosec // The palette limits it.
	switch {
	case c.Indexed && ink:
		raw = raw&0xffffff | value<<24
	case c.Indexed:
		raw = raw&0xff000000 | value*0x010101
	case ink:
		raw = raw&^3 | value
	default:
		raw = raw&3 | value*0x54
	}
	return replace(&c.Raw, raw)
}

func (f *classic) alignments() []string { return nil }

func (f *classic) alignment(ID) (int, string) { return -1, "" }

func (f *classic) setAlignment(ID, int) changes { return nil }

func (f *ng) states(control ID) []string {
	if i, ok := control.record.(*pcf.Item); ok {
		switch i.Kind {
		case pcf.ItemButton:
			return []string{"Normal", "Pressed"}
		case pcf.ItemPanel:
			return []string{""}
		}
	}
	return nil
}

// pageFonts holds the fonts of real files, in the order of fonts.
var pageFonts = []pcf.Font{
	{Name: "NONE"},
	{Name: "STANDARD", Size: 8},
	{Name: "STANDARD", Size: 10},
	{Name: "STANDARD", Size: 12},
	{Name: "STANDARD", Size: 14},
	{Name: "STANDARD", Size: 16},
}

func (f *ng) fonts() []string {
	switch {
	case f.ipronto():
		return []string{"None", "8 points", "10 points", "12 points", "14 points", "16 points", "18 points", "20 points"}
	case f.neo():
		return []string{"8 points", "10 points", "12 points"}
	case f.pro41():
		return []string{
			"None", "8 points", "10 points", "12 points", "14 points", "16 points",
			"18 points", "20 points", "22 points", "24 points", "28 points",
		}
	}
	return []string{"None", "8 points", "10 points", "12 points", "14 points", "16 points"}
}

func (f *ng) storedFonts() []pcf.Font {
	switch {
	case f.ipronto():
		return iprontoFonts
	case f.neo():
		return neoFonts
	case f.pro41():
		return pro41Fonts
	}
	return pageFonts
}

func (f *ng) font(control ID) (int, string) {
	font := control.record.(*pcf.Item).Font.Value
	if font.Size == 0 { // The name can be absent.
		return 0, "None"
	}
	return slices.Index(f.storedFonts(), font), font.Name + ", " + count(font.Size, "point")
}

func (f *ng) setFont(control ID, i int) changes {
	if old, _ := f.font(control); old == i {
		return nil
	}
	return replace(&control.record.(*pcf.Item).Font.Value, f.storedFonts()[i])
}

// pageGreys holds the 16 greys that the files of the remotes without colour use.
var pageGreys = func() color.Palette {
	var p color.Palette
	for i := range uint8(16) {
		p = append(p, color.RGBA{i * 17, i * 17, i * 17, 255})
	}
	return p
}()

func (f *ng) palette() color.Palette {
	switch f.greys() {
	case len(neoGreys):
		return neoGreys
	case len(pageGreys):
		return pageGreys
	}
	return panel.Colors
}

func pageColour(control ID, state int, ink bool) *pcf.Color {
	i := control.record.(*pcf.Item)
	switch {
	case state == 0 && ink:
		return &i.TextColor.Value
	case state == 0:
		return &i.BGColor.Value
	case ink:
		return &i.TextColorPressed.Value
	}
	return &i.BGColorPressed.Value
}

func (f *ng) colour(control ID, state int, ink bool) (int, color.Color) {
	c := pageColour(control, state, ink)
	stored := color.RGBA{c.R, c.G, c.B, 255}
	return slices.Index(f.palette(), color.Color(stored)), stored
}

func (f *ng) setColour(control ID, state int, ink bool, i int) changes {
	c := f.palette()[i].(color.RGBA)
	return replace(pageColour(control, state, ink), pcf.Color{R: c.R, G: c.G, B: c.B})
}

var pageAlignments = []string{
	"LEFT TOP", "CENTER TOP", "RIGHT TOP",
	"LEFT CENTER", "CENTER CENTER", "RIGHT CENTER", //nolint:dupword // One word for each axis.
	"LEFT BOTTOM", "CENTER BOTTOM", "RIGHT BOTTOM",
}

func (f *ng) alignments() []string {
	if f.neo() {
		return nil
	}
	var names []string
	for _, value := range pageAlignments {
		names = append(names, alignment(value))
	}
	return names
}

func (f *ng) alignment(control ID) (int, string) {
	value := control.record.(*pcf.Item).TextAlignment.Value
	return slices.Index(pageAlignments, value), cmp.Or(alignment(value), "Not set")
}

func (f *ng) setAlignment(control ID, i int) changes {
	return replace(&control.record.(*pcf.Item).TextAlignment.Value, pageAlignments[i])
}
