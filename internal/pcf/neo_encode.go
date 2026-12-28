package pcf

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/archive"
)

// neoReadOnly is ReadOnly for the dialect.
func (f *File) neoReadOnly() string {
	for _, table := range []string{"Bitmaps", "SegHeaders"} {
		if f.Root.Child(table) == nil {
			return "it has no " + table + " table"
		}
	}
	for n, d := range f.Devices {
		if d.Element != nil && (neoType(d.Element) == neoStartDevice) != (n == 0) {
			return "its start device is not the first one, or there is more than one"
		}
	}
	// This also finds data that is outside the members.
	if data, err := archive.Replace(f.Archive, nil, nil, nil); err != nil || !bytes.Equal(data, f.Archive) {
		return "its archive has a form that Prontosaurus cannot write without a loss"
	}
	return ""
}

// neoSection returns the name of the section of a record.
func neoSection(r any) string {
	switch r.(type) {
	case *Bitmap:
		return "Bitmaps"
	case *Settings:
		return "ExtendedData"
	case *Action:
		return "Actions"
	case *ActionList:
		return "ActionLists"
	case *String:
		return "Labels"
	case *Item, *Key:
		return "Items"
	case *Page:
		return "Pages"
	}
	return "Modules"
}

func (w *writer) refuse(format string, args ...any) {
	w.err = cmp.Or(w.err, fmt.Errorf(format, args...))
}

func (w *writer) encodeNEO() ([]byte, error) {
	f := w.file
	items := newTable("item", f.Items)
	for _, k := range f.Keys {
		items.kept[k.Element] = true
	}
	w.tables = map[string]*table{
		"Bitmaps":      newTable("bitmap", f.Bitmaps),
		"ExtendedData": newTable("extdata", f.Settings),
		"Actions":      newTable("action", f.Actions),
		"ActionLists":  newTable("actionlist", f.ActionLists),
		"Labels":       newTable("label", f.Strings),
		"Items":        items,
		"Pages":        newTable("page", f.Pages),
		"Modules":      newTable("module", f.Devices),
	}
	for _, t := range w.tables {
		t.last = slices.Max(append([]int{0}, f.foreign...))
	}
	line := map[*Element]int{} // Where the line of the section of a record starts.
	for _, e := range f.Root.Children {
		t := w.tables[e.Name]
		if t == nil {
			continue
		}
		at := f.lineStart(e)
		var gone []*Element
		for _, r := range e.Children {
			if r.Name != t.record {
				continue
			}
			line[r] = at
			// A deleted record counts too, so its id gets no second meaning.
			id, _ := strconv.Atoi(r.Attr("id"))
			t.last = max(t.last, id)
			if !t.kept[r] {
				gone = append(gone, r)
			}
		}
		// A new image needs the only section of the images.
		if len(gone) > 0 && len(gone) == len(e.Children) && e.Name != "Bitmaps" && f.between(e, e.Content) == "" {
			w.Cut(e, f.Root.Content.Offset)
			continue
		}
		for _, r := range gone {
			w.Cut(r, e.Content.Offset)
		}
	}

	w.pages = map[*Item]*Page{}
	for _, p := range f.Pages {
		for _, i := range p.Items {
			w.pages[i.Target] = p
		}
	}
	// A record can refer to a later one, so all ids come before the texts.
	end := f.Root.Content.Offset + f.Root.Content.Length
	if e := f.Root.Child("SegHeaders"); e != nil { // A file without it is read-only.
		end = f.lineStart(e)
	}
	w.each(line, end, w.number)
	w.each(line, end, w.write)
	if w.added != "" { // One insertion, because <Bitmaps/> accepts only one.
		e := f.Root.Child("Bitmaps")
		at := e.Content.Offset
		if n := len(e.Children); n > 0 {
			at = e.Children[n-1].Offset + e.Children[n-1].Length
		}
		w.Insert(e, at, w.added)
	}

	home := f.Home.Target
	// An iPronto file has no devicemodule.
	if home != nil && home.Element != nil && f.FirstDevice.Target != nil && (!f.ipronto() || f.neoRoot().Child("devicemodule") != nil) {
		old := ""
		if next := home.Element.Child("next"); next != nil {
			old = next.Attr("id")
		}
		if old != strconv.Itoa(refID(w, f.FirstDevice, "Modules")) {
			w.eol = f.layout("\n\t\t\t\t")
			setRef(w, f.neoRoot(), "devicemodule", f.FirstDevice, "Modules")
		}
	}
	for name, t := range w.tables {
		if t.last > math.MaxInt32 {
			w.refuse("the %s table has no free id", name)
		}
	}
	if w.err != nil {
		return nil, w.err
	}
	return w.apply(Span{Length: len(f.XML)})
}

// lineStart returns the offset of the tabs before an element.
func (f *File) lineStart(e *Element) int {
	at := e.Offset
	for f.source[at-1] == '\t' { // A root element comes before.
		at--
	}
	return at
}

// between returns the text of a range that is outside the children of an element,
// without white space. It can be a comment.
func (f *File) between(e *Element, s Span) string {
	at, end := s.Offset, s.Offset+s.Length
	var text strings.Builder
	for _, c := range e.Children {
		if c.Offset >= at && c.Offset < end {
			text.Write(f.source[at:c.Offset])
			at = c.Offset + c.Length
		}
	}
	text.Write(f.source[at:end])
	return squeeze(text.String())
}

// each visits every record once, and each one after the records that it owns.
// The offset is the place of a new record: directly before the section of the
// record that uses it, or at the end for a new device.
func (w *writer) each(line map[*Element]int, end int, visit func(r any, at int)) {
	f := w.file
	seen := map[any]bool{}
	var walk func(r any, at int)
	walk = func(r any, at int) {
		if seen[r] {
			return
		}
		seen[r] = true
		if e := r.(interface{ base() *Record }).base().Element; e != nil {
			at = line[e]
		}
		contents(r, func(c any) { walk(c, at) })
		visit(r, at)
	}
	for _, d := range f.Devices {
		if d.Element != nil {
			walk(d, end)
			continue
		}
		visit(neoComment("Start"), end)
		walk(d, end)
		visit(neoComment("End"), end)
	}
	for _, r := range f.owners() { // The file can hold records that no device uses.
		walk(r, end)
	}
	for _, s := range f.Settings {
		walk(s, end)
	}
	for _, s := range f.Strings {
		walk(s, end)
	}
	for _, b := range f.Bitmaps {
		walk(b, end)
	}
}

// neoComment stands for a comment of the vendor editor around a device.
type neoComment string

// number gives a new record its id.
func (w *writer) number(r any, _ int) {
	b, ok := r.(interface{ base() *Record })
	if !ok || b.base().Element != nil {
		return
	}
	t := w.tables[neoSection(r)]
	id := t.last + 1
	if image, ok := r.(*Bitmap); ok {
		// An image of another file stays as it is, also when it is larger than the page.
		if err := w.file.checkNEOBitmap(image.Member.Data); err != nil && image.from == nil {
			w.err = cmp.Or(w.err, err)
		}
		id, _ = w.newImage(image, id)
	}
	t.last = id
	w.ids[r] = id
}

// write patches a record of the file, or puts a new one in its place.
func (w *writer) write(r any, at int) {
	f := w.file
	if c, ok := r.(neoComment); ok {
		text := "<!--  " + string(c) + " of Module -->\n"
		if c == "End" {
			text += "\n"
		}
		w.Patch(Span{Offset: at}, f.layout(text))
		return
	}
	b := r.(interface{ base() *Record }).base()
	if b.Element != nil {
		w.neoRecord(r, b.Element)
		return
	}
	id := w.ids[r]
	section := neoSection(r)
	record := w.tables[section].record
	text := ""
	a, isAction := r.(*Action)
	copied := b.from != nil && (!isAction || !a.edited)
	switch {
	case copied:
		text = w.fromText(r, b.from, id)
	case isAction:
		text = f.neoActionContent(a, w.neoIDs(a))
	default:
		switch r := r.(type) {
		case *String:
			w.checkLabel(r.Raw.Value)
			text = "\n\t\t\t\t<type>15</type>\n\t\t\t\t" + neoLabelText(r.Raw.Value)
		case *ActionList:
			w.checkList(r, 0)
			for _, a := range r.Actions {
				text += "\n\t\t\t" + refText(w, "action", a, "Actions")
			}
		case *Bitmap:
			text = "\n\t\t\t\t<type>1800</type>\n\t\t\t\t<data>" + neoImagePath(r, id) + "</data>"
		default:
			w.refuse("a new record of the %s table has no text to start from", section)
		}
		text = f.layout(text + "\n\t\t\t")
	}
	if isAction && text == "" {
		w.refuse("a new action has no text to start from")
	}
	if !copied {
		text = fmt.Sprintf(`<%s id="%d">%s</%[1]s>`, record, id, text)
	}
	if section == "Bitmaps" {
		w.added += f.layout("\n\t\t\t") + text
		return
	}
	w.Patch(Span{Offset: at}, f.layout("\t\t<"+section+">\n\t\t\t")+text+f.layout("\n\t\t</"+section+">\n"))
}

func neoImagePath(b *Bitmap, id int) string {
	return fmt.Sprintf(`.\Bitmaps\Bitmap_id%d.%s`, id, b.extension())
}

func (w *writer) checkLabel(raw []byte) {
	if len(raw) > neoMaxLabel {
		w.refuse("a label can have only %d characters", neoMaxLabel)
	}
}

// checkList refuses a list that an edit made too long. A file can have a long one.
func (w *writer) checkList(l *ActionList, old int) {
	if len(l.Actions) > max(neoMaxActions, old) {
		w.refuse("a control can have only %d actions", neoMaxActions)
	}
}

// neoLabelText returns the content of a label as the vendor editor writes it.
func neoLabelText(raw []byte) string {
	if text := escape(raw); !strings.ContainsAny(text, ` \`) {
		return "<chars>" + text + "</chars>"
	}
	var all []string
	for _, c := range raw {
		all = append(all, fmt.Sprintf("<extended_char>%d</extended_char>", c))
	}
	return strings.Join(all, "\n\t\t\t\t")
}

// neoRecord patches the text e of a record. It writes only what differs.
func (w *writer) neoRecord(r any, e *Element) {
	f := w.file
	w.eol = f.layout("\n\t\t\t\t")
	switch r := r.(type) {
	case *Bitmap:
		if r.Element == nil {
			w.value(e, "data", neoImagePath(r, w.ids[r]))
		}
	case *String:
		old := &String{Record: Record{Element: e}}
		(&decoder{}).neoLabel(old)
		if !bytes.Equal(old.Raw.Value, r.Raw.Value) {
			w.checkLabel(r.Raw.Value)
			w.neoLabel(e, r.Raw.Value)
		}
	case *Item:
		w.neoItem(r, e)
	case *Key:
		setRef(w, e, "actionlist", r.ActionList, "ActionLists")
		setRef(w, e, "label", r.Label, "Labels")
	case *Page:
		if r.Hidden.Value {
			w.refuse("this kind of file cannot hide a page")
		}
		if n := len(r.Items); f.ipronto() && n > max(iprontoMaxItems, count(e, "item")) {
			w.refuse("a page can have only %d controls", iprontoMaxItems)
		}
		setRef(w, e, "name", r.Name, "Labels")
		setRefs(w, e, "item", r.Items, "Items")
		setRef(w, e, "next", r.Next, "Pages")
	case *Device:
		switch {
		case e.Child("Hidden") != nil && f.ipronto():
			w.hidden(e, r.Hidden.Value)
		case r.Hidden.Value:
			w.refuse("this file cannot hide the device")
		}
		// Exactly one device can be the watch device, so a copy is not.
		if f.ipronto() && r.Element == nil && isWatchDevice(e) {
			w.value(e, "watchdevice", "0")
		}
		next := r.Next
		if r == f.Home.Target {
			next = f.FirstDevice
		}
		setRef(w, e, "name", r.Name, "Labels")
		setRef(w, e, "firstpage", r.FirstPage, "Pages")
		setRef(w, e, "next", next, "Modules")
		setRef(w, e, "extdata", r.Settings, "ExtendedData")
		setRefs(w, e, "key", r.Keys, "Items")
	case *Settings:
		if r.Channel.Value != "" || r.Extender.Value != "" {
			w.refuse("this kind of file has no radio settings")
		}
	case *ActionList:
		w.checkList(r, count(e, "action"))
		w.eol = f.layout("\n\t\t\t")
		setRefs(w, e, "action", r.Actions, "Actions")
	case *Action:
		if r.edited {
			text := f.neoActionContent(r, w.neoIDs(r))
			if text == "" {
				w.refuse("an action has no target")
			}
			if squeeze(text) != squeeze(f.text(e.Content)) {
				w.Patch(e.Content, text)
			}
			return
		}
		switch r.Kind {
		case ActionButtonAlias, ActionJump, ActionKeyAlias:
			setRef(w, e, "moduleptr", r.Device, "Modules")
			setRef(w, e, "pageptr", w.neoPage(r), "Pages")
			setRef(w, e, "buttonptr", r.Button, "Items")
		}
	}
}

func count(e *Element, name string) int {
	n := 0
	for _, c := range e.Children {
		if c.Name == name {
			n++
		}
	}
	return n
}

func (w *writer) neoLabel(e *Element, raw []byte) {
	f := w.file
	text := f.layout(neoLabelText(raw))
	var old []*Element
	for _, c := range e.Children {
		if c.Name == "chars" || c.Name == "extended_char" {
			old = append(old, c)
		} else if len(old) > 0 {
			w.refuse("a label holds the unknown element %.100q", c.Name)
			return
		}
	}
	if len(old) == 0 {
		w.add(e, "chars", text)
		return
	}
	last := old[len(old)-1]
	s := Span{Offset: old[0].Offset, Length: last.Offset + last.Length - old[0].Offset}
	if f.between(e, s) != "" {
		w.refuse("a label holds a comment between its characters")
		return
	}
	w.Patch(s, text)
}

func (w *writer) neoItem(r *Item, e *Element) {
	ipronto, top := w.file.ipronto(), w.file.Variant.top()
	switch {
	case r.Kind == "":
		return
	case r.Kind == ItemButton, r.Kind == ItemPanel && ipronto:
	default:
		w.refuse("a page of this file cannot have this kind of control")
		return
	}
	if r.TextAlignment.Value != "" {
		w.refuse("this kind of file has no text alignment")
	}
	old := &Item{Record: Record{Element: e}}
	(&decoder{variant: w.file.Variant}).neoItem(old)
	number := func(name string, old, now int) {
		if old != now {
			w.value(e, name, strconv.Itoa(now))
		}
	}
	for _, c := range []struct {
		name     string
		old, now Color
	}{
		{"color_normal", old.BGColor.Value, r.BGColor.Value},
		{"color_txt_normal", old.TextColor.Value, r.TextColor.Value},
		{"color_pressed", old.BGColorPressed.Value, r.BGColorPressed.Value},
		{"color_txt_pressed", old.TextColorPressed.Value, r.TextColorPressed.Value},
	} {
		if ipronto {
			switch name := c.name + "_RGB"; {
			case c.old == c.now:
			case e.Child(name) == nil: // A panel has no pressed colours.
				w.refuse("a control has no %s", name)
			default:
				w.value(e, name, fmt.Sprintf("%d %d %d", c.now.R, c.now.G, c.now.B))
			}
			continue
		}
		now := slices.Index(neoGreys, c.now)
		if now < 0 {
			w.refuse("a ProntoNEO file has only 4 greys")
			continue
		}
		number(c.name, slices.Index(neoGreys, c.old), now)
	}
	switch font := slices.Index(neoFonts, r.Font.Value); {
	case ipronto && r.Font.Value == old.Font.Value: // It can be one that the vendor editor does not have.
	case ipronto && !slices.Contains(iprontoFonts, r.Font.Value):
		w.refuse("an iPronto file has only fonts of 8 to 20 points in steps of 2")
	case ipronto:
		number("font", old.Font.Value.Size, r.Font.Value.Size)
	case font < 0:
		w.refuse("a ProntoNEO file has only fonts of 8, 10 and 12 points")
	default:
		number("font", slices.Index(neoFonts, old.Font.Value), font)
	}
	number("position_x", old.Position.Value.X, r.Position.Value.X)
	number("position_y", old.Position.Value.Y+top, r.Position.Value.Y+top)
	number("dimension_width", old.Size.Value.Width, r.Size.Value.Width)
	number("dimension_height", old.Size.Value.Height, r.Size.Value.Height)
	if r.Kind == ItemPanel {
		var image Ref[Bitmap]
		if len(r.Bitmaps) > 0 {
			image = r.Bitmaps[0]
		}
		w.neoImage(e, "bitmap_normal", image)
	} else {
		w.neoImage(e, "bitmap_normal", r.BitmapNormal)
		w.neoImage(e, "bitmap_pressed", r.BitmapPressed)
	}
	setRef(w, e, "label", r.Label, "Labels")
	setRef(w, e, "actionlist", r.ActionList, "ActionLists")
}

// neoImage is setRef for an image. An iPronto control has its images directly after
// its colours, and a ProntoNEO one after its size.
func (w *writer) neoImage(e *Element, name string, r Ref[Bitmap]) {
	if !w.file.ipronto() || e.Child(name) != nil || r.Target == nil {
		setRef(w, e, name, r, "Bitmaps")
		return
	}
	at := e.Content.Offset
	for _, c := range e.Children {
		if c.Name == "type" || strings.HasPrefix(c.Name, "color_") || c.Name == "bitmap_normal" && name == "bitmap_pressed" {
			at = c.Offset + c.Length
		}
	}
	w.Insert(e, at, w.eol+refText(w, name, Ref[Bitmap]{Target: r.Target}, "Bitmaps"))
}

// neoPage returns the page of a jump, or the page that holds the button of a new
// button alias.
func (w *writer) neoPage(a *Action) Ref[Page] {
	if a.Kind != ActionButtonAlias || a.Element != nil && !a.edited {
		return a.Page
	}
	p := w.pages[a.Button.Target]
	if p == nil {
		w.refuse("a button that an action uses is not on a page")
	}
	return Ref[Page]{Target: p}
}

// neoIDs are the ids of the targets of an action.
type neoIDs struct{ device, page, button int }

func (w *writer) neoIDs(a *Action) neoIDs {
	switch a.Kind { // A delay can still have the device of the action before it.
	case ActionButtonAlias:
		return neoIDs{refID(w, a.Device, "Modules"), refID(w, w.neoPage(a), "Pages"), refID(w, a.Button, "Items")}
	case ActionJump:
		return neoIDs{device: refID(w, a.Device, "Modules"), page: refID(w, a.Page, "Pages")}
	case ActionKeyAlias:
		return neoIDs{device: refID(w, a.Device, "Modules")}
	}
	return neoIDs{}
}

// neoActionContent is actionContent for the dialect. It has the comments of the
// vendor editor.
func (f *File) neoActionContent(a *Action, ids neoIDs) string {
	device := fmt.Sprintf(`<moduleptr id="%d"/>`, ids.device)
	page := fmt.Sprintf(`<pageptr id="%d"/>`, ids.page)
	var lines []string
	switch {
	case a.Kind == ActionDelay:
		lines = []string{"<type>0A07</type>", "<!-- Action Delay! -->", fmt.Sprintf("<duration>%d</duration>", a.Delay.Value)}
	case a.Device.Target == nil:
		return ""
	case a.Kind == ActionButtonAlias && a.Button.Target != nil:
		lines = []string{"<type>0D05</type>", "<!-- Action Button Alias! -->", device, page, fmt.Sprintf(`<buttonptr id="%d"/>`, ids.button)}
	case a.Kind == ActionJump && a.Page.Target != nil:
		lines = []string{"<type>0D0A</type>", "<!-- Action Jump Alias! -->", device, page}
	case a.Kind == ActionKeyAlias:
		lines = []string{"<type>0D06</type>", "<!-- Action Hardkey Alias! -->", device, fmt.Sprintf(`<keyid id="%d"/>`, a.KeyID.Value)}
	default:
		return ""
	}
	return f.layout("\n\t\t\t\t" + strings.Join(lines, "\n\t\t\t\t") + "\n\t\t\t")
}

var errNoRecord = errors.New("an action or a control refers to a part that is not in the file")
