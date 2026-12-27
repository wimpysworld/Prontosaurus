package pcf

import (
	"bytes"
	"slices"
)

// ReadOnly says why Encode cannot write an edit of this file. It returns an
// empty string for a file that can change.
func (f *File) ReadOnly() string {
	if f.Variant.Version == "001.000" {
		return "it has version 001.000, and Prontosaurus can write only versions 003.000 and 003.001"
	}
	for _, table := range []string{"Actions", "ActionLists", "Strings"} {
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
	for _, a := range f.Actions {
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

func (f *File) actionRefs() []*Ref[Action] {
	lists := slices.Clone(f.ActionLists)
	for _, r := range f.listRefs() {
		if r.Target != nil && r.Target.Element == nil { // No two controls share a new list.
			lists = append(lists, r.Target)
		}
	}
	var refs []*Ref[Action]
	for _, l := range lists {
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

// SetLabel changes the label of one item. When another record uses the string,
// the item gets its own.
func (f *File) SetLabel(i *Item, raw []byte) {
	if owned(f, f.stringRefs(), i.Label.Target) {
		i.Label.Target.Raw.Value = raw
		return
	}
	i.Label.Target = &String{Raw: Value[[]byte]{Value: raw}}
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
	content := squeeze(actionContent(a))
	return content != "" && content == squeeze(f.text(a.Element.Content))
}
