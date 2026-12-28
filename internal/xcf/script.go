package xcf

import (
	"bytes"
	"encoding/xml"
	"errors"
	"slices"
	"strings"
)

// readScript returns the text of adjacent CDATA sections, which is how the
// vendor editors store "]]>". It takes the bytes of the file, because an XML
// parser changes CRLF. It returns false for content of another form.
func readScript(content []byte) (string, bool) {
	content = bytes.Trim(content, " \t\r\n")
	var text []byte
	for len(content) > 0 {
		section, ok := bytes.CutPrefix(content, []byte("<![CDATA["))
		if !ok {
			return "", false
		}
		part, rest, ok := bytes.Cut(section, []byte("]]>"))
		if !ok {
			return "", false
		}
		text, content = append(text, part...), rest
	}
	return string(text), true
}

// readPlain returns script text that is not in CDATA sections, with its line
// ends. It returns an empty string when the content has more than text.
func readPlain(content []byte) string {
	if bytes.Contains(content, []byte("<")) {
		return ""
	}
	// The XML parser changes a CR, but not a reference to one.
	content = bytes.ReplaceAll(content, []byte("\r"), []byte("&#13;"))
	var text string
	if err := xml.Unmarshal(slices.Concat([]byte("<Script>"), content, []byte("</Script>")), &text); err != nil {
		return ""
	}
	return text
}

// formatScript returns the content of a Script element in the form of the vendor
// editors. They ignore a script that is not in CDATA sections.
func formatScript(text string) string {
	return "<![CDATA[" + strings.ReplaceAll(text, "]]>", "]]]]><![CDATA[>") + "]]>"
}

// put sets p and returns the function that undoes and redoes it.
func put[T any](p *T, v T) func() {
	old := *p
	*p = v
	return func() { *p, old = old, *p }
}

// scriptOf returns the script of a record that can have one, or nil.
func scriptOf(owner any) *Script {
	switch o := owner.(type) {
	case *Activity:
		return &o.Script
	case *Page:
		return &o.Script
	case *Item:
		if o.Kind == ItemButton {
			return &o.Script
		}
	case *Key:
		if o.Kind == KeyHard {
			return &o.Script
		}
	}
	return nil
}

// find returns the first activity, page, item or key that a test accepts, or nil.
func (f *File) find(test func(any) bool) any {
	var inItems func([]*Item) any
	inItems = func(items []*Item) any {
		for _, i := range items {
			if test(i) {
				return i
			}
			if found := inItems(i.Items); found != nil {
				return found
			}
		}
		return nil
	}
	for _, a := range f.Activities {
		if test(a) {
			return a
		}
		for _, p := range a.Pages {
			if test(p) {
				return p
			}
			if found := inItems(p.Items); found != nil {
				return found
			}
		}
		for _, k := range a.Keys {
			if test(k) {
				return k
			}
		}
	}
	return nil
}

func linked(owner any) bool {
	i, ok := owner.(*Item)
	return ok && i.Linked.Value
}

// CannotScript says why the script of an activity, a page, an item or a key
// cannot change. It returns an empty string when it can.
func (f *File) CannotScript(owner any) string {
	s := scriptOf(owner)
	if s == nil {
		return "Only an activity, a page, a button and a hard key can have a script."
	}
	if f.Type == "9300" {
		return "The TSU9300 does not run scripts."
	}
	if linked(owner) {
		return "This button is linked to a hard key. Prontosaurus does not know which of the two scripts the remote runs."
	}
	if k, ok := owner.(*Key); ok {
		if !k.NoPunchThrough {
			return "This key uses the actions of the system activity."
		}
		if f.find(linked) != nil {
			return "This file links buttons to hard keys. Prontosaurus does not know which of the two scripts the remote runs."
		}
	}
	switch {
	case s.Repeated:
		return "This record has more than one script, and Prontosaurus reads only the first."
	case s.Plain && s.Body.Value == "":
		return "This script has a part that Prontosaurus does not know."
	}
	return f.cannotEdit()
}

// cannotEdit returns the reason of ReadOnly as a sentence.
func (f *File) cannotEdit() string {
	if reason := f.ReadOnly(); reason != "" {
		return "The file is read-only, because " + reason + "."
	}
	return ""
}

// SetScript changes the text of a script and keeps every byte of the new text. It
// refuses a character that XML 1.0 does not permit. The same text is no edit.
func (f *File) SetScript(s *Script, text string) ([]func(), error) {
	if text == s.Body.Value {
		return nil, nil
	}
	owner := f.find(func(o any) bool { return scriptOf(o) == s })
	if reason := f.CannotScript(owner); reason != "" {
		return nil, errors.New(strings.TrimSuffix(reason, "."))
	}
	if !permitted(lines(text)) {
		return nil, errors.New("the script has a character that the file cannot hold, such as a control character")
	}
	changed := *s
	changed.Body.Value, changed.Plain = text, false
	return []func(){put(s, changed)}, nil
}

// script is the only code that writes in the Script element of a record.
func (w *writer) script(parent *Element, s Script) {
	const name = "Script"
	e := child(parent, name)
	old, cdata := "", true
	if e != nil {
		content := w.Source[e.Content.Offset:][:e.Content.Length]
		if old, cdata = readScript(content); !cdata {
			old = readPlain(content)
		}
	}
	if s.Body.Value == old || !w.canChange(parent, name) {
		return
	}
	switch {
	case !cdata && old == "":
		w.fail(e, name, "the script has a part that Prontosaurus does not know")
	case !permitted(lines(s.Body.Value)):
		w.fail(parent, name, "the new script has a character that XML does not permit")
	case e != nil:
		w.replace(e, formatScript(s.Body.Value))
	default:
		w.add(parent, name, formatScript(s.Body.Value))
	}
	// Almost every real button and hard key with a script has this mark.
	const active = "ActiveScript"
	if old == "" && slices.Contains(known[parent.Name], active) && child(parent, active) == nil {
		w.add(parent, active, "")
	}
}
