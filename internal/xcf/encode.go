package xcf

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/wimpysworld/Prontosaurus/internal/archive"
	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// Save writes the configuration to path. It replaces an existing file only
// after it has read back and checked a complete copy in the same directory.
func (f *File) Save(path string, known []byte) error {
	data, err := f.Encode()
	if err != nil {
		return err
	}
	return ccf.WriteChecked(path, data, known, func(data []byte) error {
		_, err := Decode(data)
		return err
	})
}

// Encode returns the archive with the edits. Without an edit, it returns the
// original archive.
//
// It patches the stored XML and refuses an edit that would lose a part that the
// model does not know, or that it cannot write. It writes nothing in
// ControlPanelSettings.
func (f *File) Encode() ([]byte, error) {
	text, err := f.encodeXML()
	if err != nil {
		return nil, err
	}
	deleted, added := f.changedMembers()
	if bytes.Equal(text, f.XML) {
		if len(deleted)+len(added) == 0 {
			return bytes.Clone(f.Archive), nil
		}
		text = nil // This keeps the stored bytes of ConfigEdit.xml.
	}
	if reason := f.ReadOnly(); reason != "" {
		return nil, fmt.Errorf("xcf: the file is read-only, because %s", reason)
	}
	return archive.Replace(f.Archive, text, deleted, added)
}

// Full says why Encode cannot write the file with a new part or image, or
// returns nil.
func (f *File) Full() error {
	_, err := f.encodeXML()
	return err
}

// encodeXML reads the text again and compares the records, so no edit is lost
// without an error.
func (f *File) encodeXML() ([]byte, error) {
	w := &writer{Patcher: archive.Patcher{Source: f.source}, file: f}
	w.records()
	if w.err != nil {
		return nil, fmt.Errorf("xcf: %w", w.err)
	}
	text, err := w.Apply(Span{Length: len(f.XML)})
	if err != nil {
		return nil, fmt.Errorf("xcf: %w", err)
	}

	size := len(text)
	for key, m := range f.Members {
		if key != archive.XMLName {
			size += len(m.Data)
		}
	}
	switch {
	case len(f.Members) > archive.MaxMembers:
		return nil, fmt.Errorf("xcf: the file has no space for it, because it can have only %d images", archive.MaxMembers-1)
	case len(text) > archive.MaxXMLSize || size > archive.MaxTotalSize:
		return nil, fmt.Errorf("xcf: the file has no space for it, because its content can have only %d MiB", archive.MaxTotalSize>>20)
	}

	written := &File{Type: f.Type, Version: f.Version, XML: text, Members: f.Members}
	if err := written.read(); err != nil {
		return nil, err
	}
	for _, pair := range [][2]any{
		{f.Images, written.Images}, {f.Extenders, written.Extenders}, {f.Devices, written.Devices}, {f.Activities, written.Activities},
	} {
		if !equal(reflect.ValueOf(pair[0]), reflect.ValueOf(pair[1])) {
			return nil, errors.New("xcf: the file cannot hold one of the edits")
		}
	}
	return text, nil
}

// equal compares two records, and also the ids of their targets. The places in
// the XML can differ.
func equal(a, b reflect.Value) bool {
	switch a.Kind() {
	case reflect.Pointer:
		switch a.Interface().(type) {
		case *Element:
			return true
		case *Member:
			return a.Pointer() == b.Pointer()
		}
		return a.IsNil() == b.IsNil() && (a.IsNil() || equal(a.Elem(), b.Elem()))
	case reflect.Slice:
		if a.Len() != b.Len() {
			return false
		}
		for n := range a.Len() {
			if !equal(a.Index(n), b.Index(n)) {
				return false
			}
		}
		return true
	case reflect.Struct:
		switch x := a.Interface().(type) {
		case Span:
			return true
		case Script: // Its line ends count.
			if x.Body.Value != b.Interface().(Script).Body.Value {
				return false
			}
		case interface{ target() (string, bool) }:
			id, found := x.target()
			other, otherFound := b.Interface().(interface{ target() (string, bool) }).target()
			return id == other && found == otherFound
		}
		for n := range a.NumField() {
			if a.Type().Field(n).IsExported() && !equal(a.Field(n), b.Field(n)) {
				return false
			}
		}
		return true
	case reflect.String:
		x, y := lines(a.String()), lines(b.String())
		return x == y || x == "" && y == " " // An empty symbol has a space.
	}
	return a.Equal(b)
}

type writer struct {
	archive.Patcher // Of File.source.

	file *File
	err  error // The first refused edit.
}

// fail must not get text of the file. The element can be nil.
func (w *writer) fail(e *Element, name, reason string) {
	if w.err != nil {
		return
	}
	offset := 0
	if e != nil {
		offset = e.Offset
	}
	w.err = &FormatError{Offset: offset, Element: name, Reason: reason}
}

func (w *writer) records() {
	stored := children(w.file.Root, "Images", "Image")
	for n, e := range stored {
		if n >= len(w.file.Images) || w.file.Images[n].Element != e {
			w.fail(e, e.Name, "an image of the file must keep its record")
			return
		}
	}
	list(w, w.file.Root, "Images", "Image", w.file.Images, func(*Element, *Image) {})
	list(w, w.file.Root, "Extenders", "Extender", w.file.Extenders, func(*Element, *Extender) {})
	list(w, w.file.Root, "Devices", "Device", w.file.Devices, func(e *Element, d *Device) {
		w.text(e, "Brand", d.Brand.Value)
		w.text(e, "DeviceType", d.DeviceType.Value)
		w.text(e, "Model", d.Model.Value)
		refer(w, e, "ExtenderId", d.Extender)
		w.port(d)
		list(w, e, "Functions", "Function", d.Functions, func(*Element, *Function) {})
	})
	list(w, w.file.Root, "Activities", "Activity", w.file.Activities, w.activity)
}

func (w *writer) port(d *Device) {
	e := child(d.Element, "ExtenderPort")
	if e == nil {
		return // The comparison in encodeXML then refuses a new port.
	}
	if old, _ := strconv.Atoi(e.Attr("Number")); old == d.Port {
		return
	}
	if lowest, highest := d.Ports(); d.Port < lowest || d.Port > highest {
		w.fail(e, e.Name, "the device cannot have this port")
		return
	}
	start := Span{Offset: e.Offset, Length: e.Content.Offset - e.Offset}
	w.Patch(start, w.attribute(e, w.stored(start), "Number", strconv.Itoa(d.Port)))
}

func (w *writer) activity(e *Element, a *Activity) {
	w.text(e, "Name", a.Name.Value)
	w.script(e, a.Script)
	w.libraries(a)
	w.actions(e, a.ListID, a.Actions)
	list(w, e, "Pages", "Page", a.Pages, w.page)
	list(w, e, "Keys", "Key", a.Keys, w.key)
	w.image(e, "BackgroundImageId", a.Background)
}

func (w *writer) page(e *Element, p *Page) {
	w.text(e, "Name", p.Name.Value)
	w.flag(e, "Hidden", p.Hidden)
	w.script(e, p.Script)
	list(w, e, "Items", "Item", p.Items, w.item)
}

func (w *writer) item(record *Element, i *Item) {
	e := record.Child(i.Kind)
	w.look(e, i.Look)
	w.image(e, "DefaultImageId", i.DefaultImage)
	w.script(e, i.Script)
	w.actions(e, i.ListID, i.Actions)
	if i.Kind == ItemGroup { // Another kind can have a group beside it, which Decode does not read.
		list(w, record, ItemGroup, "Item", i.Items, w.item)
	}
}

func (w *writer) key(record *Element, k *Key) {
	e := record.Child(k.Kind)
	w.look(e, k.Look)
	w.script(e, k.Script)
	w.actions(e, k.ListID, k.Actions)
}

func (w *writer) action(e *Element, a *Action) {
	switch a.Kind {
	case ActionFunction:
		refer(w, e, "DeviceId", a.Device)
		refer(w, e, "FunctionId", a.Function)
		w.text(e, "LastValidFunctionName", a.LastFunction.Value)
	case ActionJump:
		refer(w, e, "ActivityId", a.Activity)
		refer(w, e, "PageId", a.Page)
	case ActionDelay:
		if old, _ := strconv.Atoi(e.Text); old != a.Delay.Value {
			w.content(e, strconv.Itoa(a.Delay.Value))
		}
	case ActionRelay:
		refer(w, e, "ExtenderId", a.Extender)
	case ActionChannelMacro: // A copy has other ids.
		refer(w, e, "DeviceId", a.Device)
		for _, part := range []struct {
			name string
			a    *Action
		}{{"Start", a.Start}, {"End", a.End}} {
			if f := child(child(e, part.name), ActionFunction); f != nil && part.a != nil {
				if p := w.record(f, part.a.ID, func() { w.action(f, part.a) }); p.changed {
					w.Patch(f.Span, p.text)
				}
			}
		}
		if delay := child(e, "Delay"); delay != nil {
			w.setID(delay, a.delayID)
		}
	}
}

// piece is the text of one record.
type piece struct {
	from    *Element
	text    string
	changed bool // Without a change, the text is empty.
}

// record returns the text of a record, which starts from a stored one or from the
// text of a new part. Two records can start from the same text.
func (w *writer) record(e *Element, id string, fill func()) piece {
	if e == nil {
		w.fail(nil, "document", "a new record did not come from an operation of this package")
		return piece{}
	}
	outer := w.Patches
	w.Patches = nil
	fill()
	inner := w.Patches
	p := piece{from: e, changed: len(inner) > 0 || id != "" && id != e.Attr("Id")}
	if p.changed {
		text, err := w.Apply(e.Span)
		if err != nil {
			w.fail(e, e.Name, "two edits change the same text")
		}
		p.text = string(text)
		if id != "" && id != e.Attr("Id") {
			p.text = w.attribute(e, p.text, "Id", id)
		}
	}
	w.Patches = outer
	return p
}

func pieces[T any, P recorder[T]](w *writer, records []*T, fill func(*Element, *T)) []piece {
	all := make([]piece, len(records))
	for n, r := range records {
		b := P(r).base()
		all[n] = w.record(b.Element, b.ID, func() { fill(b.Element, r) })
	}
	return all
}

// list writes the records of a list in the parent. When their order did not
// change, it only patches those that did.
func list[T any, P recorder[T]](w *writer, parent *Element, name, record string, records []*T, fill func(*Element, *T)) {
	lists, stored := elements(parent, name), children(parent, name, record)
	all := pieces[T, P](w, records, fill)
	switch {
	case w.inPlace(stored, all) || !w.canChange(parent, name):
	case len(lists) == 0:
		w.insert(parent, name, element("<"+name, name, w.join(w.newLine(parent)+"  ", all)))
	default:
		w.rewrite(lists[0], stored, all)
	}
}

func (w *writer) actions(parent *Element, id string, actions []*Action) {
	const name = "ActionList"
	e := child(parent, name)
	switch {
	case e != nil:
		p := w.record(e, id, func() {
			if all := pieces(w, actions, w.action); !w.inPlace(e.Children, all) {
				w.rewrite(e, e.Children, all)
			}
		})
		if p.changed {
			w.Patch(e.Span, p.text)
		}
	case id != "" && w.canChange(parent, name):
		start := w.attribute(parent, `<ActionList Id=""`, "Id", id)
		w.insert(parent, name, element(start, name, w.join(w.newLine(parent)+"  ", pieces(w, actions, w.action))))
	}
}

// inPlace patches the records and returns true when the list has the same ones as
// before.
func (w *writer) inPlace(stored []*Element, all []piece) bool {
	if !slices.EqualFunc(stored, all, func(e *Element, p piece) bool { return e == p.from }) {
		return false
	}
	for _, p := range all {
		if p.changed {
			w.Patch(p.from.Span, p.text)
		}
	}
	return true
}

// rewrite replaces the content of a list, and refuses one with an unknown part.
func (w *writer) rewrite(e *Element, stored []*Element, all []piece) {
	at := e.Content.Offset
	plain := len(e.Children) == len(stored)
	for _, c := range e.Children {
		plain = plain && strings.TrimSpace(w.stored(Span{Offset: at, Length: c.Offset - at})) == ""
		at = c.Offset + c.Length
	}
	if !plain || strings.TrimSpace(w.stored(Span{Offset: at, Length: e.Content.Offset + e.Content.Length - at})) != "" {
		w.fail(e, e.Name, "the list has a part that Prontosaurus does not know")
		return
	}
	w.replace(e, w.join(w.newLine(e), all))
}

// join returns the content of a list. The line end has the indent of the list. A
// stored record keeps its own indent.
func (w *writer) join(newLine string, all []piece) string {
	if len(all) == 0 {
		return ""
	}
	var b strings.Builder
	for _, p := range all {
		b.WriteString(newLine + "  ")
		if p.changed || p.from == nil {
			b.WriteString(p.text)
		} else {
			b.WriteString(w.stored(p.from.Span))
		}
	}
	return b.String() + newLine
}

var attributes = map[string]*regexp.Regexp{
	"Id":     regexp.MustCompile(`^<[^>]*?\sId\s*=\s*("[^"]*"|'[^']*')`),
	"Number": regexp.MustCompile(`^<[^>]*?\sNumber\s*=\s*("[^"]*"|'[^']*')`),
}

// attribute changes an attribute in the start tag that a text starts with.
func (w *writer) attribute(e *Element, text, name, value string) string {
	at := attributes[name].FindStringSubmatchIndex(text)
	if at == nil {
		w.fail(e, e.Name, "the record has no "+name)
		return text
	}
	return text[:at[2]] + `"` + strings.ReplaceAll(escaper.Replace(value), `"`, "&quot;") + `"` + text[at[3]:]
}

// setID gives a part of a record another id.
func (w *writer) setID(e *Element, id string) {
	if id != e.Attr("Id") {
		start := Span{Offset: e.Offset, Length: e.Content.Offset - e.Offset}
		w.Patch(start, w.attribute(e, w.stored(start), "Id", id))
	}
}

// refer writes a reference. A zero Ref removes it.
func refer[T any, P recorder[T]](w *writer, parent *Element, name string, r Ref[T]) {
	id, _ := r.target()
	e, old := child(parent, name), ""
	if e != nil {
		old = strings.TrimSpace(e.Text)
	}
	switch {
	case id == old:
	case id != "":
		w.value(parent, name, escaper.Replace(id))
	case w.canChange(parent, name):
		w.remove(parent, e)
	}
}

// look patches the appearance of an item or a firm key. Patches at one offset keep
// the order of the calls, so the calls have the order of real files.
func (w *writer) look(e *Element, l Look) {
	set(w, e, "Position", l.Position.Value, parsePoint, func(p Point) string { return fmt.Sprintf("%d %d", p.X, p.Y) })
	set(w, e, "Dimension", l.Size.Value, parseSize, func(s Size) string { return fmt.Sprintf("%d %d", s.Width, s.Height) })
	set(w, e, "BackgroundColor", l.Background.Value, parseColor, formatColor)
	set(w, e, "BackgroundColorPressed", l.BackgroundPressed.Value, parseColor, formatColor)
	w.images(e, "ImageId", elements(e, "ImageId"), l.Images)
	w.flag(e, "Transparent", l.Transparent)
	w.image(e, "ImagePressedId", l.Pressed)

	label := child(e, "Label")
	font := child(label, "Font")
	set(w, font, "FontSize", l.Label.FontSize.Value, strconv.Atoi, strconv.Itoa)
	w.fontStyle(font, l.Label.FontStyle.Value)
	w.text(label, "Symbol", l.Label.Symbol.Value)
	w.text(label, "Text", l.Label.Text.Value)
	set(w, label, "UsesSymbol", l.Label.UsesSymbol.Value, strconv.ParseBool, strconv.FormatBool)
	set(w, label, "TextColor", l.Label.Color.Value, parseColor, formatColor)
	set(w, label, "TextAlignment", l.Label.Alignment.Value, parseText, formatAlignment)
}

func formatColor(c Color) string { return fmt.Sprintf("%d %d %d", c.R, c.G, c.B) }

// formatAlignment returns an empty string for a value that no real file has.
func formatAlignment(s string) string {
	switch s {
	case "Top Left", "Top Center", "Middle Left", "Middle Center", "Middle Right", "Bottom Left", "Bottom Center":
		return s
	}
	return ""
}

// elements returns the children with a name. The parent can be nil.
func elements(parent *Element, name string) []*Element {
	var found []*Element
	if parent != nil {
		for _, c := range parent.Children {
			if c.Name == name {
				found = append(found, c)
			}
		}
	}
	return found
}

// child returns the first child with a name, or nil. The parent can be nil.
func child(parent *Element, name string) *Element {
	if parent == nil {
		return nil
	}
	return parent.Child(name)
}

// set writes a value that differs from the stored one. An absent value counts as
// the zero value, as in the model.
func set[T comparable](w *writer, parent *Element, name string, v T, parse func(string) (T, error), format func(T) string) {
	var old T
	if e := child(parent, name); e != nil {
		old, _ = parse(e.Text) // Decode has checked it.
	}
	if v == old {
		return
	}
	text := format(v)
	if back, err := parse(text); text == "" || err != nil || back != v {
		w.fail(parent, name, "the file cannot hold the new value")
		return
	}
	w.value(parent, name, text)
}

func (w *writer) text(parent *Element, name, v string) {
	old := ""
	if e := child(parent, name); e != nil {
		old = lines(e.Text)
	}
	if v = lines(v); v == old {
		return
	}
	if v == "" && name == "Symbol" {
		v = " " // Real files have this form for no symbol.
	}
	if !permitted(v) {
		w.fail(parent, name, "the new text has a character that XML does not permit")
		return
	}
	w.value(parent, name, escaper.Replace(v))
}

// lines gives all line ends the form that an XML parser returns.
func lines(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

var escaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\n", "\r\n")

// permitted reports whether XML 1.0 can hold the text.
func permitted(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsFunc(s, func(r rune) bool {
		return r < ' ' && r != '\t' && r != '\n' || r == 0xfffe || r == 0xffff
	})
}

// canChange refuses an edit in a place where it is not certain what the vendor
// editors read.
func (w *writer) canChange(parent *Element, name string) bool {
	switch {
	case parent == nil || !slices.Contains(known[parent.Name], name):
		w.fail(parent, name, "this record cannot have the value")
	case selfClosed(parent):
		w.fail(parent, name, "the record that the value belongs to is empty")
	case len(elements(parent, name)) > 1 && parent.Name != ItemSystem: // It can have several images.
		w.fail(parent, name, "the record has the value more than once")
	default:
		return true
	}
	return false
}

// value takes text with its escapes.
func (w *writer) value(parent *Element, name, text string) {
	if !w.canChange(parent, name) {
		return
	}
	if e := parent.Child(name); e != nil {
		w.content(e, text)
	} else {
		w.add(parent, name, text)
	}
}

func selfClosed(e *Element) bool { return e.Content.Offset == e.Offset+e.Length }

func (w *writer) stored(s Span) string { return string(w.Source[s.Offset : s.Offset+s.Length]) }

// onlyText refuses to replace a comment or an element inside a value.
func (w *writer) onlyText(e *Element) bool {
	if strings.Contains(w.stored(e.Content), "<") {
		w.fail(e, e.Name, "the value has a part that Prontosaurus does not know")
		return false
	}
	return true
}

func (w *writer) content(e *Element, text string) {
	if w.onlyText(e) {
		w.replace(e, text)
	}
}

// replace changes the content and keeps the attributes. An element without content
// has the form <Name />.
func (w *writer) replace(e *Element, content string) {
	if !selfClosed(e) && content != "" {
		w.Patch(e.Content, content)
		return
	}
	start := w.stored(Span{Offset: e.Offset, Length: e.Content.Offset - e.Offset})
	start = strings.TrimRight(strings.TrimSuffix(strings.TrimSuffix(start, ">"), "/"), " \t\r\n")
	w.Patch(e.Span, element(start, e.Name, content))
}

// element returns the text of an element. The start has no end mark.
func element(start, name, content string) string {
	if content == "" {
		return start + " />"
	}
	return start + ">" + content + "</" + name + ">"
}

func (w *writer) add(parent *Element, name, content string) {
	w.insert(parent, name, element("<"+name, name, content))
}

// insert puts the text of a new element in its place in the parent.
func (w *writer) insert(parent *Element, name, text string) {
	order := known[parent.Name]
	at := parent.Content.Offset
	for _, c := range parent.Children {
		if i := slices.Index(order, c.Name); i >= 0 && i <= slices.Index(order, name) {
			at = c.Offset + c.Length
		}
	}
	w.Patch(Span{Offset: at}, w.newLine(parent)+"  "+text)
}

// newLine returns a line end with the indent of an element.
func (f *File) newLine(e *Element) string {
	before := f.source[:e.Offset]
	return "\r\n" + string(before[len(bytes.TrimRight(before, " \t")):])
}

func (w *writer) newLine(e *Element) string { return w.file.newLine(e) }

func (w *writer) remove(parent, e *Element) {
	if len(e.Attrs) > 0 {
		w.fail(e, e.Name, "the value has a part that Prontosaurus does not know")
	} else if w.onlyText(e) {
		w.Cut(e, parent.Content.Offset)
	}
}

// flag writes a value that is true when its element is present.
func (w *writer) flag(parent *Element, name string, v bool) {
	e := child(parent, name)
	if (e != nil) == v || !w.canChange(parent, name) {
		return
	}
	if v {
		w.add(parent, name, "")
	} else {
		w.remove(parent, e)
	}
}

var plainStyle = regexp.MustCompile(`^(\s*<(Bold|Italic)\s*/>)*\s*$`)

func (w *writer) fontStyle(font *Element, v string) {
	const name = "FontStyle"
	var old []string
	e := child(font, name)
	if e != nil {
		for _, c := range e.Children {
			old = append(old, c.Name)
		}
	}
	styles := strings.Fields(v)
	if slices.Equal(styles, old) || !w.canChange(font, name) {
		return
	}
	if e == nil || !plainStyle.MatchString(w.stored(e.Content)) {
		w.fail(font, name, "the value has a part that Prontosaurus does not know")
		return
	}
	content := ""
	for _, s := range styles {
		if !slices.Contains(known[name], s) {
			w.fail(font, name, "the file cannot hold the new value")
			return
		}
		content += w.newLine(e) + "  <" + s + " />"
	}
	if content != "" {
		content += w.newLine(e)
	}
	w.replace(e, content)
}

// image writes a reference to one image. A zero Ref removes it.
func (w *writer) image(parent *Element, name string, r Ref[Image]) {
	old := elements(parent, name)
	var refs []Ref[Image]
	if r != (Ref[Image]{}) {
		refs = append(refs, r)
	}
	w.images(parent, name, old[:min(len(old), 1)], refs)
}

// images writes the references in the places of the old ones.
func (w *writer) images(parent *Element, name string, old []*Element, refs []Ref[Image]) {
	for n, r := range refs {
		id := r.ID
		if r.Target != nil {
			id = r.Target.ID
		}
		if n < len(old) && strings.TrimSpace(old[n].Text) == id {
			continue
		}
		if !w.canChange(parent, name) {
			return
		}
		switch {
		case !slices.Contains(w.file.Images, r.Target):
			w.fail(parent, name, "the new image is not in the file")
		case n < len(old):
			w.content(old[n], id)
		default:
			w.add(parent, name, id)
		}
	}
	for _, e := range old[min(len(refs), len(old)):] {
		if w.canChange(parent, name) {
			w.remove(parent, e)
		}
	}
}
