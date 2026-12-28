package pcf

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// LeftOut is something of the other file that MergeDevices did not copy.
type LeftOut struct {
	// Where holds the records of the other file that lead to the place: a device,
	// and then a key, or a page and its items.
	Where  []any
	What   string  // Such as "The normal image". Empty when Action is not nil.
	Action *Action // The action in the other file.
	Why    string  // It completes a sentence after "because".

	list *ActionList // The list that lost the action, at the first place that uses it.
}

const notThere = "it is not in that file"

// MergeDevices adds copies of devices of another file to the end of the main
// chain. A copy points only to other copies. The caller first checks ReadOnly, and
// that the two variants agree. The other file must not be used for anything else
// after this, but MergeDevices can use it again.
func (f *File) MergeDevices(from *File, devices []*Device) (added []*Device, left []LeftOut, undo []func(), err error) {
	f.join(from)
	c := &copier{made: map[any]any{}}
	for _, d := range devices {
		r := Ref[Device]{Target: d}
		dup(c, &r, c.device)
		added = append(added, r.Target)
	}
	c.link()

	m := &merger{copier: c, to: f, sameType: f.Variant.Type == from.Variant.Type, seen: map[any]bool{}, images: map[*Bitmap]*Bitmap{}}
	for _, d := range devices {
		if m.walk(nil, d); m.unknown {
			name := ""
			if d.Name.Target != nil {
				name = d.Name.Target.Text()
			}
			return nil, nil, nil, fmt.Errorf("the device “%s” has a link that Prontosaurus does not know. Merge the other devices without it", strings.ReplaceAll(name, "\n", " "))
		}
	}
	m.dropSettings()
	f.include(&undo, &c.added)
	grow(&undo, &f.Bitmaps, m.bitmaps)
	for _, d := range added {
		f.insertDevice(&undo, nil, d)
	}
	return added, m.left, undo, nil
}

// join puts the text of another file after the text of this one, because a copy
// starts from its old text. No save writes the text itself.
func (f *File) join(from *File) {
	if slices.Contains(f.joined, from) {
		return
	}
	shift(from.Root, len(f.source))
	f.source = slices.Concat(f.source, from.XML)
	f.joined = append(f.joined, from)
}

// merger removes from the copies what would point to a record of the other file.
// The encoder would write the id of such a record, which has another meaning here.
type merger struct {
	*copier
	to       *File
	sameType bool
	seen     map[any]bool        // The visited records of the other file.
	images   map[*Bitmap]*Bitmap // The new image of each old one, or nil for a bad one.
	bitmaps  []*Bitmap
	left     []LeftOut
	unknown  bool // A record has an id that the model does not know.
}

func (m *merger) leave(where []any, what, why string) {
	m.left = append(m.left, LeftOut{Where: where, What: what, Why: why})
}

// madeOf returns the copy of a record.
func madeOf[T any](m *merger, old *T) *T { return m.made[old].(*T) }

// tidy removes a reference without a target.
func tidy[T any](m *merger, where []any, what string, r *Ref[T]) {
	if r.Element != nil && r.Target == nil {
		m.leave(where, what, notThere)
		*r = Ref[T]{}
	}
}

func tidyAll[T any](m *merger, where []any, what string, refs []Ref[T]) []Ref[T] {
	return slices.DeleteFunc(refs, func(r Ref[T]) bool {
		tidy(m, where, what, &r)
		return r.Target == nil
	})
}

// walk visits a record of the other file and what it owns, and corrects the copies.
func (m *merger) walk(where []any, record any) {
	if m.seen[record] {
		if list, ok := record.(*ActionList); ok { // A button and a hard key can share it.
			for _, l := range m.left {
				if l.list == list {
					m.left = append(m.left, LeftOut{Where: where, What: l.What, Action: l.Action, Why: l.Why})
				}
			}
		}
		return
	}
	m.seen[record] = true
	switch old := record.(type) {
	case *Action: // Only the action stays behind.
	case *Bitmap: // The copy of a Pronto NG image does not start from its text.
		m.unknown = m.unknown || m.to.neo() && hasUnknownID(old.Element)
	default:
		m.unknown = m.unknown || hasUnknownID(record.(interface{ base() *Record }).base().Element)
	}
	switch old := record.(type) {
	case *Device:
		where = append(slices.Clip(where), old)
		n := madeOf(m, old)
		tidy(m, where, "The name of the device", &n.Name)
		tidy(m, where, "The database and radio settings of the device", &n.Settings)
		if m.to.neo() && !m.sameType && n.Settings.Target != nil {
			m.leave(where, "The code database of the device", "it belongs to another type of remote")
			n.Settings = Ref[Settings]{}
		}
		if m.to.ipronto() && isWatchDevice(old.Element) { // The writer clears the mark of each copy.
			m.leave(where, "The mark for the programme guide", "only one device of a file can have it")
		}
		tidy(m, where, "The action list", &n.ActionList)
		tidy(m, where, "The first page", &n.FirstPage)
		n.Keys = tidyAll(m, where, "A key", n.Keys)
	case *Page:
		where = append(slices.Clip(where), old)
		n, next := madeOf(m, old), old.Next
		tidy(m, where, "The name of the page", &n.Name)
		tidy(m, where, "The next page", &next)
		n.Items = tidyAll(m, where, "A control", n.Items)
	case *Key:
		where = append(slices.Clip(where), old)
		n := madeOf(m, old)
		tidy(m, where, "The label", &n.Label)
		tidy(m, where, "The action list", &n.ActionList)
	case *Item:
		where = append(slices.Clip(where), old)
		n := madeOf(m, old)
		tidy(m, where, "The label", &n.Label)
		tidy(m, where, "The action list", &n.ActionList)
		n.Items = tidyAll(m, where, "A control", n.Items)
		m.itemImages(where, n)
	case *ActionList:
		m.list(where, old, madeOf(m, old))
	}
	contents(record, func(r any) { m.walk(where, r) })
}

func hasUnknownID(e *Element) bool {
	return !e.Known && e.Attr("id") != "" || slices.ContainsFunc(e.Children, hasUnknownID)
}

func (m *merger) itemImages(where []any, n *Item) {
	hadNormal := n.BitmapNormal.Target != nil
	m.image(where, "The normal image", &n.BitmapNormal)
	if hadNormal && n.BitmapNormal.Target == nil && n.BitmapPressed.Target != nil {
		m.leave(where, "The pressed image", "a button cannot have it without the normal image")
		n.BitmapPressed = Ref[Bitmap]{}
	}
	m.image(where, "The pressed image", &n.BitmapPressed)
	n.Bitmaps = slices.Clone(n.Bitmaps)
	for i := range n.Bitmaps {
		m.image(where, "An image", &n.Bitmaps[i])
	}
	n.Bitmaps = slices.DeleteFunc(n.Bitmaps, func(r Ref[Bitmap]) bool { return r.Target == nil })
}

// image replaces an image by a new record with the same bytes, which gets an id
// and a file name that are free here.
func (m *merger) image(where []any, what string, r *Ref[Bitmap]) {
	old := r.Target
	if old == nil {
		tidy(m, where, what, r)
		return
	}
	n, ok := m.images[old]
	if !ok {
		problem := old.problem
		if !old.checked {
			_, problem = old.Image()
		}
		if problem == nil {
			n = &Bitmap{
				Member: &Member{Data: old.Member.Data}, Transparency: old.Transparency,
				TransparentColorIndex: Value[int]{Value: old.TransparentColorIndex.Value}, checked: true,
			}
			if m.to.neo() {
				n.from = old.Element
			} else if n.Transparency == "" { // Only in version 001.000, and there newImage writes no element.
				n.Transparency = "NoTransparency"
			}
			m.bitmaps = append(m.bitmaps, n)
		}
		m.images[old] = n
	}
	if r.Target = n; n == nil {
		m.leave(where, what, "its file is missing or damaged")
		*r = Ref[Bitmap]{}
	}
}

// list removes each action that cannot work in this file.
func (m *merger) list(where []any, old, n *ActionList) {
	kept := n.Actions[:0] // The copy has its own slice.
	for i, r := range n.Actions {
		if why := m.lost(old.Actions[i].Target, r.Target); why != "" {
			m.left = append(m.left, LeftOut{Where: where, What: "An action", Action: old.Actions[i].Target, Why: why, list: old})
			continue
		}
		tidy(m, where, "The name of an infrared code", &r.Target.Name)
		kept = append(kept, r)
	}
	n.Actions = kept
}

// lost says why an action stays behind, or returns an empty string.
func (m *merger) lost(old, n *Action) string {
	switch {
	case old == nil:
		return notThere
	case old.Kind == ActionIRCode && old.Code.Value == "":
		return "it has no code"
	case old.Kind != ActionIRCode && old.SendsCode() && !m.sameType:
		return "its code database belongs to another type of remote"
	case hasUnknownID(old.Element):
		return "it has a link that Prontosaurus does not know"
	case old.Kind == ActionDatabaseCode && old.Settings.Target == nil && !m.to.neo(): // There, the device has it.
		return "its code database is not in that file"
	case old.Kind != ActionButtonAlias && old.Kind != ActionJump && old.Kind != ActionKeyAlias:
		return ""
	}
	bad := old.Device.Target == nil
	switch old.Kind {
	case ActionButtonAlias:
		bad = bad || old.Button.Target == nil || old.Button.Target.Kind != ItemButton
	case ActionJump:
		bad = bad || old.Page.Target == nil
	default:
		bad = bad || old.Key() == nil
	}
	// An action can also have a reference that its kind does not need.
	if bad || dangles(old.Button) || dangles(old.Page) {
		return "its target is not in that file"
	}
	if outside(n.Device) || outside(n.Button) || outside(n.Page) {
		return "its target is not in the devices that you merge"
	}
	return ""
}

func dangles[T any](r Ref[T]) bool { return r.Element != nil && r.Target == nil }

// outside reports whether the target is not a copy. A copy has no Element.
func outside[T any, P recorder[T]](r Ref[T]) bool {
	return r.Target != nil && P(r.Target).base().Element != nil
}

// SendsCode reports whether the action sends an infrared code of any kind.
func (a *Action) SendsCode() bool {
	if a.Kind == ActionIRCode || a.Kind == ActionDatabaseCode || a.Kind == ActionDeviceCode {
		return true
	}
	e := cmp.Or(a.Element, a.from) // A code of a kind that the model does not know.
	return a.Kind == "" && e != nil && e.Child("IRCODE") != nil
}

// dropSettings takes out the settings that only a lost action had.
func (m *merger) dropSettings() {
	used := map[*Settings]bool{}
	for _, made := range m.made {
		switch r := made.(type) {
		case *Device:
			used[r.Settings.Target] = true
		case *ActionList:
			for _, a := range r.Actions {
				used[a.Target.Settings.Target] = true
			}
		}
	}
	m.added.Settings = slices.DeleteFunc(m.added.Settings, func(s *Settings) bool { return !used[s] })
}
