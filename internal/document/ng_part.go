package document

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

// The methods of pcf.File change the structure. Their results fit changes.

func itemsOn(p *pcf.Page) []*pcf.Item {
	var items []*pcf.Item
	for _, r := range p.Items {
		items = append(items, r.Target)
	}
	return items
}

// indexBefore returns the index that x gets when it moves before another
// record, or to the end when that one is nil.
func indexBefore[T any](all []*T, x, before *T) int {
	if before == nil {
		return len(all) - 1
	}
	to := slices.Index(all, before)
	if slices.Index(all, x) < to {
		to--
	}
	return to
}

// nameRef returns the reference to the name of an item, a page, a device or a timer.
func nameRef(record ID) *pcf.Ref[pcf.String] {
	switch r := record.record.(type) {
	case *pcf.Item:
		return &r.Label
	case *pcf.Page:
		return &r.Name
	case *pcf.Device:
		return &r.Name
	case *pcf.Timer:
		return &r.Label
	}
	return nil
}

func (f *ng) rename(record ID, name string) (changes, error) { return f.setText(nameRef(record), name) }

func (f *ng) renameKey(device ID, list int, name string) (changes, error) {
	return f.setText(&keysIn(device.record.(*pcf.Device))[list-1].Label, name)
}

func (f *ng) setText(r *pcf.Ref[pcf.String], name string) (changes, error) {
	// The file has both characters for the end of a line.
	raw, err := latin1(strings.NewReplacer("\r\n", "\r\n", "\n", "\r\n").Replace(name))
	if err != nil {
		return nil, err
	}
	if f.neo() {
		if err := checkNEOLabel(raw); err != nil {
			return nil, err
		}
	}
	undo := changes{keep(r), keep(r.Target)} // SetText can change either.
	f.file.SetText(r, raw)
	if err := f.file.Full(); err != nil {
		undo.back()
		return nil, err
	}
	return undo, nil
}

func (f *ng) rights(p Part) Rights {
	record := p.Record().record
	may := Rights{Rename: true, Copy: f.file.CannotCopy(record) == "", Delete: f.file.CannotDelete(record) == ""}
	switch r := record.(type) {
	case *pcf.Item:
		if r.Kind != pcf.ItemButton && r.Kind != pcf.ItemPanel {
			return Rights{}
		}
		// An item that is only in a frame has no place of its own on the page.
		all := itemsOn(p.Panel.record.(*pcf.Page))
		may.Place, may.Order = true, slices.Contains(all, r)
		may.Move = may.Order && len(all) > 1
	case *pcf.Page:
		may.Hide, may.Move = !f.neo(), len(p.Device.record.(*pcf.Device).PageChain()) > 1
	case *pcf.Device:
		all := f.file.DeviceChain(r)
		// The remote needs the system and home devices. A ProntoNEO cannot hide any.
		may.Hide, may.Move = all != nil && (!f.neo() || f.ipronto()), len(all) > 1
	case *pcf.Timer:
		may.Copy = false
	default:
		return Rights{}
	}
	return may
}

func (f *ng) adds(p Part) (kinds []PartKind, names []string) {
	if f.file.CannotAddDevice() == "" {
		kinds, names = append(kinds, PartDevice), append(names, "Device")
	}
	if !p.Device.IsZero() {
		kinds, names = append(kinds, PartPanel), append(names, "Page")
	}
	if !p.Panel.IsZero() {
		if !f.neo() || f.ipronto() {
			kinds, names = append(kinds, PartFrame), append(names, "Panel")
		}
		kinds, names = append(kinds, PartButton), append(names, "Button")
	}
	return kinds, names
}

// slots offers places in the present chain or page only. A slot without a part
// is the last one there.
func (f *ng) slots(p Part) (slots []Slot, names []string) {
	add := func(at Part, format string, args ...any) {
		slots, names = append(slots, Slot{At: at}), append(names, fmt.Sprintf(format, args...))
	}
	end := func(name string) {
		slots, names = append(slots, Slot{Inside: true}), append(names, name)
	}
	switch r := p.Record().record.(type) {
	case *pcf.Item:
		for _, i := range itemsOn(p.Panel.record.(*pcf.Page)) {
			if i != nil && i != r && i.Kind != pcf.ItemFrame && i.Kind != "" {
				at := i.Position.Value
				add(Part{p.Device, p.Panel, idOf(i)}, "Behind %s at %d, %d", label(labelOf(i.Label)), at.X, at.Y)
			}
		}
		end("In front of all")
	case *pcf.Page:
		d := p.Device.record.(*pcf.Device)
		for _, x := range d.PageChain() {
			if x != r {
				add(Part{Device: p.Device, Panel: idOf(x)}, "Before %s", label(labelOf(x.Name)))
			}
		}
		end("End of " + label(labelOf(d.Name)))
	case *pcf.Device:
		for _, x := range f.file.DeviceChain(r) {
			if x != r {
				add(Part{Device: idOf(x)}, "Before %s", label(labelOf(x.Name)))
			}
		}
		end("End of the list")
	}
	return slots, names
}

func (f *ng) addPart(kind PartKind, in Part) (added Part, undo changes, err error) {
	added = in
	switch kind {
	case PartDevice:
		var d *pcf.Device
		d, undo = f.file.AddDevice([]byte("New device"))
		added = Part{Device: idOf(d)}
	case PartPanel:
		var p *pcf.Page
		p, undo = f.file.AddPage(in.Device.record.(*pcf.Device), []byte("New page"))
		added.Panel, added.Control = idOf(p), ID{}
	case PartFrame, PartButton:
		item, name := pcf.ItemButton, "New button"
		if kind == PartFrame {
			item, name = pcf.ItemPanel, "New panel"
		}
		var i *pcf.Item
		i, undo = f.file.AddItem(in.Panel.record.(*pcf.Page), item, []byte(name))
		added.Control = idOf(i)
	default:
		return Part{}, nil, errors.ErrUnsupported
	}
	return added, undo, f.file.Full()
}

func (f *ng) copyPart(p Part, to Slot) (Part, changes, error) {
	if to != (Slot{}) {
		return Part{}, nil, errors.ErrUnsupported
	}
	var undo changes
	switch r := p.Record().record.(type) {
	case *pcf.Item:
		copied, undo, err := f.copyControls(p, []ID{p.Control}, beside(f, f.place(p.Panel), []ID{p.Control}, f.area()))
		p.Control = copied[0]
		return p, undo, err
	case *pcf.Page:
		var x *pcf.Page
		x, undo = f.file.CopyPage(p.Device.record.(*pcf.Device), r)
		p.Panel = idOf(x)
	case *pcf.Device:
		var d *pcf.Device
		d, undo = f.file.CopyDevice(r)
		p.Device = idOf(d)
	}
	return p, undo, f.file.Full()
}

func (f *ng) movePart(p Part, to Slot) (Part, changes, error) {
	var undo changes
	switch r := p.Record().record.(type) {
	case *pcf.Item:
		on := p.Panel.record.(*pcf.Page)
		before, _ := to.At.Control.record.(*pcf.Item)
		undo = f.file.MoveItem(on, r, indexBefore(itemsOn(on), r, before))
	case *pcf.Page:
		d := p.Device.record.(*pcf.Device)
		before, _ := to.At.Panel.record.(*pcf.Page)
		undo = f.file.MovePage(d, r, indexBefore(d.PageChain(), r, before))
	case *pcf.Device:
		before, _ := to.At.Device.record.(*pcf.Device)
		undo = f.file.MoveDevice(r, indexBefore(f.file.DeviceChain(r), r, before))
	}
	return p, undo, nil
}

func (f *ng) setHidden(p Part, hidden bool) changes {
	var value *pcf.Value[bool]
	switch r := p.Record().record.(type) {
	case *pcf.Page:
		value = &r.Hidden
	case *pcf.Device:
		value = &r.Hidden
	}
	if value == nil || value.Value == hidden {
		return nil
	}
	undo := changes{keep(value)}
	value.Value = hidden
	return undo
}

func (f *ng) deletePart(p Part) (undo changes, uses []string) {
	record := p.Record().record
	if _, ok := record.(*pcf.Item); ok {
		return f.remove(p, []ID{p.Control})
	}
	uses = f.usesOutside([]ID{p.Record()})
	switch r := record.(type) {
	case *pcf.Page:
		undo = f.file.DeletePage(p.Device.record.(*pcf.Device), r)
	case *pcf.Device:
		undo = f.file.DeleteDevice(r)
	case *pcf.Timer:
		undo = f.file.DeleteTimer(r)
	}
	return undo, uses
}

// usesOutside names each action that needs one of the parts, without the actions
// of the parts themselves.
func (f *ng) usesOutside(parts []ID) (uses []string) {
	for _, part := range parts {
		for _, u := range f.file.Uses(part.record) {
			if !slices.Contains(parts, ID{u.Object}) {
				// The path has each name in Go quotes, so a line end is an escape there.
				uses = append(uses, Capital(strings.ReplaceAll(u.String(), `\r\n`, " ")))
			}
		}
	}
	return uses
}

func itemsOf(controls []ID) []*pcf.Item {
	items := make([]*pcf.Item, len(controls))
	for n, c := range controls {
		items[n] = c.record.(*pcf.Item)
	}
	return items
}

func idsOf(items []*pcf.Item) []ID {
	ids := make([]ID, len(items))
	for n, i := range items {
		ids[n] = idOf(i)
	}
	return ids
}

func (f *ng) remove(p Part, controls []ID) (undo changes, uses []string) {
	uses = f.usesOutside(controls)
	for _, i := range itemsOf(controls) {
		undo = append(undo, f.file.DeleteItem(p.Panel.record.(*pcf.Page), i)...)
	}
	return undo, uses
}

func (f *ng) copyControls(p Part, controls []ID, by image.Point) ([]ID, changes, error) {
	copies, undo := f.file.CopyItem(p.Panel.record.(*pcf.Page), itemsOf(controls)...)
	for _, i := range copies {
		i.Position.Value = pcf.Point(image.Point(i.Position.Value).Add(by))
	}
	return idsOf(copies), undo, f.file.Full()
}

func (f *ng) order(p Part, controls []ID, o Order) ([]ID, changes, error) {
	page := p.Panel.record.(*pcf.Page)
	items := slices.DeleteFunc(itemsOn(page), func(i *pcf.Item) bool { return i == nil || i.Kind == pcf.ItemFrame || i.Kind == "" })
	at := o.apply(len(items), func(n int) bool { return slices.Contains(controls, idOf(items[n])) })
	if slices.IsSorted(at) {
		return controls, nil, nil
	}
	ordered := make([]*pcf.Item, len(items))
	for n, from := range at {
		ordered[n] = items[from]
	}
	undo, err := f.file.OrderItems(page, ordered)
	return controls, undo, err
}

func (f *ng) clip(controls []ID) any { return pcf.CloneItems(itemsOf(controls)) }

func (f *ng) paste(content any, to Part, at []image.Point) ([]ID, int, changes, error) {
	items, left, undo := f.file.PasteItems(to.Device.record.(*pcf.Device), to.Panel.record.(*pcf.Page), content.([]*pcf.Item))
	for n, i := range items {
		i.Position.Value = pcf.Point(at[n])
	}
	return idsOf(items), left, undo, f.file.Full()
}
