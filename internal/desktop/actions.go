package desktop

import (
	"fmt"
	"slices"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/panel"
)

// shownDevice returns the device that the selection shows in place of a panel,
// or nil.
func (d *document) shownDevice() *ccf.Device {
	if d.panel != nil {
		return nil
	}
	return d.device
}

// actions returns the field with the action list of the selection, or nil when
// the selection cannot have one.
func (d *document) actions() **ccf.ActionList {
	if child := d.selected(); child != nil && child.Button != nil {
		return &child.Button.Actions
	}
	device := d.shownDevice()
	switch {
	case device == nil:
		return nil
	case d.list == 0:
		return &device.Actions
	}
	return &device.Keys[d.list-1]
}

// stepsIn returns the actions of a list, which can be nil.
func stepsIn(list *ccf.ActionList) []ccf.Action {
	if list == nil {
		return nil
	}
	return list.Actions
}

func (d *document) selectList(i int) {
	d.list, d.step = i, 0
	d.revision++
}

func (d *document) selectStep(i int) {
	d.step = i
	d.revision++
}

// setSteps gives one control its own list, because another control can use the
// old one.
func (d *document) setSteps(list **ccf.ActionList, steps []ccf.Action) {
	*list = nil
	if len(steps) > 0 {
		*list = &ccf.ActionList{Actions: steps}
	}
	d.edited()
}

func (d *document) insertStep(list **ccf.ActionList, i int, a ccf.Action) {
	d.setSteps(list, slices.Insert(slices.Clone(stepsIn(*list)), i, a))
}

func (d *document) removeStep(list **ccf.ActionList, i int) {
	d.setSteps(list, slices.Delete(slices.Clone(stepsIn(*list)), i, i+1))
}

func (d *document) moveStep(list **ccf.ActionList, from, to int) {
	steps := slices.Clone(stepsIn(*list))
	a := steps[from]
	d.setSteps(list, slices.Insert(slices.Delete(steps, from, from+1), to, a))
}

func (d *document) setStep(list **ccf.ActionList, i int, a ccf.Action) {
	old := (*list).Actions[i]
	old.Span, a.Span = ccf.Span{}, ccf.Span{}
	if a != old {
		steps := slices.Clone((*list).Actions)
		steps[i] = a
		d.setSteps(list, steps)
	}
}

// setCommand makes a step send a command in Pronto Hex. The step gets its own
// IR code, because other actions can use the old one. In a colour file, that
// code gets an empty prefix, because the old prefix can name the old command.
func (d *document) setCommand(list **ccf.ActionList, i int, name *ccf.String, text string) error {
	old := (*list).Actions[i]
	if old.Type != ccf.ActionIRCode {
		old = ccf.Action{Type: ccf.ActionIRCode}
	}
	// This also keeps a code that the parser refuses.
	if old.IRCode != nil && strings.EqualFold(strings.Join(strings.Fields(text), " "), ccf.FormatProntoHex(old.IRCode.Data)) {
		return nil
	}
	data, err := ccf.ParseProntoHex(text)
	if err != nil {
		return err
	}
	old.IRCode = &ccf.IRCode{Name: name, Data: data}
	d.setStep(list, i, old)
	return nil
}

// devices returns every device that an action can name, with a label for each.
func (d *document) devices() (devices []*ccf.Device, names []string) {
	section := ""
	for _, r := range d.rows {
		switch {
		case r.panel != nil:
		case r.device == nil:
			section = r.text
		default:
			name := r.text
			if section != "Devices" {
				name += " (" + section + ")"
			}
			devices, names = append(devices, r.device), append(names, name)
		}
	}
	return devices, names
}

// panelsOf returns the panels of a device. The number tells panels with the
// same name apart.
func (d *document) panelsOf(device *ccf.Device) (panels []*ccf.Panel, names []string) {
	for _, r := range d.rows {
		if r.panel != nil && r.device == device {
			panels = append(panels, r.panel)
			names = append(names, fmt.Sprintf("%d. %s", len(panels), r.text))
		}
	}
	return panels, names
}

// buttonsOf returns the buttons of a panel. The position tells buttons with
// the same name apart, and many have only an image.
func buttonsOf(p *ccf.Panel) (buttons []*ccf.Button, names []string) {
	for _, c := range panel.Place(p) {
		if b := c.Child.Button; b != nil && !slices.Contains(buttons, b) {
			buttons = append(buttons, b)
			names = append(names, fmt.Sprintf("%s at %d, %d", label(b.Name), c.Bounds.Min.X, c.Bounds.Min.Y))
		}
	}
	return buttons, names
}

// keysOf returns the names of the hard keys of a device.
func (d *document) keysOf(device *ccf.Device) []string {
	names := make([]string, len(d.file.KeyNames()))
	for i, name := range d.file.KeyNames() {
		names[i] = capital(name) + " key"
		own := map[int]*ccf.String{
			ccf.KeyLeft: device.LeftKeyName, ccf.KeyRight: device.RightKeyName,
			ccf.KeyFarLeft: device.FarLeftKeyName, ccf.KeyFarRight: device.FarRightKeyName,
		}[i]
		if textOf(own) != "" {
			names[i] += " " + quoted(own)
		}
	}
	return names
}

// listsOf returns the names of the action lists of a device, in the order of
// document.list.
func (d *document) listsOf(device *ccf.Device) []string {
	keys := d.keysOf(device)
	names := append([]string{"The device itself"}, keys...)
	for i, list := range append([]*ccf.ActionList{device.Actions}, device.Keys[:len(keys)]...) {
		if n := len(stepsIn(list)); n > 0 {
			names[i] += ", " + count(n, "action")
		}
	}
	return names
}
