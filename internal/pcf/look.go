package pcf

import (
	"fmt"
	"strings"
)

// look patches the font, the colours and the alignment of an item. e is the
// ITEM, which has the alignment. The rest is in the element of the kind.
func (w *writer) look(r *Item, e *Element) {
	f := w.file
	if strings.TrimSpace(f.oldText(e, "TextAlignment")) != r.TextAlignment.Value {
		w.value(e, "TextAlignment", r.TextAlignment.Value)
	}
	e = e.child(r.Kind)
	for _, c := range []struct {
		name  string
		value Color
	}{
		{"TextColor", r.TextColor.Value},
		{"BGColor", r.BGColor.Value},
		{"TextColorPressed", r.TextColorPressed.Value},
		{"BGColorPressed", r.BGColorPressed.Value},
	} {
		if old, _ := parseColor(f.oldText(e, c.name)); old != c.value {
			w.value(e, c.name, fmt.Sprintf("%d %d %d", c.value.R, c.value.G, c.value.B))
		}
	}
	if old, _ := parseFont(strings.TrimSpace(f.oldText(e, "Font"))); old != r.Font.Value {
		w.value(e, "Font", fmt.Sprintf("%s %d", r.Font.Value.Name, r.Font.Value.Size))
	}
}
