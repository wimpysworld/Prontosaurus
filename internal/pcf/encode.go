package pcf

import (
	"archive/zip"
	"bytes"
	"cmp"
	"compress/flate"
	"errors"
	"fmt"
	"hash/crc32"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// Save writes the configuration to path. It replaces an existing file only
// after it has read back and checked a complete copy in the same directory.
func (f *File) Save(path string) error {
	data, err := f.Encode()
	if err != nil {
		return err
	}
	return ccf.WriteChecked(path, data, func(data []byte) error {
		saved, err := Decode(data)
		if err != nil {
			return err
		}
		_, err = saved.Encode()
		return err
	})
}

// Encode returns the archive with the edits, or a *ccf.ValidationError. Without
// an edit, it returns the original archive.
func (f *File) Encode() ([]byte, error) {
	var faults []ccf.Diagnostic
	for _, d := range f.Validate() {
		if d.Severity == ccf.Fault {
			faults = append(faults, d)
		}
	}
	if len(faults) > 0 {
		return nil, &ccf.ValidationError{Faults: faults}
	}
	w := &writer{file: f, ids: map[any]int{}, tables: map[string]*table{}, eol: "\n"}
	if 2*bytes.Count(f.XML, []byte("\r\n")) > bytes.Count(f.XML, []byte("\n")) {
		w.eol = "\r\n"
	}
	text, err := w.encode()
	if err != nil {
		return nil, err
	}
	if bytes.Equal(text, f.XML) {
		return bytes.Clone(f.Archive), nil
	}
	if reason := f.ReadOnly(); reason != "" {
		return nil, fmt.Errorf("the file is read-only, because %s", reason)
	}
	return f.archive(text)
}

// archive returns the archive with another ConfigEdit.xml, or with the original
// one when text is nil.
func (f *File) archive(text []byte) ([]byte, error) {
	r, err := zip.NewReader(bytes.NewReader(f.Archive), int64(len(f.Archive)))
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return nil, err
	}
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for _, m := range r.File {
		if text == nil || memberKey(strings.TrimPrefix(m.Name, "/")) != xmlName {
			if err := w.Copy(m); err != nil {
				return nil, err
			}
			continue
		}
		var packed bytes.Buffer
		c, err := flate.NewWriter(&packed, flate.DefaultCompression)
		if err != nil {
			return nil, err
		}
		if _, err := c.Write(text); err != nil {
			return nil, err
		}
		if err := c.Close(); err != nil {
			return nil, err
		}
		// Real files have no data descriptor, and CreateRaw adds none.
		h := m.FileHeader
		h.Method, h.Flags, h.Extra = zip.Deflate, 0, nil
		h.CRC32 = crc32.ChecksumIEEE(text)
		h.CompressedSize64, h.UncompressedSize64 = uint64(packed.Len()), uint64(len(text)) //nolint:gosec // No length is negative.
		member, err := w.CreateRaw(&h)
		if err != nil {
			return nil, err
		}
		if _, err := member.Write(packed.Bytes()); err != nil {
			return nil, err
		}
	}
	if err := w.SetComment(r.Comment); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// patch replaces a range of the original XML.
type patch struct {
	Span
	text string
}

// table holds the new records of one table.
type table struct {
	last int // The highest id in use.
	text strings.Builder
}

type writer struct {
	file    *File
	patches []patch
	ids     map[any]int // The ids of the new records.
	tables  map[string]*table
	eol     string
}

func (w *writer) encode() ([]byte, error) {
	f := w.file
	for name, last := range map[string]int{
		"Strings": highest(f.Strings), "ActionLists": highest(f.ActionLists), "Actions": highest(f.Actions),
	} {
		w.tables[name] = &table{last: max(last, slices.Max(append([]int{0}, f.foreign...)))}
	}
	for _, i := range f.Items {
		if i.Kind == "" {
			continue
		}
		e := i.Element.child(i.Kind)
		if old, _ := parsePoint(f.oldText(e, "Position")); old != i.Position.Value {
			w.value(e, "Position", fmt.Sprintf("%d %d", i.Position.Value.X, i.Position.Value.Y))
		}
		if old, _ := parseSize(f.oldText(e, "Dimension")); old != i.Size.Value {
			w.value(e, "Dimension", fmt.Sprintf("%d %d", i.Size.Value.Width, i.Size.Value.Height))
		}
		w.ref(e, "Label", i.Label.Element, refID(w, i.Label, "Strings"))
		w.ref(e, "ActionList", i.ActionList.Element, refID(w, i.ActionList, "ActionLists"))
	}
	for _, k := range f.Keys {
		w.ref(k.Element.child(k.Kind), "KeyActionList", k.ActionList.Element, refID(w, k.ActionList, "ActionLists"))
	}
	for _, d := range f.Devices {
		w.ref(d.Element, "ActionList", d.ActionList.Element, refID(w, d.ActionList, "ActionLists"))
	}
	for _, s := range f.Strings {
		if old, _ := unescape(s.Element); !bytes.Equal(old, s.Raw.Value) {
			w.value(s.Element, "Value", escape(s.Raw.Value))
		}
	}
	for _, l := range f.ActionLists {
		w.list(l)
	}
	for _, a := range f.Actions {
		if text := actionContent(a); a.edited && squeeze(text) != squeeze(f.text(a.Element.Content)) {
			w.patch(a.Element.Content, w.eol+strings.ReplaceAll(text, "\n", w.eol)+w.eol)
		}
	}
	for name, t := range w.tables {
		if t.last > math.MaxInt32 {
			return nil, fmt.Errorf("the %s table has no free id", name)
		}
		if e := f.Root.child(name); t.text.Len() > 0 {
			if e == nil {
				return nil, fmt.Errorf("the file has no %s table", name)
			}
			w.insert(e, e.Content.Offset+e.Content.Length, t.text.String())
		}
	}
	return w.apply()
}

func highest[T any, P interface {
	*T
	base() *Record
}](records []*T) int {
	last := 0
	for _, r := range records {
		last = max(last, P(r).base().ID)
	}
	return last
}

// apply returns the XML with the patches.
func (w *writer) apply() ([]byte, error) {
	slices.SortStableFunc(w.patches, func(a, b patch) int { return cmp.Compare(a.Offset, b.Offset) })
	var out []byte
	at := 0
	for _, p := range w.patches {
		if p.Offset < at {
			return nil, &FormatError{p.Offset, "document", "two edits change the same text"}
		}
		out = append(append(out, w.file.XML[at:p.Offset]...), p.text...)
		at = p.Offset + p.Length
	}
	return append(out, w.file.XML[at:]...), nil
}

func (w *writer) patch(s Span, text string) { w.patches = append(w.patches, patch{s, text}) }

// insert puts text at an offset in the content of an element.
func (w *writer) insert(e *Element, at int, text string) {
	if end := e.Offset + e.Length; e.Content.Offset == end { // It has the form <Name/>.
		w.patch(Span{end - len("/>"), len("/>")}, ">"+text+"</"+e.Name+">")
		return
	}
	w.patch(Span{Offset: at}, text)
}

// order holds the elements of a control in the order of real files.
var order = []string{
	"Position", "Dimension", "Hidden", "Name", "FirstPage", "Next", "ModuleExtData",
	"TextColor", "BGColor", "TextColorPressed", "BGColorPressed", "Font", "BitmapNormal", "BitmapPressed",
	"Label", "UDP_FunctionID", "ActionList", "KeyActionList", "Key",
}

// add puts a new element in its place in a control.
func (w *writer) add(parent *Element, name, text string) {
	at := parent.Content.Offset
	for _, c := range parent.Children {
		if i := slices.Index(order, c.Name); i >= 0 && i < slices.Index(order, name) {
			at = c.Offset + c.Length
		}
	}
	w.insert(parent, at, w.eol+text)
}

// value replaces the text of a value.
func (w *writer) value(parent *Element, name, text string) {
	switch e := parent.child(name); {
	case e == nil:
		w.add(parent, name, "<"+name+">"+text+"</"+name+">")
	case e.Content.Length == 0:
		w.insert(e, e.Content.Offset, text)
	default:
		w.patch(e.Content, text)
	}
}

// ref makes the reference e in a control select another id. An id of 0 is for a
// control without the reference.
func (w *writer) ref(parent *Element, name string, e *Element, id int) {
	switch {
	case e == nil && id != 0:
		w.add(parent, name, fmt.Sprintf(`<%s id="%d"/>`, name, id))
	case e != nil && e.id() != strconv.Itoa(id):
		s := w.idSpan(e)
		if old, _ := strconv.Atoi(e.id()); old != id {
			w.patch(s, strconv.Itoa(id))
		}
	}
}

// idAttr finds the value of the id in a start tag. It passes over the other
// attributes, because their values can look like an id.
var idAttr = regexp.MustCompile(`^<[^\s/>]+(?:\s+[^\s=]+\s*=\s*(?:"[^"]*"|'[^']*'))*?\s+id\s*=\s*(?:"([^"]*)"|'([^']*)')`)

func (w *writer) idSpan(e *Element) Span {
	m := idAttr.FindSubmatchIndex(w.file.XML[e.Offset : e.Offset+e.Length])
	from, to := max(m[2], m[4]), max(m[3], m[5])
	return Span{e.Offset + from, to - from}
}

// refID returns the id of the target. It makes a new record on the first use.
func refID[T any, P interface {
	*T
	base() *Record
}](w *writer, r Ref[T], name string) int {
	if r.Target == nil {
		return r.ID
	}
	if b := P(r.Target).base(); b.Element != nil {
		return b.ID
	}
	if id, ok := w.ids[r.Target]; ok {
		return id
	}
	t := w.tables[name]
	t.last++
	id := t.last
	w.ids[r.Target] = id
	record, text := "", ""
	switch target := any(r.Target).(type) {
	case *String:
		record, text = "STRING", "<Value>"+escape(target.Raw.Value)+"</Value>"
	case *ActionList:
		record, text = "ACTIONLIST", w.eol
		for _, a := range target.Actions {
			text += w.actionRef(a) + w.eol
		}
	case *Action:
		record, text = "ACTION", w.eol+strings.ReplaceAll(actionContent(target), "\n", w.eol)+w.eol
	}
	fmt.Fprintf(&t.text, `<%s id="%d">%s</%s>%s`, record, id, text, record, w.eol)
	return id
}

// actionRef returns a reference with the text that it had before a move.
func (w *writer) actionRef(r Ref[Action]) string {
	id := strconv.Itoa(refID(w, r, "Actions"))
	if r.Element == nil {
		return `<Action id="` + id + `"/>`
	}
	s, end := w.idSpan(r.Element), r.Element.Offset+r.Element.Length
	return string(w.file.XML[r.Element.Offset:s.Offset]) + id + string(w.file.XML[s.Offset+s.Length:end])
}

// list writes the references of a list in the places of the old ones, so
// anything else between them stays.
func (w *writer) list(l *ActionList) {
	var places []*Element
	for _, c := range l.Element.Children {
		if c.Name == "Action" {
			places = append(places, c)
		}
	}
	end := l.Element.Content.Offset
	more := ""
	for i, r := range l.Actions {
		if i >= len(places) {
			more += w.eol + w.actionRef(r)
			continue
		}
		end = places[i].Offset + places[i].Length
		if r.Element == places[i] {
			w.ref(l.Element, "Action", r.Element, refID(w, r, "Actions"))
		} else {
			w.patch(places[i].Span, w.actionRef(r))
		}
	}
	if more != "" {
		w.insert(l.Element, end, more)
	}
	for _, p := range places[min(len(l.Actions), len(places)):] {
		start := p.Offset
		for start > l.Element.Content.Offset && strings.IndexByte(" \t\r\n", w.file.XML[start-1]) >= 0 {
			start--
		}
		w.patch(Span{start, p.Offset + p.Length - start}, "")
	}
}

func (f *File) text(s Span) string { return string(f.XML[s.Offset : s.Offset+s.Length]) }

// oldText returns the text of a value before any edit.
func (f *File) oldText(parent *Element, name string) string {
	e := parent.child(name)
	if e == nil {
		return ""
	}
	if inner := e.child(wrappers[name]); inner != nil {
		e = inner
	}
	return e.Text
}

// escape writes a string as real files do.
func escape(raw []byte) string {
	var out strings.Builder
	for _, c := range raw {
		if c == ' ' || c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' {
			out.WriteByte(c)
		} else {
			fmt.Fprintf(&out, `\x%02x`, c)
		}
	}
	return out.String()
}

// actionContent returns the content of an ACTION that SetAction can write, and
// an empty string for any other kind.
func actionContent(a *Action) string {
	id := func(name string, r *Record) string { return fmt.Sprintf("<%s id=\"%d\"/>\n", name, r.ID) }
	var target string
	switch {
	case a.Kind == ActionDelay:
		return fmt.Sprintf("<Delay>%d</Delay>", a.Delay.Value)
	case a.Device.Target == nil:
		return ""
	case a.Kind == ActionButtonAlias && a.Button.Target != nil:
		target = id("ButtonRef", &a.Button.Target.Record)
	case a.Kind == ActionJump && a.Page.Target != nil:
		target = id("PageRef", &a.Page.Target.Record)
	case a.Kind == ActionKeyAlias && a.KeyRef.Element == nil:
		target = fmt.Sprintf("<KeyId>%d</KeyId>\n", a.KeyID.Value)
	default:
		return ""
	}
	return fmt.Sprintf("<%s>\n%s%s</%s>", a.Kind, id("ModuleRef", &a.Device.Target.Record), target, a.Kind)
}

// squeeze removes the white space, which differs between editors.
func squeeze(s string) string { return strings.Join(strings.Fields(s), "") }
