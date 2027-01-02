package document

import (
	"errors"
	"fmt"
	"image"
	"slices"

	"github.com/wimpysworld/Prontosaurus/internal/xcf"
)

// The document calls full after each edit of the structure.

func (f *professional) nameIn(record ID) *xcf.Value[string] {
	switch r := record.record.(type) {
	case *xcf.Activity:
		return &r.Name
	case *xcf.Page:
		return &r.Name
	}
	return &lookIn(record).Label.Text
}

// rename also puts the new label in the place of a symbol.
func (f *professional) rename(record ID, name string) (changes, error) {
	undo := replace(&f.nameIn(record).Value, name)
	if l := lookIn(record); l != nil && l.Label.UsesSymbol.Value && name != "" {
		undo = append(undo, replace(&l.Label.UsesSymbol.Value, false)...)
	}
	return f.checked(undo)
}

// renameKey changes the label of the firm key with the same number.
func (f *professional) renameKey(device ID, list int, name string) (changes, error) {
	k := firmKey(device.record.(*xcf.Activity), hardKeysOf(device)[list-1].KeyID.Value)
	return f.rename(idOf(k), name)
}

func (f *professional) rights(p Part) Rights {
	a, _ := p.Device.record.(*xcf.Activity)
	record := p.Record().record
	if a == nil {
		return Rights{}
	}
	may := Rights{Rename: true, Copy: f.file.CannotCopy(record) == "", Delete: f.file.CannotDelete(record) == ""}
	free := f.file.CannotArrange(a) == ""
	switch r := record.(type) {
	case *xcf.Item:
		may.Rename = r.Kind == xcf.ItemButton || r.Kind == xcf.ItemPanel
		if !free {
			return Rights{Rename: may.Rename}
		}
		// Without an item, a group has no place.
		may.Place, may.Order = r.Kind != xcf.ItemGroup || len(r.Items) > 0, true
		list := p.Panel.record.(*xcf.Page).Holder(r)
		may.Move = list != nil && len(*list) > 1
	case *xcf.Key:
		return Rights{Rename: true, Place: free}
	case *xcf.Page:
		may.Hide, may.Move = f.file.CannotAddPage(a) == "", len(a.Pages) > 1
	case *xcf.Activity:
		may.Move = may.Delete && len(f.freeActivities()) > 1
	}
	return may
}

// freeActivities returns the activities without a fixed place.
func (f *professional) freeActivities() []*xcf.Activity {
	return slices.DeleteFunc(slices.Clone(f.file.Activities), func(a *xcf.Activity) bool { return f.file.CannotDelete(a) != "" })
}

func (f *professional) adds(p Part) (kinds []PartKind, names []string) {
	kinds, names = []PartKind{PartDevice}, []string{"Activity"}
	a, ok := p.Device.record.(*xcf.Activity)
	if !ok {
		return kinds, names
	}
	if f.file.CannotAddPage(a) == "" {
		kinds, names = append(kinds, PartPanel), append(names, "Page")
	}
	if !p.Panel.IsZero() && f.file.CannotArrange(a) == "" {
		kinds, names = append(kinds, PartFrame, PartButton), append(names, "Panel", "Button")
	}
	return kinds, names
}

// slots offers places in the present list only. A slot without a part is the last
// one there.
func (f *professional) slots(p Part) (slots []Slot, names []string) {
	add := func(at Part, format string, args ...any) {
		slots, names = append(slots, Slot{At: at}), append(names, fmt.Sprintf(format, args...))
	}
	end := func(name string) {
		slots, names = append(slots, Slot{Inside: true}), append(names, name)
	}
	switch r := p.Record().record.(type) {
	case *xcf.Item:
		list := p.Panel.record.(*xcf.Page).Holder(r)
		if list == nil {
			break
		}
		for _, i := range *list {
			if i != r && i.Kind != "" {
				at, _ := f.bounds(idOf(i))
				add(Part{p.Device, p.Panel, idOf(i)}, "Behind %s at %d, %d", label(f.title(idOf(i))), at.X, at.Y)
			}
		}
		end("In front of all")
	case *xcf.Page:
		a := p.Device.record.(*xcf.Activity)
		for _, x := range a.Pages {
			if x != r {
				add(Part{Device: p.Device, Panel: idOf(x)}, "Before %s", label(x.Name.Value))
			}
		}
		end("End of " + label(a.Name.Value))
	case *xcf.Activity:
		for _, x := range f.freeActivities() {
			if x != r {
				add(Part{Device: idOf(x)}, "Before %s", label(x.Name.Value))
			}
		}
		end("End of the list")
	}
	return slots, names
}

func (f *professional) addPart(kind PartKind, in Part) (added Part, undo changes, err error) {
	added = in
	switch kind {
	case PartDevice:
		var a *xcf.Activity
		a, undo = f.file.AddActivity("New activity")
		added = Part{Device: idOf(a)}
	case PartPanel:
		var p *xcf.Page
		p, undo = f.file.AddPage(in.Device.record.(*xcf.Activity), "New page")
		added.Panel, added.Control = idOf(p), ID{}
	case PartFrame, PartButton:
		item, name := xcf.ItemButton, "New button"
		if kind == PartFrame {
			item, name = xcf.ItemPanel, "New panel"
		}
		var i *xcf.Item
		i, undo = f.file.AddItem(in.Panel.record.(*xcf.Page), item, name)
		added.Control = idOf(i)
	default:
		return Part{}, nil, errors.ErrUnsupported
	}
	return added, undo, nil
}

func (f *professional) copyPart(p Part, to Slot) (Part, changes, error) {
	if to != (Slot{}) {
		return Part{}, nil, errors.ErrUnsupported
	}
	record := p.Record().record
	if why := f.file.CannotCopy(record); why != "" {
		return Part{}, nil, errors.New(why)
	}
	var undo changes
	switch r := record.(type) {
	case *xcf.Item:
		area := f.area(p.Device.record.(*xcf.Activity))
		copied, undo, err := f.copyControls(p, []ID{p.Control}, beside(f, f.place(p.Panel), []ID{p.Control}, area))
		p.Control = copied[0]
		return p, undo, err
	case *xcf.Page:
		var x *xcf.Page
		x, undo = f.file.CopyPage(p.Device.record.(*xcf.Activity), r)
		p.Panel = idOf(x)
	case *xcf.Activity:
		var a *xcf.Activity
		a, undo = f.file.CopyActivity(r)
		p.Device = idOf(a)
	}
	return p, undo, nil
}

func (f *professional) movePart(p Part, to Slot) (Part, changes, error) {
	var undo changes
	switch r := p.Record().record.(type) {
	case *xcf.Item:
		on := p.Panel.record.(*xcf.Page)
		list := on.Holder(r)
		before, _ := to.At.Control.record.(*xcf.Item)
		if list == nil || before != nil && !slices.Contains(*list, before) {
			return Part{}, nil, errors.New("an item cannot go into a group or out of it")
		}
		undo = f.file.MoveItem(on, r, indexBefore(*list, r, before))
	case *xcf.Page:
		a := p.Device.record.(*xcf.Activity)
		before, _ := to.At.Panel.record.(*xcf.Page)
		undo = f.file.MovePage(a, r, indexBefore(a.Pages, r, before))
	case *xcf.Activity:
		before, _ := to.At.Device.record.(*xcf.Activity)
		undo = f.file.MoveActivity(r, indexBefore(f.file.Activities, r, before))
	}
	return p, undo, nil
}

func (f *professional) setHidden(p Part, hidden bool) changes {
	page, ok := p.Record().record.(*xcf.Page)
	if !ok {
		return nil
	}
	undo, _ := f.checked(replace(&page.Hidden, hidden))
	return undo
}

func (f *professional) deletePart(p Part) (undo changes, uses []string) {
	record := p.Record().record
	if _, ok := record.(*xcf.Item); ok {
		return f.remove(p, []ID{p.Control})
	}
	for _, u := range f.file.Uses(record) {
		uses = append(uses, f.ownerText(u.Object)+": "+u.Message)
	}
	switch r := record.(type) {
	case *xcf.Page:
		undo = f.file.DeletePage(p.Device.record.(*xcf.Activity), r)
	case *xcf.Activity:
		undo = f.file.DeleteActivity(r)
	}
	return undo, uses
}

// ownerText names the place of an action list, as the tree does.
func (f *professional) ownerText(owner any) string {
	for _, a := range f.file.Activities {
		text := label(a.Name.Value)
		if owner == any(a) {
			return text
		}
		if i := f.keyList(idOf(a), owner); i > 0 {
			return text + " › " + f.hardKeys(idOf(a))[i-1].Text()
		}
		for _, p := range a.Pages {
			for _, c := range f.place(idOf(p)) {
				if r := recordOf(c); r.record == owner {
					return text + " › " + label(p.Name.Value) + " › " + label(f.title(r))
				}
			}
		}
	}
	return "Another action list"
}

func partsOf(controls []ID) []*xcf.Item {
	items := make([]*xcf.Item, len(controls))
	for n, c := range controls {
		items[n] = c.record.(*xcf.Item)
	}
	return items
}

func idsOfParts(items []*xcf.Item) []ID {
	ids := make([]ID, len(items))
	for n, i := range items {
		ids[n] = idOf(i)
	}
	return ids
}

// remove finds no uses, because no action names an item.
func (f *professional) remove(p Part, controls []ID) (undo changes, uses []string) {
	for _, i := range partsOf(controls) {
		undo = append(undo, f.file.DeleteItem(p.Panel.record.(*xcf.Page), i)...)
	}
	return undo, nil
}

func (f *professional) copyControls(p Part, controls []ID, by image.Point) ([]ID, changes, error) {
	copies, undo := f.file.CopyItem(p.Panel.record.(*xcf.Page), partsOf(controls)...)
	ids := idsOfParts(copies)
	for _, control := range ids {
		at, size := f.bounds(control)
		f.put(control, at.Add(by), size)
	}
	return ids, undo, nil
}

// order moves the controls of each list on their own, because none can leave its
// group.
func (f *professional) order(p Part, controls []ID, o Order) ([]ID, changes, error) {
	page := p.Panel.record.(*xcf.Page)
	var undo changes
	done := map[*[]*xcf.Item]bool{}
	for _, i := range partsOf(controls) {
		list := page.Holder(i)
		if list == nil || done[list] {
			continue
		}
		done[list] = true
		items := slices.DeleteFunc(slices.Clone(*list), func(i *xcf.Item) bool { return i.Kind == "" })
		at := o.apply(len(items), func(n int) bool { return slices.Contains(controls, idOf(items[n])) })
		if slices.IsSorted(at) {
			continue
		}
		ordered := make([]*xcf.Item, len(items))
		for n, from := range at {
			ordered[n] = items[from]
		}
		undo = append(undo, f.file.OrderItems(page, ordered)...)
	}
	return controls, undo, nil
}

func (f *professional) clip(controls []ID) any { return f.file.CloneItems(partsOf(controls)) }

func (f *professional) paste(content any, to Part, at []image.Point) ([]ID, int, changes, error) {
	a, items := to.Device.record.(*xcf.Activity), content.([]*xcf.Item)
	for _, why := range []string{f.file.CannotArrange(a), f.file.CannotPaste(a, items)} {
		if why != "" {
			return nil, 0, nil, errors.New(why)
		}
	}
	pasted, left, undo := f.file.PasteItems(to.Panel.record.(*xcf.Page), items)
	ids := idsOfParts(pasted)
	for n, control := range ids {
		_, size := f.bounds(control)
		f.put(control, at[n], size)
	}
	return ids, left, undo, nil
}
