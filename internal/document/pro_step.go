package document

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/wimpysworld/Prontosaurus/internal/xcf"
)

// The ID of an action list is that of the activity, the button or the hard key
// with the list. A firm key on a page stands for the hard key with its number.

func (f *professional) list(owner ID, index int) ID {
	switch o := owner.record.(type) {
	case *xcf.Activity:
		if index > 0 {
			return idOf(hardKeysOf(owner)[index-1])
		}
		if o.Kind != "System" { // It has no actions of its own.
			return owner
		}
	case *xcf.Item:
		if o.Kind == xcf.ItemButton {
			return owner
		}
	case *xcf.Key:
		for _, a := range f.file.Activities {
			if slices.Contains(a.Keys, o) {
				return numbered(a, o.KeyID.Value)
			}
		}
	}
	return ID{}
}

// numbered returns the hard key of an activity with a number, or zero.
func numbered(a *xcf.Activity, number int) ID {
	for _, k := range hardKeysOf(idOf(a)) {
		if k.KeyID.Value == number {
			return idOf(k)
		}
	}
	return ID{}
}

// sharedKey returns the key of the system activity, when the key passes a press on
// to it.
func (f *professional) sharedKey(owner ID, list int) ID {
	k, ok := f.list(owner, list).record.(*xcf.Key)
	if !ok || k.NoPunchThrough {
		return ID{}
	}
	for _, a := range f.file.Activities {
		if a.Kind == "System" {
			return numbered(a, k.KeyID.Value)
		}
	}
	return ID{}
}

// No source says what the remote does with a jump at the start of an activity.
func (f *professional) linkedJump() (string, Mark) { return cannotFollow, MarkLost }

func professionalActions(list ID) []*xcf.Action {
	switch o := list.record.(type) {
	case *xcf.Activity:
		return o.Actions
	case *xcf.Item:
		return o.Actions
	case *xcf.Key:
		return o.Actions
	}
	return nil
}

var professionalKinds = []struct {
	kind Kind
	name string
	jump string // The element of a jump, or empty.
}{
	{KindFunction, "Send a function", ""},
	{KindWait, "Wait", ""},
	{KindPanel, "Go to a page", xcf.JumpPage},
	{KindDevice, "Go to an activity", xcf.JumpActivity},
	{KindHome, "Go to the home activity", xcf.JumpHome},
	{KindBack, "Go back", xcf.JumpBack},
	{KindDown, "Go to the next page", xcf.JumpDown},
	{KindUp, "Go to the previous page", xcf.JumpUp},
}

func (f *professional) kinds(list ID, _ int) (kinds []Kind, names []string) {
	if f.file.CannotAct(list.record) != "" {
		return nil, nil
	}
	for _, k := range professionalKinds {
		kinds, names = append(kinds, k.kind), append(names, k.name)
	}
	return kinds, names
}

func (f *professional) stepNote(list ID) string {
	if why := f.file.CannotAct(list.record); !list.IsZero() && why != "" {
		return "You cannot change these actions, because " + why + "."
	}
	return ""
}

func (f *professional) steps(list ID) []Step {
	var steps []Step
	for _, a := range professionalActions(list) {
		steps = append(steps, f.step(a))
	}
	return steps
}

func (f *professional) step(a *xcf.Action) Step {
	s := NewStep(-1)
	switch a.Kind {
	case xcf.ActionFunction:
		s.Kind, s.Device, s.Function = KindFunction, idOf(a.Device.Target), idOf(a.Function.Target)
	case xcf.ActionDelay:
		s.Kind, s.Delay = KindWait, a.Delay.Value
	case xcf.ActionJump:
		if a.OverlayMode.Span != (xcf.Span{}) {
			break // An overlay page has no kind yet.
		}
		for _, k := range professionalKinds {
			if k.jump != "" && k.jump == a.Jump {
				s.Kind, s.Device, s.Panel = k.kind, idOf(a.Activity.Target), idOf(a.Page.Target)
			}
		}
		if s.Kind == KindHome {
			s.Device = f.home()
		}
	}
	return s
}

func (f *professional) home() ID {
	for _, a := range f.file.Activities {
		if a.Kind == "Home" {
			return idOf(a)
		}
	}
	return ID{}
}

// newAction returns the action for a step. The step can lack a target, and old can
// be nil.
func (f *professional) newAction(list ID, old *xcf.Action, s Step) (*xcf.Action, error) {
	var a xcf.Action
	switch s.Kind {
	case KindWait:
		a.Kind, a.Delay.Value = xcf.ActionDelay, s.Delay
	case KindFunction:
		a.Kind = xcf.ActionFunction
		a.Device.Target, _ = s.Device.record.(*xcf.Device)
		a.Function.Target, _ = s.Function.record.(*xcf.Function)
	default:
		a.Kind = xcf.ActionJump
		for _, k := range professionalKinds {
			if k.kind == s.Kind {
				a.Jump = k.jump
			}
		}
		if s.Kind == KindPanel || s.Kind == KindDevice {
			a.Activity.Target, _ = s.Device.record.(*xcf.Activity)
			a.Page.Target, _ = s.Panel.record.(*xcf.Page)
		}
	}
	return f.file.NewAction(list.record, old, a)
}

func (f *professional) setSteps(list ID, actions []*xcf.Action) changes {
	if f.file.CannotAct(list.record) != "" {
		return nil
	}
	undo, _ := f.checked(f.file.SetActions(list.record, actions))
	return undo
}

func (f *professional) insertStep(list ID, i int, s Step) (int, changes) {
	if f.file.CannotAct(list.record) != "" {
		return i, nil
	}
	a, err := f.newAction(list, nil, s)
	if err != nil {
		return i, nil
	}
	return i, f.setSteps(list, slices.Insert(slices.Clone(professionalActions(list)), i, a))
}

func (f *professional) moveStep(list ID, from, to int) (int, changes) {
	return to, f.setSteps(list, moved(professionalActions(list), from, to))
}

func (f *professional) setStep(list ID, i int, s Step) (int, changes) {
	actions := slices.Clone(professionalActions(list))
	if s == f.step(actions[i]) || f.file.CannotAct(list.record) != "" {
		return i, nil
	}
	a, err := f.newAction(list, actions[i], s)
	if err != nil {
		return i, nil
	}
	actions[i] = a
	return i, f.setSteps(list, actions)
}

func (f *professional) removeStep(list ID, i int) changes {
	return f.setSteps(list, slices.Delete(slices.Clone(professionalActions(list)), i, i+1))
}

func (f *professional) setCommand(ID, int, Step, string) (changes, error) {
	return nil, errProfessionalCode
}

func (f *professional) stepTexts(list ID) []StepText {
	var texts []StepText
	for _, a := range professionalActions(list) {
		texts = append(texts, f.actionText(a))
	}
	return texts
}

// actionText returns one action in words. Validate reports a missing target.
func (f *professional) actionText(a *xcf.Action) StepText {
	device := ""
	if d := a.Device.Target; d != nil {
		device = label(f.name(idOf(d)))
	}
	switch a.Kind {
	case xcf.ActionFunction:
		if a.Function.Target == nil {
			return StepText{Icon: "signal", Verb: "Send a missing function", Name: fileText(a.LastFunction.Value), Broken: true}
		}
		return textOn("signal", "Send", device, label(fileText(a.Function.Target.Name.Value)))
	case xcf.ActionDelay:
		return waitText(int64(a.Delay.Value))
	case xcf.ActionJump:
		return f.jumpText(a)
	case xcf.ActionChannelMacro:
		return textFor("signal", "Send the channel "+fileText(a.Channel.Value)+" to", device)
	case xcf.ActionRelay:
		name := "a missing extender"
		if x := a.Extender.Target; x != nil {
			name = label(fileText(x.Name.Value))
		}
		verb := cmp.Or(map[string]string{"Open": "Open", "Close": "Close", "Toggle": "Switch"}[a.Command.Value], "Use")
		return StepText{Icon: "signal", Verb: fmt.Sprintf("%s the relay %d of", verb, a.Port), Name: name, Broken: a.Extender.Target == nil}
	case xcf.ActionSound:
		return StepText{Icon: "beep", Verb: "Play the sound", Name: fileText(a.Sound.Value)}
	}
	return unknownText()
}

func (f *professional) jumpText(a *xcf.Action) StepText {
	activity, to := "", a.Activity.Target
	if to != nil {
		activity = label(to.Name.Value)
	}
	page := func(verb string) StepText {
		if a.Page.Target == nil {
			return StepText{Icon: "jump", Verb: "Go to a missing page", Name: activity, Broken: true}
		}
		return StepText{Icon: "jump", Verb: verb, Name: activity + " › " + label(a.Page.Target.Name.Value)}
	}
	if a.OverlayMode.Span != (xcf.Span{}) {
		if a.OverlayMode.Value == "Toggle" {
			return page("Show or hide the overlay page")
		}
		return page("Change the overlay page")
	}
	switch a.Jump {
	case xcf.JumpPage:
		return page("Go to page")
	case xcf.JumpActivity:
		if to == nil {
			return StepText{Icon: "jump", Verb: "Go to a missing activity", Broken: true}
		}
		return StepText{Icon: "jump", Verb: "Go to activity", Name: activity}
	case "BrowseForwardJump":
		return StepText{Icon: "jump", Verb: "Go forward"}
	}
	for _, k := range professionalKinds {
		if k.jump != "" && k.jump == a.Jump {
			return StepText{Icon: "jump", Verb: k.name}
		}
	}
	return unknownText()
}

// DevicesFor returns what an action of a kind can have as its Device, with a label
// for each. In a Professional file, a function belongs to a device, and a page to
// an activity.
func (d *Document) DevicesFor(kind Kind) (devices []ID, names []string) {
	if _, ok := d.format.(*professional); !ok {
		return d.Devices()
	}
	wanted := NodeActivity
	if kind == KindFunction {
		wanted = NodeDevice
	}
	for _, r := range d.Rows {
		if r.Kind == wanted {
			devices, names = append(devices, r.Device), append(names, r.Text)
		}
	}
	return devices, names
}

// Functions returns the functions of a device of a Professional file, and their
// names.
func (d *Document) Functions(device ID) (functions []ID, names []string) {
	if v, ok := device.record.(*xcf.Device); ok {
		for _, u := range v.Functions {
			functions, names = append(functions, idOf(u)), append(names, label(fileText(u.Name.Value)))
		}
	}
	return functions, names
}
