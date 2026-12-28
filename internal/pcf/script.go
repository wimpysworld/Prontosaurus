package pcf

import (
	"bytes"
	"cmp"
	"errors"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/archive"
)

// Only a button and a page of version 4.1 can have a script.

const cdataStart, cdataEnd = "<![CDATA[", "]]>"

// readScript returns the text of the CDATA sections of a Script element, and their
// range. It takes the bytes of the file, because an XML parser changes CRLF. It
// returns false for content of another form.
func readScript(source []byte, e *Element) (text string, sections Span, ok bool) {
	content := source[e.Content.Offset:][:e.Content.Length]
	start := len(content) - len(bytes.TrimLeft(content, " \t\r\n"))
	content = bytes.TrimSpace(content)
	sections = Span{Offset: e.Content.Offset + start, Length: len(content)}
	var out strings.Builder
	for len(content) > 0 {
		section, found := bytes.CutPrefix(content, []byte(cdataStart))
		part, rest, ended := bytes.Cut(section, []byte(cdataEnd))
		if !found || !ended {
			return "", sections, false
		}
		out.Write(part)
		content = bytes.TrimSpace(rest)
	}
	return out.String(), sections, true
}

// scriptOf returns the script of a record and the element that holds it, or nil for
// a record that cannot have one.
func scriptOf(owner any) (*string, *Element) {
	switch r := owner.(type) {
	case *Item:
		if r.Kind == ItemButton {
			return &r.Script, cmp.Or(r.Element, r.from).Child(ItemButton)
		}
	case *Page:
		return &r.Script, cmp.Or(r.Element, r.from)
	}
	return nil, nil
}

func (f *File) readScripts() {
	if !f.pro41() {
		return
	}
	read := func(owner any) {
		if s, parent := scriptOf(owner); s != nil {
			if e := parent.Child("Script"); e != nil {
				*s, _, _ = readScript(f.XML, e)
			}
		}
	}
	for _, i := range f.Items {
		read(i)
	}
	for _, p := range f.Pages {
		read(p)
	}
}

// CannotScript says in one sentence why the script of a button or a page cannot
// change, or returns an empty string. The caller also checks ReadOnly.
func (f *File) CannotScript(owner any) string {
	_, parent := scriptOf(owner)
	var first *Element
	for _, e := range parent.Children {
		switch {
		case e.Name != "Script":
		case first != nil:
			return "This record has more than one script, and Prontosaurus reads only the first."
		default:
			first = e
		}
	}
	if first != nil {
		if _, _, ok := readScript(f.source, first); !ok {
			return "This script has a part that Prontosaurus does not know."
		}
	}
	return ""
}

// SetScript changes the script of a button or a page, and keeps every byte of the
// new text. The caller first checks CannotScript.
func (f *File) SetScript(owner any, text string) ([]func(), error) {
	if strings.Contains(text, cdataEnd) { // No real file shows its form.
		return nil, errors.New("a file of version 4.1 cannot hold ]]> in a script")
	}
	if _, err := archive.ParseXML([]byte("<Script>" + cdataStart + text + cdataEnd + "</Script>")); err != nil {
		return nil, errors.New("the script has a character that the file cannot hold, such as a control character")
	}
	var undo []func()
	s, _ := scriptOf(owner)
	change(&undo, s)
	*s = text
	return undo, nil
}

// script writes a changed script. Every real button with a script also has the
// element ActiveScript.
func (w *writer) script(owner any) {
	const active = "ActiveScript"
	s, parent := scriptOf(owner)
	if s == nil || !w.file.pro41() {
		return
	}
	e, old, sections := parent.Child("Script"), "", Span{}
	if e != nil {
		old, sections, _ = readScript(w.Source, e)
	}
	if *s == old {
		return
	}
	before := []string{"Name", "ScriptName"}
	if parent.Name == ItemButton {
		before = []string{"ActionList", active}
	}
	at := place(parent, before[0]) // A new action list of this save goes there first.
	for _, name := range before {
		if c := parent.Child(name); c != nil {
			at = c.Offset + c.Length
		}
	}
	if parent.Name == ItemButton && old == "" && parent.Child(active) == nil {
		w.Insert(parent, at, w.eol+"<"+active+"/>")
	}
	text := cdataStart + *s + cdataEnd
	switch {
	case e == nil:
		w.Insert(parent, at, w.eol+"<Script>"+w.eol+text+w.eol+"</Script>")
	case sections.Length > 0:
		w.Patch(sections, text)
	case e.Content.Length > 0:
		w.Patch(e.Content, w.eol+text+w.eol)
	default:
		w.Insert(e, e.Content.Offset, w.eol+text+w.eol)
	}
}
