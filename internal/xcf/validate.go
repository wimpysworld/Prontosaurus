package xcf

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// Validate reports what is missing, damaged or unknown. All diagnostics are
// warnings, because a save keeps what it does not change. Each one has the record
// with the problem as its Object, or nil for the whole file.
func (f *File) Validate() []ccf.Diagnostic {
	c := &checker{}
	c.file(f)
	return c.diagnostics
}

// owner is the record that a diagnostic names.
type owner struct {
	object any
	path   string
	place  string // The same in plain words.
	page   *Page  // The page that contains the record, if any.
	action int    // The number of the action, from 1, or 0.
}

// maxText keeps a message short when a damaged file has a very long name or id.
const maxText = 64

func (o owner) child(object any, kind, id, name string) owner {
	label := fmt.Sprintf("%s %.*q", kind, maxText, cmp.Or(name, id))
	if o.path != "" {
		label = o.path + " > " + label
	}
	number, _ := strconv.Atoi(id) // Only a damaged file has another id.
	return owner{object: object, path: label, place: ccf.PlaceIn(o.place, kind, int64(number), name), page: o.page}
}

// maxDiagnostics limits the memory for a hostile file.
const maxDiagnostics = 1000

type checker struct {
	diagnostics []ccf.Diagnostic
	use         func(o owner, a *Action) // It gets each action of a list, when it is not nil.
}

const keeps = ccf.NoFix + " A save keeps it as it is."

// report takes the problem and the correction in plain words, and then the
// technical detail.
func (c *checker) report(o owner, text, fix, format string, args ...any) {
	if len(c.diagnostics) > maxDiagnostics {
		return
	}
	if len(c.diagnostics) == maxDiagnostics {
		o = owner{path: "file", place: ccf.WholeFile}
		text, fix = "The file has more problems than the list shows.", "Open a good copy of the file."
		format, args = "The file has more than %d problems.", []any{maxDiagnostics}
	}
	d := ccf.Diagnostic{
		Severity: ccf.Warning, Object: o.object, Path: o.path, Message: fmt.Sprintf(format, args...),
		Text: text, Fix: fix, Place: o.place, Action: o.action,
	}
	if o.action > 0 {
		d.Place = fmt.Sprintf("%s, action %d", o.place, o.action)
	}
	if o.page != nil { // A nil page in Within would not be nil.
		d.Within = o.page
	}
	c.diagnostics = append(c.diagnostics, d)
}

// link reports a reference without its target, and returns false for it.
func link[T any](c *checker, o owner, target string, r Ref[T]) bool {
	if r.ID == "" || r.Target != nil {
		return true
	}
	c.report(o, "It uses an item that is not in the file: "+target+".", "Choose another one, or open a good copy of the file.",
		"It refers to %s %.*q, which does not exist.", target, maxText, r.ID)
	return false
}

func (c *checker) file(f *File) {
	file := owner{path: "file", place: ccf.WholeFile}
	if version := f.Root.Attr("Version"); version != f.Version {
		c.report(file, "The file names two versions.", keeps,
			"The archive comment has version %s, and the XML has version %.*q.", f.Version, maxText, version)
	}
	// The vendor editors read such a line as the version of the file. Prontosaurus
	// stops at the free text, as parseComment does.
	if _, text, _ := strings.Cut(f.Comment, "\nComments:"); strings.Contains(text, "\nVersion:") {
		c.report(file, "The comment of the file has a line that starts with \"Version:\". The Philips editors can show the file as an empty project.",
			"The project is intact here. Prontosaurus cannot change this comment, and a save keeps it.",
			"The free text of the archive comment has a Version line.")
	}
	for _, i := range f.Images {
		c.member(owner{}.child(i, "image", i.ID, ""), "image", i.FileName.Value, i.Member)
	}
	for _, v := range f.Devices {
		link(c, owner{}.child(v, "device", v.ID, v.Model.Value), "extender", v.Extender)
	}
	for _, a := range f.Activities {
		c.activity(a)
	}
	c.unknown(file, f.Root, map[[2]string]bool{})
}

func (c *checker) member(o owner, kind, name string, m *Member) {
	switch {
	case m == nil:
		c.report(o, "The file of this "+kind+" is missing.", "Open a good copy of the file.",
			"The %s file %.*q is not in the archive.", kind, maxText, name)
	case m.Err != nil:
		c.report(o, "The file of this "+kind+" is damaged.", "Open a good copy of the file.",
			"The %s file %.*q is damaged: %v.", kind, maxText, name, m.Err)
	}
}

func (c *checker) activity(a *Activity) {
	o := owner{}.child(a, "activity", a.ID, a.Name.Value)
	link(c, o, "image", a.Background)
	link(c, o, "extender", a.Extender)
	c.script(o, a.Script)
	for _, l := range a.Libraries {
		c.member(o.child(l, "library", l.ID, l.FileName.Value), "library", l.FileName.Value, l.Member)
	}
	c.actions(o, a.Actions)
	for _, p := range a.Pages {
		at := o.child(p, "page", p.ID, p.Name.Value)
		at.page = p
		c.script(at, p.Script)
		c.items(at, p.Items)
	}
	for _, k := range a.Keys {
		kind := "hard key"
		if k.Kind == KeyFirm {
			kind = "firm key"
		}
		at := o.child(k, kind, strconv.Itoa(k.KeyID.Value), k.Label.Text.Value)
		c.look(at, k.Look)
		c.script(at, k.Script)
		c.actions(at, k.Actions)
	}
}

func (c *checker) items(parent owner, items []*Item) {
	for _, i := range items {
		kind := "item"
		switch i.Kind {
		case ItemButton:
			kind = "button"
		case ItemPanel:
			kind = "panel"
		case ItemSystem:
			kind = "system item"
		case ItemGroup:
			kind = "group"
		}
		o := parent.child(i, kind, i.ID, i.Label.Text.Value)
		c.look(o, i.Look)
		link(c, o, "image", i.DefaultImage)
		c.script(o, i.Script)
		c.actions(o, i.Actions)
		c.items(o, i.Items)
	}
}

func (c *checker) look(o owner, l Look) {
	for _, i := range l.Images {
		link(c, o, "image", i)
	}
	link(c, o, "image", l.Pressed)
}

func (c *checker) script(o owner, s Script) {
	if s.Plain {
		text := "The vendor editors ignore this script."
		if s.Body.Value == "" {
			text = "Prontosaurus cannot read the script."
		}
		c.report(o, text, keeps, "The script is not in CDATA sections, so the vendor editors ignore it.")
	}
	if s.Repeated {
		c.report(o, "Prontosaurus reads only the first of several scripts.", keeps, "The record has more than one Script element.")
	}
}

func (c *checker) actions(o owner, actions []*Action) {
	for n, a := range actions {
		o.action = n + 1
		if c.use != nil {
			c.use(o, a)
		}
		c.action(o, a)
	}
}

// action does not report a function or a page when its device or activity is
// already missing.
func (c *checker) action(o owner, a *Action) {
	if link(c, o, "device", a.Device) {
		link(c, o, "function", a.Function)
	}
	if link(c, o, "activity", a.Activity) {
		link(c, o, "page", a.Page)
	}
	link(c, o, "extender", a.Extender)
	if a.Channel.Span != (Span{}) && (a.Channel.Value == "" || strings.Trim(a.Channel.Value, "0123456789") != "") {
		c.report(o, "The channel is not a number.", keeps, "The channel %.*q does not have only digits.", maxText, a.Channel.Value)
	}
	for _, f := range []*Action{a.Start, a.End} {
		if f != nil {
			c.action(o, f)
		}
	}
}

// known has the names of the children of each element. For the elements that the
// writer adds to, they have the order of real files. An element that is not here
// has none. The names of ControlPanelSettings are not here, because it can
// hold a password and unknown does not go into it.
var known = map[string][]string{
	"ConfigurationFile": {"Images", "Extenders", "Devices", "Activities"},
	"Images":            {"Image"},
	"Image":             {"FileName"},
	"Extenders":         {"Extender"},
	"Extender":          {"Model", "ExtenderID", "Name", "IPAddress"},

	"Devices": {"Device"},
	"Device": {
		"ControlType", "Brand", "DeviceType", "Model", "Location", "ExtenderId", "ExtenderPort", "PortSettings",
		"Functions", "Delays", "Comments",
	},
	"ExtenderPort": {"SerialPort", "IrPort", "RelayPort"},
	"PortSettings": {"Rs232Parity", "Rs232Databits", "Rs232BaudRate", "Rs232Stopbits"},
	"Functions":    {"Function"},
	"Function":     {"Ir", "Serial", "Name", "DeviceId", "FunctionId", "LastValidFunctionName"}, // Of a device, and an action.
	"Ir":           {"Protected", "IrCode", "Duration"},
	"Duration":     {"WhilePressed", "Normal"},
	"Serial":       {"Command", "CommandType", "Repeat", "RepeatDelay"},
	"Delays":       {"Delay"},
	"Delay":        {"General", "PowerOn"},

	"Activities": {"Activity"},
	"Activity": {
		"Normal", "Home", "System", "Macros", "EscientServer", "LutronLighting", "Name", "ProntoType",
		"Includes", "ActionList", "Pages", "Keys", "BackgroundImageId", "StretchBackground", "ScriptName", "Script",
	},
	"System":         {"ControlPanelSettings", "FontName"},
	"EscientServer":  {"MediaType", "HostName", "IPAddress"},
	"LutronLighting": {"Scene", "ExtenderPort", "ExtenderId"},
	"Scene":          {"SceneId", "SceneName"},
	"Includes":       {"Script"},
	"Script":         {"FileName"},

	"Pages": {"Page"},
	"Page": {
		"Normal", "Home", "System", "Macro", "EscientServer", "LutronLighting", "Overlay", "Name", "Hidden",
		"ScriptName", "Script", "ScriptRepeatInterval", "Items",
	},
	"Items": {"Item"},
	"Item":  {ItemButton, ItemPanel, ItemSystem, ItemGroup},
	"Group": {"Item"},
	"Button": {
		"Position", "Dimension", "BackgroundColor", "BackgroundColorPressed", "ImageId", "ImagePressedId", "Label",
		"ScriptName", "Script", "ActiveScript", "ActionList", "HardKeyLinkEnabled", "KeyId",
	},
	"Panel":      {"Position", "Dimension", "BackgroundColor", "ImageId", "Transparent", "Label", "ScriptName"},
	"SystemItem": {"Type", "Position", "Dimension", "BackgroundColor", "ImageId", "DefaultImageId", "Label"},
	"Label":      {"Font", "Symbol", "Text", "UsesSymbol", "TextColor", "TextAlignment"},
	"Font":       {"FontName", "FontSize", "FontStyle"},
	"FontStyle":  {"Bold", "Italic"},

	"Keys":    {"Key"},
	"Key":     {"KeyID", "NoPunchThrough", KeyHard, KeyFirm},
	"HardKey": {"ActionList", "ScriptName", "Script", "ActiveScript"},
	"FirmKey": {"Position", "Dimension", "BackgroundColor", "BackgroundColorPressed", "ImageId", "ImagePressedId", "Label"},

	"ActionList": {ActionFunction, ActionJump, ActionChannelMacro, ActionRelay, ActionDelay, ActionSound},
	"Jump": {
		"PageJump", "ActivityJump", "PageUpJump", "PageDownJump", "HomeJump", "BrowseBackwardJump", "BrowseForwardJump",
		"OverlayDisplayMode", "TransitionMode", "ActivityId", "PageId",
	},
	"ChannelMacro": {"Channel", "DeviceId", "Start", "End", "Delay"},
	"Start":        {"Function"},
	"End":          {"Function"},
	"Relay":        {"ExtenderId", "ExtenderPort", "Command"},
	"Sound":        {"FileName"},
}

// unknown reports each unknown name once for each name of a parent, at its first
// place. It does not go into the unknown element.
func (c *checker) unknown(file owner, parent *Element, seen map[[2]string]bool) {
	for _, e := range parent.Children {
		pair := [2]string{parent.Name, e.Name}
		switch {
		case !slices.Contains(known[parent.Name], e.Name):
			if !seen[pair] {
				seen[pair] = true
				c.report(file, "The file has a part that Prontosaurus does not know.", keeps,
					"The element %.*q in %s at offset %d of ConfigEdit.xml is unknown.", maxText, e.Name, parent.Name, e.Offset)
			}
		case e.Name != "ControlPanelSettings":
			c.unknown(file, e, seen)
		}
	}
}
