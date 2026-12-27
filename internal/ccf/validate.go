package ccf

import (
	"fmt"
	"strings"
)

// Limits from Tonto's ProntoModel.java. The TS1000 and the RU890 share the
// capability of the RU940, and the RU970 shares its own with the TSU6000. So a
// file does not identify the model.
const (
	ru940Capability = 0x00020001
	RU940Memory     = 1404 * 1024

	colorCapability = 0x00060301
	RU970Memory     = 5667 * 1024
	TSU6000Memory   = 5952 * 1024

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

// owner is the control that a diagnostic names.
type owner struct {
	object any
	path   string
	device *Device // The device that contains the control, if any.
}

func (o owner) child(object any, kind string, name *String) owner {
	label := kind
	if name != nil && len(name.Raw) > 0 {
		label = fmt.Sprintf("%s %q", kind, name.Text())
	}
	if o.path != "" {
		label = o.path + " > " + label
	}
	return owner{object, label, o.device}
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

func (c *checker) report(s Severity, o owner, format string, args ...any) {
	c.diagnostics = append(c.diagnostics, Diagnostic{s, o.object, o.path, fmt.Sprintf(format, args...)})
}

// check returns the diagnostics, and the encoded file when it has no fault.
func (f *File) check() ([]Diagnostic, []byte) {
	c := &checker{file: f, placed: map[any]bool{}, home: map[any]*Device{}}
	file := owner{path: "file"}
	if f.StoredCRC != f.ComputeCRC() {
		c.report(Fault, file, "The checksum does not match, so the file is damaged. Open a good copy.")
	}
	if f.Header.Capability != ru940Capability && !f.HasColor() {
		c.report(Fault, file, "The header has the model code 0x%08x, not 0x%08x or 0x%08x. Open a file for an RU940, an RU970 or a TSU6000.", f.Header.Capability, ru940Capability, colorCapability)
	}
	c.name(file, "version", f.Header.Version)
	c.devices("home", f.Header.FirstHome)
	c.devices("device", f.Header.FirstDevice)
	c.devices("macro group", f.Header.FirstMacro)
	c.panels(owner{path: "macro editor"}, f.Header.MacroPanel)
	for t := f.Header.FirstTimer; t != nil && !c.placed[t]; t = t.Next {
		c.placed[t] = true
		c.actions = append(c.actions, ownedActions{owner{object: t, path: "timer"}, []Action{t.StartAction, t.EndAction}})
	}
	// An action can point to a control that the walk finds later.
	for _, owned := range c.actions {
		c.checkActions(owned)
	}
	if len(onlyFaults(c.diagnostics)) > 0 {
		return c.diagnostics, nil
	}

	data, err := f.encode()
	switch size, color := len(data), f.HasColor(); {
	case err != nil:
		c.report(Fault, file, "%v. Open the file again, and change only positions and sizes.", err)
	case !color && size > RU940Memory:
		c.report(Fault, file, "The configuration needs %d bytes, and an RU940 holds %d. Remove images or controls.", size, RU940Memory)
	case color && size > TSU6000Memory:
		c.report(Fault, file, "The configuration needs %d bytes, and a TSU6000 holds %d. Remove images or controls.", size, TSU6000Memory)
	case color && size > RU970Memory:
		c.report(Warning, file, "The configuration needs %d bytes, and an RU970 holds %d. It fits only a TSU6000. For an RU970, remove images or controls.", size, RU970Memory)
	}
	return c.diagnostics, data
}

func (c *checker) devices(kind string, d *Device) {
	for ; d != nil && !c.placed[d]; d = d.Next {
		c.placed[d] = true
		o := owner{device: d}.child(d, kind, d.Name)
		c.name(o, "name", d.Name)
		c.name(o, "left key name", d.LeftKeyName)
		c.name(o, "right key name", d.RightKeyName)
		c.name(o, "far left key name", d.FarLeftKeyName)
		c.name(o, "far right key name", d.FarRightKeyName)
		c.icon(o, d.IconUnselected)
		c.icon(o, d.IconSelected)
		c.list(o, d.Actions)
		for i, name := range c.file.KeyNames() {
			c.list(owner{d, o.path + " > " + name + " key", d}, d.Keys[i])
		}
		c.panels(o, d.FirstPanel)
	}
}

func (c *checker) panels(parent owner, p *Panel) {
	for ; p != nil && !c.placed[p]; p = p.Next {
		c.placed[p] = true
		c.home[p] = parent.device
		o := parent.child(p, "panel", p.Name)
		c.name(o, "name", p.Name)
		c.children(o, p.Children, PanelWidth, PanelHeight)
	}
}

func (c *checker) children(parent owner, children []Child, width, height int) {
	if len(children) > maxCount {
		c.report(Fault, parent, "It has %d controls, and the limit is %d. Remove some controls.", len(children), maxCount)
	}
	for i := range children {
		child := &children[i]
		var o owner
		var w, h uint16
		if (child.Frame != nil && child.Type != ChildFrame) || (child.Button != nil && child.Type != ChildButton) {
			c.report(Fault, parent, "Control %d has the wrong type, so a save loses it. Open the file again.", i+1)
		}
		switch {
		case child.Frame != nil:
			o = parent.child(child.Frame, "frame", child.Frame.Name)
			w, h = child.Frame.Width, child.Frame.Height
			c.frame(o, child.Frame)
		case child.Button != nil:
			o = parent.child(child.Button, "button", child.Button.Name)
			w, h = child.Button.Width, child.Button.Height
			c.button(o, child.Button)
		default:
			c.report(Warning, parent, "Control %d is empty.", i+1)
			continue
		}
		if x, y := int(child.X), int(child.Y); x < 0 || y < 0 || x+int(w) > width || y+int(h) > height {
			c.report(Warning, o, "It extends outside its %dx%d container. Move it or make it smaller.", width, height)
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
		c.report(Fault, o, "The %s has %d characters, and the limit is %d. Shorten it.", field, len(s.Raw), maxCount)
	}
}

func (c *checker) icon(o owner, i *Icon) {
	if i == nil {
		return
	}
	if !i.Supported() || i.HasColor() && !c.file.HasColor() {
		c.report(Warning, o, "An image has the type 0x%04x, which Prontosaurus cannot show. It is saved unchanged.", i.Type)
	}
	if fixedSizes[kindIcon]+len(i.Data) > maxSize {
		c.report(Fault, o, "An image needs %d bytes, and the limit is %d. Use a smaller image.", len(i.Data), maxSize-fixedSizes[kindIcon])
	}
}

func (c *checker) list(o owner, l *ActionList) {
	if l == nil {
		return
	}
	if len(l.Actions) > maxCount {
		c.report(Fault, o, "It has %d actions, and the limit is %d. Remove some actions.", len(l.Actions), maxCount)
	}
	c.actions = append(c.actions, ownedActions{o, l.Actions})
}

func (c *checker) checkActions(owned ownedActions) {
	for i := range owned.actions {
		a := &owned.actions[i]
		missing := func(target string) {
			c.report(Fault, owned.owner, "Action %d points to a %s that does not exist. Choose another %s or remove the action.", i+1, target, target)
		}
		// Tonto replaces the device of such an action when it saves.
		checkDevice := func(target string, home *Device) {
			if home != a.Device {
				c.report(Warning, owned.owner, "Action %d names a device that does not contain its %s. Choose the %s again.", i+1, target, target)
			}
		}
		switch a.Type {
		case ActionIRCode:
			if a.IRCode == nil {
				missing("IR code")
				continue
			}
			c.name(owned.owner, "IR code name", a.IRCode.Name)
			if fixedSizes[kindIRCode]+len(a.IRCode.stored(c.file.HasColor())) > maxIR {
				c.report(Fault, owned.owner, "The IR code of action %d is too long. Shorten it.", i+1)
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
			c.report(Warning, owned.owner, "Action %d has the unknown type %d. It is saved unchanged.", i+1, a.Type)
		}
	}
}
