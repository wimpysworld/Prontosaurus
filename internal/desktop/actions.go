package desktop

import (
	"fmt"
	"slices"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

// shownDevice returns the device that the selection shows in place of a panel,
// or nil.
func (d *document) shownDevice() any {
	if d.panel != nil {
		return nil
	}
	return d.device
}

// actions returns the field with the action list of the selection, or nil when
// the selection cannot have one that changes. The field is a **ccf.ActionList
// or a *pcf.Ref[pcf.ActionList].
func (d *document) actions() any {
	if d.locked != "" {
		return nil
	}
	switch b := d.button().(type) {
	case *ccf.Button:
		return &b.Actions
	case *pcf.Item:
		return &b.ActionList
	}
	switch device := d.shownDevice().(type) {
	case *ccf.Device:
		if d.list == 0 {
			return &device.Actions
		}
		return &device.Keys[d.list-1]
	case *pcf.Device:
		if d.list == 0 {
			return &device.ActionList
		}
		return &keysIn(device)[d.list-1].ActionList
	}
	return nil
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

func (d *document) insertStep(list any, i int, s step) {
	switch list := list.(type) {
	case **ccf.ActionList:
		d.setSteps(list, slices.Insert(slices.Clone(stepsIn(*list)), i, s.action(ccf.Action{})))
	case *pageList:
		a := s.pageAction()
		d.setPageSteps(list, slices.Insert(slices.Clone(pageSteps(list)), i, pcf.Ref[pcf.Action]{Target: &a}))
	}
}

func (d *document) removeStep(list any, i int) {
	switch list := list.(type) {
	case **ccf.ActionList:
		d.setSteps(list, slices.Delete(slices.Clone(stepsIn(*list)), i, i+1))
	case *pageList:
		d.setPageSteps(list, slices.Delete(slices.Clone(pageSteps(list)), i, i+1))
	}
}

func (d *document) moveStep(list any, from, to int) {
	switch list := list.(type) {
	case **ccf.ActionList:
		d.setSteps(list, moved(stepsIn(*list), from, to))
	case *pageList:
		d.setPageSteps(list, moved(pageSteps(list), from, to))
	}
}

func moved[T any](steps []T, from, to int) []T {
	a := steps[from]
	return slices.Insert(slices.Delete(slices.Clone(steps), from, from+1), to, a)
}

func (d *document) setStep(list any, i int, s step) {
	switch list := list.(type) {
	case **ccf.ActionList:
		d.setAction(list, i, s.action((*list).Actions[i]))
	case *pageList:
		if s != d.steps(list)[i] {
			d.ng.SetAction(list, i, s.pageAction())
			d.edited()
		}
	}
}

func (d *document) setAction(list **ccf.ActionList, i int, a ccf.Action) {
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
	d.setAction(list, i, old)
	return nil
}

// devices returns every device that an action can name, with a label for each.
func (d *document) devices() (devices []any, names []string) {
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
func (d *document) panelsOf(device any) (panels []any, names []string) {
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
func buttonsOf(p any) (buttons []any, names []string) {
	for _, c := range placed(p) {
		if b := buttonOf(recordOf(c)); b != nil && !slices.Contains(buttons, b) {
			buttons = append(buttons, b)
			names = append(names, fmt.Sprintf("%s at %d, %d", label(nameOf(b)), c.Bounds.Min.X, c.Bounds.Min.Y))
		}
	}
	return buttons, names
}

// placeOf returns the first place of a button. A button of a Pronto NG file can
// be on several devices, so the one that an action names comes first.
func (d *document) placeOf(button, device any) (place, bool) {
	if d.ng == nil {
		p, ok := d.uses.buttons[button]
		return p, ok
	}
	return d.pagePlace(button, device)
}

// keysOf returns the numbers that an action uses for the keys of a device, and
// their names.
func (d *document) keysOf(device any) (ids []int, names []string) {
	switch device := device.(type) {
	case *ccf.Device:
		for i, name := range d.file.KeyNames() {
			name = capital(name) + " key"
			own := map[int]*ccf.String{
				ccf.KeyLeft: device.LeftKeyName, ccf.KeyRight: device.RightKeyName,
				ccf.KeyFarLeft: device.FarLeftKeyName, ccf.KeyFarRight: device.FarRightKeyName,
			}[i]
			if textOf(own) != "" {
				name += " " + quoted(own)
			}
			ids, names = append(ids, i), append(names, name)
		}
	case *pcf.Device:
		for _, k := range keysIn(device) {
			ids, names = append(ids, k.KeyID.Value), append(names, keyName(k))
		}
	}
	return ids, names
}

// listsOf returns the names of the action lists of a device, in the order of
// document.list.
func (d *document) listsOf(device any) []string {
	_, keys := d.keysOf(device)
	names := append([]string{"The device itself"}, keys...)
	for i := range names {
		n := 0
		switch device := device.(type) {
		case *ccf.Device:
			n = len(stepsIn(append([]*ccf.ActionList{device.Actions}, device.Keys[:]...)[i]))
		case *pcf.Device:
			list := &device.ActionList
			if i > 0 {
				list = &keysIn(device)[i-1].ActionList
			}
			n = len(pageSteps(list))
		}
		if n > 0 {
			names[i] += ", " + count(n, "action")
		}
	}
	return names
}
