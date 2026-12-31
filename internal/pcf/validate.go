package pcf

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// Validate reports the links and images that are missing or damaged. Each
// diagnostic has the control that refers to the target as its Object, or nil
// for the whole file.
func (f *File) Validate() []ccf.Diagnostic {
	c := &checker{placed: map[any]bool{}}
	c.file(f)
	return c.diagnostics
}

// owner is the control that a diagnostic names.
type owner struct {
	object any
	path   string
	place  string // The same in plain words.
	page   *Page  // The page that contains the control, if any.
	action int    // The number of the action, from 1, or 0.
	list   int    // 1 for the actions at the end of a timer, or 0.
}

// maxLabel keeps a path short when a damaged file has a very long name.
const maxLabel = 64

// child uses the id when the control has no name, because many buttons show
// only an image.
func (o owner) child(object any, kind string, name Ref[String], id int) owner {
	label, text := fmt.Sprintf("%s %d", kind, id), ""
	if name.Target != nil && len(name.Target.Raw.Value) > 0 {
		start := *name.Target // Many controls can use one very long name.
		start.Raw.Value = start.Raw.Value[:min(len(start.Raw.Value), 1024)]
		text = start.Text()
		label = fmt.Sprintf("%s %.*q", kind, maxLabel, text)
	}
	if o.path != "" {
		label = o.path + " > " + label
	}
	return owner{object: object, path: label, place: ccf.PlaceIn(o.place, plain(kind), int64(id), text), page: o.page}
}

// maxDiagnostics limits the memory for a hostile file.
const maxDiagnostics = 1000

type checker struct {
	diagnostics []ccf.Diagnostic
	// counts has a number for each severity, so that many warnings cannot hide a
	// fault, which prevents a save.
	counts [ccf.Fault + 1]int
	// placed holds each record that the walk has checked, so a shared record
	// has the path of its first owner.
	placed map[any]bool
	// use gets each action of each control, also when controls share a list.
	use   func(o owner, n int, a *Action)
	neo   bool // The file has the ProntoNEO dialect.
	pro41 bool // The file has version 4.1.
	size  Size // The area for the controls of a page.
}

const goodCopy = "Open a good copy of the file."

// report takes the problem and the correction in plain words, and then the
// technical detail.
func (c *checker) report(s ccf.Severity, o owner, text, fix, format string, args ...any) {
	if c.counts[s]++; c.counts[s] > maxDiagnostics+1 {
		return
	}
	if c.counts[s] > maxDiagnostics {
		o = owner{path: "file", place: ccf.WholeFile}
		text, fix = "The file has more problems than the list shows.", goodCopy
		format, args = "The file has more than %d problems.", []any{maxDiagnostics}
	}
	d := ccf.Diagnostic{
		Severity: s, Object: o.object, Path: o.path, Message: fmt.Sprintf(format, args...),
		Text: text, Fix: fix, Place: o.place, Key: o.list, Action: o.action,
	}
	if o.action > 0 {
		d.Place = fmt.Sprintf("%s, action %d", o.place, o.action)
	}
	if o.page != nil { // A nil page in Within would not be nil.
		d.Within = o.page
	}
	c.diagnostics = append(c.diagnostics, d)
}

// plain returns the words of the window for a kind of record.
func plain(kind string) string {
	switch kind {
	case "string":
		return "name"
	case "bitmap":
		return "image"
	case "item":
		return "control"
	case "key":
		return "hard key"
	case "IR code":
		return "infrared code"
	}
	return kind
}

// first reports whether this is the first visit to the record.
func (c *checker) first(record any) bool {
	seen := c.placed[record]
	c.placed[record] = true
	return !seen
}

func link[T any](c *checker, o owner, target string, r Ref[T]) {
	if r.Element != nil && r.Target == nil {
		word, article := plain(target), "a"
		if strings.ContainsAny(word[:1], "aiou") {
			article = "an"
		}
		text, fix := fmt.Sprintf("It uses %s %s that is not in the file.", article, word), "Delete this item, or open a good copy of the file."
		switch o.object.(type) {
		case nil:
			text, fix = fmt.Sprintf("The file uses %s %s that is not there.", article, word), goodCopy
		case *Key, *Timer: // Nobody can delete them.
			fix = goodCopy
		}
		c.report(ccf.Fault, o, text, fix, "It refers to %s %d, which does not exist. Choose another %s.", target, r.ID, target)
	}
}

func (c *checker) file(f *File) {
	c.neo, c.pro41, c.size = f.neo(), f.pro41(), f.PageSize()
	if f.ipronto() {
		c.size.Width++ // The images of the vendor editor for a full page have one more pixel.
	}
	file := owner{path: "file", place: ccf.WholeFile}
	for _, root := range []struct {
		name string
		ref  Ref[Device]
	}{{"system device", f.SystemDevice}, {"home device", f.Home}, {"first device", f.FirstDevice}} {
		if root.ref.Target == nil && (!c.neo || root.name != "system device") {
			c.report(ccf.Fault, file, "The file has no "+root.name+".", goodCopy, "The %s does not exist. Open a good copy.", root.name)
		}
	}
	link(c, file, "template device", f.TemplateDevice)
	link(c, file, "timer", f.FirstTimer)
	for _, name := range f.extenders {
		link(c, file, "string", name)
	}
	if f.CFReadOnly.Value {
		c.report(ccf.Warning, file, "The file has a read-only mark.", ccf.NoFix+" You can edit the file here, and a save keeps the mark.",
			"It has a read-only mark (CFReadOnly). You can edit it here, and a save keeps the mark.")
	}

	for _, d := range f.Devices {
		c.device(d)
	}
	for _, t := range f.Timers {
		o := owner{}.child(t, "timer", t.Label, t.ID)
		link(c, o, "string", t.Label)
		c.list(o, t.Start)
		o.list = 1
		c.list(o, t.Stop)
	}
	// The file can hold records that no device uses.
	for _, p := range f.Pages {
		c.page(owner{}, p)
	}
	for _, i := range f.Items {
		c.item(owner{}, i)
	}
	for _, k := range f.Keys {
		c.key(owner{}, k)
	}
	for _, l := range f.ActionLists {
		if !c.placed[l] {
			c.list(owner{}.child(l, "action list", Ref[String]{}, l.ID), Ref[ActionList]{Target: l})
		}
	}
	for _, a := range f.Actions {
		if !c.placed[a] {
			c.action(owner{}.child(a, "action", Ref[String]{}, a.ID), a.ID, a)
		}
	}
	used := map[*Member]bool{}
	for _, b := range f.images { // A save leaves out the images of deleted records.
		used[b.Member] = true
	}
	for _, b := range f.Bitmaps {
		used[b.Member] = true
		if !c.placed[b] {
			c.bitmap(owner{}.child(b, "bitmap", Ref[String]{}, b.ID), Ref[Bitmap]{Target: b})
		}
	}
	slices.SortFunc(f.damaged, func(a, b *Member) int { return cmp.Compare(a.Name, b.Name) })
	for _, m := range f.damaged {
		if !used[m] {
			c.report(ccf.Fault, file, "A part of the file is damaged.", goodCopy, "The archive member %q is damaged: %v.", m.Name, m.Err)
		}
	}
}

func (c *checker) device(d *Device) {
	o := owner{}.child(d, "device", d.Name, d.ID)
	link(c, o, "string", d.Name)
	link(c, o, "device", d.Next)
	if d.Settings.Element != nil && d.Settings.Target == nil {
		// A vendor editor wrote a file with this problem.
		c.report(ccf.Warning, o, "The settings of this device are not in the file.", ccf.NoFix+" A save keeps the device as it is.",
			"It refers to device settings %d, which do not exist.", d.Settings.ID)
	}
	c.list(o, d.ActionList)
	for _, k := range d.Keys {
		link(c, o, "key", k)
		if k.Target != nil {
			c.key(o, k.Target)
		}
	}
	link(c, o, "page", d.FirstPage)
	if c.pro41 && d.FirstPage.Element == nil && d.FirstPage.Target == nil {
		c.report(ccf.Warning, o, "This device has no page.", "Add a page to the device, or delete the device.", "It has no first page.")
	}
	// The device that placed a page also placed the pages after it.
	for p := d.FirstPage.Target; p != nil && !c.placed[p]; p = p.Next.Target {
		c.page(o, p)
	}
}

func (c *checker) key(parent owner, k *Key) {
	if !c.first(k) {
		return
	}
	kind := "key"
	switch k.Kind {
	case KeyFirm:
		kind = "firm key"
	case KeyHard:
		kind = "hard key"
	}
	o := parent.child(k, kind, k.Label, k.KeyID.Value)
	link(c, o, "string", k.Label)
	c.list(o, k.ActionList)
}

func (c *checker) page(parent owner, p *Page) {
	if !c.first(p) {
		return
	}
	o := parent.child(p, "page", p.Name, p.ID)
	o.page = p
	link(c, o, "string", p.Name)
	link(c, o, "page", p.Next)
	c.items(o, p.Items)
}

func (c *checker) items(o owner, items []Ref[Item]) {
	for _, i := range items {
		link(c, o, "item", i)
		if i.Target != nil {
			c.item(o, i.Target)
		}
	}
}

func (c *checker) item(parent owner, i *Item) {
	if !c.first(i) {
		return
	}
	kind := "item"
	switch i.Kind {
	case ItemButton:
		kind = "button"
	case ItemPanel:
		kind = "panel"
	case ItemStatus:
		kind = "status field"
	case ItemFrame:
		kind = "frame"
	}
	o := parent.child(i, kind, i.Label, i.ID)
	if i.Kind == "" {
		c.report(ccf.Warning, o, "Prontosaurus does not know the kind of this control.", ccf.NoFix+" A save keeps the control.", "Its kind is unknown.")
	}
	if at, size := i.Position.Value, i.Size.Value; c.neo && i.Kind != "" &&
		(at.X < 0 || at.Y < 0 || at.X+size.Width > c.size.Width || at.Y+size.Height > c.size.Height) {
		c.report(ccf.Warning, o, "A part of this control is outside the page.", "Move the control, or make it smaller.",
			"It is outside the page of %d x %d.", c.size.Width, c.size.Height)
	}
	link(c, o, "string", i.Label)
	c.bitmap(o, i.BitmapNormal)
	c.bitmap(o, i.BitmapPressed)
	for _, b := range i.Bitmaps {
		c.bitmap(o, b)
	}
	c.list(o, i.ActionList)
	c.items(o, i.Items)
}

// bitmap reports a bad image for each control that uses it.
func (c *checker) bitmap(o owner, r Ref[Bitmap]) {
	link(c, o, "bitmap", r)
	if r.Target == nil {
		return
	}
	b := r.Target
	c.placed[b] = true
	if !b.checked { // An edit cannot change an image, and it is slow to decode.
		_, b.problem = b.Image()
		b.checked = true
	}
	if b.problem != nil {
		c.report(ccf.Fault, o, "An image of this item is missing or damaged.", "Choose another image, or open a good copy of the file.",
			"Bitmap %d: %v. Choose another image.", b.ID, b.problem)
	}
}

func (c *checker) list(o owner, r Ref[ActionList]) {
	link(c, o, "action list", r)
	if r.Target == nil {
		return
	}
	if c.use != nil {
		for n, a := range r.Target.Actions {
			c.use(o, n+1, a.Target)
		}
	}
	if !c.first(r.Target) {
		return
	}
	for n, a := range r.Target.Actions {
		at := o
		at.action = n + 1
		link(c, at, "action", a)
		if a.Target != nil && c.first(a.Target) {
			c.action(at, n+1, a.Target)
		}
	}
}

func (c *checker) action(o owner, n int, a *Action) {
	number := cmp.Or(o.action, a.ID) // No list holds an action without a number.
	missing := func(target string) {
		word := plain(target)
		c.report(ccf.Fault, o, fmt.Sprintf("The %s of action %d is not in the file.", word, number), fmt.Sprintf("Choose another %s, or delete the action.", word),
			"Action %d points to a %s that does not exist. Choose another %s or remove the action.", n, target, target)
	}
	link(c, o, "string", a.Name)
	for _, s := range a.Texts {
		link(c, o, "string", s)
	}
	switch a.Kind {
	case ActionIRCode:
		switch {
		case a.Code.Value != "":
		case c.neo, c.pro41: // A real file has one.
			c.report(ccf.Warning, o, fmt.Sprintf("Action %d has no infrared code.", number), ccf.NoFix+" A save keeps the action.",
				"Action %d has no IR code.", n)
		default:
			missing("IR code")
		}
	case ActionDatabaseCode:
		if a.Settings.Target == nil && !c.neo {
			missing("code database")
		}
	case ActionButtonAlias, ActionJump, ActionKeyAlias:
		if a.Device.Target == nil {
			missing("device")
			return
		}
		switch {
		case a.Kind == ActionButtonAlias && a.Button.Target != nil && a.Button.Target.Kind == "":
			c.report(ccf.Warning, o, fmt.Sprintf("Prontosaurus does not know what action %d presses.", number), ccf.NoFix+" A save keeps the action.",
				"Action %d points to a control of an unknown kind.", n)
		case a.Kind == ActionButtonAlias && (a.Button.Target == nil || a.Button.Target.Kind != ItemButton):
			missing("button")
		case a.Kind == ActionJump && a.Page.Target == nil:
			missing("page")
		case a.Kind == ActionKeyAlias && a.Key() == nil && c.neo: // Real files have the number 0.
			c.report(ccf.Warning, o, fmt.Sprintf("The hard key of action %d is not known.", number), "Choose another hard key, or delete the action.",
				"Action %d points to the key %d, which its device does not have.", n, a.KeyID.Value)
		case a.Kind == ActionKeyAlias && a.Key() == nil:
			missing("key")
		}
	case "":
		if a.Kept != "" {
			return
		}
		c.report(ccf.Warning, o, fmt.Sprintf("Prontosaurus does not know what action %d does.", number), ccf.NoFix+" A save keeps the action.",
			"Action %d has an unknown kind.", n)
	}
}
