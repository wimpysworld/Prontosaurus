package document

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/xcf"
)

// scriptFormat is the part of format for scripts and their libraries. A script
// belongs to a part, or to a hard key when list is not 0. The texts have their
// stored line ends.
type scriptFormat interface {
	script(p Part, list int) (s storedScript, ok bool) // False without a place for one.
	cannotScript(p Part, list int) string              // Why it cannot change, in sentences, or empty.
	setScript(p Part, list int, text string) (changes, error)

	libraries(device ID) []Library
	// setLibrary replaces a library, or adds one with the name when library is zero.
	setLibrary(device, library ID, name string, data []byte) (changes, error)
	removeLibrary(device, library ID) (changes, error)
}

type storedScript struct {
	text   string
	list   int // The List of the hard key with the script, or 0. A firm key on a page stands for one.
	repeat int // In milliseconds, or 0.
}

// withoutScripts is this part for a format that has none.
type withoutScripts struct{}

func (withoutScripts) script(Part, int) (storedScript, bool)        { return storedScript{}, false }
func (withoutScripts) cannotScript(Part, int) string                { return "" }
func (withoutScripts) setScript(Part, int, string) (changes, error) { return nil, errNoScript }
func (withoutScripts) libraries(ID) []Library                       { return nil }
func (withoutScripts) removeLibrary(ID, ID) (changes, error)        { return nil, errNoLibrary }

func (withoutScripts) setLibrary(ID, ID, string, []byte) (changes, error) { return nil, errNoLibrary }

var (
	errNoScript  = errors.New("the selection cannot have a script")
	errNoLibrary = errors.New("the activity or the library is no longer in the file")
)

// Script is a script as the window shows it.
type Script struct {
	Text     string // The lines, joined with LF.
	Owner    string // Such as "Script of the button Guide".
	Runs     string // Such as "When the button is pressed".
	LineEnds string // "Windows", "Unix" or "Mixed". Empty for a single line.
	Tabs     bool
	Reason   string // Why the text cannot change, in sentences, or empty.
}

// Library is a script library of an activity.
type Library struct {
	ID                     ID
	Title, Author, Version string // Title is the file name when the library has none. The others can be empty.
	FileName               string
	Text                   string // The lines, joined with LF.
	NoText                 string // Why the text cannot show and ExportLibrary refuses, in one sentence, or empty.
	Reason                 string // Why it cannot change, in one sentence, or empty.
	Activities             int    // How many activities use it.
	data                   []byte
}

// scriptPlace tells when a kept Script or list of libraries is out of date.
type scriptPlace struct {
	edits uint64
	part  Part
	list  int
}

// kept holds the last result of a slow function.
type kept[T any] struct {
	at    scriptPlace
	value *T
}

func (k *kept[T]) get(at scriptPlace, read func() T) T {
	if k.value == nil || k.at != at {
		v := read()
		k.at, k.value = at, &v
	}
	return *k.value
}

// Script returns the script of the selection. It returns false when the selection
// has no place for one. The script can be empty.
func (d *Document) Script() (Script, bool) {
	if d.format == nil || len(d.Others) > 0 {
		return Script{}, false
	}
	part := d.Part()
	stored, ok := d.format.script(part, d.List)
	if !ok {
		return Script{}, false
	}
	return d.shownScript.get(scriptPlace{d.Edits, part, d.List}, func() Script {
		windows := strings.Count(stored.text, "\r\n")
		unix := strings.Count(stored.text, "\n") - windows
		s := Script{
			Text: joined(stored.text), Tabs: strings.Contains(stored.text, "\t"),
			Reason: d.format.cannotScript(part, d.List),
		}
		if s.Reason == "" && otherLineEnd(stored.text) {
			s.Reason = "This script has line ends that Prontosaurus cannot keep."
		}
		switch {
		case windows > 0 && unix > 0:
			s.LineEnds = "Mixed"
		case windows > 0:
			s.LineEnds = "Windows"
		case unix > 0:
			s.LineEnds = "Unix"
		}
		s.Owner, s.Runs = d.scriptWords(part, stored)
		return s
	}), true
}

func (d *Document) scriptWords(p Part, s storedScript) (owner, runs string) {
	kind := "activity"
	switch {
	case s.list > 0:
		text := "hard key"
		for _, k := range d.format.hardKeys(p.Device) {
			if k.List == s.list {
				text = label(small(k.Text()))
			}
		}
		return "Script of the " + text, "When the key is pressed"
	case !p.Control.IsZero():
		kind, runs = "button", "When the button is pressed"
	case !p.Panel.IsZero():
		kind, runs = "page", "When the page shows"
		if s.repeat > 0 {
			runs += ", and then every " + strings.TrimPrefix(waitText(int64(s.repeat)).Verb, "Wait ")
		}
	default:
		runs = "When the activity starts"
	}
	return fmt.Sprintf("Script of the %s %s", kind, label(d.Name(p.Record()))), runs
}

// SetScript changes the script of the selection, as one step of the history. The
// text can have LF and CRLF. Each line that stays keeps its stored line end, and
// the same text is no edit.
func (d *Document) SetScript(text string) error {
	shown, ok := d.Script()
	text = joined(text)
	switch {
	case !ok:
		return errNoScript
	case text == shown.Text:
		return nil
	case shown.Reason != "":
		return errors.New(strings.TrimSuffix(shown.Reason, "."))
	case otherLineEnd(text): // The script could then not change again.
		return errors.New("the script has a line end that Prontosaurus cannot keep. Delete it, and press Enter in its place")
	}
	stored, _ := d.format.script(d.Part(), d.List)
	undo, err := d.format.setScript(d.Part(), d.List, withLineEnds(stored.text, text))
	if err != nil || len(undo) == 0 {
		return err
	}
	d.edited(d.Selection, d.Selection, undo)
	d.Message = "Changed the " + small(shown.Owner)
	return nil
}

func joined(text string) string { return strings.ReplaceAll(text, "\r\n", "\n") }

// otherLineEnd reports whether a text has a line end other than LF and CRLF. The
// text field of the window ends a line at some of them.
func otherLineEnd(text string) bool {
	return strings.ContainsAny(joined(text), "\r\v\f\u0085\u2028\u2029")
}

// withLineEnds returns a text with LF in the line ends of the stored text. The
// equal lines at the start and at the end keep theirs. When the number of lines
// is the same, a changed line has the line end of the old one. Each other line
// gets the most common line end.
func withLineEnds(stored, text string) string {
	common := "\n"
	if windows := strings.Count(stored, "\r\n"); 2*windows > strings.Count(stored, "\n") {
		common = "\r\n"
	}
	old, lines := strings.SplitAfter(stored, "\n"), strings.Split(text, "\n")
	equal := func(was, now int) bool { return strings.TrimSuffix(joined(old[was]), "\n") == lines[now] }
	shorter, first, last := min(len(old), len(lines)), 0, 0
	for first < shorter && equal(first, first) {
		first++
	}
	for last < shorter-first && equal(len(old)-1-last, len(lines)-1-last) {
		last++
	}
	var out strings.Builder
	for i, line := range lines {
		out.WriteString(line)
		if i == len(lines)-1 {
			break
		}
		was := -1
		switch {
		case i < first || len(old) == len(lines):
			was = i
		case i >= len(lines)-last:
			was = i + len(old) - len(lines)
		}
		switch {
		case was < 0 || !strings.HasSuffix(old[was], "\n"): // The last line had none.
			out.WriteString(common)
		case strings.HasSuffix(old[was], "\r\n"):
			out.WriteString("\r\n")
		default:
			out.WriteString("\n")
		}
	}
	return out.String()
}

// Libraries returns the libraries of the activity of the selection. Nobody changes
// the content of the slice.
func (d *Document) Libraries() []Library {
	if d.format == nil {
		return nil
	}
	return d.shownLibraries.get(scriptPlace{edits: d.Edits, part: Part{Device: d.Device}}, func() []Library {
		return d.format.libraries(d.Device)
	})
}

// ImportLibrary returns a function that reads a library, and that can run on
// another goroutine. The function that it returns puts the library in the file, as
// one step of the history. It adds the library to the activity of the selection
// now when the ID is zero. If not, it replaces the library with that ID for each
// activity that uses it.
func (d *Document) ImportLibrary(library ID) func(path string) (func() error, error) {
	file, device := d.format, d.Device
	verb, old := "Added", ""
	if l, ok := d.library(library); ok {
		verb, old = "Replaced", l.FileName
	}
	return func(path string) (func() error, error) {
		data, err := ccf.ReadRegular(path, maxFile+1)
		switch {
		case errors.Is(err, syscall.EISDIR) || errors.Is(err, ccf.ErrNotRegular):
			return nil, errors.New("this is not an ordinary file. Choose a .js file")
		case err != nil:
			return nil, reason(err)
		case len(data) > maxFile:
			return nil, fmt.Errorf("the library is larger than %d MiB", maxFile>>20)
		}
		return func() error {
			if d.format != file { // Another file can open first.
				return nil
			}
			return d.alterLibrary(device, verb+" the library "+cmp.Or(old, filepath.Base(path)), func() (changes, error) {
				return file.setLibrary(device, library, filepath.Base(path), data)
			})
		}, nil
	}
}

// RemoveLibrary removes a library from the activity of the selection. The file
// loses it when no other activity uses it.
func (d *Document) RemoveLibrary(library ID) error {
	l, ok := d.library(library)
	if !ok {
		return errNoLibrary
	}
	return d.alterLibrary(d.Device, "Removed the library "+l.FileName, func() (changes, error) {
		return d.format.removeLibrary(d.Device, library)
	})
}

// ExportLibrary returns a function that writes the stored bytes of a library to a
// file. That function can run on another goroutine.
func (d *Document) ExportLibrary(library ID) (func(path string) error, error) {
	l, ok := d.library(library)
	if !ok {
		return nil, errNoLibrary
	}
	if l.NoText != "" {
		return nil, errors.New(strings.TrimSuffix(l.NoText, "."))
	}
	return func(path string) error {
		return reason(ccf.WriteChecked(path, l.data, nil, func([]byte) error { return nil })) // It compares the bytes itself.
	}, nil
}

func (d *Document) library(id ID) (Library, bool) {
	all := d.Libraries()
	i := slices.IndexFunc(all, func(l Library) bool { return l.ID == id })
	if i < 0 {
		return Library{}, false
	}
	return all[i], true
}

// alterLibrary first commits an open script, so that the history has the order of
// the person.
func (d *Document) alterLibrary(device ID, message string, change func() (changes, error)) error {
	if !d.Settled() {
		return errors.New("an entry is not complete. Correct it, then try again")
	}
	if !slices.ContainsFunc(d.Rows, func(r Row) bool { return r.Device == device }) {
		return errNoLibrary
	}
	undo, err := change()
	if err != nil || len(undo) == 0 {
		return err
	}
	at := d.Selection
	if device != d.Device { // The person can select another activity while the file is read.
		at = d.find(Part{Device: device})
	}
	d.edited(at, at, undo)
	d.Message = message
	return nil
}

func (f *professional) scriptOf(p Part, list int) (owner any, s *xcf.Script, key int) {
	a, ok := p.Device.record.(*xcf.Activity)
	if !ok {
		return nil, nil, 0
	}
	k, _ := p.Control.record.(*xcf.Key)
	if k != nil { // A firm key stands for the hard key with its number.
		k, _ = numbered(a, k.KeyID.Value).record.(*xcf.Key)
		list = f.keyList(p.Device, k)
	} else if list > 0 {
		k = hardKeysOf(p.Device)[list-1]
	}
	if k != nil {
		return k, &k.Script, list
	}
	switch r := p.Record().record.(type) {
	case *xcf.Item:
		if r.Kind == xcf.ItemButton {
			return r, &r.Script, 0
		}
	case *xcf.Page:
		return r, &r.Script, 0
	case *xcf.Activity:
		return r, &r.Script, 0
	}
	return nil, nil, 0
}

func (f *professional) script(p Part, list int) (storedScript, bool) {
	owner, s, key := f.scriptOf(p, list)
	if s == nil {
		return storedScript{}, false
	}
	stored := storedScript{text: s.Body.Value, list: key}
	if page, ok := owner.(*xcf.Page); ok {
		stored.repeat = page.RepeatInterval.Value
	}
	return stored, true
}

func (f *professional) cannotScript(p Part, list int) string {
	owner, _, _ := f.scriptOf(p, list)
	return f.file.CannotScript(owner)
}

func (f *professional) setScript(p Part, list int, text string) (changes, error) {
	_, s, _ := f.scriptOf(p, list)
	undo, err := f.file.SetScript(s, text)
	if err != nil {
		return nil, err
	}
	return f.checked(undo)
}

func (f *professional) libraries(device ID) []Library {
	a, ok := device.record.(*xcf.Activity)
	if !ok {
		return nil
	}
	all := make([]Library, len(a.Libraries))
	for i, l := range a.Libraries {
		v := Library{ID: idOf(l), FileName: label(fileText(l.FileName.Value)), Reason: f.file.CannotChange(l)}
		for _, other := range f.file.Activities {
			if slices.ContainsFunc(other.Libraries, func(o *xcf.Library) bool { return o == l || o.Member == l.Member && l.Member != nil }) {
				v.Activities++
			}
		}
		switch m := l.Member; {
		case strings.HasSuffix(strings.ToLower(l.FileName.Value), ".pjs"):
			v.NoText = v.Reason
		case m == nil:
			v.NoText = "The file of this library is missing."
		case m.Err != nil:
			v.NoText = "The file of this library is damaged."
		default:
			header, _ := xcf.ReadHeader(m.Data) // It returns the good fields with an error.
			v.Title, v.Author, v.Version = header.Title, header.Author, header.Version
			v.Text, v.data = joined(strings.ToValidUTF8(string(m.Data), "\ufffd")), m.Data
		}
		v.Title = cmp.Or(v.Title, v.FileName)
		all[i] = v
	}
	return all
}

func (f *professional) setLibrary(device, library ID, name string, data []byte) (changes, error) {
	a, ok := device.record.(*xcf.Activity)
	if !ok {
		return nil, errors.New("select an activity first")
	}
	var undo changes
	var err error
	if library.IsZero() {
		undo, err = f.file.AddLibrary(a, name, data)
	} else {
		l, _ := library.record.(*xcf.Library)
		if !slices.Contains(a.Libraries, l) {
			return nil, errNoLibrary
		}
		undo, err = f.file.ReplaceLibrary(l, data)
	}
	if err != nil {
		return nil, err
	}
	return f.checked(undo)
}

func (f *professional) removeLibrary(device, library ID) (changes, error) {
	a, l := device.record.(*xcf.Activity), library.record.(*xcf.Library)
	if why := f.file.CannotChange(l); why != "" {
		return nil, errors.New(strings.TrimSuffix(why, "."))
	}
	return f.checked(f.file.RemoveLibrary(a, l))
}
