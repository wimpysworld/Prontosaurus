package xcf

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/wimpysworld/Prontosaurus/internal/archive"
)

// Header is what an unprotected library says about itself.
type Header struct{ Title, Author, Version string }

var (
	headerLine    = regexp.MustCompile(`(?m)^[ \t*]*(@title|@author|@version)([ \t\r].*)?$`)
	headerText    = regexp.MustCompile(`^[a-zA-Z0-9 ,.;\-_:/@]{1,80}$`)
	headerVersion = regexp.MustCompile(`^([0-9]{1,3}\.[0-9]{1,3})(\s|$)`)
)

// ReadHeader reads the comment that the vendor editor needs in an unprotected
// library. The ProntoScript Developer's Guide has its rules in section 9.3. With
// an error, which names the first bad field, it returns the good fields.
func ReadHeader(js []byte) (Header, error) {
	var h Header
	if !utf8.Valid(js) {
		return h, errors.New("this library is not in UTF-8")
	}
	before, rest, found := strings.Cut(string(js), "/*!")
	comment, _, closed := strings.Cut(rest, "*/")
	if !found || !closed || strings.Count(before, "\n") >= 100 {
		return h, errors.New("this library has no header, which is a comment from /*! to */ that starts in the first 100 lines")
	}
	fields := map[string]string{}
	for _, line := range headerLine.FindAllStringSubmatch(comment, -1) {
		if _, again := fields[line[1]]; !again {
			fields[line[1]] = strings.TrimSpace(line[2])
		}
	}
	var err error
	bad := func(name, rule string) {
		problem := "this library has no " + name + " line in its header"
		if _, ok := fields[name]; ok {
			problem = "the " + name + " line in the header of this library must have " + rule
		}
		err = cmp.Or(err, errors.New(problem))
	}
	const rule = "1 to 80 letters, digits, spaces or characters of , . ; - _ : / @"
	if v := fields["@title"]; headerText.MatchString(v) {
		h.Title = v
	} else {
		bad("@title", rule)
	}
	if v := fields["@author"]; headerText.MatchString(v) {
		h.Author = v
	} else {
		bad("@author", rule)
	}
	if v := headerVersion.FindStringSubmatch(fields["@version"]); v != nil {
		h.Version = v[1]
	} else {
		bad("@version", "two numbers from 0 to 999 with a point between them")
	}
	return h, err
}

// CannotChange says why a library cannot change. It returns an empty string when
// it can.
func (f *File) CannotChange(l *Library) string {
	if strings.HasSuffix(archive.Key(l.FileName.Value), ".pjs") {
		return "Protected. It cannot be shown or changed."
	}
	return f.cannotEdit()
}

// plainName reports whether a new member can have the name. Windows does not
// permit some characters, and the archive writer does not mark a name as UTF-8.
func plainName(name string) bool {
	return !strings.ContainsFunc(name, func(r rune) bool {
		return r < ' ' || r > '~' || strings.ContainsRune(`/\:*?"<>|`, r)
	})
}

// AddLibrary adds a library to an activity. When the file has the same library
// already, the activity uses that one.
func (f *File) AddLibrary(a *Activity, name string, js []byte) ([]func(), error) {
	key := archive.Key("Libraries/" + name)
	m := f.Members[key]
	differs := m != nil && (m.Err != nil || !bytes.Equal(m.Data, js))
	// DeleteActivity leaves the files of its libraries, and those can change.
	used := slices.ContainsFunc(f.Activities, func(a *Activity) bool {
		return slices.ContainsFunc(a.Libraries, func(l *Library) bool { return l.Member == m })
	})
	reason := f.cannotEdit()
	switch {
	case reason != "":
	case f.Version == "5.0":
		reason = "a file of version 5.0 cannot have a library"
	case len(elements(a.Element, "Includes")) != 1:
		reason = "an activity of this kind cannot have a library"
	case strings.HasSuffix(archive.Key(name), ".pjs"):
		reason = "Prontosaurus cannot add a protected library"
	case !strings.HasSuffix(archive.Key(name), ".js") || !plainName(name):
		reason = "the file name of a library must end in .js and have only characters that Windows permits, without accents"
	case slices.ContainsFunc(a.Libraries, func(l *Library) bool { return archive.Key("Libraries/"+l.FileName.Value) == key }):
		reason = "the activity has a library with this file name. Use Replace to change it"
	case differs && used:
		reason = "the file has another library with this file name. Use Replace to change it"
	}
	if reason != "" {
		return nil, errors.New(strings.TrimSuffix(reason, "."))
	}
	if _, err := ReadHeader(js); err != nil {
		return nil, err
	}
	var undo []func()
	if m == nil || differs {
		m = &Member{Name: "Libraries/" + name, Data: bytes.Clone(js)}
		undo = append(undo, f.putMember(key, m))
	}
	l := &Library{Record: Record{ID: f.newID("Script")}, Member: m}
	l.FileName.Value = path.Base(m.Name)
	return append(undo, put(&a.Libraries, append(slices.Clip(a.Libraries), l))), nil
}

// putMember changes a copy of File.Members, because an undo needs the old one. A
// nil member deletes.
func (f *File) putMember(key string, m *Member) func() {
	members := maps.Clone(f.Members)
	if members[key] = m; m == nil {
		delete(members, key)
	}
	return put(&f.Members, members)
}

// ReplaceLibrary changes the content of a library for each activity that has it.
func (f *File) ReplaceLibrary(l *Library, js []byte) ([]func(), error) {
	old := l.Member
	reason := f.CannotChange(l)
	switch {
	case reason != "":
	case old == nil:
		reason = "the file of this library is missing"
	case !plainName(path.Base(old.Name)):
		reason = "Prontosaurus cannot write the file name of this library"
	}
	if reason != "" {
		return nil, errors.New(strings.TrimSuffix(reason, "."))
	}
	if _, err := ReadHeader(js); err != nil {
		return nil, err
	}
	if old.Err == nil && bytes.Equal(old.Data, js) {
		return nil, nil
	}
	m := &Member{Name: old.Name, Data: bytes.Clone(js)}
	undo := []func(){f.putMember(archive.Key(m.Name), m)}
	for _, a := range f.Activities {
		for _, other := range a.Libraries {
			if other.Member == old {
				undo = append(undo, put(&other.Member, m))
			}
		}
	}
	return undo, nil
}

// RemoveLibrary removes a library from an activity, and from the file when no
// other activity has it. It does nothing when CannotChange has a reason.
func (f *File) RemoveLibrary(a *Activity, l *Library) []func() {
	at := slices.Index(a.Libraries, l)
	if at < 0 || f.CannotChange(l) != "" {
		return nil
	}
	undo := []func(){put(&a.Libraries, slices.Delete(slices.Clone(a.Libraries), at, at+1))}
	used := slices.ContainsFunc(f.Activities, func(a *Activity) bool {
		return slices.ContainsFunc(a.Libraries, func(other *Library) bool { return other.Member == l.Member })
	})
	if l.Member != nil && !used {
		undo = append(undo, f.putMember(archive.Key(l.Member.Name), nil))
	}
	return undo
}

// changedMembers returns the difference between File.Members and the archive, in
// the form that archive.Replace takes.
func (f *File) changedMembers() (deleted map[string]bool, added []*Member) {
	deleted = map[string]bool{}
	for key, m := range f.stored {
		if f.Members[key] != m {
			deleted[key] = true
		}
	}
	for _, key := range slices.Sorted(maps.Keys(f.Members)) {
		if m := f.Members[key]; f.stored[key] != m {
			added = append(added, m)
		}
	}
	return deleted, added
}

// libraries writes the list of an activity. A present entry changes only when a
// copied activity gives it another id.
func (w *writer) libraries(a *Activity) {
	const name = "Includes"
	kept := map[*Element]bool{}
	var entries strings.Builder
	list := child(a.Element, name)
	for _, l := range a.Libraries {
		if l.Element != nil {
			kept[l.Element] = true
			w.setID(l.Element, l.ID)
			continue
		}
		if list == nil || !w.canChange(a.Element, name) {
			w.fail(a.Element, name, "this record cannot have a library")
			return
		}
		line := w.newLine(list) + "  "
		fmt.Fprintf(&entries, `%s<Script Id="%s" AutoInclude="True">%s  <FileName>%s</FileName>%s</Script>`,
			line, l.ID, line, escaper.Replace(l.FileName.Value), line)
	}
	for _, e := range elements(a.Element, name) {
		var removed []*Element
		rest := w.stored(e.Content)
		for _, c := range e.Children {
			if c.Name == "Script" && !kept[c] {
				removed = append(removed, c)
				rest = strings.Replace(rest, w.stored(c.Span), "", 1)
			}
		}
		added := ""
		if e == list {
			added = entries.String()
		}
		switch {
		case len(removed) == 0 && added == "":
		case strings.TrimSpace(rest) == "": // No entry stays.
			if added != "" {
				added += w.newLine(e)
			}
			w.replace(e, added)
		default:
			for _, c := range removed {
				w.Cut(c, e.Content.Offset)
			}
			last := e.Children[len(e.Children)-1]
			w.Patch(Span{Offset: last.Offset + last.Length}, added)
		}
	}
}
