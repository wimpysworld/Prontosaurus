package desktop

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/panel"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

// This file shows the records of a Pronto NG file to the document. A page there
// has the role of a panel.

type pageList = pcf.Ref[pcf.ActionList]

// panelWord returns the name of a screen in the open file.
func (d *document) panelWord() string {
	if d.ng != nil {
		return "page"
	}
	return "panel"
}

// labelOf returns a stored string with one character for the end of a line.
func labelOf(r pcf.Ref[pcf.String]) string {
	if r.Target == nil {
		return ""
	}
	return strings.ReplaceAll(r.Target.Text(), "\r\n", "\n")
}

func pageRows(f *pcf.File) []row {
	var out []row
	seen := map[*pcf.Device]bool{nil: true}
	add := func(d *pcf.Device) {
		seen[d] = true
		out = append(out, row{text: label(labelOf(d.Name)), device: d, hidden: d.Hidden.Value})
		for p := d.FirstPage.Target; p != nil && len(out) < maxRows; p = p.Next.Target {
			out = append(out, row{text: label(labelOf(p.Name)), device: d, panel: p, hidden: p.Hidden.Value})
		}
	}
	section := func(title string, devices ...*pcf.Device) {
		devices = slices.DeleteFunc(devices, func(d *pcf.Device) bool { return seen[d] })
		if len(devices) > 0 {
			out = append(out, row{text: title})
		}
		for _, d := range devices {
			if len(out) < maxRows {
				add(d)
			}
		}
	}
	section("System", f.SystemDevice.Target)
	section("Home", f.Home.Target)
	var chain []*pcf.Device
	for d := f.FirstDevice.Target; d != nil; d = d.Next.Target {
		chain = append(chain, d)
	}
	section("Devices", chain...)
	section("Other devices", slices.Clone(f.Devices)...)
	if len(out) >= maxRows {
		out = append(out, row{text: "The list is too long to show in full."})
	}
	return out
}

func keysIn(d *pcf.Device) []*pcf.Key {
	var keys []*pcf.Key
	for _, r := range d.Keys {
		if r.Target != nil {
			keys = append(keys, r.Target)
		}
	}
	return keys
}

// keyName uses the number, because no source says which key it is.
func keyName(k *pcf.Key) string {
	kind := "Hard key"
	if k.Kind == pcf.KeyFirm {
		kind = "Firm key"
	}
	name := fmt.Sprintf("%s %d", kind, k.KeyID.Value)
	if text := labelOf(k.Label); text != "" {
		name += fmt.Sprintf(" %q", text)
	}
	return name
}

// hasSystemFunction reports whether the selection cannot have actions.
func (d *document) hasSystemFunction() bool {
	if i, ok := d.button().(*pcf.Item); ok {
		return i.System
	}
	if device, ok := d.shownDevice().(*pcf.Device); ok && d.list > 0 {
		return keysIn(device)[d.list-1].System
	}
	return false
}

// pagePlace returns the first place of a button on the pages of a device.
func (d *document) pagePlace(button, device any) (place, bool) {
	if button == nil {
		return place{}, false
	}
	pages, _ := d.panelsOf(device)
	for _, p := range pages {
		for _, c := range placed(p) {
			if button == any(c.Item) {
				return place{p, c.Bounds.Min}, true
			}
		}
	}
	return place{}, false
}

func pageSteps(list *pageList) []pcf.Ref[pcf.Action] {
	if list.Target == nil {
		return nil
	}
	return list.Target.Actions
}

func (d *document) setPageSteps(list *pageList, steps []pcf.Ref[pcf.Action]) {
	d.ng.SetActions(list, steps)
	d.edited()
}

func pageStep(a *pcf.Action) step {
	s := newStep(-1)
	if a == nil {
		return s
	}
	s.device = target(a.Device.Target)
	switch a.Kind {
	case pcf.ActionDelay:
		s.kind, s.delay = kindWait, a.Delay.Value
	case pcf.ActionButtonAlias:
		s.kind, s.button = kindButton, target(a.Button.Target)
	case pcf.ActionJump:
		s.kind, s.panel = kindPanel, target(a.Page.Target)
	case pcf.ActionKeyAlias:
		s.kind, s.key = kindKey, a.KeyID.Value
	}
	return s
}

// pageAction returns the step for a Pronto NG file. The form offers no other
// kind there.
func (s step) pageAction() pcf.Action {
	var a pcf.Action
	a.Device.Target, _ = s.device.(*pcf.Device)
	switch s.kind {
	case kindWait:
		a.Kind, a.Delay.Value = pcf.ActionDelay, s.delay
	case kindButton:
		a.Kind = pcf.ActionButtonAlias
		a.Button.Target, _ = s.button.(*pcf.Item)
	case kindPanel:
		a.Kind = pcf.ActionJump
		a.Page.Target, _ = s.panel.(*pcf.Page)
	case kindKey:
		a.Kind, a.KeyID.Value = pcf.ActionKeyAlias, s.key
	}
	return a
}

// pageActionText returns one action in words. Validate reports a missing
// target.
func (d *document) pageActionText(a *pcf.Action) string {
	if a == nil {
		return "A missing action"
	}
	device := "a missing device"
	if a.Device.Target != nil {
		device = fmt.Sprintf("%q", nameOf(a.Device.Target))
	}
	switch a.Kind {
	case pcf.ActionIRCode:
		if name := labelOf(a.Name); name != "" {
			return fmt.Sprintf("Send the IR code %q", name)
		}
		return "Send an IR code without a name"
	case pcf.ActionDatabaseCode:
		return fmt.Sprintf("Send the database function %s", a.FunctionID.Value)
	case pcf.ActionButtonAlias:
		if a.Button.Target == nil {
			return "Press a missing button of " + device
		}
		if name := nameOf(a.Button.Target); name != "" {
			return fmt.Sprintf("Press the button %q of %s", name, device)
		}
		if p, ok := d.placeOf(a.Button.Target, target(a.Device.Target)); ok {
			return fmt.Sprintf("Press the button at %d, %d on the page %q of %s", p.at.X, p.at.Y, nameOf(p.panel), device)
		}
		return "Press a button without a name of " + device
	case pcf.ActionJump:
		if a.Page.Target == nil {
			return "Go to a missing page of " + device
		}
		return fmt.Sprintf("Go to the page %q of %s", nameOf(a.Page.Target), device)
	case pcf.ActionKeyAlias:
		if a.KeyRef.Element != nil {
			return fmt.Sprintf("Press the key with the reference %d of %s", a.KeyRef.ID, device)
		}
		if a.Key() == nil {
			return "Press a missing key of " + device
		}
		name := keyName(a.Key())
		return fmt.Sprintf("Press the %s of %s", strings.ToLower(name[:1])+name[1:], device)
	case pcf.ActionDelay:
		return fmt.Sprintf("Wait, stored value %d", a.Delay.Value)
	case pcf.ActionBeep:
		return "Beep, stored values " + a.Beep.Value
	}
	return "An unknown action"
}

// storedRoute shows the stored text, because no source gives the form of the
// numbers.
func storedRoute(d *pcf.Device) string {
	s := d.Settings.Target
	if s == nil {
		return "The file has no radio or database settings for this device."
	}
	return fmt.Sprintf("Stored values, which you cannot change here:\nRF channel: %s\nRF extender: %s\nDatabase device type: %s\nDatabase code set: %s\nDatabase brand: %s",
		cmp.Or(s.Channel.Value, "none"), cmp.Or(s.Extender.Value, "none"),
		cmp.Or(s.DeviceType.Value, "none"), cmp.Or(s.CodeSet.Value, "none"), cmp.Or(s.Brand.Value, "none"))
}

// sharedNote says that an edit of the button shows on other pages, or returns
// an empty string.
func (d *document) sharedNote(button any) string {
	n := 0
	for _, p := range d.ng.Pages {
		if slices.ContainsFunc(panel.PlacePage(p), func(c panel.Control) bool { return button == any(c.Item) }) {
			n++
		}
	}
	if n < 2 {
		return ""
	}
	return fmt.Sprintf("This button is on %d pages. A change shows on each of them.", n)
}

// describePage returns the properties of the selected item or device. A file
// that cannot change has no form, so the text then has everything.
func (d *document) describePage() string {
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	actions := func(list *pageList) {
		for n, r := range pageSteps(list) {
			line("%d. %s", n+1, d.pageActionText(r.Target))
		}
	}
	i, ok := d.selected().(*pcf.Item)
	if !ok {
		device := d.device.(*pcf.Device)
		line("Kind: device\nName: %q\n\n%s", nameOf(device), storedRoute(device))
		line("\nActions of the device itself: %d", len(pageSteps(&device.ActionList)))
		actions(&device.ActionList)
		for _, k := range keysIn(device) {
			line("\n%s, %s", keyName(k), count(len(pageSteps(&k.ActionList)), "action"))
			actions(&k.ActionList)
		}
		return b.String()
	}

	kind := map[string]string{pcf.ItemButton: "button", pcf.ItemPanel: "panel", pcf.ItemStatus: "status field"}[i.Kind]
	line("Kind: %s", kind)
	if d.actions() == nil {
		line("Name: %q", nameOf(i))
		at, size := boundsOf(i)
		line("Position: %d, %d\nSize: %d x %d", at.X, at.Y, size.X, size.Y)
	}
	if i.Status != "" {
		line("Shows: %s", i.Status)
	}
	if i.SystemObject.Value != "" {
		line("System object: %s", i.SystemObject.Value)
	}
	if font := i.Font.Value; font.Size > 0 {
		line("Font: %s, %d pt", font.Name, font.Size)
	} else {
		line("Font: none, so the name is hidden")
	}
	line("Alignment: %s", i.TextAlignment.Value)
	line("Colours: %s", pageColours(i.TextColor.Value, i.BGColor.Value))
	for _, r := range i.Bitmaps {
		line("Image: %s", pageImage(r))
	}
	if i.Kind == pcf.ItemButton {
		line("Image: %s", pageImage(i.BitmapNormal))
		line("\nPressed")
		line("Colours: %s", pageColours(i.TextColorPressed.Value, i.BGColorPressed.Value))
		line("Image: %s", pageImage(i.BitmapPressed))
		if d.actions() == nil {
			line("\nActions, in order: %d", len(pageSteps(&i.ActionList)))
			actions(&i.ActionList)
		}
	}
	return b.String()
}

func pageColours(text, background pcf.Color) string {
	return fmt.Sprintf("#%02x%02x%02x text on #%02x%02x%02x", text.R, text.G, text.B, background.R, background.G, background.B)
}

func pageImage(r pcf.Ref[pcf.Bitmap]) string {
	if r.Target == nil {
		return "none"
	}
	img, err := r.Target.Image()
	if err != nil {
		return fmt.Sprintf("not readable (%v)", err)
	}
	size := img.Bounds().Size()
	return fmt.Sprintf("%d x %d, %s", size.X, size.Y, cmp.Or(r.Target.Transparency, "no transparency mode"))
}
