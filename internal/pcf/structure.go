package pcf

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/archive"
	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// An operation adds, copies, moves or deletes a part. It returns the functions
// that undo it in reverse order. The same functions redo it in their order.
//
// The caller first checks ReadOnly, CannotCopy and CannotDelete. An operation
// never changes the content of a slice, because an undo needs the old one.

// change keeps the present value of p for an undo. Call it before the change.
func change[T any](undo *[]func(), p *T) {
	old := *p
	*undo = append(*undo, func() { *p, old = old, *p })
}

func grow[T any](undo *[]func(), list *[]T, more []T) {
	if len(more) > 0 {
		change(undo, list)
		*list = append(slices.Clip(*list), more...)
	}
}

// include puts the new records at the end of the tables.
func (f *File) include(undo *[]func(), added *File) {
	Unshare(added.listRefs())
	grow(undo, &f.Settings, added.Settings)
	grow(undo, &f.Items, added.Items)
	grow(undo, &f.Keys, added.Keys)
	grow(undo, &f.Pages, added.Pages)
	grow(undo, &f.Devices, added.Devices)
	grow(undo, &f.Timers, added.Timers)
}

// addParts puts the text that an added part starts from after the XML.
func (f *File) addParts() error {
	f.lines = f.eol()
	if f.neo() {
		return f.setParts([]byte(f.neoParts()))
	}
	system := ""
	if f.Variant.Version == "003.001" {
		system = "<SystemObject></SystemObject>\n"
	}
	const (
		place = "<Position>60 130</Position>\n<Dimension>120 60</Dimension>\n" +
			"<TextColor>255 255 255</TextColor>\n<BGColor>0 0 0</BGColor>\n"
		pressed = "<TextColorPressed>0 0 0</TextColorPressed>\n<BGColorPressed>255 255 255</BGColorPressed>\n"
		text    = "<Font>STANDARD 10</Font>\n<Label id=\"0\"/>\n"
		align   = "<TextAlignment>CENTER CENTER</TextAlignment>\n"
	)
	items := "<ITEM id=\"0\">\n<BUTTON>" + place + pressed + text + "<ActionList id=\"0\"/>\n</BUTTON>\n" + align + system + "</ITEM>" +
		"<ITEM id=\"0\">\n<PANEL>" + place + text + "</PANEL>\n" + align + system + "</ITEM>"
	if f.pro41() {
		return f.setParts([]byte(f.pro41Parts(items)))
	}
	// Every device of version 3 has these keys, and the first four are firm keys.
	keys, list, codes := []int{4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 17, 22, 23, 24, 25}, "", "3"
	if f.Variant.older() {
		keys = []int{5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 24, 17, 22, 25, 23}
		codes = "e" // As the learned devices of a real file have.
		list = "<KeyActionList id=\"0\"/>\n"
	}
	var b strings.Builder
	b.WriteString(`<Parts><MODULEEXTDATA id="0">
<UDP_RCSDeviceID>2</UDP_RCSDeviceID>
<UDP_RCSCodeSetID>` + codes + `</UDP_RCSCodeSetID>
<UDP_RCSBrandID>3</UDP_RCSBrandID>
</MODULEEXTDATA>`)
	b.WriteString(items)
	for _, id := range keys {
		kind, label := KeyHard, ""
		if id <= 7 {
			kind, label = KeyFirm, "<Label id=\"0\"/>\n"
		}
		fmt.Fprintf(&b, "<KEY id=\"0\">\n<%s>\n%s%s</%s><KeyID>%d</KeyID></KEY>", kind, label, list, kind, id)
	}
	b.WriteString(`<PAGE id="0">
<Name id="0"/>
<Hidden>false</Hidden>
</PAGE><MODULE id="0">
<Position>
0 0</Position>
<Dimension>
240 320</Dimension>
<Hidden>false</Hidden>
<Name id="0"/>
<ModuleExtData id="0"/>
</MODULE><USERTIMER id="0">
<StartTime>08:00:00</StartTime>
<StopTime>09:00:00</StopTime>
<StartDate>000;2004/01/01</StartDate>
<RepeatEndDate>000;2004/01/01</RepeatEndDate>
<RepeatEndDateUsed>false</RepeatEndDateUsed>
<RepeatRate>NONE</RepeatRate>
<RepeatDays></RepeatDays>
<Label id="0"/>
<StartActionList id="0"/>
<StopActionList id="0"/>
<Active>true</Active>
</USERTIMER></Parts>`)
	source := b.String()
	if f.Variant.older() {
		var wrap []string
		for name, inner := range wrappers {
			start, end := "<"+name+">", "</"+name+">"
			// The replacer takes the first match, so the longer one comes first.
			wrap = append(wrap, start+"\n", start+"\n<"+inner+">", start, start+"<"+inner+">", end, "</"+inner+">"+end)
		}
		source = strings.NewReplacer(wrap...).Replace(source)
	}
	return f.setParts([]byte(strings.ReplaceAll(source, "\n", f.lines)))
}

func (f *File) setParts(parts []byte) error {
	root, err := archive.ParseXML(parts)
	if err != nil {
		return prefixed(err)
	}
	at := len(f.XML)
	shift(root, at)
	f.parts = root
	f.source = slices.Concat(f.XML, parts)
	f.XML = f.source[:at:at]
	return nil
}

func shift(e *Element, by int) {
	e.Offset += by
	e.Content.Offset += by
	for _, c := range e.Children {
		shift(c, by)
	}
}

// fresh returns a new record that starts from a text, with the values that read
// takes from it.
func fresh[T any, P recorder[T]](e *Element, read func(*T)) *T {
	r := new(T)
	P(r).base().Element = e
	if read != nil {
		read(r)
	}
	*P(r).base() = Record{from: e}
	return r
}

func newText(raw []byte) *String { return &String{Raw: Value[[]byte]{Value: raw}} }

func (f *File) newPage(name []byte) *Page {
	p := fresh[Page](cmp.Or(f.parts.Child("PAGE"), f.parts.Child("page")), nil)
	p.Name.Target = newText(name)
	return p
}

// CannotAddDevice says in one sentence why AddDevice cannot add a device, or
// returns an empty string.
func (f *File) CannotAddDevice() string {
	if f.ipronto() {
		return "Prontosaurus does not know the code settings of a new iPronto device. Duplicate a device in place of this."
	}
	return ""
}

// AddDevice adds a device with the keys of a real one and with one page, at the
// end of the main chain. The caller first checks CannotAddDevice.
func (f *File) AddDevice(name []byte) (*Device, []func()) {
	if f.neo() {
		return f.addNEODevice(name)
	}
	read := &decoder{}
	p := f.newPage([]byte("New page"))
	d := fresh[Device](f.parts.Child("MODULE"), nil)
	d.Name.Target, d.FirstPage.Target = newText(name), p
	added := &File{Pages: []*Page{p}, Devices: []*Device{d}}
	if e := f.parts.Child("MODULEEXTDATA"); e != nil { // Version 4.1 has no settings.
		d.Settings.Target = fresh(e, read.setting)
		added.Settings = []*Settings{d.Settings.Target}
	}
	for _, e := range f.parts.Children {
		if e.Name != "KEY" {
			continue
		}
		k := fresh(e, read.key)
		if k.Label.Element != nil {
			k.Label.Target = newText(nil)
		}
		if k.ActionList.Element != nil {
			k.ActionList.Target = &ActionList{}
		}
		added.Keys = append(added.Keys, k)
		d.Keys = append(d.Keys, Ref[Key]{Target: k})
	}
	var undo []func()
	f.include(&undo, added)
	f.insertDevice(&undo, nil, d)
	return d, undo
}

// AddPage adds an empty page at the end of a device.
func (f *File) AddPage(d *Device, name []byte) (*Page, []func()) {
	p := f.newPage(name)
	var undo []func()
	f.include(&undo, &File{Pages: []*Page{p}})
	d.insertPage(&undo, nil, p)
	return p, undo
}

// AddItem adds an ItemButton or an ItemPanel on top of the other items.
func (f *File) AddItem(p *Page, kind string, name []byte) (*Item, []func()) {
	var i *Item
	if f.neo() {
		e := f.parts.Child("item")
		for _, other := range f.parts.Children {
			if kind == ItemPanel && neoType(other) == iprontoPanel {
				e = other
			}
		}
		i = fresh(e, (&decoder{variant: f.Variant}).neoItem)
		i.Kind = kind // The writer refuses a panel on a ProntoNEO.
	} else {
		at := slices.IndexFunc(f.parts.Children, func(e *Element) bool { return e.Child(kind) != nil })
		i = fresh(f.parts.Children[at], (&decoder{}).item)
	}
	i.Label.Target = newText(name)
	if kind == ItemButton {
		i.ActionList.Target = &ActionList{}
	}
	var undo []func()
	f.include(&undo, &File{Items: []*Item{i}})
	grow(&undo, &p.Items, []Ref[Item]{{Target: i}})
	return i, undo
}

// CannotAddTimer says in one sentence why AddTimer cannot add a timer, or returns
// an empty string. No known file has two timers.
func (f *File) CannotAddTimer() string {
	switch {
	case f.neo(), f.pro41():
		return "This kind of file has no timers."
	case f.Variant.older():
		return "A Pronto NG file of version 001.000 cannot hold a new timer."
	case len(f.Timers) > 0:
		return "Prontosaurus can write only one timer in a Pronto NG file."
	}
	return ""
}

// AddTimer adds a timer that runs once, with two empty action lists. The date has
// the form of Timer.StartDate. The caller first checks CannotAddTimer.
func (f *File) AddTimer(name []byte, date string) (*Timer, []func()) {
	t := fresh(f.parts.Child("USERTIMER"), (&decoder{}).timer)
	t.StartDate.Value, t.EndDate.Value = date, date
	t.Label.Target, t.Start.Target, t.Stop.Target = newText(name), &ActionList{}, &ActionList{}
	var undo []func()
	f.include(&undo, &File{Timers: []*Timer{t}})
	change(&undo, &f.FirstTimer)
	f.FirstTimer.Target = t
	return t, undo
}

// DeleteTimer deletes a timer as DeleteDevice deletes a device.
func (f *File) DeleteTimer(t *Timer) []func() {
	var undo []func()
	if f.FirstTimer.Target == t {
		change(&undo, &f.FirstTimer)
		f.FirstTimer = Ref[Timer]{}
	}
	f.remove(&undo, t)
	return undo
}

// Devices and pages form chains of Next links.

func nextDevice(d *Device) *Ref[Device] { return &d.Next }
func nextPage(p *Page) *Ref[Page]       { return &p.Next }

func chain[T any](start *Ref[T], next func(*T) *Ref[T]) []*T {
	var all []*T
	for r := start.Target; r != nil; r = next(r).Target {
		all = append(all, r)
	}
	return all
}

// relink makes a chain hold all. It changes only the links that differ.
func relink[T any](undo *[]func(), start *Ref[T], next func(*T) *Ref[T], all []*T) {
	r := start
	for _, x := range all {
		if r.Target != x {
			change(undo, r)
			r.Target = x
		}
		r = next(x)
	}
	if r.Target != nil {
		change(undo, r)
		*r = Ref[T]{}
	}
}

// chainOf returns the chain of a device, or nil for a device in no chain.
func (f *File) chainOf(d *Device) (*Ref[Device], []*Device) {
	for _, start := range []*Ref[Device]{&f.FirstDevice, &f.TemplateDevice} {
		if all := chain(start, nextDevice); slices.Contains(all, d) {
			return start, all
		}
	}
	return nil, nil
}

// DeviceChain returns the devices that a device can move between, or nil for the
// system and home devices.
func (f *File) DeviceChain(d *Device) []*Device {
	_, all := f.chainOf(d)
	return all
}

// PageChain returns the pages of a device in their order.
func (d *Device) PageChain() []*Page { return chain(&d.FirstPage, nextPage) }

func (f *File) insertDevice(undo *[]func(), after, d *Device) {
	start, all := f.chainOf(after)
	if start == nil {
		start, all = &f.FirstDevice, chain(&f.FirstDevice, nextDevice)
	}
	relink(undo, start, nextDevice, insertAfter(all, after, d))
}

func (d *Device) insertPage(undo *[]func(), after, p *Page) {
	relink(undo, &d.FirstPage, nextPage, insertAfter(d.PageChain(), after, p))
}

func insertAfter[T any](all []*T, after, x *T) []*T {
	at := slices.Index(all, after) + 1
	if at == 0 {
		at = len(all)
	}
	return slices.Insert(all, at, x)
}

func without[T any](all []*T, x *T) []*T {
	return slices.DeleteFunc(slices.Clone(all), func(r *T) bool { return r == x })
}

func moved[T any](all []*T, x *T, to int) []*T {
	rest := without(all, x)
	return slices.Insert(rest, min(max(to, 0), len(rest)), x)
}

// MoveDevice gives a device another index in its chain. A device in no chain
// stays where it is.
func (f *File) MoveDevice(d *Device, to int) []func() {
	var undo []func()
	if start, all := f.chainOf(d); start != nil {
		relink(&undo, start, nextDevice, moved(all, d, to))
	}
	return undo
}

// MovePage gives a page another index in its device.
func (f *File) MovePage(d *Device, p *Page, to int) []func() {
	var undo []func()
	relink(&undo, &d.FirstPage, nextPage, moved(d.PageChain(), p, to))
	return undo
}

// MoveItem gives an item another index in p.Items. In real files, an item comes
// before the frame that holds it, so the two do not pass each other.
func (f *File) MoveItem(p *Page, i *Item, to int) []func() {
	from := indexOf(p.Items, i)
	if from < 0 {
		return nil
	}
	items := slices.Delete(slices.Clone(p.Items), from, from+1)
	to = min(max(to, 0), len(items))
	for n, r := range items {
		if r.Target == nil || indexOf(r.Target.Items, i) < 0 && indexOf(i.Items, r.Target) < 0 {
			continue
		}
		if n >= from {
			to = min(to, n)
		} else {
			to = max(to, n+1)
		}
	}
	if to == from {
		return nil
	}
	var undo []func()
	change(&undo, &p.Items)
	p.Items = slices.Insert(items, to, p.Items[from])
	return undo
}

// OrderItems puts the entries of items in p.Items in the order of items. Each
// other entry keeps its place, but a frame that would then come before one of
// its items goes directly after the last of them. The caller gives entries only.
func (f *File) OrderItems(p *Page, items []*Item) ([]func(), error) {
	list := slices.Clone(p.Items)
	next := 0
	for n, r := range p.Items {
		if slices.Contains(items, r.Target) {
			list[n] = p.Items[indexOf(p.Items, items[next])]
			next++
		}
	}
	// after returns the last index of an item that comes after its frame, or -1.
	after := func(n int) int {
		if list[n].Target != nil {
			for last := len(list) - 1; last > n; last-- {
				if indexOf(list[n].Target.Items, list[last].Target) >= 0 {
					return last
				}
			}
		}
		return -1
	}
	// A frame can hold a frame, so a move can make another one necessary.
	for range list {
		sorted := true
		for n := range list {
			if to := after(n); to >= 0 {
				r := list[n]
				list = slices.Insert(slices.Delete(list, n, n+1), to, r)
				sorted = false
			}
		}
		if sorted {
			var undo []func()
			change(&undo, &p.Items)
			p.Items = list
			return undo, nil
		}
	}
	return nil, errors.New("the frames of this page do not allow another order")
}

func indexOf(items []Ref[Item], i *Item) int {
	return slices.IndexFunc(items, func(r Ref[Item]) bool { return r.Target == i })
}

// holders returns the lists on a page that hold an item: the list of the page
// and those of its frames.
func (p *Page) holders(i *Item) []*[]Ref[Item] {
	var holders []*[]Ref[Item]
	seen := map[*Item]bool{nil: true}
	var walk func(list *[]Ref[Item])
	walk = func(list *[]Ref[Item]) {
		if indexOf(*list, i) >= 0 {
			holders = append(holders, list)
		}
		for _, r := range *list {
			if !seen[r.Target] {
				seen[r.Target] = true
				walk(&r.Target.Items)
			}
		}
	}
	walk(&p.Items)
	return holders
}

// copier copies the records of a part, each of them once. The images stay
// shared.
type copier struct {
	made  map[any]any // The new record of each old one.
	added File
}

func dup[T any, P recorder[T]](c *copier, r *Ref[T], fill func(*T)) {
	if r.Target == nil {
		return
	}
	if made, ok := c.made[r.Target]; ok {
		r.Target = made.(*T)
		return
	}
	n := new(T)
	*n = *r.Target
	b := P(n).base()
	*b = Record{from: cmp.Or(b.Element, b.from)}
	c.made[r.Target] = n
	r.Target = n
	if fill != nil {
		fill(n)
	}
}

func dupAll[T any, P recorder[T]](c *copier, refs []Ref[T], fill func(*T)) []Ref[T] {
	refs = slices.Clone(refs)
	for n := range refs {
		dup[T, P](c, &refs[n], fill)
	}
	return refs
}

func (c *copier) device(d *Device) {
	c.added.Devices = append(c.added.Devices, d)
	d.Next = Ref[Device]{}
	dup(c, &d.Name, nil)
	dup(c, &d.Settings, c.settings)
	dup(c, &d.ActionList, c.list)
	d.Keys = dupAll(c, d.Keys, c.key)
	var pages []*Page
	for _, p := range d.PageChain() {
		r := Ref[Page]{Target: p}
		dup(c, &r, c.page)
		pages = append(pages, r.Target)
	}
	relink(new([]func()), &d.FirstPage, nextPage, pages) // Nothing uses the new records yet.
}

func (c *copier) page(p *Page) {
	c.added.Pages = append(c.added.Pages, p)
	p.Next = Ref[Page]{}
	dup(c, &p.Name, nil)
	p.Items = dupAll(c, p.Items, c.item)
}

func (c *copier) item(i *Item) {
	c.added.Items = append(c.added.Items, i)
	dup(c, &i.Label, nil)
	dup(c, &i.ActionList, c.list)
	i.Items = dupAll(c, i.Items, c.item)
}

func (c *copier) key(k *Key) {
	c.added.Keys = append(c.added.Keys, k)
	dup(c, &k.Label, nil)
	dup(c, &k.ActionList, c.list)
}

// maxUnshared limits the memory for a hostile file, where many controls share a
// long list. Real files need far fewer copies.
const maxUnshared = 100_000

// Unshare gives each control with a new list its own list and its own actions. The
// Philips editor writes a shared record once for each user, all with one id, and
// its converter then stops. The lists must be new, because this changes them.
func Unshare(lists []*Ref[ActionList]) {
	seen, used, copies := map[*ActionList]bool{}, map[*Action]bool{}, 0
	for _, r := range lists {
		if r.Target == nil {
			continue
		}
		if seen[r.Target] {
			if copies += 1 + len(r.Target.Actions); copies > maxUnshared {
				return
			}
			dup(&copier{made: map[any]any{}}, r, nil)
		}
		seen[r.Target] = true
		r.Target.Actions = ownActions(used, r.Target.Actions)
	}
}

// ownActions returns the actions with a copy of each one that is in used, and adds
// them to used.
func ownActions(used map[*Action]bool, actions []Ref[Action]) []Ref[Action] {
	actions = slices.Clone(actions)
	for n := range actions {
		if r := &actions[n]; used[r.Target] {
			dup(&copier{made: map[any]any{}}, r, nil)
		}
		used[actions[n].Target] = true
	}
	return actions
}

func (c *copier) settings(s *Settings) { c.added.Settings = append(c.added.Settings, s) }

func (c *copier) list(l *ActionList) { l.Actions = dupAll(c, l.Actions, c.action) }

func (c *copier) action(a *Action) {
	dup(c, &a.Name, nil)
	for n := range a.Texts {
		dup(c, &a.Texts[n], nil)
	}
	dup(c, &a.Settings, c.settings)
}

// copyPart copies a part. The actions of the copy point to the parts of the copy
// where the old ones point to parts of the source.
func copyPart[T any, P recorder[T]](f *File, part *T, fill func(*copier, *T)) (*T, []func()) {
	c := &copier{made: map[any]any{}}
	r := Ref[T]{Target: part}
	dup[T, P](c, &r, func(n *T) { fill(c, n) })
	c.link()
	var undo []func()
	f.include(&undo, &c.added)
	return r.Target, undo
}

// link points each copied action to the copies of its targets.
func (c *copier) link() {
	for _, made := range c.made {
		if a, ok := made.(*Action); ok {
			retarget(c, &a.Device)
			retarget(c, &a.Page)
			retarget(c, &a.Button)
		}
	}
}

func (c *copier) items(items []*Item) []*Item {
	copies := make([]*Item, len(items))
	for n, i := range items {
		r := Ref[Item]{Target: i}
		dup(c, &r, c.item)
		copies[n] = r.Target
	}
	return copies
}

// CloneItems returns copies of items that are in no file, for PasteItems. No
// edit of the file changes them.
func CloneItems(items []*Item) []*Item {
	c := &copier{made: map[any]any{}}
	copies := c.items(items)
	c.link()
	return copies
}

// PasteItems puts copies of the items from CloneItems on top of a page. It
// leaves out each action whose target is no longer in the file, and each ProntoNEO
// database code from another code database. It returns the number of them.
func (f *File) PasteItems(d *Device, p *Page, items []*Item) (pasted []*Item, left int, undo []func()) {
	c := &copier{made: map[any]any{}}
	pasted = c.items(items)
	lost := func(r Ref[Action]) bool {
		a := r.Target
		if a == nil {
			return true
		}
		switch a.Kind {
		case ActionButtonAlias:
			if _, ok := c.made[a.Button.Target]; ok {
				a.Device.Target = d
				if f.neo() {
					a.Page.Target = p
				}
			} else if !slices.Contains(f.Items, a.Button.Target) {
				return true
			}
		case ActionJump:
			if !slices.Contains(f.Pages, a.Page.Target) {
				return true
			}
		case ActionKeyAlias:
		case ActionDatabaseCode:
			return f.neo() && !sameDatabase(a.database, d.Settings.Target)
		default:
			return false
		}
		return !slices.Contains(f.Devices, a.Device.Target)
	}
	for _, made := range c.made {
		if l, ok := made.(*ActionList); ok {
			n := len(l.Actions)
			l.Actions = slices.DeleteFunc(l.Actions, lost) // Nothing else has the new list.
			left += n - len(l.Actions)
		}
	}
	c.link()
	f.include(&undo, &c.added)
	// The deletion of the last user of an image removed it from the table.
	var images []*Bitmap
	for _, i := range c.added.Items {
		for _, r := range append([]Ref[Bitmap]{i.BitmapNormal, i.BitmapPressed}, i.Bitmaps...) {
			if b := r.Target; b != nil && !slices.Contains(f.Bitmaps, b) && !slices.Contains(images, b) {
				images = append(images, b)
			}
		}
	}
	grow(&undo, &f.Bitmaps, images)
	var refs []Ref[Item]
	for _, i := range pasted {
		refs = append(refs, Ref[Item]{Target: i})
	}
	grow(&undo, &p.Items, refs)
	return pasted, left, undo
}

func retarget[T any](c *copier, r *Ref[T]) {
	if n, ok := c.made[r.Target]; ok {
		r.Target = n.(*T)
	}
}

// CopyDevice puts a copy after a device. The copy of a device in no chain goes
// to the end of the main chain.
func (f *File) CopyDevice(d *Device) (*Device, []func()) {
	n, undo := copyPart(f, d, (*copier).device)
	f.insertDevice(&undo, d, n)
	return n, undo
}

// CopyPage puts a copy after a page.
func (f *File) CopyPage(d *Device, p *Page) (*Page, []func()) {
	n, undo := copyPart(f, p, (*copier).page)
	d.insertPage(&undo, p, n)
	return n, undo
}

// CopyItem puts a copy after each item, also in the frame that holds the item.
func (f *File) CopyItem(p *Page, items ...*Item) ([]*Item, []func()) {
	c := &copier{made: map[any]any{}}
	copies := c.items(items)
	c.link()
	var undo []func()
	f.include(&undo, &c.added)
	for n, i := range items {
		for _, list := range p.holders(i) {
			change(&undo, list)
			*list = slices.Insert(slices.Clone(*list), indexOf(*list, i)+1, Ref[Item]{Target: copies[n]})
		}
	}
	return copies, undo
}

// DeleteDevice deletes a device with everything that only it uses, and each
// action that Uses names.
func (f *File) DeleteDevice(d *Device) []func() {
	var undo []func()
	if start, all := f.chainOf(d); start != nil {
		relink(&undo, start, nextDevice, without(all, d))
	}
	f.remove(&undo, d)
	return undo
}

// DeletePage deletes a page as DeleteDevice deletes a device.
func (f *File) DeletePage(d *Device, p *Page) []func() {
	var undo []func()
	relink(&undo, &d.FirstPage, nextPage, without(d.PageChain(), p))
	f.remove(&undo, p)
	return undo
}

// DeleteItem takes an item from a page and its frames. When no other page has
// the item, it deletes the item as DeleteDevice deletes a device.
func (f *File) DeleteItem(p *Page, i *Item) []func() {
	var undo []func()
	for _, list := range p.holders(i) {
		change(&undo, list)
		*list = slices.DeleteFunc(slices.Clone(*list), func(r Ref[Item]) bool { return r.Target == i })
	}
	f.remove(&undo, i)
	return undo
}

func visitAll[T any](visit func(any), refs ...Ref[T]) {
	for _, r := range refs {
		if r.Target != nil {
			visit(r.Target)
		}
	}
}

// contents visits the records that a record owns. It does not own the targets
// of a jump or an alias, and not the next device or page.
func contents(r any, visit func(any)) {
	switch r := r.(type) {
	case *Device:
		visitAll(visit, r.Name)
		visitAll(visit, r.Settings)
		visitAll(visit, r.ActionList)
		visitAll(visit, r.Keys...)
		for _, p := range r.PageChain() {
			visit(p)
		}
	case *Page:
		visitAll(visit, r.Name)
		visitAll(visit, r.Items...)
	case *Item:
		visitAll(visit, r.Label)
		visitAll(visit, r.ActionList)
		visitAll(visit, r.BitmapNormal, r.BitmapPressed)
		visitAll(visit, r.Bitmaps...)
		visitAll(visit, r.Items...)
	case *Key:
		visitAll(visit, r.Label)
		visitAll(visit, r.ActionList)
	case *ActionList:
		visitAll(visit, r.Actions...)
	case *Action:
		visitAll(visit, r.Name)
		visitAll(visit, r.Texts[:]...)
		visitAll(visit, r.Settings)
	case *Timer:
		visitAll(visit, r.Label)
		visitAll(visit, r.Start, r.Stop)
	}
}

// owners returns each record that can own another one.
func (f *File) owners() []any {
	var all []any
	add := func(r any) { all = append(all, r) }
	for _, d := range f.Devices {
		add(d)
	}
	for _, p := range f.Pages {
		add(p)
	}
	for _, i := range f.Items {
		add(i)
	}
	for _, k := range f.Keys {
		add(k)
	}
	for _, t := range f.Timers {
		add(t)
	}
	for _, l := range f.lists() {
		add(l)
	}
	for _, a := range f.actions() {
		add(a)
	}
	return all
}

// remove deletes the records of a part that nothing else uses, and the actions
// that need one of them. The part is no longer in its chain or on its page.
func (f *File) remove(undo *[]func(), part any) {
	gone := map[any]bool{}
	var take func(any)
	take = func(r any) {
		if !gone[r] {
			gone[r] = true
			contents(r, take)
		}
	}
	take(part)

	// A record that stays keeps what it owns and what its Next selects.
	var keep, keepUsed func(any)
	keep = func(r any) {
		if gone[r] {
			delete(gone, r)
			keepUsed(r)
		}
	}
	keepUsed = func(r any) {
		contents(r, keep)
		switch r := r.(type) {
		case *Device:
			visitAll(keep, r.Next)
		case *Page:
			visitAll(keep, r.Next)
		}
	}
	visitAll(keep, f.SystemDevice, f.Home, f.FirstDevice, f.TemplateDevice)
	visitAll(keep, f.extenders...)
	owners := f.owners()
	for _, r := range owners {
		if !gone[r] {
			keepUsed(r)
		}
	}
	for r := range gone {
		// An element that the model does not know can use a record too.
		if b := r.(interface{ base() *Record }).base(); b.Element != nil && slices.Contains(f.foreign, b.ID) {
			keep(r)
		}
	}

	for _, r := range owners {
		if a, ok := r.(*Action); ok && a.needs(gone) {
			gone[a] = true
		}
	}
	for _, l := range f.lists() {
		if lost := func(r Ref[Action]) bool { return gone[r.Target] }; !gone[l] && slices.ContainsFunc(l.Actions, lost) {
			change(undo, &l.Actions)
			l.Actions = slices.DeleteFunc(slices.Clone(l.Actions), lost)
		}
	}
	drop(undo, &f.Bitmaps, gone)
	drop(undo, &f.Settings, gone)
	drop(undo, &f.Actions, gone)
	drop(undo, &f.ActionLists, gone)
	drop(undo, &f.Strings, gone)
	drop(undo, &f.Items, gone)
	drop(undo, &f.Keys, gone)
	drop(undo, &f.Pages, gone)
	drop(undo, &f.Devices, gone)
	drop(undo, &f.Timers, gone)
}

// needs reports whether a jump or an alias has a target in gone. An action of
// another kind can still have the device of the action that it replaced.
func (a *Action) needs(gone map[any]bool) bool {
	switch a.Kind {
	case ActionButtonAlias, ActionJump, ActionKeyAlias:
		return gone[a.Device.Target] || gone[a.Page.Target] || gone[a.Button.Target]
	}
	return false
}

func drop[T any](undo *[]func(), list *[]*T, gone map[any]bool) {
	if lost := func(r *T) bool { return gone[r] }; slices.ContainsFunc(*list, lost) {
		change(undo, list)
		*list = slices.DeleteFunc(slices.Clone(*list), lost)
	}
}

// CannotDelete says why a device, a page, an item or a timer cannot be deleted. It
// returns an empty string for one that can.
func (f *File) CannotDelete(part any) string {
	switch part := part.(type) {
	case *Item:
		if part.System {
			return "it has a system function"
		}
	case *Device:
		if part == f.SystemDevice.Target || part == f.Home.Target || f.neo() && part == f.startDevice() {
			return "the remote needs it"
		}
		if f.ipronto() && part.Element != nil && isWatchDevice(part.Element) {
			return "the programme guide uses it to change the channel"
		}
		if _, all := f.chainOf(part); len(all) == 1 {
			return "it is the only device in its list"
		}
	case *Page:
		if f.neo() && part.Next.Target == nil && slices.ContainsFunc(f.Devices, func(d *Device) bool { return d.FirstPage.Target == part }) {
			return "it is the only page of its device"
		}
	case *Timer:
		if len(f.Timers) > 1 {
			return "Prontosaurus does not know how the timers of this file refer to each other"
		}
	}
	return ""
}

// CannotCopy says why a device, a page or an item cannot be copied, as
// CannotDelete does.
func (f *File) CannotCopy(part any) string {
	if i, ok := part.(*Item); ok && i.System {
		return "it has a system function"
	}
	if d, ok := part.(*Device); ok && f.neo() && d == f.startDevice() {
		return "a remote can have only one start device"
	}
	return ""
}

// Uses returns the actions outside a device, a page or an item that its deletion
// removes. Each entry has the control of the action as its Object.
func (f *File) Uses(part any) []ccf.Diagnostic {
	// Only the deletion itself knows what goes away.
	var undo []func()
	switch part := part.(type) {
	case *Device:
		undo = f.DeleteDevice(part)
	case *Page:
		for _, d := range f.Devices {
			if slices.Contains(d.PageChain(), part) {
				undo = f.DeletePage(d, part)
				break
			}
		}
	case *Item:
		for _, p := range f.Pages {
			if len(p.holders(part)) > 0 {
				undo = f.DeleteItem(p, part)
				break
			}
		}
	}
	left := map[any]bool{}
	for _, r := range f.owners() {
		left[r] = true
	}
	for _, u := range slices.Backward(undo) {
		u()
	}

	var uses []ccf.Diagnostic
	c := &checker{placed: map[any]bool{}, use: func(o owner, n int, a *Action) {
		if a != nil && !left[a] && left[o.object] {
			uses = append(uses, ccf.Diagnostic{Severity: ccf.Warning, Object: o.object, Path: o.path, Message: fmt.Sprintf("Action %d uses it.", n)})
		}
	}}
	c.file(f)
	return uses
}
