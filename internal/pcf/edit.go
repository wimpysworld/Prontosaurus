package pcf

import (
	"archive/zip"
	"bytes"
	"cmp"
	"errors"
	"slices"
)

// ReadOnly says why Encode cannot write an edit of this file. It returns an
// empty string for a file that can change.
func (f *File) ReadOnly() string {
	if f.neo() {
		return f.neoReadOnly()
	}
	if f.pro41() {
		return f.pro41ReadOnly()
	}
	for _, table := range []string{"ModuleExtDatas", "Actions", "ActionLists", "Strings", "Items", "Keys", "Pages", "Modules"} {
		if f.Root.Child(table) == nil {
			return "it has no " + table + " table"
		}
	}
	// This also finds data that is outside the members.
	if !copies(f.Archive) {
		return "its archive has a form that Prontosaurus cannot write without a loss"
	}
	return ""
}

// copies reports whether a copy of the members and the comment is the same
// archive. It accepts fewer files than archive.Replace, which can write more forms.
func copies(data []byte) bool {
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return false
	}
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for _, m := range r.File {
		if w.Copy(m) != nil {
			return false
		}
	}
	return w.SetComment(r.Comment) == nil && w.Close() == nil && bytes.Equal(out.Bytes(), data)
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
		for n := range a.Texts {
			refs = append(refs, &a.Texts[n])
		}
	}
	for _, t := range f.Timers {
		refs = append(refs, &t.Label)
	}
	for n := range f.extenders {
		refs = append(refs, &f.extenders[n])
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
// another control uses the list, this one gets its own, with a copy of each
// action that another list has. In version 4.1, the first action of a key also sets
// NoPunchThrough. The functions undo only that change.
func (f *File) SetActions(r *Ref[ActionList], actions []Ref[Action]) []func() {
	had := r.Target != nil
	switch {
	case len(actions) == 0 && r.Element == nil:
		r.Target = nil
	case owned(f, f.listRefs(), r.Target):
		r.Target.Actions = actions
	default:
		r.Target = &ActionList{Actions: ownActions(f.usedActions(), actions)}
	}
	var undo []func()
	if has := r.Target != nil; f.pro41() && has != had {
		for _, k := range f.Keys {
			if &k.ActionList == r {
				change(&undo, &k.NoPunchThrough)
				k.NoPunchThrough = has
			}
		}
	}
	return undo
}

func (f *File) usedActions() map[*Action]bool {
	used := map[*Action]bool{}
	for _, r := range f.actionRefs() {
		used[r.Target] = true
	}
	return used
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

// SetCode changes the code and the name of an IR code of one control. When
// anything else uses the list or the action, this control gets a copy that starts
// from the old text. It returns the functions of an operation.
func (f *File) SetCode(r *Ref[ActionList], index int, code string, name []byte) []func() {
	old := r.Target.Actions[index].Target
	if old.Code.Value == code && bytes.Equal(old.NameBytes(), name) {
		return nil
	}
	var undo []func()
	c := &copier{made: map[any]any{}}
	if !owned(f, f.listRefs(), r.Target) {
		used := f.usedActions()
		change(&undo, r)
		dup(c, r, nil)
		r.Target.Actions = ownActions(used, r.Target.Actions)
	}
	if !owned(f, f.actionRefs(), r.Target.Actions[index].Target) {
		change(&undo, &r.Target.Actions)
		r.Target.Actions = slices.Clone(r.Target.Actions)
		dup(c, &r.Target.Actions[index], nil)
	}
	a := r.Target.Actions[index].Target
	change(&undo, &a.Code)
	a.Code.Value = code
	if !bytes.Equal(a.NameBytes(), name) {
		change(&undo, &a.Name)
		if a.Name.Target != nil {
			change(&undo, a.Name.Target)
		}
		f.SetText(&a.Name, name)
	}
	return undo
}

// CopyAction returns a new action with the text and the settings of a, for
// SetActions. It takes a value, because an edit can change the record of an
// action in its place.
func (f *File) CopyAction(a Action, name []byte) (*Action, []func()) {
	c := &copier{made: map[any]any{}}
	r := Ref[Action]{Target: &a}
	dup(c, &r, c.action)
	if !bytes.Equal(r.Target.NameBytes(), name) {
		f.SetText(&r.Target.Name, name)
	}
	var undo []func()
	f.include(&undo, &c.added)
	return r.Target, undo
}

// canRewrite reports whether the text of the action holds only what
// actionContent writes.
func (f *File) canRewrite(a *Action) bool {
	if a.Element == nil || a.edited {
		return true
	}
	content := squeeze(f.actionContent(a, a.Device.ID, cmp.Or(a.Button.ID, a.Page.ID, a.Name.ID)))
	if f.neo() {
		content = squeeze(f.neoActionContent(a, neoIDs{a.Device.ID, a.Page.ID, a.Button.ID}))
	}
	return content != "" && content == squeeze(f.text(a.Element.Content))
}
