package xcf

import (
	"errors"
	"fmt"
	"slices"
)

// The jumps that NewAction makes, which are values of Action.Jump.
const (
	JumpPage     = "PageJump"
	JumpActivity = "ActivityJump"
	JumpHome     = "HomeJump"
	JumpUp       = "PageUpJump"
	JumpDown     = "PageDownJump"
	JumpBack     = "BrowseBackwardJump"
)

func hasLink(i *Item) bool { return i.Linked.Value || slices.ContainsFunc(i.Items, hasLink) }

// linked reports whether a button of the file holds a copy of the actions of a key.
func (f *File) linked() bool {
	return slices.ContainsFunc(f.Activities, func(a *Activity) bool {
		return slices.ContainsFunc(a.Pages, func(p *Page) bool { return slices.ContainsFunc(p.Items, hasLink) })
	})
}

const twoLists = "a button of this file has a link to a key, and Prontosaurus does not know which of the two lists the remote uses"

// CannotAct says why the actions of an activity, an item or a key cannot change.
// It returns an empty string when they can.
func (f *File) CannotAct(owner any) string {
	switch owner := owner.(type) {
	case *Activity:
		if owner.Kind == "System" {
			return "the system activity has no actions of its own"
		}
		return ""
	case *Item:
		switch {
		case owner.Linked.Value:
			return twoLists
		case owner.Kind == ItemButton:
			return ""
		}
	case *Key:
		switch {
		case owner.Kind != KeyHard:
		case f.linked():
			return twoLists
		case !owner.NoPunchThrough:
			return "the key uses the actions of the system activity"
		default:
			return ""
		}
	}
	return "it has no actions"
}

// SetActions changes the actions of an activity, a button or a hard key. The
// caller first checks CannotAct.
func (f *File) SetActions(owner any, actions []*Action) []func() {
	var id *string
	var list *[]*Action
	switch owner := owner.(type) {
	case *Activity:
		id, list = &owner.ListID, &owner.Actions
	case *Item:
		id, list = &owner.ListID, &owner.Actions
	case *Key:
		id, list = &owner.ListID, &owner.Actions
	default:
		return nil
	}
	var undo []func()
	if *id == "" {
		alter(&undo, id)
		*id = f.newID("ActionList")
	}
	alter(&undo, list)
	*list = actions
	return undo
}

// NewAction returns an action for SetActions. Its owner is an activity, a button
// or a hard key. It takes the kind, the targets and the delay from a. When old has
// the same kind, the new action takes its place and keeps its id and the parts that
// the model does not know. Otherwise old can be nil.
func (f *File) NewAction(owner any, old *Action, a Action) (*Action, error) {
	var content string
	var levels int
	var near *Element
	switch owner := owner.(type) {
	case *Activity:
		near, levels = owner.Element, 2
	case *Item:
		near, levels = owner.Element, 3
	case *Key:
		near, levels = owner.Element, 3
	default:
		return nil, errors.New("this part has no actions")
	}
	n := Action{Kind: a.Kind}
	switch a.Kind {
	case ActionFunction:
		d, u := a.Device.Target, a.Function.Target
		if d == nil || !slices.Contains(f.Devices, d) || !slices.Contains(d.Functions, u) {
			return nil, errors.New("the function is not in the file")
		}
		n.Device, n.Function, n.LastFunction.Value = Ref[Device]{Target: d}, Ref[Function]{Target: u}, u.Name.Value
		content = ">\n  <DeviceId>0</DeviceId>\n  <FunctionId>0</FunctionId>\n  <LastValidFunctionName />\n</Function>"
	case ActionDelay:
		if a.Delay.Value < 0 {
			return nil, errors.New("a delay cannot be negative")
		}
		n.Delay.Value, content = a.Delay.Value, ">0</Delay>"
	case ActionJump:
		n.Jump = a.Jump
		to, page := a.Activity.Target, a.Page.Target
		content = ">\n  <" + a.Jump + " />"
		switch a.Jump {
		case JumpPage, JumpActivity:
			if to == nil || !slices.Contains(f.Activities, to) || (a.Jump == JumpPage) != (page != nil) || page != nil && !slices.Contains(to.Pages, page) {
				return nil, errors.New("the target of the jump is not in the file")
			}
			n.Activity = Ref[Activity]{Target: to}
			content += "\n  <ActivityId>0</ActivityId>"
			if page != nil {
				n.Page = Ref[Page]{Target: page}
				content += "\n  <PageId>0</PageId>"
			}
		case JumpHome, JumpUp, JumpDown, JumpBack:
		default:
			return nil, fmt.Errorf("the file cannot get a new jump of the kind %q", a.Jump)
		}
		content += "\n</Jump>"
	default:
		return nil, errors.New("the file cannot get a new action of this kind")
	}
	if old != nil && old.Kind == n.Kind && old.Jump == n.Jump && old.OverlayMode.Span == (Span{}) {
		n.Record, n.TransitionMode = old.Record, old.TransitionMode
		return &n, nil
	}
	n.Record = Record{f.newID(actionID), f.part(near, levels, "<"+a.Kind+` Id="0"`+content)}
	return &n, nil
}

// CannotSwitch says why SwitchKey cannot change a key, or returns an empty string.
func (f *File) CannotSwitch(k *Key) string {
	for _, a := range f.Activities {
		switch {
		case !slices.Contains(a.Keys, k):
		case a.Kind == "System":
			return "it is the key of the system activity"
		case k.NoPunchThrough && slices.ContainsFunc(a.Keys, func(o *Key) bool { return o.Kind == KeyFirm && o.KeyID.Value == k.KeyID.Value }):
			return "ProntoEdit Professional would then remove the firm key from the screen"
		}
	}
	names := func(e *Element) (all []string) {
		for _, c := range e.Children {
			all = append(all, c.Name)
		}
		return all
	}
	allowed := []string{"KeyID", KeyHard}
	if k.NoPunchThrough {
		allowed = []string{"KeyID", "NoPunchThrough", KeyHard}
	}
	switch {
	case k.Kind != KeyHard:
		return "it is not a hard key"
	case f.linked():
		return twoLists
	case len(k.Actions) > 0:
		return "its actions would be lost"
	case k.Script.Body.Value != "":
		return "its script would be lost"
	case k.Script.Plain, k.Script.Repeated, !slices.Equal(names(k.Element), allowed):
		return unknown
	}
	for _, name := range names(k.Element.Child(KeyHard)) {
		if !k.NoPunchThrough || !slices.Contains(known[KeyHard], name) {
			return unknown
		}
	}
	return ""
}

// SwitchKey gives a hard key its own empty list of actions, or makes it use the key
// of the system activity again. The caller first checks CannotSwitch.
func (f *File) SwitchKey(k *Key) []func() {
	own := !k.NoPunchThrough
	n := (&decoder{file: f}).key(f.part(k.Element, 0, keyText(k.KeyID.Value, own)))
	n.ID = k.ID
	if own {
		n.ListID = f.newID("ActionList")
	}
	var undo []func()
	alter(&undo, k)
	*k = *n
	return undo
}

// Ports returns the limits of the port number of a device.
func (d *Device) Ports() (lowest, highest int) {
	if d.ControlType.Value == "RS" {
		return 1, 4
	}
	return 0, 4
}
