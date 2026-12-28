package xcf

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/archive"
	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// An operation adds, copies, moves or deletes a part. It returns the functions
// that undo it in reverse order. The same functions redo it in their order.
//
// The caller first checks ReadOnly and the Cannot methods. An operation never
// changes the content of a slice, because an undo needs the old one.

// alter keeps the present value of p for an undo. Call it before the change.
func alter[T any](undo *[]func(), p *T) {
	old := *p
	*undo = append(*undo, func() { *p, old = old, *p })
}

func insert[T any](undo *[]func(), list *[]*T, at int, more ...*T) {
	alter(undo, list)
	*list = slices.Insert(slices.Clone(*list), at, more...)
}

func without[T any](undo *[]func(), list *[]*T, x *T) {
	alter(undo, list)
	*list = slices.DeleteFunc(slices.Clone(*list), func(r *T) bool { return r == x })
}

func move[T any](undo *[]func(), list *[]*T, x *T, to int) {
	from := slices.Index(*list, x)
	to = min(max(to, 0), len(*list)-1)
	if from < 0 || from == to {
		return
	}
	alter(undo, list)
	*list = slices.Insert(slices.Delete(slices.Clone(*list), from, from+1), to, x)
}

// newID returns an id that no record of the file has. An undo does not give it
// back.
func (f *File) newID(kind string) string {
	if f.last == nil {
		f.last = map[string]int{}
		f.highest(f.Root)
	}
	f.last[kind]++
	return strconv.Itoa(f.last[kind])
}

// actionID is the kind of the ids of all actions. The other kinds are the names
// of the elements.
const actionID = "action"

func (f *File) highest(parent *Element) {
	for _, e := range parent.Children {
		kind := e.Name
		if slices.Contains([]string{"ActionList", "Start", "End", ActionChannelMacro}, parent.Name) {
			kind = actionID
		}
		id, _ := strconv.Atoi(e.Attr("Id"))
		f.last[kind] = max(f.last[kind], id)
		f.highest(e)
	}
}

// part returns the element of a new record from its text, with the indent of an
// element and some more levels. The text is constant, but for escaped names.
func (f *File) part(near *Element, levels int, text string) *Element {
	line := f.newLine(near) + strings.Repeat("  ", levels)
	text = line + strings.ReplaceAll(text, "\n", line)
	e, err := archive.ParseXML([]byte(text))
	if err != nil {
		panic(err)
	}
	shift(e, len(f.source))
	f.source = append(f.source, text...)
	return e
}

func shift(e *Element, by int) {
	e.Offset += by
	e.Content.Offset += by
	for _, c := range e.Children {
		shift(c, by)
	}
}

// indented puts a text one or more levels deeper.
func indented(levels int, text string) string {
	line := "\n" + strings.Repeat("  ", levels)
	return line + strings.ReplaceAll(text, "\n", line)
}

// extended reports whether the file has the elements that ProntoEdit Professional
// 3 adds to version 6.1.
func (f *File) extended() bool {
	return slices.ContainsFunc(f.Activities, func(a *Activity) bool { return a.ProntoType.Span != Span{} })
}

func (f *File) only(extended string) string {
	if f.extended() {
		return extended
	}
	return ""
}

// These are the texts of new records. Each id is 0, and the operation sets it.
const (
	emptyScript = "<Script><![CDATA[]]></Script>"
	emptyList   = `<ActionList Id="0" />`

	labelText = `<Label>
  <Font>
    <FontName>ProntoMaestro</FontName>
    <FontSize>14</FontSize>
    <FontStyle />
  </Font>
  <Symbol> </Symbol>
  <Text />
  <UsesSymbol>false</UsesSymbol>
  <TextColor>255 255 255</TextColor>
  <TextAlignment>Middle Center</TextAlignment>
</Label>`
)

func (f *File) scriptName() string { return "<ScriptName" + f.only(` ReadOnly="False"`) + " />" }

func (f *File) itemText(kind string) string {
	pressed, end := "", "\n<ScriptName />"
	if kind == ItemButton {
		pressed = "\n<BackgroundColorPressed>255 255 255</BackgroundColorPressed>"
		end = "\n" + f.scriptName() + "\n" + emptyScript + "\n" + emptyList +
			f.only("\n<HardKeyLinkEnabled>False</HardKeyLinkEnabled>\n<KeyId>Home_RC54Exit</KeyId>")
	}
	content := "<Position>60 130</Position>\n<Dimension>120 60</Dimension>\n<BackgroundColor>0 0 0</BackgroundColor>" +
		pressed + "\n" + labelText + end
	return `<Item Id="0">` + "\n  <" + kind + ">" + indented(2, content) + "\n  </" + kind + ">\n</Item>"
}

// pageText leaves out the list of items, as real files do for an empty page.
func (f *File) pageText(kind string) string {
	content := f.only("<"+kind+" />\n") + "<Name />\n" + f.scriptName() + "\n" + emptyScript + "\n<ScriptRepeatInterval>0</ScriptRepeatInterval>"
	return `<Page Id="0">` + indented(1, content) + "\n</Page>"
}

// keyText returns a hard key with its own actions, or one that uses the key of
// the system activity.
func keyText(number int, own bool) string {
	content := fmt.Sprintf("<KeyID>%d</KeyID>\n", number)
	if own {
		content += "<NoPunchThrough />\n<HardKey>" + indented(1, emptyList+"\n<ScriptName />\n"+emptyScript) + "\n</HardKey>"
	} else {
		content += "<HardKey />"
	}
	return `<Key Id="0">` + indented(1, content) + "\n</Key>"
}

// newActivity returns an activity with one page. The kind is the text of an
// element.
func (f *File) newActivity(kind, page, name string, keys []string) *Activity {
	content := kind + "\n<Name />"
	if i := slices.IndexFunc(f.Activities, func(a *Activity) bool { return a.Kind == "Home" }); i >= 0 && f.extended() {
		content += "\n<ProntoType>" + escaper.Replace(f.Activities[i].ProntoType.Value) + "</ProntoType>"
	}
	if f.Version != "5.0" {
		content += "\n<Includes />"
	}
	if page != "System" { // It has no list in real files.
		content += "\n" + emptyList
	}
	content += "\n<Pages>" + indented(1, f.pageText(page)) + "\n</Pages>"
	if len(keys) > 0 {
		content += "\n<Keys>" + indented(1, strings.Join(keys, "\n")) + "\n</Keys>"
	}
	content += "\n<ScriptName />\n" + emptyScript

	a := &Activity{Record: newRecord(f.part(f.Root, 2, `<Activity Id="0">`+indented(1, content)+"\n</Activity>"))}
	d := &decoder{file: f}
	a.Pages, _ = readTable[Page](d, a.Element, "Pages", "Page")
	d.activity(a)
	a.ID, a.Name.Value, a.Pages[0].ID = f.newID("Activity"), name, f.newID("Page")
	if a.ListID != "" {
		a.ListID = f.newID("ActionList")
	}
	return a
}

// AddActivity adds an activity with one page at the end. Its hard keys use those
// of the system activity.
func (f *File) AddActivity(name string) (*Activity, []func()) {
	var keys, ids []string
	for _, a := range f.Activities {
		for _, k := range a.Keys {
			if a.Kind == "System" && k.Kind == KeyHard {
				keys, ids = append(keys, keyText(k.KeyID.Value, false)), append(ids, k.ID)
			}
		}
	}
	a := f.newActivity("<Normal />", "Normal", name, keys)
	a.Pages[0].Name.Value = "New page"
	for n, k := range a.Keys {
		k.ID = ids[n]
	}
	var undo []func()
	insert(&undo, &f.Activities, len(f.Activities), a)
	return a, undo
}

// CannotAddPage says why an activity cannot get a page, or returns an empty
// string.
func (f *File) CannotAddPage(a *Activity) string {
	if a.Kind == "System" {
		return "the system activity can have only one page"
	}
	return ""
}

// AddPage adds an empty page at the end of an activity.
func (f *File) AddPage(a *Activity, name string) (*Page, []func()) {
	kind := "Normal"
	if a.Kind == "Macros" {
		kind = "Macro"
	}
	p := &Page{Record: newRecord(f.part(a.Element, 2, f.pageText(kind)))}
	(&decoder{file: f}).page(p)
	p.ID, p.Name.Value = f.newID("Page"), name
	var undo []func()
	insert(&undo, &a.Pages, len(a.Pages), p)
	return p, undo
}

// AddItem adds an ItemButton or an ItemPanel on top of the other items.
func (f *File) AddItem(p *Page, kind, name string) (*Item, []func()) {
	i := (&decoder{file: f}).item(f.part(p.Element, 2, f.itemText(kind)))
	i.ID, i.Label.Text.Value = f.newID("Item"), name
	if i.ListID != "" {
		i.ListID = f.newID("ActionList")
	}
	var undo []func()
	insert(&undo, &p.Items, len(p.Items), i)
	return i, undo
}

// fixed reports whether an activity must keep its place.
func (a *Activity) fixed() bool { return slices.Contains([]string{"System", "Home", "Macros"}, a.Kind) }

// MoveActivity gives an activity another index in the file. The system, home and
// macro activities stay where they are, and the others stay after them.
func (f *File) MoveActivity(a *Activity, to int) []func() {
	var undo []func()
	if !a.fixed() {
		for n, other := range f.Activities {
			if other.fixed() {
				to = max(to, n+1)
			}
		}
		move(&undo, &f.Activities, a, to)
	}
	return undo
}

// MovePage gives a page another index in its activity.
func (f *File) MovePage(a *Activity, p *Page, to int) []func() {
	var undo []func()
	move(&undo, &a.Pages, p, to)
	return undo
}

// Holder returns the list that holds an item: that of the page or that of a group
// on it. It returns nil for an item that is not on the page.
func (p *Page) Holder(i *Item) *[]*Item { return holder(&p.Items, i) }

func holder(list *[]*Item, i *Item) *[]*Item {
	if slices.Contains(*list, i) {
		return list
	}
	for _, group := range *list {
		if found := holder(&group.Items, i); found != nil {
			return found
		}
	}
	return nil
}

// MoveItem gives an item another index in the list that holds it.
func (f *File) MoveItem(p *Page, i *Item, to int) []func() {
	var undo []func()
	if list := p.Holder(i); list != nil {
		move(&undo, list, i, to)
	}
	return undo
}

// OrderItems puts items of one list in a new order. Each other item of the list
// keeps its place.
func (f *File) OrderItems(p *Page, items []*Item) []func() {
	var undo []func()
	if len(items) == 0 {
		return nil
	}
	list := p.Holder(items[0])
	if list == nil {
		return nil
	}
	ordered, next := slices.Clone(*list), 0
	for n, i := range ordered {
		if slices.Contains(items, i) {
			ordered[n] = items[next]
			next++
		}
	}
	if next != len(items) {
		return nil // They are in more than one list.
	}
	alter(&undo, list)
	*list = ordered
	return undo
}

// copier copies the records of one part. The images, devices and functions stay
// shared.
type copier struct {
	file    *File
	lists   map[string]*copiedList // By the old id.
	made    map[any]any            // The new activity or page of each old one.
	actions []*Action
	foreign bool // The old records are in another file, so no list can stay shared.
}

// copiedList keeps the new ids, because a linked button has the same list as its
// key.
type copiedList struct {
	id  string
	ids map[string]string
}

func (f *File) copier() *copier {
	return &copier{file: f, lists: map[string]*copiedList{}, made: map[any]any{}}
}

func each[T any](list []*T, copied func(*T) *T) []*T {
	var all []*T
	for _, r := range list {
		all = append(all, copied(r))
	}
	return all
}

func (c *copier) activity(old *Activity) *Activity {
	a := *old
	a.ID = c.file.newID("Activity")
	c.made[old] = &a
	a.Libraries = each(old.Libraries, func(old *Library) *Library {
		l := *old
		if l.ID != "" { // In real files, no two activities have an entry with the same id.
			l.ID = c.file.newID("Script")
		}
		return &l
	})
	// The keys come first, because a linked button follows its key.
	a.Keys = each(old.Keys, func(old *Key) *Key {
		k := *old
		k.ListID, k.Actions = c.list(old.ListID, old.Actions)
		return &k
	})
	a.ListID, a.Actions = c.list(old.ListID, old.Actions)
	a.Pages = each(old.Pages, c.page)
	return &a
}

func (c *copier) page(old *Page) *Page {
	p := *old
	p.ID = c.file.newID("Page")
	c.made[old] = &p
	p.Items = each(old.Items, c.item)
	return &p
}

func (c *copier) item(old *Item) *Item {
	i := *old
	i.ID = c.file.newID("Item")
	// A linked button without its key in the copied part keeps the list.
	if !old.Linked.Value || c.foreign || c.lists[old.ListID] != nil {
		i.ListID, i.Actions = c.list(old.ListID, old.Actions)
	}
	i.Items = each(old.Items, c.item)
	return &i
}

func (c *copier) list(id string, actions []*Action) (string, []*Action) {
	if id == "" {
		return "", actions
	}
	l := c.lists[id]
	if l == nil {
		l = &copiedList{c.file.newID("ActionList"), map[string]string{}}
		c.lists[id] = l
	}
	return l.id, each(actions, func(a *Action) *Action { return c.action(a, l.ids, "") })
}

func (c *copier) action(old *Action, ids map[string]string, within string) *Action {
	if old == nil {
		return nil
	}
	a := *old
	newID := func(key string) string {
		if ids[key] == "" {
			ids[key] = c.file.newID(actionID)
		}
		return ids[key]
	}
	a.ID = newID(within + old.ID)
	if old.delayID != "" {
		a.delayID = newID("Delay " + old.delayID)
	}
	a.Start, a.End = c.action(old.Start, ids, "Start "), c.action(old.End, ids, "End ")
	c.actions = append(c.actions, &a)
	return &a
}

// link points the copied jumps to the copies of their targets.
func (c *copier) link() {
	for _, a := range c.actions {
		if made, ok := c.made[a.Activity.Target]; ok {
			a.Activity.Target = made.(*Activity)
		}
		if made, ok := c.made[a.Page.Target]; ok {
			a.Page.Target = made.(*Page)
		}
	}
}

// CopyActivity puts a copy after an activity.
func (f *File) CopyActivity(a *Activity) (*Activity, []func()) {
	c := f.copier()
	n := c.activity(a)
	c.link()
	var undo []func()
	insert(&undo, &f.Activities, slices.Index(f.Activities, a)+1, n)
	return n, undo
}

// CopyPage puts a copy after a page.
func (f *File) CopyPage(a *Activity, p *Page) (*Page, []func()) {
	c := f.copier()
	n := c.page(p)
	c.link()
	var undo []func()
	insert(&undo, &a.Pages, slices.Index(a.Pages, p)+1, n)
	return n, undo
}

// CopyItem puts a copy after each item, also in the group that holds the item.
func (f *File) CopyItem(p *Page, items ...*Item) ([]*Item, []func()) {
	var undo []func()
	copies := each(items, f.copier().item)
	for n, i := range items {
		if list := p.Holder(i); list != nil {
			insert(&undo, list, slices.Index(*list, i)+1, copies[n])
		}
	}
	return copies, undo
}

// CloneItems returns copies of items that are in no activity, for PasteItems. No
// edit of the file changes them.
func (f *File) CloneItems(items []*Item) []*Item {
	copies := each(items, f.copier().item)
	for n, i := range items {
		for _, a := range f.Activities {
			if slices.ContainsFunc(a.Pages, func(p *Page) bool { return p.Holder(i) != nil }) {
				copies[n].from = a
			}
		}
	}
	return copies
}

// CannotPaste says why the items from CloneItems cannot go into an activity, or
// returns an empty string.
func (f *File) CannotPaste(a *Activity, items []*Item) string {
	if slices.ContainsFunc(items, func(i *Item) bool { return i.from != a && hasLink(i) }) {
		return "a button with a link to a key must stay in its activity"
	}
	return ""
}

// PasteItems puts copies of the items from CloneItems on top of a page. It leaves
// out each jump whose target is no longer in the file, and returns the number of
// them.
func (f *File) PasteItems(p *Page, items []*Item) (pasted []*Item, left int, undo []func()) {
	lost := func(a *Action) bool {
		to := a.Activity.Target
		return to != nil && (!slices.Contains(f.Activities, to) || a.Page.Target != nil && !slices.Contains(to.Pages, a.Page.Target))
	}
	pasted = each(items, f.copier().item)
	var check func(items []*Item)
	check = func(items []*Item) {
		for _, i := range items {
			n := len(i.Actions)
			i.Actions = slices.DeleteFunc(slices.Clone(i.Actions), lost)
			left += n - len(i.Actions)
			// The undo of a new image took it out of the table.
			for _, r := range append([]Ref[Image]{i.Pressed, i.DefaultImage}, i.Images...) {
				if r.Target != nil {
					f.include(&undo, r.Target)
				}
			}
			check(i.Items)
		}
	}
	check(pasted)
	insert(&undo, &p.Items, len(p.Items), pasted...)
	return pasted, left, undo
}

// DeleteActivity deletes an activity and each action that Uses names.
func (f *File) DeleteActivity(a *Activity) []func() {
	var undo []func()
	without(&undo, &f.Activities, a)
	f.removeUses(&undo, a)
	return undo
}

// DeletePage deletes a page and each action that Uses names.
func (f *File) DeletePage(a *Activity, p *Page) []func() {
	var undo []func()
	without(&undo, &a.Pages, p)
	f.removeUses(&undo, p)
	return undo
}

// DeleteItem deletes an item. No action refers to an item.
func (f *File) DeleteItem(p *Page, i *Item) []func() {
	var undo []func()
	if list := p.Holder(i); list != nil {
		without(&undo, list, i)
	}
	return undo
}

// needs reports whether a jump has the activity or the page as its target.
func (a *Action) needs(part any) bool {
	return a.Activity.Target != nil && any(a.Activity.Target) == part || a.Page.Target != nil && any(a.Page.Target) == part
}

func (f *File) removeUses(undo *[]func(), part any) {
	needs := func(a *Action) bool { return a.needs(part) }
	remove := func(list *[]*Action) {
		if slices.ContainsFunc(*list, needs) {
			alter(undo, list)
			*list = slices.DeleteFunc(slices.Clone(*list), needs)
		}
	}
	for _, a := range f.Activities {
		remove(&a.Actions)
		for _, k := range a.Keys {
			remove(&k.Actions)
		}
	}
	for i := range f.items() {
		remove(&i.Actions)
	}
}

// items goes through all items, also those in groups.
func (f *File) items() func(yield func(*Item) bool) {
	return func(yield func(*Item) bool) {
		var walk func(items []*Item) bool
		walk = func(items []*Item) bool {
			for _, i := range items {
				if !yield(i) || !walk(i.Items) {
					return false
				}
			}
			return true
		}
		for _, a := range f.Activities {
			for _, p := range a.Pages {
				if !walk(p.Items) {
					return
				}
			}
		}
	}
}

// Uses returns the actions outside an activity or a page that its deletion
// removes. Each entry has the control of the action as its Object.
func (f *File) Uses(part any) []ccf.Diagnostic {
	var uses []ccf.Diagnostic
	c := &checker{use: func(o owner, a *Action) {
		if a.needs(part) && (o.page == nil || any(o.page) != part) {
			uses = append(uses, ccf.Diagnostic{
				Severity: ccf.Warning, Object: o.object, Path: o.path, Message: fmt.Sprintf("Action %d uses it.", o.action),
			})
		}
	}}
	for _, a := range f.Activities {
		if any(a) != part {
			c.activity(a)
		}
	}
	return uses
}

const (
	needed  = "the remote needs it"
	unknown = "it has a part that Prontosaurus does not know"
)

// CannotDelete says why an activity, a page or an item cannot be deleted. It
// returns an empty string for one that can.
func (f *File) CannotDelete(part any) string {
	switch part := part.(type) {
	case *Activity:
		if part.fixed() {
			return needed
		}
	case *Page:
		if !slices.Contains([]string{"", "Normal", "Macro", "Overlay"}, part.Kind) {
			return needed
		}
		for _, a := range f.Activities {
			if len(a.Pages) == 1 && a.Pages[0] == part {
				return "it is the only page of its activity"
			}
		}
	case *Item:
		return part.holdsSystem()
	default:
		return "Prontosaurus cannot add or remove one in this kind of file"
	}
	return ""
}

func hasUnknown(i *Item) bool { return i.Kind == "" || slices.ContainsFunc(i.Items, hasUnknown) }

// holdsSystem says which content of an item must stay.
func (i *Item) holdsSystem() string {
	switch i.Kind {
	case "":
		return unknown
	case ItemSystem:
		return "it has a system function"
	}
	for _, c := range i.Items {
		if why := c.holdsSystem(); why != "" {
			return why
		}
	}
	return ""
}

// CannotCopy says why an activity, a page or an item cannot be copied, as
// CannotDelete does.
func (f *File) CannotCopy(part any) string {
	switch part := part.(type) {
	case *Activity:
		if part.Kind != "Normal" {
			return "a remote can have only one activity of this kind"
		}
		for _, p := range part.Pages {
			if why := f.CannotCopy(p); why != "" {
				return why
			}
		}
	case *Page:
		for _, a := range f.Activities {
			if why := f.CannotAddPage(a); why != "" && slices.Contains(a.Pages, part) {
				return why
			}
		}
		if !slices.Contains([]string{"", "Normal", "Macro"}, part.Kind) {
			return "Prontosaurus cannot add a page of this kind"
		}
		if slices.ContainsFunc(part.Items, hasUnknown) {
			return unknown
		}
	case *Item:
		if part.Kind == ItemGroup {
			return "Prontosaurus cannot add a group"
		}
		return part.holdsSystem()
	default:
		return f.CannotDelete(part)
	}
	return ""
}

// screens has the size of the screen for each File.Type.
var screens = map[string]Size{
	"9300": {240, 320}, "9400": {240, 320}, "9600": {640, 480}, "9800": {640, 480}, "TSW9500": {320, 240},
}

// Screen returns the size of the screen that an activity was designed for.
func (f *File) Screen(a *Activity) Size {
	own := a.ProntoType.Value
	return cmp.Or(screens[own], screens[strings.TrimPrefix(own, "TSU")], screens[f.Type])
}

// CannotArrange says why the pages of an activity cannot get another layout, or
// returns an empty string.
func (f *File) CannotArrange(a *Activity) string {
	if a.Kind != "Macros" && f.Screen(a) != screens[f.Type] { // The macros have no screen.
		return "the activity was designed for a remote with another screen"
	}
	return ""
}
