package xcf

import (
	"bytes"
	"fmt"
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
// model does not know. It writes nothing in ControlPanelSettings.
func (f *File) Encode() ([]byte, error) {
	w := &writer{Patcher: archive.Patcher{Source: f.XML}, file: f}
	w.records()
	if w.err != nil {
		return nil, fmt.Errorf("xcf: %w", w.err)
	}
	text, err := w.Apply(Span{Length: len(f.XML)})
	if err != nil {
		return nil, fmt.Errorf("xcf: %w", err)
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

type writer struct {
	archive.Patcher // Of File.XML.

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
	for _, d := range w.file.Devices {
		w.text(d.Element, "Brand", d.Brand.Value)
		w.text(d.Element, "DeviceType", d.DeviceType.Value)
		w.text(d.Element, "Model", d.Model.Value)
	}
	for _, a := range w.file.Activities {
		w.text(a.Element, "Name", a.Name.Value)
		w.script(a.Element, a.Script)
		w.libraries(a)
		for _, p := range a.Pages {
			w.text(p.Element, "Name", p.Name.Value)
			w.flag(p.Element, "Hidden", p.Hidden)
			w.script(p.Element, p.Script)
			w.items(p.Items)
		}
		for _, k := range a.Keys {
			w.look(k.Element.Child(k.Kind), k.Look)
			w.script(k.Element.Child(k.Kind), k.Script)
		}
	}
}

func (w *writer) items(items []*Item) {
	for _, i := range items {
		e := i.Element.Child(i.Kind)
		w.look(e, i.Look)
		w.image(e, "DefaultImageId", i.DefaultImage)
		w.script(e, i.Script)
		w.items(i.Items)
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

// add puts a new element in its place in the parent.
func (w *writer) add(parent *Element, name, content string) {
	order := known[parent.Name]
	at := parent.Content.Offset
	for _, c := range parent.Children {
		if i := slices.Index(order, c.Name); i >= 0 && i <= slices.Index(order, name) {
			at = c.Offset + c.Length
		}
	}
	w.Patch(Span{Offset: at}, w.newLine(parent)+"  "+element("<"+name, name, content))
}

// newLine returns a line end with the indent of an element.
func (w *writer) newLine(e *Element) string {
	before := w.Source[:e.Offset]
	return "\r\n" + string(before[len(bytes.TrimRight(before, " \t")):])
}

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
