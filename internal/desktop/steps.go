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

// stepKinds holds the actions that the editor can make. The others stay in a
// list as they are.
var stepKinds = []struct {
	name   string
	action ccf.Action // Without its target.
}{
	kindIRCode:  {"Send an IR code", ccf.Action{Type: ccf.ActionIRCode}},
	kindWait:    {"Wait", ccf.Action{Type: ccf.ActionDelay}},
	kindButton:  {"Press a button", ccf.Action{Type: ccf.ActionButtonAlias}},
	kindKey:     {"Press a hard key", ccf.Action{Type: ccf.ActionKeyAlias}},
	kindDevice:  {"Run the actions of a device", ccf.Action{Type: ccf.ActionDeviceAlias}},
	kindPanel:   {"Go to a panel", ccf.Action{Type: ccf.ActionJump}},
	kindForward: {"Go forward", ccf.Action{Type: ccf.ActionJump, P2: ccf.JumpForward}},
	kindBack:    {"Go back", ccf.Action{Type: ccf.ActionJump, P2: ccf.JumpBack}},
	kindDown:    {"Scroll down", ccf.Action{Type: ccf.ActionJump, P2: ccf.JumpScrollDown}},
	kindUp:      {"Scroll up", ccf.Action{Type: ccf.ActionJump, P2: ccf.JumpScrollUp}},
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

// The indexes of stepKinds.
const (
	kindIRCode = iota
	kindWait
	kindButton
	kindKey
	kindDevice
	kindPanel
	kindForward
	kindBack
	kindDown
	kindUp
)

// kinds returns the actions that the editor can make in the open file.
func (d *document) kinds() (kinds []int, names []string) {
	if d.ng != nil {
		return []int{kindWait, kindButton, kindKey, kindPanel}, []string{"Wait", "Press a button", "Press a key", "Go to a page"}
	}
	for i, k := range stepKinds {
		kinds, names = append(kinds, i), append(names, k.name)
	}
	return kinds, names
}

// step is an action of either format as the form shows it. The targets are
// pointers to records, or nil.
type step struct {
	kind                  int // An index of stepKinds, or -1 for an action that cannot change here.
	device, panel, button any
	key                   int // The number that the action uses for the key, or -1.
	delay                 int
	code                  *ccf.IRCode
}

// newStep returns an action without its target.
func newStep(kind int) step { return step{kind: kind, key: -1, delay: 100} }

// target keeps a nil pointer from becoming an interface that is not nil.
func target[T any](p *T) any {
	if p == nil {
		return nil
	}
	return p
}

// steps returns the actions of a list from document.actions.
func (d *document) steps(list any) []step {
	var all []step
	switch list := list.(type) {
	case **ccf.ActionList:
		for _, a := range stepsIn(*list) {
			s := newStep(kindOf(&a))
			s.device, s.panel, s.button, s.code = target(a.Device), target(a.Panel), target(a.Button), a.IRCode
			switch {
			case a.Type == ccf.ActionDelay:
				s.delay = int(a.P2)
			case a.Type == ccf.ActionKeyAlias && int64(a.P2) < int64(len(d.file.KeyNames())):
				s.key = int(a.P2)
			}
			all = append(all, s)
		}
	case *pageList:
		for _, r := range pageSteps(list) {
			all = append(all, pageStep(r.Target))
		}
	}
	return all
}

// action returns the step for a CCF file. It keeps the unknown values of the
// old action when the kind does not change.
func (s step) action(old ccf.Action) ccf.Action {
	a := stepKinds[s.kind].action
	if s.kind == kindOf(&old) && (s.kind == kindIRCode || s.kind == kindWait) {
		a = old
	}
	switch s.kind {
	case kindWait:
		a.P2 = uint32(s.delay) //nolint:gosec // The form limits it.
	case kindKey:
		a.P2 = uint32(s.key) //nolint:gosec // The form has a key from the list.
	case kindIRCode:
		a.IRCode = s.code
	}
	a.Device, _ = s.device.(*ccf.Device)
	a.Panel, _ = s.panel.(*ccf.Panel)
	a.Button, _ = s.button.(*ccf.Button)
	return a
}

type stepPosition struct {
	list  any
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
	fixed                       bool // The control cannot get actions.

	// The draft is the selected step as the pickers show it. It goes in the
	// document when it has every target, so an unfinished choice changes nothing.
	draft  step
	loaded step         // The draft before the person changed it.
	at     stepPosition // The step that the draft belongs to.
	entry  int          // Changes when the fields must drop what they hold.
	// within is the panel of the target button.
	within any
}

// all returns the actions of the list that the draft belongs to.
func (s *steps) all() []step { return s.doc.steps(s.at.list) }

// load makes the draft agree with the selected step.
func (s *steps) load() {
	s.entry++
	s.draft, s.within = newStep(-1), nil
	if all := s.all(); len(all) > 0 {
		s.draft = all[s.at.index]
		p, _ := s.doc.placeOf(s.draft.button, s.draft.device)
		s.within = p.panel
	}
	s.prepare()
	s.loaded = s.draft
}

// prepare gives a draft without a command an empty one, which can hold a name.
func (s *steps) prepare() {
	if s.draft.kind == kindIRCode && s.draft.code == nil {
		s.draft.code = &ccf.IRCode{}
	}
}

// missing names what the draft needs before it can go in the document.
func (s *steps) missing() string {
	if len(s.all()) == 0 {
		return ""
	}
	a := &s.draft
	switch a.kind {
	case kindIRCode:
		if a.code.Data == nil {
			return "Enter the Pronto Hex"
		}
	case kindButton, kindKey, kindDevice, kindPanel:
		ids, _ := s.doc.keysOf(a.device)
		switch {
		case a.device == nil:
			return "Choose a device"
		case a.kind == kindButton && a.button == nil && s.within == nil, a.kind == kindPanel && a.panel == nil:
			return "Choose a " + s.doc.panelWord()
		case a.kind == kindButton && a.button == nil:
			return "Choose a button"
		case a.kind == kindKey && !slices.Contains(ids, a.key):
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
func (s *steps) use(a step) {
	s.draft = a
	if s.missing() == "" {
		s.doc.setStep(s.at.list, s.at.index, a)
	}
}

func (s *steps) controls() []*control { return []*control{&s.add, &s.remove, &s.up, &s.down} }

// pickers returns the pickers for the draft.
func (s *steps) pickers() []*picker {
	if len(s.all()) == 0 || s.draft.kind < 0 {
		return nil
	}
	switch s.draft.kind {
	case kindButton:
		return []*picker{&s.kind, &s.device, &s.panel, &s.target}
	case kindKey:
		return []*picker{&s.kind, &s.device, &s.target}
	case kindDevice:
		return []*picker{&s.kind, &s.device}
	case kindPanel:
		return []*picker{&s.kind, &s.device, &s.panel}
	}
	return []*picker{&s.kind}
}

// fields returns the entries for the draft.
func (s *steps) fields() []*field {
	switch {
	case len(s.all()) == 0:
	case s.draft.kind == kindWait:
		return []*field{&s.time}
	case s.draft.kind == kindIRCode:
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
	d, list := s.doc, s.doc.actions()
	all := d.steps(list)
	if at := (stepPosition{list, d.step}); s.at != at {
		s.at = at
		s.load()
	}

	a.AddWidget(&s.heading)
	setText(&s.heading, "Actions, in order", theme.ink, 1, true)
	s.add.text, s.remove.text, s.up.text, s.down.text = "Add", "Remove", "Up", "Down"
	s.add.act = func() {
		to := min(d.step+1, len(all))
		d.insertStep(list, to, newStep(kindWait)) // Waiting needs no target.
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
	a.AddWidget(&s.note)
	setNote(&s.note, "")
	s.fixed = d.hasSystemFunction()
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

	if s.draft.kind < 0 {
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
	}
	switch s.draft.kind {
	case kindWait:
		unit := "Milliseconds"
		if d.ng != nil {
			unit = "Delay, stored value" // No source gives the unit.
		}
		s.time.build(a, unit, s.entry, strconv.Itoa(s.draft.delay), func(text string) error {
			// The file has 32 bits, but Tonto reads them as a signed number.
			n, err := wholeNumber(text, 0, math.MaxInt32)
			if err == nil {
				to := s.draft
				to.delay = n
				s.use(to)
			}
			return err
		})
	case kindIRCode:
		s.name.build(a, "Name of the IR code", s.entry, textOf(s.draft.code.Name), func(text string) error {
			if text == textOf(s.draft.code.Name) {
				return nil
			}
			name, err := newString(text)
			if err == nil {
				to := s.draft
				to.code = &ccf.IRCode{Name: name, Prefix: s.draft.code.Prefix, Data: s.draft.code.Data}
				s.use(to)
			}
			return err
		})
		s.code.input.SetMultiline(true)
		s.code.input.SetWrapMode(bw.WrapModeNormal)
		s.code.build(a, "Pronto Hex", s.entry, ccf.FormatProntoHex(s.draft.code.Data), func(text string) error {
			err := d.setCommand(list.(**ccf.ActionList), d.step, s.draft.code.Name, text)
			if err == nil {
				s.draft = d.steps(list)[d.step]
			}
			return err
		})
		s.code.input.SetVerticalAlign(bw.VerticalAlignTop)
	}
}

func (s *steps) buildPickers() {
	d, draft := s.doc, s.draft
	kinds, names := d.kinds()
	s.kind.set("What the action does", names, slices.Index(kinds, draft.kind), func(i int) {
		s.entry++
		s.within = nil
		s.draft = newStep(kinds[i])
		s.prepare()
		s.use(s.draft)
	})

	devices, names := d.devices()
	s.device.set("Device", names, slices.Index(devices, draft.device), func(i int) {
		s.within = nil
		to := newStep(draft.kind)
		to.device, to.key = devices[i], draft.key
		s.use(to)
	})
	if draft.device == nil {
		s.panel.set(capital(d.panelWord()), nil, -1, nil)
		s.target.set("Target", nil, -1, nil)
		return
	}

	panels, names := d.panelsOf(draft.device)
	shown := draft.panel
	if draft.kind == kindButton {
		shown = s.within
	}
	s.panel.set(capital(d.panelWord()), names, slices.Index(panels, shown), func(i int) {
		to := newStep(draft.kind)
		to.device = draft.device
		if draft.kind == kindPanel {
			to.panel = panels[i]
			s.use(to)
			return
		}
		s.within = panels[i]
		s.draft = to
	})

	if draft.kind == kindKey {
		ids, keys := d.keysOf(draft.device)
		s.target.set("Key", keys, slices.Index(ids, draft.key), func(i int) {
			to := newStep(draft.kind)
			to.device, to.key = draft.device, ids[i]
			s.use(to)
		})
		return
	}
	var buttons []any
	names = nil
	if s.within != nil {
		buttons, names = buttonsOf(s.within)
	}
	s.target.set("Button", names, slices.Index(buttons, draft.button), func(i int) {
		to := newStep(draft.kind)
		to.device, to.button = draft.device, buttons[i]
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
	switch s.draft.kind {
	case kindWait:
		p.row(u, &s.time)
	case kindIRCode:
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
	all := v.doc.stepTexts(v.doc.actions())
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
