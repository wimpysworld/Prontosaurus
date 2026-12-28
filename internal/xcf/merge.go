package xcf

import (
	"bytes"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/archive"
)

// LeftOut is something of the other file that MergeActivities did not copy.
type LeftOut struct {
	// Where holds the records of the other file that lead to the place: an activity
	// and then a key, or a page and its items. It can also be a device.
	Where  []any
	What   string  // Such as "The normal image". Empty when Action is not nil.
	Action *Action // The action in the other file.
	Why    string  // It completes a sentence after "because".
}

// Merged is what MergeActivities added.
type Merged struct {
	Activities []*Activity
	Devices    []*Device   // Those that the actions need and that the file did not have.
	Extenders  []*Extender // Those that the file did not have.
	Images     int
	Left       []LeftOut
}

// quoted returns a name for a message.
func quoted(name string) string {
	return fmt.Sprintf("“%.*s”", maxText, strings.ReplaceAll(name, "\n", " "))
}

const notThere = "it is not in that file"

// Holds reports whether the form of this file has every element of another one.
// The vendor editors read version 5.0 to 6.1 with the same code, and each version
// only adds elements. So do the files of ProntoEdit Professional 3.
func (f *File) Holds(other *File) bool {
	if f.Version != other.Version {
		return f.Version > other.Version
	}
	return f.extended() || !other.extended()
}

// MergeActivities adds copies of activities of another file at the end, with the
// images, libraries, devices and extenders that they use. A copy points only to
// other copies, or to a device or an extender with equal content. The caller first
// checks ReadOnly, Holds, CannotCopy, and that the two types agree. The other file
// must not be used for anything else after this, but MergeActivities can use it
// again. On an error, the undo holds what it did.
func (f *File) MergeActivities(from *File, activities []*Activity) (*Merged, []func(), error) {
	f.join(from)
	m := &merger{
		copier: f.copier(), images: map[*Image]*Image{}, extenders: map[*Extender]*Extender{},
		devices: map[*Device]*Device{}, functions: map[*Function]*Function{},
	}
	m.foreign = true
	for _, a := range activities {
		if hasUnknownPart(a.Element) {
			return nil, nil, fmt.Errorf("the activity %s has a part that Prontosaurus does not know. Merge the other activities without it", quoted(a.Name.Value))
		}
		m.added.Activities = append(m.added.Activities, m.activity(a))
	}
	m.link()
	for n, a := range activities {
		m.walk(a, m.added.Activities[n])
	}
	if m.err != nil {
		return nil, m.undo, m.err
	}
	insert(&m.undo, &f.Activities, len(f.Activities), m.added.Activities...)
	return &m.added, m.undo, nil
}

// join puts the text of another file after the text of this one, because a copy
// starts from its old text. No save writes the text itself.
func (f *File) join(from *File) {
	if !slices.Contains(f.joined, from) {
		shift(from.Root, len(f.source))
		f.source = slices.Concat(f.source, from.XML)
		f.joined = append(f.joined, from)
	}
}

// hasUnknownPart does not look at the actions, because each of them can stay
// behind on its own.
func hasUnknownPart(e *Element) bool {
	return slices.ContainsFunc(e.Children, func(c *Element) bool {
		return e.Name != "ActionList" && (!slices.Contains(known[e.Name], c.Name) || hasUnknownPart(c))
	})
}

// merger removes from the copies what would point to a record of the other file.
// The encoder would write the id of such a record, which has another meaning here.
// Each map has the record of this file for one of the other file, or nil for one
// that cannot come across.
type merger struct {
	*copier
	images    map[*Image]*Image
	extenders map[*Extender]*Extender
	devices   map[*Device]*Device
	functions map[*Function]*Function
	added     Merged
	undo      []func()
	err       error
}

func (m *merger) leave(where []any, what, why string) {
	m.added.Left = append(m.added.Left, LeftOut{Where: slices.Clone(where), What: what, Why: why})
}

// walk visits an activity of the other file and corrects its copy.
func (m *merger) walk(old, n *Activity) {
	where := []any{old}
	m.image(where, "The background image", &n.Background)
	m.libraries(where, n)
	n.Actions = m.actions(where, old.Actions, n.Actions)
	for i, p := range old.Pages {
		m.items(append(where, p), p.Items, n.Pages[i].Items)
	}
	for i, k := range old.Keys {
		at := append(slices.Clip(where), k)
		m.look(at, &n.Keys[i].Look)
		n.Keys[i].Actions = m.actions(at, k.Actions, n.Keys[i].Actions)
	}
}

func (m *merger) items(where []any, old, copies []*Item) {
	for i, n := range copies {
		at := append(slices.Clip(where), old[i])
		m.look(at, &n.Look)
		m.image(at, "The default image", &n.DefaultImage)
		n.Actions = m.actions(at, old[i].Actions, n.Actions)
		m.items(at, old[i].Items, n.Items)
	}
}

// look removes all images of a control when a normal one is missing. The place of
// an image in the list has a meaning, and a pressed image needs a normal one.
func (m *merger) look(where []any, l *Look) {
	l.Images = slices.Clone(l.Images) // The other file has the same slice.
	bad := false
	for i := range l.Images {
		bad = !m.image(where, "The normal image", &l.Images[i]) || bad
	}
	if bad {
		l.Images = nil
		if l.Pressed.ID != "" {
			m.leave(where, "The pressed image", "a control cannot have it without the normal image")
			l.Pressed = Ref[Image]{}
		}
	}
	m.image(where, "The pressed image", &l.Pressed)
}

// image points a reference to a new record with the same bytes. It returns false
// when the image stays behind.
func (m *merger) image(where []any, what string, r *Ref[Image]) bool {
	if r.ID == "" {
		return true
	}
	old := r.Target
	n := m.images[old]
	if n == nil && old != nil && old.Member != nil && old.Member.Err == nil {
		extension := strings.ToLower(path.Ext(old.Member.Name))
		if slices.Contains([]string{".png", ".bmp", ".jpg", ".jpeg"}, extension) {
			n = &Image{Member: &Member{Name: extension, Data: old.Member.Data}}
			m.file.include(&m.undo, n)
			m.images[old] = n
			m.added.Images++
		}
	}
	if *r = (Ref[Image]{Target: n}); n == nil {
		m.leave(where, what, "its file is missing, damaged or of an unknown type")
	}
	return n != nil
}

// libraries never replaces a library of this file, because other activities use it.
func (m *merger) libraries(where []any, n *Activity) {
	var kept []*Library
	for _, old := range n.Libraries {
		name := old.FileName.Value
		key := archive.Key("Libraries/" + name)
		member, why := m.file.Members[key], ""
		switch {
		case old.Member == nil || old.Member.Err != nil:
			why = "its file is missing or damaged"
		case !plainName(name):
			why = "Prontosaurus cannot write its file name"
		case member == nil:
			member = &Member{Name: "Libraries/" + name, Data: old.Member.Data}
			m.undo = append(m.undo, m.file.putMember(key, member))
		case member.Err != nil || !bytes.Equal(member.Data, old.Member.Data):
			why = "the open file has another library with this file name"
		}
		if why != "" {
			m.leave(where, fmt.Sprintf("The library %s", quoted(name)), why)
			continue
		}
		l := *old
		l.Member = member
		kept = append(kept, &l)
	}
	n.Libraries = kept
}

// actions removes each action that cannot work in this file.
func (m *merger) actions(where []any, old, copies []*Action) []*Action {
	var kept []*Action
	for i, n := range copies {
		if why := m.lost(old[i]); why != "" {
			m.added.Left = append(m.added.Left, LeftOut{Where: slices.Clone(where), Action: old[i], Why: why})
			continue
		}
		m.retarget(n)
		kept = append(kept, n)
	}
	return kept
}

func dangles[T any](r Ref[T]) bool { return r.ID != "" && r.Target == nil }

// lost says why an action stays behind, or returns an empty string.
func (m *merger) lost(old *Action) string {
	switch {
	case old.Kind == "" || hasUnknownPart(old.Element):
		return unknown
	case dangles(old.Device), dangles(old.Function), dangles(old.Extender), dangles(old.Activity), dangles(old.Page):
		return "its target is not in that file"
	case old.Activity.Target != nil && m.made[old.Activity.Target] == nil:
		return "its target is not in the activities that you merge"
	case old.Extender.Target != nil && m.extender(old.Extender.Target) == nil:
		return otherExtender
	}
	for _, f := range []*Action{old.Start, old.End} {
		if f != nil {
			if why := m.lost(f); why != "" {
				return why
			}
		}
	}
	return ""
}

// retarget points an action to a device and an extender of this file. The jumps
// have their targets already.
func (m *merger) retarget(a *Action) {
	if a == nil {
		return
	}
	if a.Device.Target != nil {
		a.Device = Ref[Device]{Target: m.device(a.Device.Target)}
	}
	if a.Function.Target != nil {
		a.Function = Ref[Function]{Target: m.functions[a.Function.Target]}
	}
	if a.Extender.Target != nil {
		a.Extender = Ref[Extender]{Target: m.extender(a.Extender.Target)}
	}
	m.retarget(a.Start)
	m.retarget(a.End)
}

const otherExtender = "the open file has another extender with the same number"

// extender returns the extender of this file for one of the other file, or nil
// when another one has its number. The number is a switch on the extender.
func (m *merger) extender(old *Extender) *Extender {
	n, done := m.extenders[old]
	if done {
		return n
	}
	at := slices.IndexFunc(m.file.Extenders, func(x *Extender) bool { return x.ExtenderID.Value == old.ExtenderID.Value })
	switch {
	case hasUnknownPart(old.Element):
		m.err = fmt.Errorf("the extender %s has a part that Prontosaurus does not know. Merge the activities that do not use it", quoted(old.Name.Value))
	case at < 0:
		x := *old
		x.ID, n = m.file.newID("Extender"), &x
		insert(&m.undo, &m.file.Extenders, len(m.file.Extenders), n)
		m.added.Extenders = append(m.added.Extenders, n)
	case alike(m.file.Extenders[at].Element, old.Element):
		n = m.file.Extenders[at]
	}
	m.extenders[old] = n
	return n
}

// HasAddress reports whether the extender has an address in the network.
func (x *Extender) HasAddress() bool {
	e := child(x.Element, "IPAddress")
	return e != nil && strings.TrimSpace(e.Text) != ""
}

// device returns the device of this file for one of the other file. It copies the
// device only when this file has no equal one.
func (m *merger) device(old *Device) *Device {
	if n := m.devices[old]; n != nil {
		return n
	}
	if hasUnknownPart(old.Element) {
		m.err = fmt.Errorf("the device %s has a part that Prontosaurus does not know. Merge the activities that do not use it", quoted(old.Model.Value))
	}
	var extender Ref[Extender]
	switch {
	case dangles(old.Extender):
		m.leave([]any{old}, "The extender of the device", notThere)
	case old.Extender.Target != nil:
		if extender.Target = m.extender(old.Extender.Target); extender.Target == nil {
			m.leave([]any{old}, "The extender of the device", otherExtender)
			extender = Ref[Extender]{}
		}
	}
	var n *Device
	if at := slices.IndexFunc(m.file.Devices, func(d *Device) bool {
		return d.Extender.Target == extender.Target && !dangles(d.Extender) && sameDevice(d, old)
	}); at >= 0 {
		n = m.file.Devices[at]
	} else {
		d := *old
		n = &d
		n.ID, n.Extender = m.file.newID("Device"), extender
		n.Functions = each(old.Functions, func(old *Function) *Function {
			f := *old
			f.ID = m.file.newID("Function") // No other device can use it.
			return &f
		})
		insert(&m.undo, &m.file.Devices, len(m.file.Devices), n)
		m.added.Devices = append(m.added.Devices, n)
	}
	m.devices[old] = n
	for i, f := range old.Functions {
		m.functions[f] = n.Functions[i]
	}
	return n
}

// sameDevice compares everything that decides what the remote sends, but not the
// extender. An edit can change the values that the model has.
func sameDevice(a, b *Device) bool {
	if a.Brand.Value != b.Brand.Value || a.DeviceType.Value != b.DeviceType.Value || a.Model.Value != b.Model.Value ||
		a.Port != b.Port || len(a.Functions) != len(b.Functions) {
		return false
	}
	rest := func(d *Device) []*Element {
		return slices.DeleteFunc(slices.Clone(d.Element.Children), func(e *Element) bool {
			return slices.Contains([]string{"Brand", "DeviceType", "Model", "Location", "ExtenderId", "ExtenderPort", "Comments"}, e.Name)
		})
	}
	return slices.EqualFunc(rest(a), rest(b), alike)
}

// alike compares two elements without their ids.
func alike(a, b *Element) bool {
	return a.Name == b.Name && a.Text == b.Text && slices.EqualFunc(a.Children, b.Children, alike)
}
