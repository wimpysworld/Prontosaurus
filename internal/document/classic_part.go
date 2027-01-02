package document

import (
	"errors"
	"fmt"
	"image"
	"math"
	"slices"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/panel"
)

// A device and a macro group are the same record in different lists. A slot
// inside a list of devices names the field of the header that starts it.

func nextDevice(d *ccf.Device) **ccf.Device { return &d.Next }

func nextPanel(p *ccf.Panel) **ccf.Panel { return &p.Next }

// linkTo returns the pointer that leads to a record, or to the end of the list.
func linkTo[T any](first **T, next func(*T) **T, to *T) **T {
	for *first != nil && *first != to {
		first = next(*first)
	}
	return first
}

func takeOut[T any](link **T, next func(*T) **T) changes {
	x := *link
	undo := changes{keep(link), keep(next(x))}
	*link, *next(x) = *next(x), nil
	return undo
}

func putIn[T any](link **T, next func(*T) **T, x *T) changes {
	undo := changes{keep(link), keep(next(x))}
	*next(x), *link = *link, x
	return undo
}

// relink moves a record between two places, which can be in different lists.
func relink[T any](from, to **T, next func(*T) **T) changes {
	x := *from
	if to == from || to == next(x) {
		return nil
	}
	return append(takeOut(from, next), putIn(to, next, x)...)
}

// listOf returns the start of the list with a device, or nil.
func (f *classic) listOf(d *ccf.Device) **ccf.Device {
	h := &f.file.Header
	for _, first := range []**ccf.Device{&h.FirstHome, &h.FirstDevice, &h.FirstMacro} {
		if d != nil && *linkTo(first, nextDevice, d) == d {
			return first
		}
	}
	return nil
}

func (f *classic) deviceLink(to Slot) **ccf.Device {
	if first, ok := to.At.Device.record.(**ccf.Device); ok {
		return linkTo(first, nextDevice, nil)
	}
	d := to.At.Device.record.(*ccf.Device)
	return linkTo(f.listOf(d), nextDevice, d)
}

func panelLink(to Slot) **ccf.Panel {
	before, _ := to.At.Panel.record.(*ccf.Panel) // Nil for a slot inside the device.
	return linkTo(&to.At.Device.record.(*ccf.Device).FirstPanel, nextPanel, before)
}

func (f *classic) rights(p Part) Rights {
	if !p.Control.IsZero() {
		return Rights{Rename: true, Place: true, Copy: true, Move: true, Delete: true, Order: true}
	}
	if isTimer(p.Device) {
		return Rights{Delete: true}
	}
	d, ok := p.Device.record.(*ccf.Device)
	if !ok {
		return Rights{} // Tonto drops a second panel of the macro editor.
	}
	// The remote needs its home device, with a panel.
	home := f.listOf(d) == &f.file.Header.FirstHome
	if p.Panel.IsZero() {
		free := !home && !f.uses.shared
		return Rights{Rename: true, Copy: !home, Move: free, Delete: free}
	}
	free := (!home || d.FirstPanel.Next != nil) && !f.uses.shared
	return Rights{Rename: true, Copy: true, Move: free, Hide: true, Delete: free}
}

func (f *classic) adds(p Part) (kinds []PartKind, names []string) {
	kinds, names = []PartKind{PartDevice, PartMacroGroup}, []string{"Device", "Macro group"}
	if !p.Device.IsZero() {
		kinds, names = append(kinds, PartPanel), append(names, "Panel")
	}
	if !p.Panel.IsZero() {
		kinds, names = append(kinds, PartFrame, PartButton), append(names, "Frame", "Button")
	}
	return kinds, names
}

func (f *classic) slots(p Part) (slots []Slot, names []string) {
	add := func(at Part, inside bool, format string, args ...any) {
		slots, names = append(slots, Slot{at, inside}), append(names, fmt.Sprintf(format, args...))
	}
	text := func(id ID) string { return label(f.title(id)) }
	switch {
	case !p.Control.IsZero():
		f.controlSlots(p, add, text)
	case !p.Panel.IsZero():
		rows := f.rows()
		for i, r := range rows {
			if r.Device.IsZero() {
				continue
			}
			if !r.Panel.IsZero() && r.Panel != p.Panel {
				add(Part{Device: r.Device, Panel: r.Panel}, false, "Before %s, %s", r.Text, text(r.Device))
			}
			if i+1 == len(rows) || rows[i+1].Panel.IsZero() {
				add(Part{Device: r.Device}, true, "End of %s", text(r.Device))
			}
		}
	default:
		h := &f.file.Header
		for i, first := range []**ccf.Device{&h.FirstDevice, &h.FirstMacro} {
			for d := *first; d != nil; d = d.Next {
				if idOf(d) != p.Device {
					add(Part{Device: idOf(d)}, false, "Before %s", text(idOf(d)))
				}
			}
			add(Part{Device: idOf(first)}, true, "End of the %s", []string{"devices", "macro groups"}[i])
		}
	}
	return slots, names
}

// controlSlots offers the frames of the shown panel only. No action can name a
// control of the macro editor, so nothing from another panel goes there.
func (f *classic) controlSlots(p Part, add func(at Part, inside bool, format string, args ...any), text func(ID) string) {
	for _, r := range f.rows() {
		at := Part{Device: r.Device, Panel: r.Panel}
		switch {
		case r.Panel.IsZero():
		case !r.Device.IsZero():
			add(at, true, "Panel %s, %s", r.Text, text(r.Device))
		case r.Panel == p.Panel:
			add(at, true, "Panel %s", r.Text)
		}
	}
	seen := map[*ccf.Frame]bool{}
	framesIn(p.Control.record.(*ccf.Child), seen)
	for _, c := range f.place(p.Panel) {
		if frame := c.Child.Frame; frame != nil && !seen[frame] {
			seen[frame] = true
			add(Part{p.Device, p.Panel, idOf(c.Child)}, true, "Frame %s", text(idOf(c.Child)))
		}
	}
}

// framesIn finds the frame of a control and each frame inside it.
func framesIn(c *ccf.Child, found map[*ccf.Frame]bool) {
	if c.Frame == nil || found[c.Frame] {
		return
	}
	found[c.Frame] = true
	for i := range c.Frame.Children {
		framesIn(&c.Frame.Children[i], found)
	}
}

// container returns the controls around a control, and its index there.
func container(children *[]ccf.Child, control *ccf.Child, seen map[*ccf.Frame]bool) (*[]ccf.Child, int) {
	for i := range *children {
		c := &(*children)[i]
		if c == control {
			return children, i
		}
		if c.Frame != nil && !seen[c.Frame] {
			seen[c.Frame] = true
			if in, at := container(&c.Frame.Children, control, seen); in != nil {
				return in, at
			}
		}
	}
	return nil, 0
}

// A room is the space for the controls of a frame or of the whole panel.
type room struct {
	children *[]ccf.Child
	bounds   image.Rectangle // On the panel.
}

func roomOf(p *ccf.Panel, children *[]ccf.Child) room {
	for _, c := range panel.Place(p) {
		if frame := c.Child.Frame; frame != nil && &frame.Children == children {
			return room{children, c.Bounds}
		}
	}
	return room{children, panel.Bounds}
}

// roomIn returns the space inside a frame or a panel.
func roomIn(at Part) room {
	p := at.Panel.record.(*ccf.Panel)
	if c, ok := at.Control.record.(*ccf.Child); ok {
		return roomOf(p, &c.Frame.Children)
	}
	return roomOf(p, &p.Children)
}

// put adds a control at an index, with its corner at a point of the room. It
// makes a new slice, because undo brings back the old one.
func (r room) put(i int, c ccf.Child, at, size image.Point) (ID, changes) {
	at = fit(at, size, r.bounds.Size())
	c.X, c.Y = int16(at.X), int16(at.Y) //nolint:gosec // fit limits them.
	undo := changes{keep(r.children)}
	*r.children = slices.Insert(slices.Clone(*r.children), i, c)
	return idOf(&(*r.children)[i]), undo
}

// fit keeps a control inside its container when it is small enough.
func fit(at, size, room image.Point) image.Point {
	inside := func(at, size, room int) int { return min(max(at, 0), max(room-size, 0), math.MaxInt16) }
	return image.Pt(inside(at.X, size.X, room.X), inside(at.Y, size.Y, room.Y))
}

// boundsOn returns the place of a control on the screen.
func boundsOn(p *ccf.Panel, control *ccf.Child) image.Rectangle {
	for _, c := range panel.Place(p) {
		if c.Child == control {
			return c.Bounds
		}
	}
	return image.Rectangle{}
}

func newName(text string) *ccf.String { return &ccf.String{Raw: []byte(text)} }

// newColors returns the stored form of two levels in panel.Greys.
func (f *classic) newColors(ink, background int) ccf.Color {
	if !f.file.HasColor() {
		return ccf.Color{Raw: uint32(ink | background*0x54)} //nolint:gosec // The levels go from 0 to 3.
	}
	index := func(level int) int { return panel.Palette(true).Index(panel.Greys[level]) }
	return ccf.Color{Raw: uint32(index(ink)<<24 | index(background)*0x010101), Indexed: true} //nolint:gosec // A palette has at most 256 colours.
}

func (f *classic) addPart(kind PartKind, in Part) (Part, changes, error) {
	const font = 2 // 10 pt.
	h := &f.file.Header
	switch kind {
	case PartDevice, PartMacroGroup:
		first, name := &h.FirstDevice, "New device"
		if kind == PartMacroGroup {
			first, name = &h.FirstMacro, "New macro group"
		}
		d := &ccf.Device{Name: newName(name)}
		return Part{Device: idOf(d)}, putIn(linkTo(first, nextDevice, nil), nextDevice, d), nil
	case PartPanel:
		p := &ccf.Panel{Name: newName("New panel")}
		to := panelLink(Slot{Part{Device: in.Device}, true})
		return Part{Device: in.Device, Panel: idOf(p)}, putIn(to, nextPanel, p), nil
	}

	if !f.button(in.Control).IsZero() {
		in.Control = ID{} // A button goes beside the selected one, on the panel.
	}
	r := roomIn(in)
	limit := func(width, height int) (size image.Point, w, h uint16) {
		size = image.Pt(max(1, min(width, r.bounds.Dx())), max(1, min(height, r.bounds.Dy())))
		return size, uint16(size.X), uint16(size.Y) //nolint:gosec // The numbers above limit them.
	}
	const black, darkGrey, lightGrey, white = 0, 1, 2, 3
	var c ccf.Child
	var size image.Point
	pressed := f.newColors(black, lightGrey)
	if kind == PartFrame {
		frame := &ccf.Frame{Name: newName("New frame"), Font: font, Colors: pressed}
		size, frame.Width, frame.Height = limit(120, 80)
		c = ccf.Child{Type: ccf.ChildFrame, Frame: frame}
	} else {
		button := &ccf.Button{Name: newName("New button"), Font: font}
		size, button.Width, button.Height = limit(80, 30)
		normal := f.newColors(white, darkGrey)
		button.States[ccf.InactiveUnselected].Colors, button.States[ccf.ActiveUnselected].Colors = normal, normal
		button.States[ccf.InactiveSelected].Colors, button.States[ccf.ActiveSelected].Colors = pressed, pressed
		c = ccf.Child{Type: ccf.ChildButton, Button: button}
	}
	control, undo := r.put(len(*r.children), c, r.bounds.Size().Sub(size).Div(2), size)
	undo, _, err := f.settle(undo) // It refuses a frame that is too deep.
	return Part{in.Device, in.Panel, control}, undo, err
}

func (f *classic) copyPart(p Part, to Slot) (Part, changes, error) {
	c := &copier{made: map[any]any{}}
	made := to.At
	var undo changes
	switch {
	case !p.Control.IsZero():
		if to != (Slot{}) && !to.Inside {
			return Part{}, nil, errors.ErrUnsupported
		}
		one := []ID{p.Control}
		if !to.Inside {
			copied, undo, err := f.copyControls(p, one, beside(f, f.place(p.Panel), one, panel.Bounds))
			p.Control = copied[0]
			return p, undo, err
		}
		r, screen := roomIn(to.At), boundsOn(p.Panel.record.(*ccf.Panel), p.Control.record.(*ccf.Child))
		at := fit(screen.Min.Sub(r.bounds.Min), screen.Size(), r.bounds.Size())
		copied, left, undo, err := f.paste(f.clip(one), to.At, []image.Point{at})
		if err == nil && left > 0 {
			err = errors.New("one of its actions has no target")
		}
		made.Control = copied[0]
		return made, undo, err
	case !p.Panel.IsZero():
		old := p.Panel.record.(*ccf.Panel)
		link := &old.Next
		if to != (Slot{}) {
			link = panelLink(to)
		} else {
			made = p
		}
		x := c.panel(old)
		made.Panel, undo = idOf(x), putIn(link, nextPanel, x)
	default:
		old := p.Device.record.(*ccf.Device)
		link := &old.Next
		if to != (Slot{}) {
			link = f.deviceLink(to)
		}
		x := c.device(old)
		made.Device, undo = idOf(x), putIn(link, nextDevice, x)
	}
	c.link()
	undo, _, err := f.settle(undo)
	return made, undo, err
}

func (f *classic) movePart(p Part, to Slot) (Part, changes, error) {
	made := to.At
	var undo changes
	switch {
	case !p.Control.IsZero():
		if !to.Inside {
			return Part{}, nil, errors.ErrUnsupported
		}
		on, child := p.Panel.record.(*ccf.Panel), p.Control.record.(*ccf.Child)
		if target, ok := to.At.Control.record.(*ccf.Child); ok {
			own := map[*ccf.Frame]bool{}
			if framesIn(child, own); own[target.Frame] {
				return Part{}, nil, errors.New("a frame cannot go inside itself")
			}
		}
		from, i := container(&on.Children, child, map[*ccf.Frame]bool{})
		r, screen := roomIn(to.At), boundsOn(on, child)
		if r.children == from && i == len(*from)-1 {
			return p, nil, nil
		}
		undo = changes{keep(from)}
		moved := *child
		*from = slices.Delete(slices.Clone(*from), i, i+1)
		var put changes
		made.Control, put = r.put(len(*r.children), moved, screen.Min.Sub(r.bounds.Min), screen.Size())
		undo = append(undo, put...)
	case !p.Panel.IsZero():
		from := panelLink(Slot{At: p})
		undo, made.Panel = relink(from, panelLink(to), nextPanel), p.Panel
	default:
		undo, made.Device = relink(f.deviceLink(Slot{At: p}), f.deviceLink(to), nextDevice), p.Device
	}
	if len(undo) == 0 {
		return p, nil, nil
	}
	undo, _, err := f.settle(undo)
	return made, undo, err
}

func (f *classic) deletePart(p Part) (undo changes, uses []string) {
	switch {
	case !p.Control.IsZero():
		return f.remove(p, []ID{p.Control})
	case !p.Panel.IsZero():
		undo = takeOut(panelLink(Slot{At: p}), nextPanel)
	case isTimer(p.Device):
		undo = f.takeTimer(p.Device.record.(*ccf.Timer))
	default:
		undo = takeOut(f.deviceLink(Slot{At: p}), nextDevice)
	}
	undo, uses, _ = f.settle(undo) // Fewer frames cannot nest deeper.
	return undo, uses
}

// held is a container with the indexes of some of its controls.
type held struct {
	children *[]ccf.Child
	at       []int
}

// holding finds the containers of controls. An edit of a container gives its
// controls other IDs, so this looks at all of them first.
func holding(p Part, controls []ID) []held {
	var all []held
	for _, control := range controls {
		children, i := container(&p.Panel.record.(*ccf.Panel).Children, control.record.(*ccf.Child), map[*ccf.Frame]bool{})
		n := slices.IndexFunc(all, func(h held) bool { return h.children == children })
		if n < 0 {
			n, all = len(all), append(all, held{children: children})
		}
		all[n].at = append(all[n].at, i)
	}
	return all
}

func (f *classic) remove(p Part, controls []ID) (undo changes, uses []string) {
	for _, h := range holding(p, controls) {
		undo = append(undo, keep(h.children))
		var rest []ccf.Child
		for i, c := range *h.children {
			if !slices.Contains(h.at, i) {
				rest = append(rest, c)
			}
		}
		*h.children = rest
	}
	undo, uses, _ = f.settle(undo) // Fewer frames cannot nest deeper.
	return undo, uses
}

func (f *classic) copyControls(p Part, controls []ID, by image.Point) ([]ID, changes, error) {
	c := &copier{made: map[any]any{}}
	made := map[ID]ID{}
	var undo changes
	for _, h := range holding(p, controls) {
		undo = append(undo, keep(h.children))
		old := *h.children
		children := make([]ccf.Child, 0, len(old)+len(h.at)) // The IDs need slices that do not grow.
		for i := range old {
			children = append(children, old[i])
			if slices.Contains(h.at, i) {
				x := c.children(old[i : i+1])[0]
				x.X, x.Y = x.X+int16(by.X), x.Y+int16(by.Y) //nolint:gosec // limitShift limits it.
				children = append(children, x)
				made[idOf(&old[i])] = idOf(&children[len(children)-1])
			}
		}
		*h.children = children
	}
	c.link()
	undo, _, err := f.settle(undo)
	return mapped(controls, made), undo, err
}

func mapped(controls []ID, made map[ID]ID) []ID {
	out := slices.Clone(controls)
	for n, control := range controls {
		if to, ok := made[control]; ok {
			out[n] = to
		}
	}
	return out
}

func (f *classic) order(p Part, controls []ID, o Order) ([]ID, changes, error) {
	made := map[ID]ID{}
	var undo changes
	for _, h := range holding(p, controls) {
		old := *h.children
		at := o.apply(len(old), func(i int) bool { return slices.Contains(h.at, i) })
		if slices.IsSorted(at) {
			continue
		}
		undo = append(undo, keep(h.children))
		children := make([]ccf.Child, len(old))
		for i, from := range at {
			children[i] = old[from]
			made[idOf(&old[from])] = idOf(&children[i])
		}
		*h.children = children
	}
	return mapped(controls, made), undo, nil
}

func (f *classic) clip(controls []ID) any {
	c := &copier{made: map[any]any{}}
	var children []ccf.Child
	for _, control := range controls {
		children = append(children, *control.record.(*ccf.Child))
	}
	children = c.children(children)
	c.link()
	return children
}

func (f *classic) paste(content any, to Part, at []image.Point) ([]ID, int, changes, error) {
	c := &copier{made: map[any]any{}}
	added := c.children(content.([]ccf.Child))
	left := 0
	for _, l := range c.lists {
		n := len(l.Actions)
		l.Actions = slices.DeleteFunc(l.Actions, func(a ccf.Action) bool { return f.lost(&a, c, to.Device) })
		for i := range l.Actions {
			// The encoder would write a device that is gone again.
			if a := &l.Actions[i]; a.IsSpecialJump() && !f.has(a.Device) {
				a.Device, a.P1 = nil, 0
			}
		}
		if left += n - len(l.Actions); n > 0 && len(l.Actions) == 0 { // As setActions stores it.
			for _, x := range c.made {
				if b, ok := x.(*ccf.Button); ok && b.Actions == l {
					b.Actions = nil
				}
			}
		}
	}
	c.link()

	children := roomIn(to).children
	undo := changes{keep(children)}
	first := len(*children)
	*children = slices.Concat(*children, added)
	controls := make([]ID, len(added))
	for n := range added {
		x := &(*children)[first+n]
		x.X, x.Y = int16(at[n].X), int16(at[n].Y) //nolint:gosec // The caller limits them.
		controls[n] = idOf(x)
	}
	undo, _, err := f.settle(undo)
	return controls, left, undo, err
}

// has reports whether a device, a panel or a button is in the file.
func (f *classic) has(record any) bool {
	_, ok := f.uses.home[record]
	return ok
}

// lost reports whether the target of a copied action is not in the file and not
// in the copy. No action can name a control of the macro editor, which has no
// device.
func (f *classic) lost(a *ccf.Action, c *copier, device ID) bool {
	switch {
	case a.IsSpecialJump():
		return false
	case a.Type == ccf.ActionButtonAlias:
		if _, ok := c.made[a.Button]; ok { // settle gives it the new device.
			return device.IsZero()
		}
		return !f.has(a.Button) || !f.has(a.Device)
	case a.Type == ccf.ActionJump, a.Type == ccf.ActionMarantzJump:
		return !f.has(a.Panel) || !f.has(a.Device)
	case a.Type == ccf.ActionKeyAlias, a.Type == ccf.ActionDeviceAlias:
		return !f.has(a.Device)
	case a.Type == ccf.ActionTimer:
		return !f.has(a.Timer)
	}
	return false
}

func (f *classic) setHidden(p Part, hidden bool) changes {
	shown := p.Panel.record.(*ccf.Panel)
	if shown.Hidden == hidden {
		return nil
	}
	undo := changes{keep(&shown.Hidden)}
	shown.Hidden = hidden
	return undo
}

// TimerGoes ends the line of a timer that goes because of a deletion.
const TimerGoes = ", because nothing else uses it"

// settle makes each action agree with a change of the structure. It compares the
// file with f.uses, which has the state before the change. It adds what undoes
// its own work, and returns a line for each action and timer that it removed.
func (f *classic) settle(undo changes) (changes, []string, error) {
	now, err := survey(f.file)
	if err != nil {
		return undo, nil, err
	}
	var lines []string
	unused := f.unusedTimers(now)
	for _, t := range unused {
		undo = append(undo, f.takeTimer(t)...)
		lines = append(lines, "Timer "+hours(t)+TimerGoes)
	}
	for _, o := range now.lists {
		if slices.Contains(unused, o.timer) {
			continue
		}
		follow := func(a ccf.Action) (ccf.Action, bool) {
			to, ok := f.follow(a, now)
			if !ok {
				lines = append(lines, f.ownerText(o)+": "+f.actionText(&a).String())
			}
			return to, ok
		}
		if o.timer != nil { // It always has two actions, so an empty one stays.
			for _, a := range []*ccf.Action{&o.timer.StartAction, &o.timer.EndAction} {
				to, ok := follow(*a)
				if !ok {
					to = ccf.Action{}
				}
				if to != *a {
					undo = append(undo, keep(a))
					*a = to
				}
			}
			continue
		}
		var actions []ccf.Action
		for _, a := range o.list.Actions {
			if to, ok := follow(a); ok {
				actions = append(actions, to)
			}
		}
		if !slices.Equal(actions, o.list.Actions) {
			undo = append(undo, keep(o.list))
			o.list.Actions = actions
			if len(actions) == 0 { // As setActions stores it.
				undo = append(undo, keep(o.field))
				*o.field = nil
			}
		}
	}
	return undo, lines, nil
}

// follow returns an action with the device that now contains its target, and
// false when the target is gone. An action that named another device before is
// not corrected, because the person did not change it.
func (f *classic) follow(a ccf.Action, now uses) (ccf.Action, bool) {
	gone := func(record any) bool {
		_, before := f.uses.home[record]
		_, after := now.home[record]
		return before && !after
	}
	var target any
	switch {
	case a.IsSpecialJump():
		// It can name a device that it does not need. The encoder would write
		// that device again.
		if gone(a.Device) {
			a.Device, a.P1 = nil, 0
		}
		return a, true
	case a.Type == ccf.ActionButtonAlias:
		target = a.Button
	case a.Type == ccf.ActionJump, a.Type == ccf.ActionMarantzJump:
		target = a.Panel
	case a.Type == ccf.ActionKeyAlias, a.Type == ccf.ActionDeviceAlias:
		target = a.Device
	case a.Type == ccf.ActionTimer:
		target = a.Timer
	default:
		return a, true
	}
	before, known := f.uses.home[target]
	if home := now.home[target]; home != nil && (!known || a.Device == before) {
		a.Device = home
	}
	return a, !gone(target) && !gone(a.Device)
}

// ownerText names the place of an action list.
func (f *classic) ownerText(o ownedList) string {
	if o.timer != nil {
		return "Timer " + hours(o.timer)
	}
	text := "Macro editor"
	if o.device != nil {
		text = spell(textOf(o.device.Name))
	}
	switch {
	case o.button != nil:
		return text + " › " + spell(textOf(o.panel.Name)) + " › " + spell(textOf(o.button.Name))
	case o.key != "":
		return text + " › " + Capital(o.key) + " key"
	}
	return text
}

// copier copies a part with its own records for everything that an edit can
// change. Edits replace strings, images and IR codes, so a copy shares those. A
// copy has no Span, because the encoder keeps the place of a record with one.
type copier struct {
	made  map[any]any // The copy of each record.
	lists []*ccf.ActionList
}

// once returns the copy of a record. The first call makes it, and finish gives
// it its own content.
func once[T any](c *copier, old *T, finish func(x *T)) *T {
	if old == nil {
		return nil
	}
	if made, ok := c.made[old]; ok {
		return made.(*T)
	}
	x := *old
	c.made[old] = &x
	finish(&x)
	return &x
}

func (c *copier) device(old *ccf.Device) *ccf.Device {
	return once(c, old, func(d *ccf.Device) {
		d.Span, d.Next, d.FirstPanel = ccf.Span{}, nil, nil
		d.Actions = c.list(d.Actions)
		for i := range d.Keys {
			d.Keys[i] = c.list(d.Keys[i])
		}
		link := &d.FirstPanel
		for p := old.FirstPanel; p != nil; p = p.Next {
			*link = c.panel(p)
			link = &(*link).Next
		}
	})
}

func (c *copier) panel(old *ccf.Panel) *ccf.Panel {
	return once(c, old, func(p *ccf.Panel) {
		p.Span, p.Next, p.Children = ccf.Span{}, nil, c.children(p.Children)
	})
}

func (c *copier) children(old []ccf.Child) []ccf.Child {
	children := slices.Clone(old)
	for i := range children {
		child := &children[i]
		child.Span = ccf.Span{}
		child.Frame = once(c, child.Frame, func(f *ccf.Frame) {
			f.Span, f.Children = ccf.Span{}, c.children(f.Children)
		})
		child.Button = once(c, child.Button, func(b *ccf.Button) {
			b.Span, b.Actions = ccf.Span{}, c.list(b.Actions)
		})
	}
	return children
}

func (c *copier) list(old *ccf.ActionList) *ccf.ActionList {
	return once(c, old, func(l *ccf.ActionList) {
		l.Span, l.Actions = ccf.Span{}, slices.Clone(l.Actions)
		c.lists = append(c.lists, l)
	})
}

// link points each copied action to the copy of its target, when there is one.
func (c *copier) link() {
	for _, l := range c.lists {
		for i := range l.Actions {
			a := &l.Actions[i]
			a.Span = ccf.Span{}
			if x, ok := c.made[a.Device]; ok {
				a.Device = x.(*ccf.Device)
			}
			if x, ok := c.made[a.Panel]; ok {
				a.Panel = x.(*ccf.Panel)
			}
			if x, ok := c.made[a.Button]; ok {
				a.Button = x.(*ccf.Button)
			}
		}
	}
}
