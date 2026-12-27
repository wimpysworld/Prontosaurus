package archive

import (
	"bytes"
	"cmp"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// Real files nest 14 levels. The largest has fewer than 300,000 elements and
// attributes, which take more memory than their text.
const (
	maxDepth = 32
	maxNodes = 1 << 20
	// The name of each element holds a copy of its namespace. No real file has one.
	maxNamespace = 256
)

// FormatError describes a value that a format cannot accept.
type FormatError struct {
	Offset  int // Offset of the element in ConfigEdit.xml.
	Element string
	Reason  string
}

func (e *FormatError) Error() string {
	return fmt.Sprintf("ConfigEdit.xml offset %d: %s: %s", e.Offset, e.Element, e.Reason)
}

// Span is a range of bytes in the XML.
type Span struct {
	Offset int
	Length int
}

// Element is an XML element. The tree holds every element, with those
// that no model knows.
type Element struct {
	Span            // From the start tag to the end tag.
	Name     string // With the prefix or namespace of a name that has one.
	Attrs    []xml.Attr
	Children []*Element
	Text     string // Empty when the element has children.
	// Content is the range between the tags. For an element without an end tag,
	// such as <Name/>, it is empty and follows the element.
	Content Span

	Known bool // Set by a format whose model has a record or a reference for the id.
}

// Child returns the first child with the name, or nil.
func (e *Element) Child(name string) *Element {
	for _, c := range e.Children {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// Attr returns the value of an attribute without a namespace, or an empty string.
func (e *Element) Attr(name string) string {
	for _, a := range e.Attrs {
		if a.Name.Space == "" && a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func fullName(n xml.Name) string {
	if n.Space == "" {
		return n.Local
	}
	return n.Space + ":" + n.Local
}

// byteOrderMark starts some Professional files.
var byteOrderMark = []byte("\ufeff")

// ParseXML returns the root element.
func ParseXML(data []byte) (*Element, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	document := &Element{}
	open := []*Element{document}
	texts := [][]byte{nil} // The text of each open element.
	nodes := 0
	for {
		start := int(d.InputOffset())
		token, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("ConfigEdit.xml: %w", err)
		}
		end := int(d.InputOffset())
		parent := open[len(open)-1]
		switch token := token.(type) {
		case xml.StartElement:
			for _, a := range token.Attr {
				if (a.Name.Space == "xmlns" || a.Name == (xml.Name{Local: "xmlns"})) && len(a.Value) > maxNamespace {
					return nil, &FormatError{start, "document", fmt.Sprintf("a namespace has more than %d bytes", maxNamespace)}
				}
			}
			e := &Element{Span: Span{Offset: start}, Name: fullName(token.Name), Attrs: token.Attr, Content: Span{Offset: end}}
			if len(open) > maxDepth {
				return nil, &FormatError{start, e.Name, fmt.Sprintf("the elements nest more than %d levels", maxDepth)}
			}
			if nodes += 1 + len(token.Attr); nodes > maxNodes {
				return nil, &FormatError{start, e.Name, fmt.Sprintf("the file has more than %d elements and attributes", maxNodes)}
			}
			parent.Children = append(parent.Children, e)
			open = append(open, e)
			texts = append(texts, nil)
		case xml.EndElement:
			parent.Length = end - parent.Offset
			parent.Content.Length = start - parent.Content.Offset
			if len(parent.Children) == 0 {
				parent.Text = string(texts[len(open)-1])
			}
			open = open[:len(open)-1]
			texts = texts[:len(open)]
		case xml.CharData:
			texts[len(open)-1] = append(texts[len(open)-1], token...)
		case xml.Directive:
			// It can declare entities, and no real file has one.
			return nil, &FormatError{start, "document", "a DOCTYPE or an entity declaration is not permitted"}
		}
	}
	if bytes.HasPrefix(data, byteOrderMark) {
		texts[0] = texts[0][len(byteOrderMark):]
	}
	if len(document.Children) != 1 || len(bytes.TrimSpace(texts[0])) > 0 {
		return nil, &FormatError{0, "document", "it must have one root element and no other text"}
	}
	return document.Children[0], nil
}

// Patch replaces a range of the source.
type Patch struct {
	Span
	Text string
}

// Patcher collects the changes of a text. Patches at one offset keep their order.
type Patcher struct {
	Source  []byte
	Patches []Patch
}

// Apply returns a range of the source with the patches.
func (p *Patcher) Apply(s Span) ([]byte, error) {
	slices.SortStableFunc(p.Patches, func(a, b Patch) int { return cmp.Compare(a.Offset, b.Offset) })
	var out []byte
	at := s.Offset
	for _, c := range p.Patches {
		if c.Offset < at {
			return nil, &FormatError{c.Offset, "document", "two edits change the same text"}
		}
		out = append(append(out, p.Source[at:c.Offset]...), c.Text...)
		at = c.Offset + c.Length
	}
	return append(out, p.Source[at:s.Offset+s.Length]...), nil
}

// Patch adds the replacement of a range.
func (p *Patcher) Patch(s Span, text string) { p.Patches = append(p.Patches, Patch{s, text}) }

// Insert puts text at an offset in the content of an element.
func (p *Patcher) Insert(e *Element, at int, text string) {
	if end := e.Offset + e.Length; e.Content.Offset == end { // It has the form <Name/>.
		p.Patch(Span{end - len("/>"), len("/>")}, ">"+text+"</"+e.Name+">")
		return
	}
	p.Patch(Span{Offset: at}, text)
}

// Cut removes an element and the white space before it, down to an offset.
func (p *Patcher) Cut(e *Element, lowest int) {
	start := e.Offset
	for start > lowest && strings.IndexByte(" \t\r\n", p.Source[start-1]) >= 0 {
		start--
	}
	p.Patch(Span{start, e.Offset + e.Length - start}, "")
}
