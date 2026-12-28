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
func (f *File) Save(path string, known []byte) error {
	data, err := f.Encode()
	if err != nil {
		return err
	}
	return ccf.WriteChecked(path, data, known, func(data []byte) error {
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
	text, images, err := f.encodeXML()
	if err != nil {
		return nil, err
	}
	if bytes.Equal(text, f.XML) {
		return bytes.Clone(f.Archive), nil
	}
	if reason := f.ReadOnly(); reason != "" {
		return nil, fmt.Errorf("the file is read-only, because %s", reason)
	}
	return f.archive(text, images...)
}

// eol returns the line end that the XML has most.
func (f *File) eol() string {
	if 2*bytes.Count(f.XML, []byte("\r\n")) > bytes.Count(f.XML, []byte("\n")) {
		return "\r\n"
	}
	return "\n"
}

// archive returns the archive with another ConfigEdit.xml, or with the original
// one when text is nil. Another one leaves out the images of deleted records.
// The new images go to the end.
func (f *File) archive(text []byte, images ...*Member) ([]byte, error) {
	r, err := zip.NewReader(bytes.NewReader(f.Archive), int64(len(f.Archive)))
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return nil, err
	}
	deleted := map[string]bool{}
	if text != nil {
		deleted = f.deletedMembers()
	}
	var out bytes.Buffer
	var header zip.FileHeader // Of ConfigEdit.xml.
	w := zip.NewWriter(&out)
	for _, m := range r.File {
		key := memberKey(strings.TrimPrefix(m.Name, "/"))
		if deleted[key] {
			continue
		}
		if text == nil || key != xmlName {
			if err := w.Copy(m); err != nil {
				return nil, err
			}
			continue
		}
		header = m.FileHeader
		if err := writeMember(w, header, text); err != nil {
			return nil, err
		}
	}
	slash := ""
	if strings.HasPrefix(header.Name, "/") { // Then every image has one too.
		slash = "/"
	}
	for _, m := range images {
		header.Name = slash + m.Name
		if err := writeMember(w, header, m.Data); err != nil {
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

// writeMember adds a member to an archive. The header has its name and date.
func writeMember(w *zip.Writer, h zip.FileHeader, data []byte) error {
	var packed bytes.Buffer
	c, err := flate.NewWriter(&packed, flate.DefaultCompression)
	if err != nil {
		return err
	}
	if _, err := c.Write(data); err != nil {
		return err
	}
	if err := c.Close(); err != nil {
		return err
	}
	// Real files have no data descriptor, and CreateRaw adds none.
	h.Method, h.Flags, h.Extra = zip.Deflate, 0, nil
	h.CRC32 = crc32.ChecksumIEEE(data)
	h.CompressedSize64, h.UncompressedSize64 = uint64(packed.Len()), uint64(len(data)) //nolint:gosec // No length is negative.
	member, err := w.CreateRaw(&h)
	if err != nil {
		return err
	}
	_, err = member.Write(packed.Bytes())
	return err
}

// patch replaces a range of File.source.
type patch struct {
	Span
	text string
}

// table holds the changes of one table.
type table struct {
	record string // The element name of a record.
	kept   map[*Element]bool
	last   int      // The highest id in use.
	texts  []string // The new records in the order of their ids.
}

func newTable[T any, P recorder[T]](record string, records []*T) *table {
	t := &table{record: record, kept: map[*Element]bool{}}
	for _, r := range records {
		t.kept[P(r).base().Element] = true
	}
	return t
}

type writer struct {
	file    *File
	patches []patch
	ids     map[any]int // The ids of the new records.
	tables  map[string]*table
	images  []*Member // The files of the new image records.
	eol     string
	err     error // The first error in a new record.
}

// ErrEncode tells that the file cannot hold the edits in a form that Encode
// can write.
var ErrEncode = errors.New("the edits cannot be written")

// encodeXML also returns the members for the new image records.
func (f *File) encodeXML() ([]byte, []*Member, error) {
	w := &writer{file: f, ids: map[any]int{}, eol: f.eol()}
	text, err := w.encode()
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrEncode, err)
	}
	return text, w.images, nil
}

// Full says why the file has no place for a new part, image or longer name, or
// returns nil. It keeps 1 MiB free, because nothing checks the small edits.
func (f *File) Full() error {
	const limit = maxXMLSize - 1<<20
	text, images, err := f.encodeXML()
	if err == nil && len(text) > limit {
		err = fmt.Errorf("the file has no space for it, because its text can have only %d MiB", limit>>20)
	}
	if err != nil {
		return err
	}
	return f.tooMany(text, images)
}

func (w *writer) encode() ([]byte, error) {
	f := w.file
	w.tables = map[string]*table{
		"Bitmaps":        newTable("BITMAP", f.Bitmaps),
		"ModuleExtDatas": newTable("MODULEEXTDATA", f.Settings),
		"Actions":        newTable("ACTION", f.Actions),
		"ActionLists":    newTable("ACTIONLIST", f.ActionLists),
		"Strings":        newTable("STRING", f.Strings),
		"Items":          newTable("ITEM", f.Items),
		"Keys":           newTable("KEY", f.Keys),
		"Pages":          newTable("PAGE", f.Pages),
		"Modules":        newTable("MODULE", f.Devices),
		"UserTimers":     newTable("USERTIMER", f.Timers),
	}
	for _, t := range w.tables {
		t.last = slices.Max(append([]int{0}, f.foreign...))
	}
	for _, e := range f.Root.Children {
		t := w.tables[e.Name]
		if t == nil {
			continue
		}
		// No real file has an empty table of timers. A record with an unknown
		// meaning stays, so its table stays too.
		unknown := slices.ContainsFunc(e.Children, func(r *Element) bool { return r.Name != t.record })
		if e.Name == "UserTimers" && len(f.Timers) == 0 && len(e.Children) > 0 && !unknown {
			w.cut(e, f.Root.Content.Offset)
			continue
		}
		for _, r := range e.Children {
			if r.Name != t.record {
				continue
			}
			// A deleted record counts too, so its id gets no second meaning.
			id, _ := strconv.Atoi(r.id())
			t.last = max(t.last, id)
			if !t.kept[r] {
				w.cut(r, e.Content.Offset)
			}
		}
	}
	writeTable(w, f.Bitmaps, "Bitmaps")
	writeTable(w, f.Items, "Items")
	writeTable(w, f.Keys, "Keys")
	writeTable(w, f.Pages, "Pages")
	writeTable(w, f.Devices, "Modules")
	writeTable(w, f.Timers, "UserTimers")
	writeTable(w, f.Settings, "ModuleExtDatas")
	writeTable(w, f.Strings, "Strings")
	writeTable(w, f.ActionLists, "ActionLists")
	writeTable(w, f.Actions, "Actions")
	roots := f.Root.child("Roots").child("ROOT").child("UserCF")
	setRef(w, roots, "SystemModule", f.SystemDevice, "Modules")
	setRef(w, roots, "Home", f.Home, "Modules")
	setRef(w, roots, "Device", f.FirstDevice, "Modules")
	setRef(w, roots, "TemplateModule", f.TemplateDevice, "Modules")
	setRef(w, roots, "UserTimer", f.FirstTimer, "UserTimers")
	if w.err != nil {
		return nil, w.err
	}
	for name, t := range w.tables {
		if t.last > math.MaxInt32 {
			return nil, fmt.Errorf("the %s table has no free id", name)
		}
		if e, text := f.Root.child(name), strings.Join(t.texts, ""); text != "" {
			switch {
			case e != nil:
				w.insert(e, e.Content.Offset+e.Content.Length, text)
			case name == "UserTimers": // Only a file with a timer has this table.
				w.insert(f.Root, f.Root.child("Roots").Offset, "<"+name+">"+w.eol+text+"</"+name+">"+w.eol)
			default:
				return nil, fmt.Errorf("the file has no %s table", name)
			}
		}
	}
	return w.apply(Span{Length: len(f.XML)})
}

func writeTable[T any, P recorder[T]](w *writer, records []*T, name string) {
	for _, r := range records {
		if e := P(r).base().Element; e != nil {
			w.record(r, e)
		} else {
			refID[T, P](w, Ref[T]{Target: r}, name)
		}
	}
}

// record patches the text e of a record. Insertions at one offset keep the
// order of the calls, so the calls have the order of real files.
func (w *writer) record(r any, e *Element) {
	f := w.file
	switch r := r.(type) {
	case *Item:
		if r.Kind == "" {
			return
		}
		w.look(r, e)
		e = e.child(r.Kind)
		if old, _ := parsePoint(f.oldText(e, "Position")); old != r.Position.Value {
			w.value(e, "Position", fmt.Sprintf("%d %d", r.Position.Value.X, r.Position.Value.Y))
		}
		if old, _ := parseSize(f.oldText(e, "Dimension")); old != r.Size.Value {
			w.value(e, "Dimension", fmt.Sprintf("%d %d", r.Size.Value.Width, r.Size.Value.Height))
		}
		setRef(w, e, "BitmapNormal", r.BitmapNormal, "Bitmaps")
		setRef(w, e, "BitmapPressed", r.BitmapPressed, "Bitmaps")
		setRefs(w, e, "Bitmap", r.Bitmaps, "Bitmaps")
		setRef(w, e, "Label", r.Label, "Strings")
		setRef(w, e, "ActionList", r.ActionList, "ActionLists")
		setRefs(w, e, "Item", r.Items, "Items")
	case *Key:
		if r.Kind == "" {
			return
		}
		e = e.child(r.Kind)
		setRef(w, e, "Label", r.Label, "Strings")
		setRef(w, e, "KeyActionList", r.ActionList, "ActionLists")
	case *Page:
		setRef(w, e, "Name", r.Name, "Strings")
		w.hidden(e, r.Hidden.Value)
		setRefs(w, e, "Item", r.Items, "Items")
		setRef(w, e, "Next", r.Next, "Pages")
	case *Device:
		w.hidden(e, r.Hidden.Value)
		setRef(w, e, "Name", r.Name, "Strings")
		setRef(w, e, "FirstPage", r.FirstPage, "Pages")
		setRef(w, e, "Next", r.Next, "Modules")
		setRef(w, e, "ModuleExtData", r.Settings, "ModuleExtDatas")
		setRef(w, e, "ActionList", r.ActionList, "ActionLists")
		setRefs(w, e, "Key", r.Keys, "Keys")
	case *Settings:
		w.optional(e, "ChannelID", r.Channel.Value)
		w.optional(e, "ExtenderID", r.Extender.Value)
	case *Timer:
		for _, v := range r.values() {
			if strings.TrimSpace(f.oldText(e, v.name)) != v.value.Value {
				w.value(e, v.name, v.value.Value)
			}
		}
		setRef(w, e, "Label", r.Label, "Strings")
		setRef(w, e, "StartActionList", r.Start, "ActionLists")
		setRef(w, e, "StopActionList", r.Stop, "ActionLists")
	case *String:
		if old, _ := unescape(e); !bytes.Equal(old, r.Raw.Value) {
			w.value(e, "Value", escape(r.Raw.Value))
		}
	case *ActionList:
		setRefs(w, e, "Action", r.Actions, "Actions")
	case *Action:
		w.action(r, e)
	}
}

func (w *writer) action(a *Action, e *Element) {
	if a.edited {
		if text := w.actionContent(a); squeeze(text) != squeeze(w.file.text(e.Content)) {
			w.patch(e.Content, w.eol+strings.ReplaceAll(text, "\n", w.eol)+w.eol)
		}
		return
	}
	switch a.Kind {
	case ActionIRCode:
		e = e.child("IRCODE").child(a.Kind)
		name := "Name"
		if e.child(name) == nil {
			name = "Label" // Version 001.000.
		}
		setRef(w, e, name, a.Name, "Strings")
	case ActionDatabaseCode:
		setRef(w, e.child("IRCODE").child(a.Kind), "ModuleExtData", a.Settings, "ModuleExtDatas")
	case ActionButtonAlias, ActionJump, ActionKeyAlias:
		e = e.child(a.Kind)
		setRef(w, e, "ModuleRef", a.Device, "Modules")
		setRef(w, e, "PageRef", a.Page, "Pages")
		setRef(w, e, "ButtonRef", a.Button, "Items")
	}
}

// apply returns a range of the source with the patches.
func (w *writer) apply(s Span) ([]byte, error) {
	slices.SortStableFunc(w.patches, func(a, b patch) int { return cmp.Compare(a.Offset, b.Offset) })
	var out []byte
	at := s.Offset
	for _, p := range w.patches {
		if p.Offset < at {
			return nil, &FormatError{p.Offset, "document", "two edits change the same text"}
		}
		out = append(append(out, w.file.source[at:p.Offset]...), p.text...)
		at = p.Offset + p.Length
	}
	return append(out, w.file.source[at:s.Offset+s.Length]...), nil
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

// order holds the elements of a control, of the ITEM around it, of settings, of a
// timer and of UserCF, each in the order of real files.
var order = []string{
	"StartTime", "StopTime", "StartDate", "RepeatEndDate", "RepeatEndDateUsed", "RepeatRate", "RepeatDays",
	"Position", "Dimension", "Hidden", "Name", "FirstPage", "Item", "Next", "ModuleExtData",
	"TextColor", "BGColor", "TextColorPressed", "BGColorPressed", "Font", "Bitmap", "BitmapNormal", "BitmapPressed",
	"Label", "UDP_FunctionID", "ActionList", "KeyActionList", "Key",
	ItemButton, ItemPanel, "TextAlignment",
	"UDP_RCSDeviceID", "UDP_RCSCodeSetID", "UDP_RCSBrandID", "ChannelID", "ExtenderID",
	"StartActionList", "StopActionList", "Active",
	"SETTINGS", "SystemModule", "Home", "Device", "TemplateModule", "UserTimer",
}

// place returns the offset of a new element in a control.
func place(parent *Element, name string) int {
	at := parent.Content.Offset
	for _, c := range parent.Children {
		if i := slices.Index(order, c.Name); i >= 0 && i < slices.Index(order, name) {
			at = c.Offset + c.Length
		}
	}
	return at
}

// add puts a new element in its place in a control.
func (w *writer) add(parent *Element, name, text string) {
	w.insert(parent, place(parent, name), w.eol+text)
}

// cut removes an element and the white space before it, down to an offset.
func (w *writer) cut(e *Element, lowest int) {
	start := e.Offset
	for start > lowest && strings.IndexByte(" \t\r\n", w.file.source[start-1]) >= 0 {
		start--
	}
	w.patch(Span{start, e.Offset + e.Length - start}, "")
}

func (w *writer) hidden(e *Element, hidden bool) {
	if old, _ := strconv.ParseBool(strings.TrimSpace(w.file.oldText(e, "Hidden"))); old != hidden {
		w.value(e, "Hidden", strconv.FormatBool(hidden))
	}
}

// optional writes a value that is absent when it is empty.
func (w *writer) optional(parent *Element, name, text string) {
	switch old := strings.TrimSpace(w.file.oldText(parent, name)); {
	case old == text:
	case text == "":
		w.cut(parent.child(name), parent.Content.Offset)
	default:
		w.value(parent, name, text)
	}
}

// value replaces the text of a value, inside the extra element of version
// 001.000 where there is one.
func (w *writer) value(parent *Element, name, text string) {
	e, wrapper := parent.child(name), wrappers[name]
	if e == nil && wrapper != "" && w.file.Variant.older() {
		text = "<" + wrapper + ">" + text + "</" + wrapper + ">"
	} else if e != nil && e.child(wrapper) != nil {
		e = e.child(wrapper)
	}
	switch {
	case e == nil:
		w.add(parent, name, "<"+name+">"+text+"</"+name+">")
	case e.Content.Length == 0:
		w.insert(e, e.Content.Offset, text)
	default:
		w.patch(e.Content, text)
	}
}

// setRef makes the reference in a control select the target of r. It removes
// the reference when r is zero.
func setRef[T any, P recorder[T]](w *writer, parent *Element, name string, r Ref[T], table string) {
	e := parent.child(name)
	switch {
	case r.Element != nil || r.Target != nil:
		id := refID[T, P](w, r, table)
		if e == nil {
			w.add(parent, name, fmt.Sprintf(`<%s id="%d"/>`, name, id))
		} else {
			w.setID(e, id)
		}
	case e != nil:
		w.cut(e, parent.Content.Offset)
	}
}

func (w *writer) setID(e *Element, id int) {
	if old, _ := strconv.Atoi(e.id()); old != id {
		w.patch(w.idSpan(e), strconv.Itoa(id))
	}
}

// idAttr finds the value of the id in a start tag. It passes over the other
// attributes, because their values can look like an id.
var idAttr = regexp.MustCompile(`^<[^\s/>]+(?:\s+[^\s=]+\s*=\s*(?:"[^"]*"|'[^']*'))*?\s+id\s*=\s*(?:"([^"]*)"|'([^']*)')`)

func (w *writer) idSpan(e *Element) Span {
	m := idAttr.FindSubmatchIndex(w.file.source[e.Offset : e.Offset+e.Length])
	from, to := max(m[2], m[4]), max(m[3], m[5])
	return Span{e.Offset + from, to - from}
}

// refID returns the id of the target. It makes a new record on the first use.
func refID[T any, P recorder[T]](w *writer, r Ref[T], name string) int {
	if r.Target == nil {
		return r.ID
	}
	b := P(r.Target).base()
	if b.Element != nil {
		return b.ID
	}
	if id, ok := w.ids[r.Target]; ok {
		return id
	}
	// The record can refer to itself or to later ones, so its id and its place
	// come before its text.
	t := w.tables[name]
	id, n, text := t.last+1, len(t.texts), ""
	if image, ok := any(r.Target).(*Bitmap); ok {
		id, text = w.newImage(image, id)
	}
	t.last = id
	w.ids[r.Target] = id
	t.texts = append(t.texts, "")
	switch target := any(r.Target).(type) {
	case *String:
		text = "<Value>" + escape(target.Raw.Value) + "</Value>"
	case *ActionList:
		text = w.eol
		for _, a := range target.Actions {
			text += refText(w, "Action", a, "Actions") + w.eol
		}
	case *Action:
		text = w.eol + strings.ReplaceAll(w.actionContent(target), "\n", w.eol) + w.eol
	}
	text = fmt.Sprintf(`<%s id="%d">%s</%s>`, t.record, id, text, t.record)
	if a, ok := any(r.Target).(*Action); b.from != nil && (!ok || !a.edited) {
		text = w.fromText(r.Target, b.from, id)
	}
	t.texts[n] = text + w.eol
	return id
}

// fromText returns the text of a new record that starts from another text.
func (w *writer) fromText(r any, from *Element, id int) string {
	patches := w.patches
	w.patches = nil
	w.setID(from, id)
	w.record(r, from)
	text, err := w.apply(from.Span)
	w.err = cmp.Or(w.err, err)
	w.patches = patches
	return string(text)
}

// refText returns a reference with the text that it had before a move.
func refText[T any, P recorder[T]](w *writer, name string, r Ref[T], table string) string {
	id := strconv.Itoa(refID[T, P](w, r, table))
	if r.Element == nil {
		return "<" + name + ` id="` + id + `"/>`
	}
	s, end := w.idSpan(r.Element), r.Element.Offset+r.Element.Length
	return string(w.file.source[r.Element.Offset:s.Offset]) + id + string(w.file.source[s.Offset+s.Length:end])
}

// setRefs writes the references of a list in the places of the old ones, so
// anything else between them stays.
func setRefs[T any, P recorder[T]](w *writer, parent *Element, name string, refs []Ref[T], table string) {
	var places []*Element
	for _, c := range parent.Children {
		if c.Name == name {
			places = append(places, c)
		}
	}
	end := place(parent, name)
	more := ""
	for i, r := range refs {
		if i >= len(places) {
			more += w.eol + refText[T, P](w, name, r, table)
			continue
		}
		end = places[i].Offset + places[i].Length
		if r.Element == places[i] {
			w.setID(r.Element, refID[T, P](w, r, table))
		} else {
			w.patch(places[i].Span, refText[T, P](w, name, r, table))
		}
	}
	if more != "" {
		w.insert(parent, end, more)
	}
	for _, p := range places[min(len(refs), len(places)):] {
		w.cut(p, parent.Content.Offset)
	}
}

func (f *File) text(s Span) string { return string(f.source[s.Offset : s.Offset+s.Length]) }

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

// actionContent returns the content of an action with the ids of its targets.
func (w *writer) actionContent(a *Action) string {
	device, target := 0, 0
	switch a.Kind { // A delay can still have the device of the action before it.
	case ActionButtonAlias:
		device, target = refID(w, a.Device, "Modules"), refID(w, a.Button, "Items")
	case ActionJump:
		device, target = refID(w, a.Device, "Modules"), refID(w, a.Page, "Pages")
	case ActionKeyAlias:
		device = refID(w, a.Device, "Modules")
	}
	return w.file.actionContent(a, device, target)
}

// actionContent returns the content of an ACTION that SetAction can write, and
// an empty string for any other kind. The target is the id of a button or page.
func (f *File) actionContent(a *Action, device, target int) string {
	var line string
	switch {
	case a.Kind == ActionDelay:
		return fmt.Sprintf("<Delay>%d</Delay>", a.Delay.Value)
	case a.Device.Target == nil:
		return ""
	case a.Kind == ActionButtonAlias && a.Button.Target != nil:
		line = fmt.Sprintf(`<ButtonRef id="%d"/>`, target)
	case a.Kind == ActionJump && a.Page.Target != nil:
		line = fmt.Sprintf(`<PageRef id="%d"/>`, target)
	case a.Kind == ActionKeyAlias && f.Variant.older():
		line = fmt.Sprintf(`<KeyRef id="%d"/>`, a.KeyID.Value)
	case a.Kind == ActionKeyAlias:
		line = fmt.Sprintf("<KeyId>%d</KeyId>", a.KeyID.Value)
	default:
		return ""
	}
	return fmt.Sprintf("<%s>\n<ModuleRef id=\"%d\"/>\n%s\n</%s>", a.Kind, device, line, a.Kind)
}

// squeeze removes the white space, which differs between editors.
func squeeze(s string) string { return strings.Join(strings.Fields(s), "") }
