package desktop

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strconv"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/basicwidget/basicwidgetdraw"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/wimpysworld/Prontosaurus/internal/document"
)

type stepPosition struct {
	list  document.ID
	index int
}

// steps edits the action list of the selection. It is a part of the form.
type steps struct {
	doc                   *document.Document
	heading, note         bw.Text
	list                  stepList
	add, remove, up, down control

	kind, device, panel, target picker
	time, name, code            field
	fixed                       bool        // The control cannot get actions.
	settle                      func() bool // As Document.Settle, but the draft can be unfinished.

	// The draft is the selected step as the pickers show it. It goes in the
	// document when it has every target, so an unfinished choice changes nothing.
	draft  document.Step
	loaded document.Step // The draft before the person changed it.
	at     stepPosition  // The step that the draft belongs to.
	entry  int           // Changes when the fields must drop what they hold.
	// within is the panel of the target button.
	within document.ID
}

// all returns the actions of the list that the draft belongs to.
func (s *steps) all() []document.Step { return s.doc.Steps(s.at.list) }

// load makes the draft agree with the selected step.
func (s *steps) load() {
	s.entry++
	s.draft, s.within = document.NewStep(-1), document.ID{}
	if all := s.all(); len(all) > 0 {
		s.draft = all[s.at.index]
		s.within = s.doc.PanelOf(s.draft.Button, s.draft.Device)
	}
	s.loaded = s.draft
}

// missing names what the draft needs before it can go in the document.
func (s *steps) missing() string {
	if len(s.all()) == 0 {
		return ""
	}
	a := &s.draft
	switch a.Kind {
	case document.KindIRCode:
		if !a.HasCode() {
			return "Enter the Pronto Hex"
		}
	case document.KindButton, document.KindKey, document.KindDevice, document.KindPanel:
		ids, _ := s.doc.Keys(a.Device)
		switch {
		case a.Device.IsZero():
			return "Choose a device"
		case a.Kind == document.KindButton && a.Button.IsZero() && s.within.IsZero(), a.Kind == document.KindPanel && a.Panel.IsZero():
			return "Choose a " + s.doc.Traits().PanelWord
		case a.Kind == document.KindButton && a.Button.IsZero():
			return "Choose a button"
		case a.Kind == document.KindKey && !slices.Contains(ids, a.Key):
			return "Choose a key"
		}
	}
	return ""
}

// unfinished returns the widget where the draft waits for a target, and what it
// needs, or nil.
func (s *steps) unfinished() (guigui.Widget, string) {
	missing := s.missing()
	if missing == "" || s.draft == s.loaded {
		return nil, ""
	}
	for _, p := range s.pickers() {
		if p.current < 0 {
			return p, missing
		}
	}
	return &s.code.input, missing
}

// drop shows the action of the file again when the draft is unfinished.
func (s *steps) drop() {
	if at, _ := s.unfinished(); at != nil {
		s.at = stepPosition{}
	}
}

// use replaces the draft.
func (s *steps) use(a document.Step) {
	s.draft = a
	if s.missing() == "" {
		s.doc.SetStep(s.at.list, s.at.index, a)
	}
}

// canInsert reports whether the selection can get an action.
func (s *steps) canInsert() bool {
	list := s.doc.Actions()
	return !list.IsZero() && (len(s.doc.Steps(list)) > 0 || !s.doc.HasSystemFunction())
}

// insert puts an action after the selected one, and reports whether it could.
func (s *steps) insert() bool {
	if !s.doc.Settled() {
		return false
	}
	list := s.doc.Actions()
	to := min(s.doc.Step+1, len(s.doc.Steps(list)))
	s.doc.InsertStep(list, to, document.NewStep(document.KindWait)) // Waiting needs no target.
	s.at = stepPosition{}
	return true
}

func (s *steps) controls() []*control { return []*control{&s.add, &s.remove, &s.up, &s.down} }

// pickers returns the pickers for the draft.
func (s *steps) pickers() []*picker {
	if len(s.all()) == 0 || s.draft.Kind < 0 {
		return nil
	}
	switch s.draft.Kind {
	case document.KindButton:
		return []*picker{&s.kind, &s.device, &s.panel, &s.target}
	case document.KindKey:
		return []*picker{&s.kind, &s.device, &s.target}
	case document.KindDevice:
		return []*picker{&s.kind, &s.device}
	case document.KindPanel:
		return []*picker{&s.kind, &s.device, &s.panel}
	}
	return []*picker{&s.kind}
}

// fields returns the entries for the draft.
func (s *steps) fields() []*field {
	switch {
	case len(s.all()) == 0:
	case s.draft.Kind == document.KindWait:
		return []*field{&s.time}
	case s.draft.Kind == document.KindIRCode:
		return []*field{&s.name, &s.code}
	}
	return nil
}

func (s *steps) stops() []guigui.Widget {
	if len(s.all()) == 0 {
		if s.fixed {
			return nil
		}
		return []guigui.Widget{&s.add}
	}
	stops := []guigui.Widget{&s.list}
	for _, w := range s.controls() {
		stops = append(stops, w)
	}
	for _, w := range s.pickers() {
		stops = append(stops, w)
	}
	for _, f := range s.fields() {
		stops = append(stops, &f.input)
	}
	return stops
}

func (s *steps) build(c *guigui.Context, a *guigui.ChildAdder, ring bool) {
	d, list := s.doc, s.doc.Actions()
	all := d.Steps(list)
	if at := (stepPosition{list, d.Step}); s.at != at {
		s.at = at
		s.load()
	}

	a.AddWidget(&s.heading)
	setText(&s.heading, "Actions, in order", theme.ink, 1, true)
	s.add.text, s.remove.text, s.up.text, s.down.text = "Add", "Remove", "Up", "Down"
	s.add.act = func() { s.insert() }
	s.remove.act = func() {
		if !s.settle() {
			return
		}
		if len(all) == 1 {
			c.SetFocused(&s.add, true) // Remove goes away.
		}
		d.RemoveStep(list, d.Step)
		s.at = stepPosition{}
	}
	move := func(by int) func() {
		return func() {
			if to := d.Step + by; to >= 0 && to < len(all) && d.Settled() {
				d.MoveStep(list, d.Step, to)
			}
		}
	}
	s.up.act, s.down.act = move(-1), move(1)
	a.AddWidget(&s.note)
	setNote(&s.note, d.StepNote(list))
	s.fixed = d.HasSystemFunction()
	if len(all) == 0 && s.fixed {
		setNote(&s.note, "The file gives this control a system function (GID), so it cannot have actions.")
		return
	}
	a.AddWidget(&s.add)
	if len(all) == 0 {
		setNote(&s.note, "There are no actions.")
		s.add.ring = ring
		return
	}
	a.AddWidget(&s.list)
	s.list.doc, s.list.ring = d, ring
	for _, w := range s.controls() {
		a.AddWidget(w)
		w.ring = ring
	}

	if s.draft.Kind < 0 {
		setNote(&s.note, "This action cannot change here. You can move it or remove it.")
		return
	}
	if missing := s.missing(); missing != "" {
		setNote(&s.note, missing+" to finish this action. Until then, the list keeps the old one.")
		setText(&s.note, s.note.Value(), theme.warning.text, 1, false)
	}
	s.buildPickers()
	for _, p := range s.pickers() {
		a.AddWidget(p)
		p.ring = ring
		pick := p.pick
		p.pick = func(i int) {
			if s.settle() {
				pick(i)
			}
		}
	}
	switch s.draft.Kind {
	case document.KindWait:
		s.time.build(a, "Milliseconds", s.entry, strconv.Itoa(s.draft.Delay), func(text string) error {
			// The file has 32 bits, but Tonto reads them as a signed number.
			n, err := wholeNumber(text, 0, math.MaxInt32)
			if err == nil {
				to := s.draft
				to.Delay = n
				s.use(to)
			}
			return err
		})
	case document.KindIRCode:
		s.name.build(a, "Name of the IR code", s.entry, s.draft.CodeName(), func(text string) error {
			if text == s.draft.CodeName() {
				return nil
			}
			to, err := s.draft.WithCodeName(text)
			if err == nil {
				s.use(to)
			}
			return err
		})
		s.code.input.SetMultiline(true)
		s.code.input.SetWrapMode(bw.WrapModeNormal)
		s.code.build(a, "Pronto Hex", s.entry, s.draft.CodeHex(), func(text string) error {
			err := d.SetCommand(list, d.Step, s.draft, text)
			if err == nil {
				s.draft = d.Steps(list)[d.Step]
			}
			return err
		})
		s.code.input.SetVerticalAlign(bw.VerticalAlignTop)
	}
}

func (s *steps) buildPickers() {
	d, draft := s.doc, s.draft
	kinds, names := d.Kinds(s.at.list, s.at.index)
	s.kind.set("What the action does", names, slices.Index(kinds, draft.Kind), func(i int) {
		s.entry++
		s.within = document.ID{}
		s.draft = document.NewStep(kinds[i])
		s.use(s.draft)
	})

	devices, names := d.Devices()
	s.device.set("Device", names, slices.Index(devices, draft.Device), func(i int) {
		s.within = document.ID{}
		to := document.NewStep(draft.Kind)
		to.Device, to.Key = devices[i], draft.Key
		s.use(to)
	})
	if draft.Device.IsZero() {
		s.panel.set(document.Capital(d.Traits().PanelWord), nil, -1, nil)
		s.target.set("Target", nil, -1, nil)
		return
	}

	panels, names := d.Panels(draft.Device)
	shown := draft.Panel
	if draft.Kind == document.KindButton {
		shown = s.within
	}
	s.panel.set(document.Capital(d.Traits().PanelWord), names, slices.Index(panels, shown), func(i int) {
		to := document.NewStep(draft.Kind)
		to.Device = draft.Device
		if draft.Kind == document.KindPanel {
			to.Panel = panels[i]
			s.use(to)
			return
		}
		s.within = panels[i]
		s.draft = to
	})

	if draft.Kind == document.KindKey {
		ids, keys := d.Keys(draft.Device)
		s.target.set("Key", keys, slices.Index(ids, draft.Key), func(i int) {
			to := document.NewStep(draft.Kind)
			to.Device, to.Key = draft.Device, ids[i]
			s.use(to)
		})
		return
	}
	var buttons []document.ID
	names = nil
	if !s.within.IsZero() {
		buttons, names = d.Buttons(s.within)
	}
	s.target.set("Button", names, slices.Index(buttons, draft.Button), func(i int) {
		to := document.NewStep(draft.Kind)
		to.Device, to.Button = draft.Device, buttons[i]
		s.use(to)
	})
}

func (s *steps) place(p *column) {
	p.text(&s.heading)
	if len(s.all()) == 0 {
		p.text(&s.note)
		if !s.fixed {
			p.pair(&s.add, nil)
		}
		return
	}
	p.full(&s.list)
	p.pair(&s.add, &s.remove)
	p.pair(&s.up, &s.down)
	if s.note.Value() != "" {
		p.text(&s.note)
	}
	for _, w := range s.pickers() {
		p.full(w)
	}
	u := bw.UnitSize(p.c)
	switch s.draft.Kind {
	case document.KindWait:
		p.row(u, &s.time)
	case document.KindIRCode:
		p.row(u, &s.name)
		p.row(6*u, &s.code)
	}
}

// stepList shows the actions in words, and selects one. Its bounds include the
// room for the focus ring.
type stepList struct {
	guigui.DefaultWidget
	doc   *document.Document
	lines guigui.WidgetSlice[*bw.Text]
	ring  bool
}

func (v *stepList) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteUint64(v.doc.Revision)
	k.WriteBool(v.ring)
}

func (v *stepList) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	all := v.doc.StepTexts(v.doc.Actions())
	v.lines.SetLen(len(all))
	for i, t := range v.lines.All() {
		a.AddWidget(t)
		c.SetPassthrough(t, true)
		setNote(t, fmt.Sprintf("%d. %s", i+1, all[i]))
		setText(t, t.Value(), theme.ink, 1, false)
	}
	return nil
}

// row returns the bounds of one action, from the corner of the list. The index
// after the last one gives the end of the list.
func (v *stepList) row(c *guigui.Context, width, index int) image.Rectangle {
	room := ringRoom(c)
	r := image.Rect(room, room, width-room, room)
	for i, t := range v.lines.All() {
		if i > index {
			break
		}
		r.Min.Y = r.Max.Y
		r.Max.Y += t.Measure(c, guigui.FixedWidthConstraints(r.Dx()-2*room)).Y + room
	}
	return r
}

func (v *stepList) Measure(c *guigui.Context, constraints guigui.Constraints) image.Point {
	width, _ := constraints.FixedWidth()
	return image.Pt(width, v.row(c, width, v.lines.Len()).Max.Y+ringRoom(c))
}

func (v *stepList) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	room := ringRoom(c)
	y := b.Bounds().Min.Y + room
	for _, t := range v.lines.All() {
		left, right := b.Bounds().Min.X+2*room, b.Bounds().Max.X-2*room
		height := t.Measure(c, guigui.FixedWidthConstraints(right-left)).Y
		l.LayoutWidget(t, image.Rect(left, y+room/2, right, y+room/2+height))
		y += height + room
	}
}

func (v *stepList) HandlePointingInput(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	if !b.IsHitAtCursor() || !inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		return guigui.HandleInputResult{}
	}
	c.SetFocused(v, true) // This commits an entry, so it comes before the selection.
	at := image.Pt(ebiten.CursorPosition()).Sub(b.Bounds().Min)
	for i := range v.lines.Len() {
		if at.In(v.row(c, b.Bounds().Dx(), i)) {
			v.doc.SelectStep(i)
			break
		}
	}
	return guigui.HandleInputByWidget(v)
}

func (v *stepList) HandleButtonInput(*guigui.Context, *guigui.WidgetBounds) guigui.HandleInputResult {
	last := v.lines.Len() - 1
	for key, move := range map[ebiten.Key]int{ebiten.KeyUp: -1, ebiten.KeyDown: 1, ebiten.KeyHome: -last, ebiten.KeyEnd: last} {
		if d := inpututil.KeyPressDuration(key); d == 1 || d >= 24 && d%3 == 0 {
			v.doc.SelectStep(max(0, min(v.doc.Step+move, last)))
			return guigui.HandleInputByWidget(v)
		}
	}
	return guigui.HandleInputResult{}
}

func (v *stepList) CursorShape(*guigui.Context, *guigui.WidgetBounds) (ebiten.CursorShapeType, bool) {
	return ebiten.CursorShapePointer, true
}

func (v *stepList) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	radius := bw.UnitSize(c) / 4
	r := v.row(c, b.Bounds().Dx(), v.doc.Step).Add(b.Bounds().Min)
	basicwidgetdraw.DrawRoundedRect(c, dst, r, theme.selection.wash, radius)
	if v.ring && c.IsFocused(v) {
		border(c, dst, b.Bounds(), theme.selection.fill, radius, 2)
	}
}
