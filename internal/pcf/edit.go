package pcf

import (
	"bytes"
	"cmp"
	"slices"
)

// ReadOnly says why Encode cannot write an edit of this file. It returns an
// empty string for a file that can change.
func (f *File) ReadOnly() string {
	for _, table := range []string{"ModuleExtDatas", "Actions", "ActionLists", "Strings", "Items", "Keys", "Pages", "Modules"} {
		if f.Root.child(table) == nil {
			return "it has no " + table + " table"
		}
	}
	// This also finds data that is outside the members.
	if same, err := f.archive(nil); err != nil || !bytes.Equal(same, f.Archive) {
		return "its archive has a form that Prontosaurus cannot write without a loss"
	}
	return ""
}

func (f *File) stringRefs() []*Ref[String] {
	var refs []*Ref[String]
	for _, i := range f.Items {
		refs = append(refs, &i.Label)
	}
	for _, k := range f.Keys {
		refs = append(refs, &k.Label)
	}
	for _, p := range f.Pages {
		refs = append(refs, &p.Name)
	}
	for _, d := range f.Devices {
		refs = append(refs, &d.Name)
	}
	for _, a := range f.actions() {
		refs = append(refs, &a.Name)
	}
	for _, t := range f.Timers {
		refs = append(refs, &t.Label)
	}
	return refs
}

func (f *File) listRefs() []*Ref[ActionList] {
	var refs []*Ref[ActionList]
	for _, i := range f.Items {
		refs = append(refs, &i.ActionList)
	}
	for _, k := range f.Keys {
		refs = append(refs, &k.ActionList)
	}
	for _, d := range f.Devices {
		refs = append(refs, &d.ActionList)
	}
	for _, t := range f.Timers {
		refs = append(refs, &t.Start, &t.Stop)
	}
	return refs
}

// lists returns the action lists of the file and the new ones.
func (f *File) lists() []*ActionList {
	lists := slices.Clone(f.ActionLists)
	seen := map[*ActionList]bool{nil: true}
	for _, r := range f.listRefs() {
		if !seen[r.Target] && r.Target.Element == nil {
			lists = append(lists, r.Target)
		}
		seen[r.Target] = true
	}
	return lists
}

// actions returns the actions of the file and the new ones.
func (f *File) actions() []*Action {
	actions := slices.Clone(f.Actions)
	seen := map[*Action]bool{nil: true}
	for _, r := range f.actionRefs() {
		if !seen[r.Target] && r.Target.Element == nil {
			actions = append(actions, r.Target)
		}
		seen[r.Target] = true
	}
	return actions
}

func (f *File) actionRefs() []*Ref[Action] {
	var refs []*Ref[Action]
	for _, l := range f.lists() {
		for i := range l.Actions {
			refs = append(refs, &l.Actions[i])
		}
	}
	return refs
}

// owned reports whether target has one user. An element that the model does not
// know can be another user.
func owned[T any, P interface {
	*T
	base() *Record
}](f *File, users []*Ref[T], target P) bool {
	if target == nil {
		return false
	}
	if r := target.base(); r.Element != nil && slices.Contains(f.foreign, r.ID) {
		return false
	}
	n := 0
	for _, r := range users {
		if r.Target == (*T)(target) {
			n++
		}
	}
	return n == 1
}

// SetText changes the label or the name that r belongs to. When another record
// uses the string, this one gets its own.
func (f *File) SetText(r *Ref[String], raw []byte) {
	if owned(f, f.stringRefs(), r.Target) {
		r.Target.Raw.Value = raw
		return
	}
	r.Target = &String{Raw: Value[[]byte]{Value: raw}}
}

// SetActions changes the actions of one control, which r belongs to. When
// another control uses the list, this one gets its own.
func (f *File) SetActions(r *Ref[ActionList], actions []Ref[Action]) {
	switch {
	case len(actions) == 0 && r.Element == nil:
		r.Target = nil
	case owned(f, f.listRefs(), r.Target):
		r.Target.Actions = actions
	default:
		r.Target = &ActionList{Actions: actions}
	}
}

// SetRadio changes the channel and the extender of devices that have the same
// settings, or removes both when they are empty. When anything else uses those
// settings, the devices get their own. It returns the functions of an operation.
func (f *File) SetRadio(channel, extender string, devices ...*Device) []func() {
	var refs []*Ref[Settings]
	for _, d := range f.Devices {
		if !slices.Contains(devices[1:], d) { // The devices count as one user.
			refs = append(refs, &d.Settings)
		}
	}
	for _, a := range f.actions() {
		refs = append(refs, &a.Settings)
	}
	var undo []func()
	if !owned(f, refs, devices[0].Settings.Target) {
		c := &copier{made: map[any]any{}}
		for _, d := range devices {
			change(&undo, &d.Settings)
			dup(c, &d.Settings, c.settings)
		}
		f.include(&undo, &c.added)
	}
	s := devices[0].Settings.Target
	change(&undo, &s.Channel)
	change(&undo, &s.Extender)
	s.Channel.Value, s.Extender.Value = channel, extender
	return undo
}

// SetAction replaces one action of a control with a delay, a jump or an alias.
// It changes the record in its place when nothing else uses it. An action that
// it cannot write again in full stays in the file without a user.
func (f *File) SetAction(r *Ref[ActionList], index int, a Action) {
	old := r.Target.Actions[index].Target
	if owned(f, f.listRefs(), r.Target) && owned(f, f.actionRefs(), old) && f.canRewrite(old) {
		a.Record, a.edited = old.Record, true
		*old = a
		return
	}
	actions := slices.Clone(r.Target.Actions)
	actions[index].Target = &a
	f.SetActions(r, actions)
}

// canRewrite reports whether the text of the action holds only what
// actionContent writes.
func (f *File) canRewrite(a *Action) bool {
	if a.Element == nil || a.edited {
		return true
	}
	content := squeeze(f.actionContent(a, a.Device.ID, cmp.Or(a.Button.ID, a.Page.ID)))
	return content != "" && content == squeeze(f.text(a.Element.Content))
}
