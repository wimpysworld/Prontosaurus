package document

import (
	"bytes"
	"cmp"
	"fmt"
	"image"
	"image/draw"
	"slices"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/gallery"
	"github.com/wimpysworld/Prontosaurus/internal/mcf"
	"github.com/wimpysworld/Prontosaurus/internal/panel"
	"github.com/wimpysworld/Prontosaurus/internal/xcf"
)

// maxItems limits the keys of an activity, the actions of a macro and the values
// of a record. The window makes a widget for each one, and more make it slow.
const maxItems = 1000

// project is a TSU9200 project. An activity and a device there have the role of
// a device, and a favourite that of a panel.
type project struct {
	viewOnly
	data        []byte // The content of the file.
	file        *mcf.Project
	diagnostics []ccf.Diagnostic
	keys        map[*mcf.Activity]*activityKeys
	owners      map[*mcf.Macro]*mcf.Key // The first key with a macro, because a macro has no name.
	images      map[ID]string           // What imageFact found.
}

// activityKeys holds the keys of an activity.
type activityKeys struct {
	own    *mcf.Key   // The one for the actions of the activity itself, or nil.
	others []*mcf.Key // The hard keys, those on the screen and those of favourites.
	shown  []HardKey  // For others.
	more   int        // How many keys are not in others.
}

func newProject(data []byte) (*project, error) {
	file, err := mcf.Decode(data)
	if err != nil {
		return nil, err
	}
	f := &project{
		data: data, file: file, diagnostics: slices.Clone(file.Validate()),
		keys: map[*mcf.Activity]*activityKeys{}, owners: map[*mcf.Macro]*mcf.Key{}, images: map[ID]string{},
	}
	for _, a := range file.Activities {
		keys := &activityKeys{}
		f.keys[a] = keys
		for _, k := range a.Keys {
			if k.Number == 0 && keys.own == nil {
				keys.own = k
				continue
			}
			if len(keys.others) == maxItems {
				keys.more++
				continue
			}
			keys.others = append(keys.others, k)
			keys.shown = append(keys.shown, HardKey{
				ID: int(k.Number), List: len(keys.others), Name: keyText(k), Actions: len(actionsOf(k)),
			})
		}
	}
	for _, k := range file.Keys {
		if k.Macro != nil && f.owners[k.Macro] == nil {
			f.owners[k.Macro] = k
		}
	}
	for i := range f.diagnostics { // The tree has no line for these two.
		d := &f.diagnostics[i]
		switch o := d.Object.(type) {
		case *mcf.Function:
			if o.Device != nil {
				d.Within = o.Device
			}
		case *mcf.Key:
			if o.Activity != nil && f.keys[o.Activity].own == o {
				d.Object = o.Activity
			}
		}
	}
	return f, nil
}

// isProject reports whether the data is a SQLite 3 database, as a TSU9200
// project is.
func isProject(data []byte) bool { return bytes.HasPrefix(data, []byte("SQLite format 3\x00")) }

// showsProject reports whether the open file is a TSU9200 project.
func (d *Document) showsProject() bool {
	_, ok := d.format.(*project)
	return ok
}

// DeviceWord returns what the device of the selection is: "device" or
// "activity".
func (d *Document) DeviceWord() string {
	return deviceWord(d.Device)
}

func deviceWord(device ID) string {
	switch device.record.(type) {
	case *mcf.Activity, *xcf.Activity:
		return "activity"
	}
	return "device"
}

// fileText returns a text of the file for the window. A damaged file can have a
// very long one, and the window would then stop.
func fileText(text string) string {
	const longest = 1000
	n := 0
	for i := range text {
		if n++; n > longest {
			text = text[:i] + "…"
			break
		}
	}
	return strings.ReplaceAll(text, "\r\n", "\n")
}

func keyText(k *mcf.Key) string {
	name, word := k.Name, "Hard key"
	switch {
	case k.Favorite != nil:
		name, word = k.Favorite.Name, "Key of favourite"
	case k.Number >= 100: // The name is then the id of a missing favourite.
		name, word = "", "Favourite key"
	case k.Number < 0:
		word = "Screen key"
	}
	if name == "" {
		return fmt.Sprintf("%s %d", word, max(k.Number, -k.Number))
	}
	return label(fileText(name))
}

func (f *project) traits() Traits { return Traits{PanelWord: "favourite"} }

func (f *project) readOnly() string {
	return "Prontosaurus can show a TSU9200 project, but no real project was available to test a save"
}

func (f *project) validate() []ccf.Diagnostic { return f.diagnostics }

func (f *project) encode() ([]byte, error) { return f.data, nil }

func (f *project) rows() []Row {
	var out []Row
	if len(f.file.Activities) > 0 {
		out = append(out, Row{Kind: NodeHeading, Text: "Activities"})
	}
	for _, a := range f.file.Activities {
		out = append(out, Row{Kind: NodeActivity, Text: label(f.name(idOf(a))), Device: idOf(a)})
		for _, v := range a.Favorites {
			out = append(out, Row{Kind: NodePanel, Text: label(f.name(idOf(v))), Device: idOf(a), Panel: idOf(v)})
		}
	}
	if len(f.file.Devices) > 0 {
		out = append(out, Row{Kind: NodeHeading, Text: "Devices"})
	}
	for _, d := range f.file.Devices {
		out = append(out, Row{Kind: NodeDevice, Text: label(f.name(idOf(d))), Device: idOf(d)})
	}
	return out
}

// draw shows the image of a favourite. No source says where the remote puts it.
func (f *project) draw(p ID, _ []panel.Control, _ func(int) bool) *image.RGBA {
	screen := image.NewRGBA(image.Rect(0, 0, mcf.ScreenWidth, mcf.ScreenHeight))
	draw.Draw(screen, screen.Rect, image.White, image.Point{}, draw.Src)
	if v, ok := p.record.(*mcf.Favorite); ok && v.Image != "" {
		if img, err := v.Image.Decode(); err == nil {
			size := img.Bounds().Size()
			at := screen.Rect.Size().Sub(size).Div(2)
			draw.Draw(screen, image.Rectangle{Min: at, Max: at.Add(size)}, img, img.Bounds().Min, draw.Over)
		}
	}
	return screen
}

func (f *project) outline() *panel.Outline { return panel.TSU9200Remote }

// screen names one that no gallery item has.
func (f *project) screen() gallery.Screen { return "colour and 176 × 220 pixels" }

func (f *project) name(record ID) string {
	switch r := record.record.(type) {
	case *mcf.Activity:
		return fileText(r.Name)
	case *mcf.Favorite:
		return fileText(r.Name)
	case *mcf.Device:
		return strings.TrimSpace(fileText(r.Brand) + " " + fileText(r.Model))
	}
	return ""
}

func (f *project) title(record ID) string { return f.name(record) }

// list returns the key, because a key without actions has no macro.
func (f *project) list(owner ID, index int) ID {
	a, _ := owner.record.(*mcf.Activity)
	keys := f.keys[a]
	switch {
	case keys == nil || index > len(keys.others):
		return ID{}
	case index == 0:
		return idOf(keys.own)
	}
	return idOf(keys.others[index-1])
}

func (f *project) hasSystemFunction(ID, int) bool { return false }

func (f *project) hardKeys(device ID) []HardKey {
	if a, ok := device.record.(*mcf.Activity); ok && f.keys[a] != nil {
		return f.keys[a].shown
	}
	return nil
}

func (f *project) keyList(device ID, object any) int {
	k, isKey := object.(*mcf.Key)
	a, isActivity := device.record.(*mcf.Activity)
	if !isKey || !isActivity {
		return 0
	}
	return slices.Index(f.keys[a].others, k) + 1
}

// No source says what the remote does with a jump in a macro in a macro.
func (f *project) linkedJump() (string, Mark) { return cannotFollow, MarkLost }

func (f *project) sharedKey(ID, int) ID { return ID{} }

func actionsOf(k *mcf.Key) []*mcf.Action {
	if k == nil || k.Macro == nil {
		return nil
	}
	return k.Macro.Actions
}

// steps has as many items as stepTexts.
func (f *project) steps(list ID) []Step {
	k, _ := list.record.(*mcf.Key)
	steps := make([]Step, min(len(actionsOf(k)), maxItems+1))
	for i := range steps {
		steps[i] = NewStep(-1)
	}
	return steps
}

func (f *project) stepTexts(list ID) []StepText {
	k, _ := list.record.(*mcf.Key)
	var texts []StepText
	for i, a := range actionsOf(k) {
		if i == maxItems {
			return append(texts, StepText{Icon: "more", Verb: tooLong, Broken: true})
		}
		texts = append(texts, f.actionText(a))
	}
	return texts
}

// actionText returns one action in words. Validate reports a missing target.
func (f *project) actionText(a *mcf.Action) StepText {
	value := label(fileText(a.Value))
	to := func(icon, verb, missing string) StepText {
		if a.Target == nil {
			return StepText{Icon: icon, Verb: missing, Broken: true}
		}
		return StepText{Icon: icon, Verb: verb, Name: f.targetText(a.Target)}
	}
	switch a.Type {
	case "IR":
		return to("signal", "Send", "Send a missing function")
	case "PCX":
		return to("signal", "Send with PCX", "Send a missing function with PCX")
	case "NM":
		return to("link", "Run the macro of", "Run a missing macro")
	case "Delay":
		if a.Value == "1" {
			return waitText(1000)
		}
		return StepText{Icon: "wait", Verb: "Wait " + value + " seconds"}
	case "Sound":
		if parts := strings.Split(value, "|"); len(parts) == 3 {
			value = fmt.Sprintf("duration %s, frequency %s, volume %s", parts[0], parts[1], parts[2])
		}
		return StepText{Icon: "beep", Verb: "Play a sound: " + value}
	case "JumpToMedia":
		return StepText{Icon: "jump", Verb: "Go to media", Name: value}
	case "JumpToHome":
		return to("jump", "Go to the home screen of", "Go to the home screen of a missing activity")
	case "JumpToMore":
		return to("jump", "Go to the More screen for", "Go to the More screen for a missing key")
	case "JumpToFavorite":
		return to("jump", "Go to the favourite", "Go to a missing favourite")
	}
	return unknownText()
}

func (f *project) targetText(target any) string {
	switch t := target.(type) {
	case *mcf.Function:
		return f.functionText(t)
	case *mcf.Activity:
		return label(f.name(idOf(t)))
	case *mcf.Key:
		return keyText(t)
	case *mcf.Favorite:
		return label(f.name(idOf(t)))
	case *mcf.Macro:
		k := f.owners[t]
		switch {
		case k == nil:
			return fmt.Sprintf("no key, number %d", t.ID)
		case k.Activity == nil:
			return keyText(k)
		case k == f.keys[k.Activity].own:
			return label(f.name(idOf(k.Activity)))
		}
		return label(f.name(idOf(k.Activity))) + " › " + keyText(k)
	}
	return ""
}

func (f *project) functionText(v *mcf.Function) string {
	device := "Missing device"
	if v.Device != nil {
		device = label(f.name(idOf(v.Device)))
	}
	return device + " › " + label(fileText(v.Name))
}

// projectNames has plain words for the names of the project values. The panel
// settings have such names in the file.
var projectNames = map[string]string{
	"CustomerName": "Customer", "ProjectName": "Project", "ProntoType": "Remote type", "FileNamePath": "Saved as",
}

// mediaWords says what the number of an activity means.
var mediaWords = map[string]string{"0": "No", "1": "Yes", "2": "No, with PCX", "3": "Yes, with PCX"}

func (f *project) facts(p Part) []Fact {
	var facts []Fact
	add := func(in Group, name, value string) {
		facts = append(facts, Fact{In: in, Label: label(fileText(name)), Value: cmp.Or(fileText(value), "None")})
	}
	limit := func(n int, items string) int {
		if n > maxItems {
			facts = append(facts, Fact{In: InFirst, Value: fmt.Sprintf("Prontosaurus shows only the first %d of %d %s.", maxItems, n, items)})
		}
		return min(n, maxItems)
	}
	switch r := p.Record().record.(type) {
	case nil:
		values := slices.Concat(f.file.Info, f.file.Panel)
		for _, s := range values[:limit(len(values), "values")] {
			add(InFirst, cmp.Or(projectNames[s.Name], s.Name), s.Value)
		}
	case *mcf.Activity:
		add(InFirst, "Media", cmp.Or(mediaWords[r.Media], "Unknown ("+cmp.Or(fileText(r.Media), "no value")+")"))
		var devices []string
		for _, d := range r.Devices[:limit(len(r.Devices), "devices")] {
			devices = append(devices, label(f.name(idOf(d))))
		}
		add(InFirst, "Devices", strings.Join(devices, "\n"))
		add(InFirst, "Icon", f.imageFact(idOf(r), r.Icon))
		keys := f.keys[r]
		limit(len(keys.others)+keys.more, "keys")
	case *mcf.Favorite:
		add(InFirst, "Channel", r.Channel)
		add(InFirst, "Delay", r.Delay)
		for i, v := range []*mcf.Function{r.Start, r.Stop} {
			text := ""
			if v != nil {
				text = f.functionText(v)
			}
			add(InFirst, []string{"Start action", "Stop action"}[i], text)
		}
		add(InFirst, "Image", f.imageFact(idOf(r), r.Image))
	case *mcf.Device:
		add(InFirst, "Brand", r.Brand)
		add(InFirst, "Type", r.Type)
		add(InFirst, "Model", r.Model)
		extender := r.Extender
		if extender == "255" {
			extender = ""
		}
		add(InSending, "Extender", extender)
		add(InSending, "IR port", r.IRPort)
		add(InSending, "Channel", r.Channel)
		add(InSending, "Port", r.Port)
		for _, v := range r.Functions[:limit(len(r.Functions), "functions")] {
			add(InSending, v.Name, functionKind(v))
		}
	}
	return facts
}

// functionKind says how a function goes out, but not its code.
func functionKind(v *mcf.Function) string {
	var words []string
	for _, k := range []struct {
		has  bool
		word string
	}{{v.IR, "infrared"}, {v.Serial, "serial"}, {v.Ethernet, "Ethernet"}} {
		if k.has {
			words = append(words, k.word)
		}
	}
	if len(words) == 0 {
		words = []string{"no code"}
	}
	if v.Protected {
		words = append(words, "protected")
	}
	return Capital(strings.Join(words, ", "))
}

// imageFact describes an image. The window asks for it many times.
func (f *project) imageFact(record ID, i mcf.Image) string {
	if i == "" {
		return ""
	}
	if f.images[record] == "" {
		f.images[record] = "An image that Prontosaurus cannot read"
		if img, err := i.Decode(); err == nil {
			f.images[record] = fmt.Sprintf("%d × %d pixels", img.Bounds().Dx(), img.Bounds().Dy())
		}
	}
	return f.images[record]
}
