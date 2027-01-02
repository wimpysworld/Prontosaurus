package document

import (
	"image"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/wimpysworld/Prontosaurus/internal/panel"
)

// symbols names each code of the Philips screen font with a symbol. The font draws
// the other codes as Latin-1 letters. The font of a Professional remote has each
// symbol at its code plus symbolPage.
var symbols = map[rune]string{
	0x7f: "Picture in picture", 0x80: "Full picture", 0x81: "Move small picture", 0x83: "Small picture size",
	0x85: "Pause", 0x86: "Stop", 0x87: "Play", 0x89: "Play backwards", 0x8b: "Freeze",
	0x8d: "Picture mosaic", 0x8e: "Small picture up", 0x8f: "Lock",
	0x90: "Timer", 0x95: "Left", 0x96: "Previous channel", 0x97: "Right",
	0x99: "Slow play", 0x9b: "Slow play backwards", 0x9d: "Light", 0x9e: "Teletext",
	0xa0: "Rewind", 0xa2: "Slow motion", 0xa3: "Person", 0xa4: "Sound I-II", 0xa5: "Power", 0xa6: "Mountains",
	0xa7: "Down", 0xa9: "Record", 0xaa: "Previous", 0xab: "Eject", 0xac: "Up",
	0xad: "Teletext page up", 0xae: "Step forward", 0xaf: "Teletext size",
	0xb0: "Teletext lines", 0xb1: "Subtitles", 0xb2: "Two digits", 0xb3: "Fast forward", 0xb6: "Step back",
	0xb7: "Screen off", 0xb9: "Brightness", 0xba: "Next", 0xbb: "Contrast", 0xbc: "Brightness and contrast",
	0xbd: "Colour", 0xbe: "Slow motion backwards",
	0xc0: "Freeze half picture", 0xc1: "Swap pictures", 0xc2: "Two pictures", 0xc3: "Wide picture", 0xc4: "PP",
	0xc5: "Freeze small picture", 0xc6: "Teletext information", 0xc7: "Freeze picture", 0xc8: "Clock",
	0xc9: "Enter", 0xca: "Help", 0xcb: "Clock on screen", 0xcc: "Guide", 0xcd: "Source", 0xce: "Output", 0xcf: "Input",
	0xd7: "Teletext page down",
	0xe0: "Information", 0xe1: "Rotate picture", 0xe3: "Picture height", 0xe5: "Stereo", 0xe6: "Screen",
	0xec: "Music", 0xed: "Surround",
	0xf0: "Mute", 0xf1: "More information", 0xf5: "Add small picture", 0xf7: "Left and right",
	0xf8: "Input and output", 0xfd: "Surround field", 0xfe: "Dolby", 0xff: "DTS",
}

const symbolPage = 0xf000

// loneSymbol returns the code of a text that is one symbol, or 0.
func loneSymbol(text string) rune {
	if r, size := utf8.DecodeRuneInString(text); size == len(text) && symbols[r] != "" {
		return r
	}
	return 0
}

// A Symbol is a letter of a label that the remote draws as a picture.
type Symbol struct {
	Letter, Name string
	Picture      *image.Alpha // In native pixels. Do not modify it.
}

// Symbols returns the symbols that the font of the selected control has, by name.
// ok is false when a label of this file has no letters for symbols.
func (d *Document) Symbols() (all []Symbol, ok bool) {
	control := d.Selected()
	if len(d.States(control)) == 0 || ofProfessional(d.format) {
		return nil, false
	}
	_, points := d.format.caption(control)
	letters := d.format.letters()
	for code, name := range symbols {
		if letters == panel.ClassicLetters && code >= 0xfe {
			continue // Its font has other pictures than those of Dolby and DTS.
		}
		if letters.Symbol(code, points) != nil {
			// The pictures have one size that is easy to see.
			all = append(all, Symbol{string(code), name, letters.Symbol(code, 14)})
		}
	}
	slices.SortFunc(all, func(a, b Symbol) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return all, true
}

// words puts the name of each symbol in its place, for example "Power" for "¥". A
// code that touches a letter stays, because a person meant the ã of "Gravação". A
// name that the text already has does not come twice.
func words(text string) string {
	if !strings.ContainsFunc(text, func(r rune) bool { return symbols[r] != "" }) {
		return text
	}
	var b strings.Builder
	has := " " + strings.ToLower(strings.Join(strings.Fields(text), " ")) + " "
	runes := []rune(text)
	letter := func(i int) bool {
		return i >= 0 && i < len(runes) && unicode.IsLetter(runes[i]) && symbols[runes[i]] == ""
	}
	for i, r := range runes {
		inWord := unicode.IsLetter(r) && (letter(i-1) || letter(i+1))
		switch name := symbols[r]; {
		case name == "" || inWord:
			b.WriteRune(r)
		case strings.Contains(has, " "+strings.ToLower(name)+" "):
			b.WriteByte(' ')
		default:
			b.WriteString(" " + name + " ")
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// spell returns a text in the Philips screen font for a list, as label does.
func spell(text string) string { return label(words(text)) }
