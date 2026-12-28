package desktop

import (
	"cmp"
	"image"

	"github.com/guigui-gui/guigui"

	"github.com/wimpysworld/Prontosaurus/internal/document"
)

// setting has the controls for each kind of document.Field. One kind shows.
type setting struct {
	entry  field
	days   [len(dayLabels)]check
	on     check
	choice picker
}

var dayLabels = [...]string{"Mo", "Tu", "We", "Th", "Fr", "Sa", "Su"}

// buildSettings shows the settings of a timer or of the file. Settings one after
// the other with the same reason have it once, under the last one.
func (v *form) buildSettings(part document.Part, fields []document.Field) {
	d, locked := v.doc, v.doc.ReadOnly() != ""
	for i, f := range fields {
		if f.Reason != "" {
			from := (*column).value
			if f.Sentences[0] != "" {
				from = func(p *column) int { return p.left + p.px(20) } // Beside the icon.
				v.remarkAt("lock", f.Value.Text, theme.subtle, theme.ink, 1, func(p *column) int { return p.left })
			} else {
				v.fact(f.Label, cmp.Or(f.Value.Text, "None"), locked)
			}
			if !locked && (i+1 == len(fields) || fields[i+1].Reason != f.Reason) {
				v.noteAt(f.Reason, theme.subtle, from)
			}
			continue
		}
		w := v.settings[f.Label]
		if w == nil {
			w = &setting{}
			if v.settings == nil {
				v.settings = map[string]*setting{}
			}
			v.settings[f.Label] = w
		}
		set := func(value document.FieldValue) {
			v.change(func() error { return d.SetField(f.Label, value) })
		}
		switch f.Kind {
		case document.FieldDays:
			boxes := make([]*check, len(w.days))
			for i := range w.days {
				b, day := &w.days[i], uint8(1)<<i
				b.text, b.on = dayLabels[i], f.Value.Days&day != 0
				b.act = func() { set(document.FieldValue{Days: f.Value.Days ^ day}) }
				boxes[i] = b
			}
			v.checks(f.Label, boxes...)
		case document.FieldSwitch:
			w.on.text, w.on.on = f.Label, f.Value.On
			w.on.act = func() { set(document.FieldValue{On: !f.Value.On}) }
			v.checks("", &w.on)
		case document.FieldChoice:
			w.choice.set(f.Options, f.Value.Chosen, func(i int) { set(document.FieldValue{Chosen: i}) })
			v.picker(f.Label, &w.choice)
		default:
			w.entry.build(v.a, f.Label, part, f.Value.Text, func(text string) error {
				return d.SetField(f.Label, document.FieldValue{Text: text})
			})
			v.field(f.Label, &w.entry, 1, 1)
		}
	}
}

// checks adds check boxes in columns, on as many lines as they need. One whose
// text is too long for that starts at the left of the form.
func (v *form) checks(name string, boxes ...*check) {
	for _, w := range boxes {
		v.a.AddWidget(w)
		v.stops = append(v.stops, w)
		w.ring = v.ring
	}
	columns := func(p *column) (width, step, count int) {
		for _, w := range boxes {
			width = max(width, w.Measure(p.c, guigui.Constraints{}).X)
		}
		room := p.right - p.value() + ringRoom(p.c)
		count = max(1, min(len(boxes), room/width))
		return width, room / count, count
	}
	v.row(name, func(p *column) int {
		_, _, count := columns(p)
		return (len(boxes) + count - 1) / count * p.px(27)
	}, func(p *column, box image.Rectangle) {
		width, step, count := columns(p)
		if width > step {
			box.Min.X = p.left
		}
		for i, w := range boxes {
			at := box.Min.Add(image.Pt(i%count*step-ringRoom(p.c), i/count*p.px(27)))
			p.put(w, image.Rectangle{Min: at, Max: at.Add(image.Pt(width, p.px(27)))})
		}
	})
}

// buildEnds shows the two action lists of a timer. The selected one is under it.
func (v *form) buildEnds(counts []int) {
	if len(counts) == 0 {
		return
	}
	w := &v.ends
	w.rows = nil
	for i, name := range []string{"At the start", "At the end"} {
		k := remoteKey{HardKey: document.HardKey{Actions: counts[i]}}
		w.rows = append(w.rows, line{icon: "timer", text: name, note: k.actions()})
	}
	w.at, w.ring, w.pick = v.doc.List, v.ring, v.doc.SelectList
	v.list(w)
}
