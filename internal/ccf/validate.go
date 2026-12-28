package ccf

import (
	"fmt"
	"strings"
)

// The capabilities of the known files. Several remotes share one, so a file
// does not identify the model.
const (
	earlyCapability   = 0x00000001 // Its header has no timer list.
	CapabilityGrey    = 0x00020001 // TS1000, RU890 and RU940.
	CapabilityTSU2000 = 0x00060001
	CapabilityColor   = 0x00060301 // TSU6000 and RU970.
)

// Limits from Tonto's ProntoModel.java.
const (
	RU940Memory   = 1404 * 1024
	RU970Memory   = 5667 * 1024
	TSU6000Memory = 5952 * 1024

	// PanelWidth and PanelHeight are the size of every screen in pixels.
	PanelWidth  = 240
	PanelHeight = 220

	maxCount = 0xff   // Strings, children and actions have a one-byte count.
	maxSize  = 0xffff // Icons have a two-byte size.
	maxIR    = 0x7fff // IR codes too, but Tonto reads it as a signed number.
)

// Severity tells whether a diagnostic prevents a save.
type Severity uint8

// A warning permits a save. A fault prevents it.
const (
	Warning Severity = iota
	Fault
)

// Diagnostic describes one problem and how to correct it.
type Diagnostic struct {
	Severity Severity
	// Object is the *Device, *Panel, *Frame, *Button or *Timer with the
	// problem, or nil when the problem is in the whole file.
	Object  any
	Path    string // The names that lead to Object.
	Message string

	// The window shows these. Path and Message are the technical detail.
	Text   string // The problem in plain words.
	Fix    string // What the person can do.
	Place  string // For example "TV › Main › Play".
	Key    int    // The number of a hard key of a Classic device, from 1, 1 for the end of a Pronto NG timer, or 0.
	Action int    // The number of the action, from 1, or 0.
	Within any    // What to select when Object has no place of its own, or nil.
}

func (d Diagnostic) String() string { return d.Path + ": " + d.Message }

// ValidationError lists the faults that prevent a save.
type ValidationError struct {
	Faults []Diagnostic
}

func (e *ValidationError) Error() string {
	lines := make([]string, len(e.Faults))
	for i, fault := range e.Faults {
		lines[i] = fault.String()
	}
	return "the configuration cannot be saved: " + strings.Join(lines, " ")
}

// Validate checks the configuration, with its edits, against the rules of
// the remote.
func (f *File) Validate() []Diagnostic {
	diagnostics, _ := f.check()
	return diagnostics
}

// Encode returns the bytes of the configuration, or a *ValidationError.
func (f *File) Encode() ([]byte, error) {
	diagnostics, data := f.check()
	if faults := onlyFaults(diagnostics); len(faults) > 0 {
		return nil, &ValidationError{faults}
	}
	return data, nil
}

func onlyFaults(diagnostics []Diagnostic) []Diagnostic {
	var faults []Diagnostic
	for _, d := range diagnostics {
		if d.Severity == Fault {
			faults = append(faults, d)
		}
	}
	return faults
}

// WholeFile is the place of a problem that no item has.
const WholeFile = "The file"

// NoFix is the correction of a problem that a save keeps as it is.
const NoFix = "No correction is needed."

// PlaceIn adds an item to the place that contains it. An item without a name
// has its kind and its number.
func PlaceIn(parent, kind string, number int64, name string) string {
	const longest = 64 // A damaged file can have a very long name.
	text := []rune(strings.TrimSpace(strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ").Replace(name)))
	label := string(text[:min(len(text), longest)])
	if label == "" {
		label = fmt.Sprintf("%s%s %d", strings.ToUpper(kind[:1]), kind[1:], number)
	}
	if parent != "" {
		label = parent + " › " + label
	}
	return label
}

// owner is the control that a diagnostic names.
type owner struct {
	object any
	path   string
	place  string  // The same in plain words.
	device *Device // The device that contains the control, if any.
	key    int     // As in Diagnostic, and action too.
	action int
}

// maxPath limits the memory for a file with very deep frames, because each frame
// has a copy of the path of its parent.
const maxPath = 2048

// child uses the number when the control has no name. A path that is too long
// starts again at the child.
func (o owner) child(object any, kind string, number int, name *String) owner {
	label, text := kind, ""
	if name != nil && len(name.Raw) > 0 {
		text = name.Text()
		label = fmt.Sprintf("%s %q", kind, text)
	}
	if len(o.path) > maxPath {
		o.path, o.place = "", ""
	}
	if o.path != "" {
		label = o.path + " > " + label
	}
	return owner{object: object, path: label, place: PlaceIn(o.place, kind, int64(number), text), device: o.device}
}

type ownedActions struct {
	owner
	actions []Action
}

type checker struct {
	file        *File
	diagnostics []Diagnostic
	// placed holds each device, panel, frame, button and timer that a remote
	// can reach without an action.
	placed map[any]bool
	// home holds the device of each panel and button. A control in several
	// devices has the first one.
	home    map[any]*Device
	actions []ownedActions
}

// report takes the problem and the correction in plain words, and then the
// technical detail.
func (c *checker) report(s Severity, o owner, text, fix, format string, args ...any) {
	place := o.place
	if o.action > 0 {
		place = fmt.Sprintf("%s, action %d", place, o.action)
	}
	c.diagnostics = append(c.diagnostics, Diagnostic{
		Severity: s, Object: o.object, Path: o.path, Message: fmt.Sprintf(format, args...),
		Text: text, Fix: fix, Place: place, Key: o.key, Action: o.action,
	})
}

// check returns the diagnostics, and the encoded file when it has no fault.
func (f *File) check() ([]Diagnostic, []byte) {
	f.size = len(f.data)
	c := &checker{file: f, placed: map[any]bool{}, home: map[any]*Device{}}
	file := owner{path: "file", place: WholeFile}
	if f.StoredCRC != f.ComputeCRC() {
		c.report(Fault, file, "The file does not match its own check value, so it is damaged.", "Open a good copy of the file.",
			"The checksum does not match, so the file is damaged. Open a good copy.")
	}
	if code := f.Header.Capability; code != CapabilityGrey && code != CapabilityTSU2000 && !f.HasColor() && !f.IsEarly() {
		const fix = "Open a file for a TS1000, RU890, TSU2000, RU940, RU970 or TSU6000."
		c.report(Fault, file, "The file is for a remote that Prontosaurus does not know.", fix,
			"The header has the unknown model code 0x%08x. %s", code, fix)
	}
	if f.Header.FirstTimer != nil && !f.HasTimers() {
		const text, fix = "This file has no place for timers.", "Make a new configuration for a remote with timers."
		c.report(Fault, file, text, fix, "%s %s", text, fix)
	}
	c.name(file, "version", f.Header.Version)
	c.devices("home", f.Header.FirstHome)
	c.devices("device", f.Header.FirstDevice)
	c.devices("macro group", f.Header.FirstMacro)
	c.panels(owner{path: "macro editor", place: "Macro editor"}, f.Header.MacroPanel)
	named := map[*Timer]bool{}
	for _, owned := range c.actions {
		for _, a := range owned.actions {
			named[a.Timer] = true
		}
	}
	for t, n := f.Header.FirstTimer, 1; t != nil && !c.placed[t]; t, n = t.Next, n+1 {
		c.placed[t] = true
		if !named[t] {
			c.report(Warning, owner{}.child(t, "timer", n, nil), "No button uses this timer, so ProntoEdit drops it when it saves the file.",
				"To keep it for ProntoEdit, add a new timer with the same settings, and delete this one.",
				"No action names it. ProntoEdit drops such a timer when it saves the file.")
		}
		c.actions = append(c.actions, ownedActions{owner{}.child(t, "timer", n, nil), []Action{t.StartAction, t.EndAction}})
	}
	// An action can point to a control that the walk finds later.
	for _, owned := range c.actions {
		c.checkActions(owned)
	}
	if len(onlyFaults(c.diagnostics)) > 0 {
		return c.diagnostics, nil
	}

	data, err := f.encode()
	if err == nil {
		f.size = len(data)
	}
	needs := fmt.Sprintf("The file needs %d KiB", (len(data)+1023)/1024)
	const smaller = "Remove images or controls."
	switch size, color := len(data), f.HasColor(); {
	case err != nil:
		c.report(Fault, file, "This edit moves data that Prontosaurus does not know.", "Open the file again, and change only positions and sizes.",
			"%v. Open the file again, and change only positions and sizes.", err)
	case !color && size > RU940Memory:
		c.report(Fault, file, fmt.Sprintf("%s, and an RU940 holds %d KiB.", needs, RU940Memory/1024), smaller,
			"The configuration needs %d bytes, and an RU940 holds %d. Remove images or controls.", size, RU940Memory)
	case color && size > TSU6000Memory:
		c.report(Fault, file, fmt.Sprintf("%s, and a TSU6000 holds %d KiB.", needs, TSU6000Memory/1024), smaller,
			"The configuration needs %d bytes, and a TSU6000 holds %d. Remove images or controls.", size, TSU6000Memory)
	}
	return c.diagnostics, data
}

func (c *checker) devices(kind string, d *Device) {
	for n := 1; d != nil && !c.placed[d]; d, n = d.Next, n+1 {
		c.placed[d] = true
		o := owner{device: d}.child(d, kind, n, d.Name)
		c.name(o, "name", d.Name)
		c.name(o, "left key name", d.LeftKeyName)
		c.name(o, "right key name", d.RightKeyName)
		c.name(o, "far left key name", d.FarLeftKeyName)
		c.name(o, "far right key name", d.FarRightKeyName)
		c.icon(o, d.IconUnselected)
		c.icon(o, d.IconSelected)
		c.list(o, d.Actions)
		for i, name := range c.file.KeyNames() {
			key := o
			key.path += " > " + name + " key"
			key.place += " › " + strings.ToUpper(name[:1]) + name[1:] + " key"
			key.key = i + 1
			c.list(key, d.Keys[i])
		}
		c.panels(o, d.FirstPanel)
	}
}

func (c *checker) panels(parent owner, p *Panel) {
	for n := 1; p != nil && !c.placed[p]; p, n = p.Next, n+1 {
		c.placed[p] = true
		c.home[p] = parent.device
		o := parent.child(p, "panel", n, p.Name)
		c.name(o, "name", p.Name)
		c.children(o, p.Children, PanelWidth, PanelHeight)
	}
}

func (c *checker) children(parent owner, children []Child, width, height int) {
	if len(children) > maxCount {
		c.report(Fault, parent, fmt.Sprintf("It has %d controls, and the limit is %d.", len(children), maxCount), "Remove some controls.",
			"It has %d controls, and the limit is %d. Remove some controls.", len(children), maxCount)
	}
	for i := range children {
		child := &children[i]
		var o owner
		var w, h uint16
		if (child.Frame != nil && child.Type != ChildFrame) || (child.Button != nil && child.Type != ChildButton) {
			c.report(Fault, parent, "A control has the wrong type, so a save loses it.", "Open the file again.",
				"Control %d has the wrong type, so a save loses it. Open the file again.", i+1)
		}
		switch {
		case child.Frame != nil:
			o = parent.child(child.Frame, "frame", i+1, child.Frame.Name)
			w, h = child.Frame.Width, child.Frame.Height
			c.frame(o, child.Frame)
		case child.Button != nil:
			o = parent.child(child.Button, "button", i+1, child.Button.Name)
			w, h = child.Button.Width, child.Button.Height
			c.button(o, child.Button)
		default:
			c.report(Warning, parent, fmt.Sprintf("Control %d is empty.", i+1), "Prontosaurus cannot change an empty control.",
				"Control %d is empty.", i+1)
			continue
		}
		if x, y := int(child.X), int(child.Y); x < 0 || y < 0 || x+int(w) > width || y+int(h) > height {
			c.report(Warning, o, "It crosses the edge of the panel or frame that contains it.", "Move it, or make it smaller.",
				"It extends outside its %dx%d container. Move it or make it smaller.", width, height)
		}
	}
}

func (c *checker) frame(o owner, f *Frame) {
	// A frame can have several parents, so a second visit adds nothing and can
	// take exponential time.
	if c.placed[f] {
		return
	}
	c.placed[f] = true
	c.name(o, "name", f.Name)
	c.icon(o, f.Icon)
	c.children(o, f.Children, int(f.Width), int(f.Height))
}

func (c *checker) button(o owner, b *Button) {
	if c.placed[b] {
		return
	}
	c.placed[b] = true
	c.home[b] = o.device
	c.name(o, "name", b.Name)
	c.name(o, "ID tag", b.IDTag)
	for _, s := range b.States {
		c.icon(o, s.Icon)
	}
	c.list(o, b.Actions)
}

func (c *checker) name(o owner, field string, s *String) {
	if s != nil && len(s.Raw) > maxCount {
		c.report(Fault, o, fmt.Sprintf("The %s has %d characters, and the limit is %d.", plain(field), len(s.Raw), maxCount), "Shorten it.",
			"The %s has %d characters, and the limit is %d. Shorten it.", field, len(s.Raw), maxCount)
	}
}

func (c *checker) icon(o owner, i *Icon) {
	if i == nil {
		return
	}
	if !i.Supported() || i.HasColor() && !c.file.HasColor() {
		c.report(Warning, o, "Prontosaurus cannot show an image of this item.", NoFix+" A save keeps the image.",
			"An image has the type 0x%04x, which Prontosaurus cannot show. It is saved unchanged.", i.Type)
	}
	if fixedSizes[kindIcon]+len(i.Data) > maxSize {
		c.report(Fault, o, "An image is too large for the file.", "Use a smaller image.",
			"An image needs %d bytes, and the limit is %d. Use a smaller image.", len(i.Data), maxSize-fixedSizes[kindIcon])
	}
}

func (c *checker) list(o owner, l *ActionList) {
	if l == nil {
		return
	}
	if len(l.Actions) > maxCount {
		c.report(Fault, o, fmt.Sprintf("It has %d actions, and the limit is %d.", len(l.Actions), maxCount), "Remove some actions.",
			"It has %d actions, and the limit is %d. Remove some actions.", len(l.Actions), maxCount)
	}
	c.actions = append(c.actions, ownedActions{o, l.Actions})
}

// plain returns the words of the window for a target or a field.
func plain(name string) string {
	switch name {
	case "key":
		return "hard key"
	case "IR code":
		return "infrared code"
	case "IR code name":
		return "name of the infrared code"
	}
	return name
}

func (c *checker) checkActions(owned ownedActions) {
	for i := range owned.actions {
		a, o := &owned.actions[i], owned.owner
		o.action = i + 1
		if _, ok := o.object.(*Timer); ok && a.Type == 0 && a.P1 == 0 && a.P2 == 0 {
			continue // A timer always has two actions, and this one is empty.
		}
		missing := func(target string) {
			c.report(Fault, o, fmt.Sprintf("The %s of action %d is not in the file.", plain(target), i+1), fmt.Sprintf("Choose another %s, or delete the action.", plain(target)),
				"Action %d points to a %s that does not exist. Choose another %s or remove the action.", i+1, target, target)
		}
		// Tonto replaces the device of such an action when it saves.
		checkDevice := func(target string, home *Device) {
			if home != a.Device {
				c.report(Warning, o, fmt.Sprintf("Action %d names the wrong device for its %s.", i+1, target), fmt.Sprintf("Choose the %s again.", target),
					"Action %d names a device that does not contain its %s. Choose the %s again.", i+1, target, target)
			}
		}
		switch a.Type {
		case ActionIRCode:
			if a.IRCode == nil {
				missing("IR code")
				continue
			}
			c.name(o, "IR code name", a.IRCode.Name)
			if a.IRCode.Prefix != nil && !c.file.HasPrefix() {
				c.report(Fault, o, fmt.Sprintf("The infrared code of action %d is from another kind of file.", i+1), "Delete the action, then add the code again.",
					"The IR code of action %d has 6 bytes that this file has no place for. Delete the action, then add the code again.", i+1)
			}
			if fixedSizes[kindIRCode]+len(a.IRCode.stored(c.file.HasPrefix())) > maxIR {
				c.report(Fault, o, fmt.Sprintf("The infrared code of action %d is too long.", i+1), "Use a shorter code.",
					"The IR code of action %d is too long. Shorten it.", i+1)
			}
		case ActionTimer:
			if !c.placed[a.Timer] {
				missing("timer")
			}
		case ActionButtonAlias:
			if !c.placed[a.Device] || !c.placed[a.Button] {
				missing("button")
				continue
			}
			checkDevice("button", c.home[a.Button])
		case ActionJump, ActionMarantzJump:
			if a.IsSpecialJump() {
				continue
			}
			if !c.placed[a.Device] || !c.placed[a.Panel] {
				missing("panel")
				continue
			}
			checkDevice("panel", c.home[a.Panel])
		case ActionKeyAlias:
			if !c.placed[a.Device] || int64(a.P2) >= int64(len(c.file.KeyNames())) {
				missing("key")
			}
		case ActionDeviceAlias:
			if !c.placed[a.Device] {
				missing("device")
			}
		case ActionDelay, ActionBeep:
		default:
			c.report(Warning, o, fmt.Sprintf("Prontosaurus does not know what action %d does.", i+1), NoFix+" A save keeps the action.",
				"Action %d has the unknown type %d. It is saved unchanged.", i+1, a.Type)
		}
	}
}
