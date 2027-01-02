package document

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/gallery"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

// A Professional file of version 4.1 is an ng too. These values differ from those
// of a Pronto NG file. The names come from the later versions.

func (f *ng) pro41() bool { return f.file.Variant.Family() == pcf.Pro41 }

// ofProfessional reports whether a format is a Professional file of any version.
func ofProfessional(f format) bool {
	switch f := f.(type) {
	case *professional:
		return true
	case *ng:
		return f.pro41()
	}
	return false
}

// needsXCF refuses a Professional file with another extension, because a gallery
// and a file of the vendor editor have the same archive comment.
func needsXCF(path string) error {
	if path != "" && !strings.EqualFold(filepath.Ext(path), ".xcf") {
		return fmt.Errorf("%w: only a Professional file with the extension .xcf is a configuration", ccf.ErrOtherFile)
	}
	return nil
}

// pro41Fonts holds the fonts of real files.
var pro41Fonts = append(slices.Clone(iprontoFonts),
	pcf.Font{Name: "STANDARD", Size: 22}, pcf.Font{Name: "STANDARD", Size: 24}, pcf.Font{Name: "STANDARD", Size: 28})

// pro41Size returns the screen. That of the RC9001 is an inference, because its
// only known file has the form of the TSU9600 files.
func (f *ng) pro41Size() pcf.Size {
	if f.file.Variant.Type == "9400" {
		return pcf.Size{Width: 240, Height: 320}
	}
	return pcf.Size{Width: 640, Height: 480}
}

// professionalScreen returns the screen of a Professional remote. The smallest one
// equals that of a Pronto NG, and the TSW9500 has the one of 320 pixels.
func professionalScreen(width int) gallery.Screen {
	switch width {
	case 240:
		return gallery.Colour
	case 320:
		return gallery.Wall
	}
	return gallery.Large
}

// backlight is a key of the files that the key map of no Professional remote has.
const backlight = 1

func pro41KeyName(id int) string {
	if id == backlight {
		return "Backlight"
	}
	return professionalKeys[id]
}

func (f *ng) pro41Facts() string {
	keys := map[int]bool{}
	for _, k := range f.file.Keys {
		keys[k.KeyID.Value] = true
	}
	delete(keys, backlight)
	size := f.pro41Size()
	return fmt.Sprintf("%d × %d pixels, colour, %s", size.Width, size.Height, count(len(keys), "hard key"))
}

// specialJumps holds the words for each SPECIALACTION of real files.
var specialJumps = map[string]string{
	"Home": "Go to the home activity", "Page Up": "Go to the previous page", "Page Down": "Go to the next page",
	"Browse Backward": "Go back",
}

// keptText returns an action of version 4.1 that Prontosaurus only keeps in words.
func keptText(a *pcf.Action) StepText {
	switch a.Kept {
	case "MYDBCODE":
		name, function := labelOf(a.Texts[0]), labelOf(a.Texts[4])
		if name = cmp.Or(name, function); name != "" {
			return StepText{Icon: "signal", Verb: "Send the database code", Name: label(name)}
		}
		return StepText{Icon: "signal", Verb: "Send a database code"}
	case "UEICODE":
		return StepText{Icon: "signal", Verb: "Send a database code"}
	case "SOUNDACTION":
		return StepText{Icon: "beep", Verb: "Play a sound"}
	case "SPECIALACTION":
		if verb := specialJumps[a.FunctionID.Value]; verb != "" {
			return StepText{Icon: "jump", Verb: verb}
		}
	}
	return unknownText()
}

// keyFields returns the switch of a hard key of version 4.1. The list of the key
// stays in the file in both positions.
func (f *ng) keyFields(device ID, list int) []Field {
	d, ok := device.record.(*pcf.Device)
	if !ok || !f.pro41() || list < 1 {
		return nil
	}
	k := keysIn(d)[list-1]
	field := Field{
		Label: "Use the actions of the system device", Kind: FieldSwitch, Value: FieldValue{On: !k.NoPunchThrough},
		Sentences: [2]string{ownActions, "This key uses the actions of the system device."},
	}
	field.set = func(to FieldValue) (changes, error) { return replace(&k.NoPunchThrough, !to.On), nil }
	if d == f.file.SystemDevice.Target {
		field = field.fixed("You cannot change this, because it is the key of the system device.")
	}
	return []Field{field}
}

// scriptOwner returns the button or the page of version 4.1 that a part selects, or
// nil. No other part can have a script there.
func (f *ng) scriptOwner(p Part, list int) (owner any, text string) {
	if !f.pro41() || list > 0 {
		return nil, ""
	}
	switch r := p.Record().record.(type) {
	case *pcf.Item:
		if r.Kind == pcf.ItemButton {
			return r, r.Script
		}
	case *pcf.Page:
		return r, r.Script
	}
	return nil, ""
}

func (f *ng) script(p Part, list int) (storedScript, bool) {
	owner, text := f.scriptOwner(p, list)
	return storedScript{text: text}, owner != nil
}

func (f *ng) cannotScript(p Part, list int) string {
	if f.locked != "" {
		return "The file is read-only, because " + f.locked + "."
	}
	owner, _ := f.scriptOwner(p, list)
	return f.file.CannotScript(owner)
}

func (f *ng) setScript(p Part, list int, text string) (changes, error) {
	owner, _ := f.scriptOwner(p, list)
	undo, err := f.file.SetScript(owner, text)
	if err != nil {
		return nil, err
	}
	if err := f.file.Full(); err != nil {
		changes(undo).back()
		return nil, err
	}
	return undo, nil
}

func (f *ng) setLibrary(device, library ID, name string, data []byte) (changes, error) {
	if f.pro41() {
		return nil, errors.New("a file of version 4.1 holds no libraries")
	}
	return f.withoutScripts.setLibrary(device, library, name, data)
}
