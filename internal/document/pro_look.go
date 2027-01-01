package document

import (
	"cmp"
	"fmt"
	"image/color"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/wimpysworld/Prontosaurus/internal/panel"
	"github.com/wimpysworld/Prontosaurus/internal/xcf"
)

// lookIn returns the appearance of an item or a firm key, or nil.
func lookIn(control ID) *xcf.Look {
	switch r := control.record.(type) {
	case *xcf.Item:
		return &r.Look
	case *xcf.Key:
		return &r.Look
	}
	return nil
}

func (f *professional) states(control ID) []string {
	switch r := control.record.(type) {
	case *xcf.Key:
		return []string{"Normal", "Pressed"}
	case *xcf.Item:
		switch r.Kind {
		case xcf.ItemButton:
			return []string{"Normal", "Pressed"}
		case xcf.ItemPanel, xcf.ItemSystem:
			return []string{""}
		}
	}
	return nil
}

// letterSizes holds the sizes that the vendor editor offers, in pixels.
var letterSizes = []int{8, 10, 12, 14, 16, 18, 20, 22, 24, 28, 32, 48, 72}

func (f *professional) fonts() []string {
	var names []string
	for _, size := range letterSizes {
		names = append(names, count(size, "pixel"))
	}
	return names
}

func (f *professional) font(control ID) (int, string) {
	l := lookIn(control).Label
	name := fileText(l.FontName.Value)
	return slices.Index(letterSizes, l.FontSize.Value), strings.TrimPrefix(name+", "+count(l.FontSize.Value, "pixel"), ", ")
}

// setFont keeps the name of the font, because only the vendor editor can tell
// which ones the remote has.
func (f *professional) setFont(control ID, i int) changes {
	return replace(&lookIn(control).Label.FontSize.Value, letterSizes[i])
}

func (f *professional) palette() color.Palette { return panel.Colors }

func (f *professional) colourIn(control ID, state int, ink bool) *xcf.Color {
	l := lookIn(control)
	switch {
	case ink: // Both states share it.
		return &l.Label.Color.Value
	case state == 1:
		return &l.BackgroundPressed.Value
	}
	return &l.Background.Value
}

func (f *professional) colour(control ID, state int, ink bool) (int, color.Color) {
	c := f.colourIn(control, state, ink)
	stored := color.RGBA{c.R, c.G, c.B, 255}
	return slices.Index(f.palette(), color.Color(stored)), stored
}

func (f *professional) setColour(control ID, state int, ink bool, i int) changes {
	c := f.palette()[i].(color.RGBA)
	return replace(f.colourIn(control, state, ink), xcf.Color{R: c.R, G: c.G, B: c.B})
}

// professionalAlignments leaves out two places at the right, because no real file
// has them.
var professionalAlignments = []string{
	"Top Left", "Top Center", "Middle Left", "Middle Center", "Middle Right", "Bottom Left", "Bottom Center",
}

func (f *professional) alignments() []string {
	var names []string
	for _, value := range professionalAlignments {
		names = append(names, alignment(value))
	}
	return names
}

func (f *professional) alignment(control ID) (int, string) {
	value := lookIn(control).Label.Alignment.Value
	return slices.Index(professionalAlignments, value), cmp.Or(alignment(value), "Not set")
}

func (f *professional) setAlignment(control ID, i int) changes {
	return replace(&lookIn(control).Label.Alignment.Value, professionalAlignments[i])
}

// pictures holds the codes of the Philips screen font with a symbol. The font of a
// Professional remote has each one at its code plus symbolPage.
const (
	pictures = "\u007f\u0080\u0081\u0083\u0085\u0086\u0087\u0089\u008b\u008d\u008e\u008f\u0090\u0095\u0096\u0097\u0099\u009b\u009d\u009e\u00a0" +
		"¢£¤¥¦§©ª«¬\u00ad®¯°±²³¶·¹º»¼½¾ÀÁÂÃÄÅÆÇÈÉÊËÌÍÎÏ×àáãåæìíðñõ÷øýþÿ"
	symbolPage = 0xf000
)

func (f *professional) caption(control ID) (string, int) {
	l := lookIn(control).Label
	text, points := l.Text.Value, (panel.LetterSize(l.FontSize.Value)*72+48)/96
	if symbol, _ := utf8.DecodeRuneInString(strings.TrimSpace(l.Symbol.Value)); l.UsesSymbol.Value && symbol > symbolPage && symbol <= symbolPage+0xff {
		text = string(symbol - symbolPage)
	}
	return text, points
}

func (f *professional) screenText() string {
	size := f.area(nil).Size()
	return fmt.Sprintf("%d × %d pixels, colour", size.X, size.Y)
}
