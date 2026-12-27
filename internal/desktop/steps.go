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

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// noKey is the P2 of a draft that waits for a hard key.
const noKey = math.MaxUint32

// stepKinds holds the actions that the editor can make. The others stay in a
// list as they are.
var stepKinds = []struct {
	name   string
	action ccf.Action // Without its target.
}{
	{"Send an IR code", ccf.Action{Type: ccf.ActionIRCode}},
	{"Wait", ccf.Action{Type: ccf.ActionDelay, P2: 100}},
	{"Press a button", ccf.Action{Type: ccf.ActionButtonAlias}},
	{"Press a hard key", ccf.Action{Type: ccf.ActionKeyAlias, P2: noKey}},
	{"Run the actions of a device", ccf.Action{Type: ccf.ActionDeviceAlias}},
	{"Go to a panel", ccf.Action{Type: ccf.ActionJump}},
	{"Go forward", ccf.Action{Type: ccf.ActionJump, P2: ccf.JumpForward}},
	{"Go back", ccf.Action{Type: ccf.ActionJump, P2: ccf.JumpBack}},
	{"Scroll down", ccf.Action{Type: ccf.ActionJump, P2: ccf.JumpScrollDown}},
	{"Scroll up", ccf.Action{Type: ccf.ActionJump, P2: ccf.JumpScrollUp}},
}

// kindOf returns the index of an action in stepKinds, or -1.
func kindOf(a *ccf.Action) int {
	for i := range stepKinds {
		k := &stepKinds[i].action
		if k.Type == a.Type && k.IsSpecialJump() == a.IsSpecialJump() && (!a.IsSpecialJump() || k.P2 == a.P2) {
			return i
		}
	}
	return -1
}

type stepPosition struct {
	list  **ccf.ActionList
	index int
}

// steps edits the action list of the selection. It is a part of the form.
type steps struct {
	doc                   *document
	heading, note         bw.Text
	list                  stepList
	add, remove, up, down control

	kind, device, panel, target picker
	time, name, code            field

	// The draft is the selected step as the pickers show it. It goes in the
	// document when it has every target, so an unfinished choice changes nothing.
	draft  ccf.Action
	loaded ccf.Action   // The draft before the person changed it.
	at     stepPosition // The step that the draft belongs to.
	entry  int          // Changes when the fields must drop what they hold.
	// within is the panel of the target button.
	within *ccf.Panel
}

// all returns the actions of the list that the draft belongs to.
func (s *steps) all() []ccf.Action {
	if s.at.list == nil {
		return nil
	}
	return stepsIn(*s.at.list)
}

// load makes the draft agree with the selected step.
func (s *steps) load() {
	s.entry++
	s.draft, s.within = ccf.Action{}, nil
	if all := s.all(); len(all) > 0 {
		s.draft = all[s.at.index]
		s.within = s.doc.uses.buttons[s.draft.Button].panel
	}
	s.prepare()
	s.loaded = s.draft
}

// prepare gives a draft without a command an empty one, which can hold a name.
func (s *steps) prepare() {
	if s.draft.Type == ccf.ActionIRCode && s.draft.IRCode == nil {
		s.draft.IRCode = &ccf.IRCode{}
	}
}

// missing names what the draft needs before it can go in the document.
func (s *steps) missing() string {
	if len(s.all()) == 0 {
		return ""
	}
	a := &s.draft
	switch a.Type {
	case ccf.ActionIRCode:
		if a.IRCode.Data == nil {
			return "Enter the Pronto Hex"
		}
	case ccf.ActionButtonAlias, ccf.ActionKeyAlias, ccf.ActionDeviceAlias, ccf.ActionJump:
		switch {
		case a.IsSpecialJump():
		case a.Device == nil:
			return "Choose a device"
		case a.Type == ccf.ActionButtonAlias && a.Button == nil && s.within == nil, a.Type == ccf.ActionJump && a.Panel == nil:
			return "Choose a panel"
		case a.Type == ccf.ActionButtonAlias && a.Button == nil:
			return "Choose a button"
		case a.Type == ccf.ActionKeyAlias && int64(a.P2) >= int64(len(s.doc.file.KeyNames())):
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

// use replaces the draft.
func (s *steps) use(a ccf.Action) {
	s.draft = a
	if s.missing() == "" {
		s.doc.setStep(s.at.list, s.at.index, a)
	}
}

func (s *steps) controls() []*control { return []*control{&s.add, &s.remove, &s.up, &s.down} }

// pickers returns the pickers for the draft.
func (s *steps) pickers() []*picker {
	if len(s.all()) == 0 || kindOf(&s.draft) < 0 {
		return nil
	}
	switch s.draft.Type {
	case ccf.ActionButtonAlias:
		return []*picker{&s.kind, &s.device, &s.panel, &s.target}
	case ccf.ActionKeyAlias:
		return []*picker{&s.kind, &s.device, &s.target}
	case ccf.ActionDeviceAlias:
		return []*picker{&s.kind, &s.device}
	case ccf.ActionJump:
		if !s.draft.IsSpecialJump() {
			return []*picker{&s.kind, &s.device, &s.panel}
		}
	}
	return []*picker{&s.kind}
}

// fields returns the entries for the draft.
func (s *steps) fields() []*field {
	switch {
	case len(s.all()) == 0:
	case s.draft.Type == ccf.ActionDelay:
		return []*field{&s.time}
	case s.draft.Type == ccf.ActionIRCode:
		return []*field{&s.name, &s.code}
	}
	return nil
}

func (s *steps) stops() []guigui.Widget {
	if len(s.all()) == 0 {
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
	d, list := s.doc, s.doc.actions()
	all := stepsIn(*list)
	if at := (stepPosition{list, d.step}); s.at != at {
		s.at = at
		s.load()
	}

	a.AddWidget(&s.heading)
	setText(&s.heading, "Actions, in order", theme.ink, 1, true)
	s.add.text, s.remove.text, s.up.text, s.down.text = "Add", "Remove", "Up", "Down"
	s.add.act = func() {
		to := min(d.step+1, len(all))
		d.insertStep(list, to, stepKinds[1].action) // Waiting needs no target.
		d.selectStep(to)
		s.at = stepPosition{}
	}
	s.remove.act = func() {
		if len(all) == 1 {
			c.SetFocused(&s.add, true) // Remove goes away.
		}
		d.removeStep(list, d.step)
		d.selectStep(max(0, min(d.step, len(all)-2)))
		s.at = stepPosition{}
	}
	move := func(by int) func() {
		return func() {
			if to := d.step + by; to >= 0 && to < len(all) {
				d.moveStep(list, d.step, to)
				d.selectStep(to)
				s.at.index = to // Keep a draft and a wrong entry.
			}
		}
	}
	s.up.act, s.down.act = move(-1), move(1)
	a.AddWidget(&s.add)
	a.AddWidget(&s.note)
	setNote(&s.note, "")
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

	kind := kindOf(&s.draft)
	if kind < 0 {
		setNote(&s.note, "This action cannot change here. You can move it or remove it.")
		return
	}
	if missing := s.missing(); missing != "" {
		setNote(&s.note, missing+" to finish this action. Until then, the list keeps the old one.")
		setText(&s.note, s.note.Value(), theme.warning.text, 1, false)
	}
	s.buildPickers(kind)
	for _, p := range s.pickers() {
		a.AddWidget(p)
		p.ring = ring
	}
	switch s.draft.Type {
	case ccf.ActionDelay:
		s.time.build(a, "Milliseconds", s.entry, strconv.FormatUint(uint64(s.draft.P2), 10), func(text string) error {
			// The file has 32 bits, but Tonto reads them as a signed number.
			n, err := wholeNumber(text, 0, math.MaxInt32)
			if err == nil {
				to := s.draft
				to.P2 = uint32(n) //nolint:gosec // wholeNumber limits n.
				s.use(to)
			}
			return err
		})
	case ccf.ActionIRCode:
		s.name.build(a, "Name of the IR code", s.entry, textOf(s.draft.IRCode.Name), func(text string) error {
			if text == textOf(s.draft.IRCode.Name) {
				return nil
			}
			name, err := newString(text)
			if err == nil {
				to := s.draft
				to.IRCode = &ccf.IRCode{Name: name, Prefix: s.draft.IRCode.Prefix, Data: s.draft.IRCode.Data}
				s.use(to)
			}
			return err
		})
		s.code.input.SetMultiline(true)
		s.code.input.SetWrapMode(bw.WrapModeNormal)
		s.code.build(a, "Pronto Hex", s.entry, ccf.FormatProntoHex(s.draft.IRCode.Data), func(text string) error {
			err := d.setCommand(list, d.step, s.draft.IRCode.Name, text)
			if err == nil {
				s.draft = (*list).Actions[d.step]
			}
			return err
		})
		s.code.input.SetVerticalAlign(bw.VerticalAlignTop)
	}
}

func (s *steps) buildPickers(kind int) {
	d, draft := s.doc, s.draft
	kinds := make([]string, len(stepKinds))
	for i, k := range stepKinds {
		kinds[i] = k.name
	}
	s.kind.set("What the action does", kinds, kind, func(i int) {
		s.entry++
		s.within = nil
		s.draft = stepKinds[i].action
		s.prepare()
		s.use(s.draft)
	})

	devices, names := d.devices()
	s.device.set("Device", names, slices.Index(devices, draft.Device), func(i int) {
		s.within = nil
		to := ccf.Action{Type: draft.Type, Device: devices[i]}
		if draft.Type == ccf.ActionKeyAlias {
			to.P2 = draft.P2
		}
		s.use(to)
	})
	if draft.Device == nil {
		s.panel.set("Panel", nil, -1, nil)
		s.target.set("Target", nil, -1, nil)
		return
	}

	panels, names := d.panelsOf(draft.Device)
	shown := draft.Panel
	if draft.Type == ccf.ActionButtonAlias {
		shown = s.within
	}
	s.panel.set("Panel", names, slices.Index(panels, shown), func(i int) {
		if draft.Type == ccf.ActionJump {
			s.use(ccf.Action{Type: draft.Type, Device: draft.Device, Panel: panels[i]})
			return
		}
		s.within = panels[i]
		s.draft = ccf.Action{Type: draft.Type, Device: draft.Device}
	})

	if draft.Type == ccf.ActionKeyAlias {
		key := -1
		keys := d.keysOf(draft.Device)
		if int64(draft.P2) < int64(len(keys)) {
			key = int(draft.P2)
		}
		s.target.set("Key", keys, key, func(i int) {
			s.use(ccf.Action{Type: draft.Type, Device: draft.Device, P2: uint32(i)}) //nolint:gosec // There are few keys.
		})
		return
	}
	var buttons []*ccf.Button
	names = nil
	if s.within != nil {
		buttons, names = buttonsOf(s.within)
	}
	s.target.set("Button", names, slices.Index(buttons, draft.Button), func(i int) {
		s.use(ccf.Action{Type: draft.Type, Device: draft.Device, Button: buttons[i]})
	})
}

func (s *steps) place(p *column) {
	p.text(&s.heading)
	if len(s.all()) == 0 {
		p.text(&s.note)
		p.pair(&s.add, nil)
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
	switch s.draft.Type {
	case ccf.ActionDelay:
		p.row(u, &s.time)
	case ccf.ActionIRCode:
		p.row(u, &s.name)
		p.row(6*u, &s.code)
	}
}

// stepList shows the actions in words, and selects one. Its bounds include the
// room for the focus ring.
type stepList struct {
	guigui.DefaultWidget
	doc   *document
	lines guigui.WidgetSlice[*bw.Text]
	ring  bool
}

func (v *stepList) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteUint64(v.doc.revision)
	k.WriteBool(v.ring)
}

func (v *stepList) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	all := stepsIn(*v.doc.actions())
	v.lines.SetLen(len(all))
	for i, t := range v.lines.All() {
		a.AddWidget(t)
		c.SetPassthrough(t, true)
		setNote(t, fmt.Sprintf("%d. %s", i+1, v.doc.action(&all[i])))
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
			v.doc.selectStep(i)
			break
		}
	}
	return guigui.HandleInputByWidget(v)
}

func (v *stepList) HandleButtonInput(*guigui.Context, *guigui.WidgetBounds) guigui.HandleInputResult {
	last := v.lines.Len() - 1
	for key, move := range map[ebiten.Key]int{ebiten.KeyUp: -1, ebiten.KeyDown: 1, ebiten.KeyHome: -last, ebiten.KeyEnd: last} {
		if d := inpututil.KeyPressDuration(key); d == 1 || d >= 24 && d%3 == 0 {
			v.doc.selectStep(max(0, min(v.doc.step+move, last)))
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
	r := v.row(c, b.Bounds().Dx(), v.doc.step).Add(b.Bounds().Min)
	basicwidgetdraw.DrawRoundedRect(c, dst, r, theme.selection.wash, radius)
	if v.ring && c.IsFocused(v) {
		border(c, dst, b.Bounds(), theme.selection.fill, radius, 2)
	}
}
