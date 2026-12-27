package pcf

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
)

// Real files nest seven levels. The largest has fewer than 300,000 elements and
// attributes, which take more memory than their text.
const (
	maxDepth = 32
	maxNodes = 1 << 20
)

// FormatError describes a value that Decode cannot accept.
type FormatError struct {
	Offset  int // Offset of the element in ConfigEdit.xml.
	Element string
	Reason  string
}

func (e *FormatError) Error() string {
	return fmt.Sprintf("pcf: ConfigEdit.xml offset %d: %s: %s", e.Offset, e.Element, e.Reason)
}

func (e *Element) child(name string) *Element {
	for _, c := range e.Children {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func (e *Element) attr(name string) string {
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

// parseXML returns the root element.
func parseXML(data []byte) (*Element, error) {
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
			return nil, fmt.Errorf("pcf: ConfigEdit.xml: %w", err)
		}
		end := int(d.InputOffset())
		parent := open[len(open)-1]
		switch token := token.(type) {
		case xml.StartElement:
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
	if len(document.Children) != 1 || len(bytes.TrimSpace(texts[0])) > 0 {
		return nil, &FormatError{0, "document", "it must have one root element and no other text"}
	}
	return document.Children[0], nil
}
