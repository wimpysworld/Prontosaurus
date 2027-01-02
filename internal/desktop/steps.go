package desktop

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"

	"github.com/wimpysworld/Prontosaurus/internal/document"
)

type stepPosition struct {
	list  document.ID
	index int
}

// steps edits the action list of the selection. It is a part of the form.
type steps struct {
	doc     *document.Document
	settle  func() bool // As Document.Settle, but the draft can be unfinished.
	actions actions     // The commands for the selected action.
	aim     func(w guigui.Widget)
	offer   func(items []menuItem)

	shown   bool // The form has the list now.
	asks    bool // The menu of add opens when the control is in view.
	list    lines
	add     control
	addCode control // "Add IR code", while the list is empty.
	tools   [len(stepTools)]control

	kind, device, panel, target picker
	time, name, code            field

	source   picker  // The codes that the file already has.
	learn    control // Opens the dialog that learns a code.
	askLearn func()
	codeKind picker   // Pronto Hex, or a kind with numbers.
	numbers  [3]field // For a kind with numbers.
	signal   signal
	form     int   // 0 for Pronto Hex, or an index in document.CodeKinds plus 1.
	digits   []int // The numbers of form. One is -1 until the person enters it.

	// The draft is the selected step as the pickers show it. It goes in the
	// document when it has every target, so an unfinished choice changes nothing.
	draft  document.Step
	loaded document.Step // The draft before the person changed it.
	at     stepPosition  // The step that the draft belongs to.
	first  document.ID   // The list that gets the draft as a new action at the index of at, or zero.
	pause  bool          // The file did not store the last pause of the code that the person entered.
	entry  int           // Changes when the fields must drop what they hold.
	// within is the panel of the target button.
	within document.ID
	kept   map[document.Kind]keptStep // What the draft had before it got another kind.
}

type keptStep struct {
	step   document.Step
	within document.ID
}

// stepTools are at the right under the list.
var stepTools = [...]struct {
	id   commandID
	icon string
}{{cmdDuplicate, "copy"}, {cmdDelete, "trash"}, {cmdMoveUp, "up"}, {cmdMoveDown, "down"}}

// all returns the actions of the list that the draft belongs to.
func (s *steps) all() []document.Step { return s.doc.Steps(s.at.list) }

// idle reports whether there is no action to edit.
func (s *steps) idle() bool {
	return len(s.all()) == 0 && !s.starts()
}

// starts reports whether the draft is a new action, which the list does not have.
func (s *steps) starts() bool { return !s.first.IsZero() && s.first == s.at.list }

// load makes the draft agree with the selected step.
func (s *steps) load() {
	s.entry++
	s.first, s.pause = document.ID{}, false
	s.draft, s.within, s.kept = document.NewStep(-1), document.ID{}, map[document.Kind]keptStep{}
	if all := s.all(); len(all) > 0 {
		s.draft = all[s.at.index]
		s.within = s.doc.PanelOf(s.draft.Button, s.draft.Device)
	}
	s.loaded = s.draft
	s.readForm()
}

// readForm finds the form in which the code of the draft shows.
func (s *steps) readForm() {
	s.form, s.digits = 0, nil
	if s.draft.Kind == document.KindIRCode {
		kind, _ := document.CodeNumbers(s.draft.CodeHex())
		s.useForm(kind + 1)
	}
}

// useForm shows the code in a form. The numbers of another kind are empty.
func (s *steps) useForm(form int) {
	s.form, s.digits = form, nil
	if form == 0 {
		return
	}
	kind, numbers := document.CodeNumbers(s.draft.CodeHex())
	for i := range document.CodeKinds()[form-1].Fields {
		n := -1
		if kind == form-1 && i < len(numbers) {
			n = numbers[i]
		}
		s.digits = append(s.digits, n)
	}
}

// missing names what the draft needs before it can go in the document.
func (s *steps) missing() string {
	if s.idle() {
		return ""
	}
	a := &s.draft
	switch a.Kind {
	case document.KindIRCode:
		if i := slices.Index(s.digits, -1); i >= 0 {
			return "Enter the " + strings.ToLower(document.CodeKinds()[s.form-1].Fields[i].Name)
		}
		if !a.HasCode() {
			codes, _ := s.doc.CodesToCopy()
			switch {
			case len(codes) > 0 && usbHere:
				return "Copy or learn a code, or enter the Pronto Hex"
			case len(codes) > 0:
				return "Choose a code to copy, or enter the Pronto Hex"
			case usbHere:
				return "Learn a code, or enter the Pronto Hex"
			}
			return "Enter the Pronto Hex"
		}
	case document.KindButton, document.KindKey, document.KindDevice, document.KindPanel, document.KindFunction:
		ids, _ := s.doc.Keys(a.Device)
		switch {
		case a.Device.IsZero():
			return s.chooseOwner()
		case a.Kind == document.KindButton && a.Button.IsZero() && s.within.IsZero(), a.Kind == document.KindPanel && a.Panel.IsZero():
			return "Choose a " + s.doc.Traits().PanelWord
		case a.Kind == document.KindButton && a.Button.IsZero():
			return "Choose a button"
		case a.Kind == document.KindKey && !slices.Contains(ids, a.Key):
			return "Choose a key"
		case a.Kind == document.KindFunction && a.Function.IsZero():
			return "Choose a function"
		}
	}
	return ""
}

// chooseOwner names the device or the activity that the draft needs.
func (s *steps) chooseOwner() string {
	if s.ownerWord() == "activity" {
		return "Choose an activity"
	}
	return "Choose a device"
}

// ownerWord returns what the draft has as its device: "device" or "activity".
func (s *steps) ownerWord() string {
	if s.draft.Kind == document.KindFunction {
		return "device"
	}
	return cmp.Or(s.doc.Traits().OwnerWord, "device")
}

// locked reports whether the format refuses each change of a list.
func (s *steps) locked(list document.ID) bool {
	kinds, _ := s.doc.Kinds(list, 0)
	return len(kinds) == 0
}

// unfinished returns the widget where the draft waits for a target, and what it
// needs, or nil.
func (s *steps) unfinished() (guigui.Widget, string) {
	missing := s.missing()
	empty := slices.Index(s.digits, -1)
	typed := slices.ContainsFunc(s.digits, func(n int) bool { return n >= 0 })
	if missing == "" || s.draft == s.loaded && (empty < 0 || !typed) {
		return nil, ""
	}
	for _, p := range s.pickers() {
		if p.current < 0 {
			return p, missing
		}
	}
	if empty >= 0 {
		return &s.numbers[empty].input, missing
	}
	return &s.code.input, missing
}

// drop shows the action of the file again when the draft is unfinished.
func (s *steps) drop() {
	if at, _ := s.unfinished(); at != nil {
		if s.starts() { // The new action goes away.
			s.aim(&s.add)
		}
		s.at = stepPosition{}
	}
}

// use replaces the draft.
func (s *steps) use(a document.Step) {
	s.draft = a
	if s.missing() != "" {
		return
	}
	if s.starts() {
		s.first = document.ID{}
		s.doc.InsertStep(s.at.list, s.at.index, a)
	} else {
		s.doc.SetStep(s.at.list, s.at.index, a)
	}
	s.at.index = s.doc.Step // It is still the same action when it goes to the end.
}

// canInsert reports whether the selection can get an action.
func (s *steps) canInsert() bool {
	list := s.doc.Actions()
	if list.IsZero() {
		return false
	}
	n := len(s.doc.Steps(list))
	kinds, _ := s.doc.Kinds(list, n) // The list of a Classic timer can be full.
	return len(kinds) > 0 && (n > 0 || !s.doc.HasSystemFunction())
}

// canInsertCode reports whether the selection can get an IR code.
func (s *steps) canInsertCode() bool {
	list := s.doc.Actions()
	kinds, _ := s.doc.Kinds(list, len(s.doc.Steps(list)))
	return s.canInsert() && slices.Contains(kinds, document.KindIRCode)
}

// insert puts an action after the selected one. An action that needs a target
// goes in the file when it has one.
func (s *steps) insert(kind document.Kind) {
	d := s.doc
	if !d.Settled() {
		return
	}
	list := d.Actions()
	at := min(d.Step+1, len(d.Steps(list)))
	var next guigui.Widget
	switch kind {
	case document.KindIRCode:
		next = &s.code.input
	case document.KindButton, document.KindKey, document.KindDevice, document.KindPanel, document.KindFunction:
		next = &s.device
	default:
		d.InsertStep(list, at, document.NewStep(kind))
		s.at = stepPosition{list, d.Step}
		s.load()
		return
	}
	s.at = stepPosition{list, 0}
	s.load()
	s.at.index, s.first = at, list
	s.draft, s.loaded = document.NewStep(kind), document.NewStep(-1)
	s.readForm()
	s.aim(next)
}

// pickers returns the pickers for the draft.
func (s *steps) pickers() []*picker {
	if s.idle() || s.draft.Kind < 0 {
		return nil
	}
	switch s.draft.Kind {
	case document.KindButton:
		return []*picker{&s.kind, &s.device, &s.panel, &s.target}
	case document.KindKey, document.KindFunction:
		return []*picker{&s.kind, &s.device, &s.target}
	case document.KindDevice:
		return []*picker{&s.kind, &s.device}
	case document.KindPanel:
		return []*picker{&s.kind, &s.device, &s.panel}
	}
	return []*picker{&s.kind}
}

// edits reports whether a widget belongs to the editor of the selected action.
func (s *steps) edits(w guigui.Widget) bool {
	return slices.Contains([]guigui.Widget{&s.kind, &s.device, &s.panel, &s.target, &s.time.input, &s.name.input, &s.code.input, &s.source, &s.learn, &s.codeKind, &s.numbers[0].input, &s.numbers[1].input, &s.numbers[2].input}, w)
}

func (s *steps) build(r *rows) {
	d, list := s.doc, s.doc.ShownActions()
	readOnly := d.ReadOnly() != ""
	locked := readOnly || s.locked(list)
	texts := d.StepTexts(list)
	s.shown = !locked
	starts := s.starts() && s.at.list == list
	if len(texts) == 0 && !starts {
		s.at, s.first = stepPosition{list: list}, document.ID{}
		if d.HasSystemFunction() {
			word := "button"
			if _, ok := d.Key(); ok {
				word = "key"
			}
			r.remark("info", "The remote gives this "+word+" its own function, so it cannot have actions.", theme.subtle, theme.subtle)
			return
		}
		none := r.text("No actions.", theme.ink, 1, false)
		setText(none, none.Value(), theme.ink, 1, true)
		r.place(func(p *column) {
			height := p.height(none, p.right-p.left)
			top := p.take(height)
			p.put(none, image.Rect(p.left, top, p.right, top+height))
		})
		if note := d.StepNote(list); locked && !readOnly && note != "" {
			r.remark("lock", note, theme.subtle, theme.subtle)
		}
		if !readOnly {
			s.buildTools(r, false)
		}
		return
	}

	s.list.rows = nil
	for _, t := range texts {
		row := line{icon: t.Icon, text: t.Verb, target: t.Name}
		if i := strings.LastIndex(t.Name, " › "); i >= 0 {
			row.name, row.target = t.Name[:i], strings.TrimSpace(t.Name[i:])
		}
		s.list.rows = append(s.list.rows, row)
	}
	if starts {
		s.at.index = min(s.at.index, len(texts))
		kinds, names := d.Kinds(list, len(texts))
		s.list.rows = slices.Insert(s.list.rows, s.at.index, line{icon: "more", text: "New action: " + names[slices.Index(kinds, s.draft.Kind)]})
	}
	s.list.numbered, s.list.ring = true, r.ring
	if locked {
		s.list.at, s.list.foot, s.list.pick, s.list.move = -1, 0, func(int) {}, nil
		r.list(&s.list)
		if note := d.StepNote(list); note != "" && !readOnly {
			r.remark("lock", note, theme.subtle, theme.subtle)
		}
		return
	}
	if at := (stepPosition{list, d.Step}); s.at != at && !starts {
		s.at = at
		s.load()
	}
	s.list.at, s.list.pick = s.at.index, d.SelectStep
	s.list.move = func(from, to int) {
		if d.Settled() {
			d.MoveStep(list, from, to)
		}
	}
	r.a.AddWidget(&s.list) // Under the editor.
	r.stops = append(r.stops, &s.list)
	outer := r.places
	r.places = nil
	s.buildEditor(r)
	editor := r.places
	r.places = outer
	r.place(func(p *column) { s.placeList(p, editor) })
	s.buildTools(r, !starts)
	if note := d.StepNote(list); note != "" {
		r.remark("info", note, theme.subtle, theme.subtle)
	}
}

// placeList puts the editor of the selected action in the foot of the list.
func (s *steps) placeList(p *column, editor []func(p *column)) {
	pad := boxEdge(p.c) + p.px(9)
	inside := func(top int, put func(w guigui.Widget, r image.Rectangle)) int {
		foot := &column{c: p.c, put: put, left: p.left + pad, right: p.right - pad, y: top + p.px(9)}
		for _, place := range editor {
			place(foot)
		}
		return foot.y + p.px(9)
	}
	s.list.foot = inside(0, func(guigui.Widget, image.Rectangle) {})
	height := s.list.Measure(p.c, guigui.FixedWidthConstraints(p.right-p.left)).Y
	top := p.take(height)
	p.put(&s.list, image.Rect(p.left, top, p.right, top+height))
	inside(top+s.list.rowsHeight(p.c), p.put)
}

// buildTools shows "Add action", and with an action the tools for it.
func (s *steps) buildTools(r *rows, all bool) {
	r.a.AddWidget(&s.add)
	r.stops = append(r.stops, &s.add)
	s.add.text, s.add.icon, s.add.opens, s.add.ring = "Add action", "plus", true, r.ring
	s.add.off, s.add.hint = !s.canInsert(), ""
	if s.add.off {
		s.add.hint = s.doc.StepNote(s.doc.Actions())
	}
	s.add.act = func() {
		s.asks = false
		s.offer(s.choices())
	}
	code := s.idle() && s.canInsertCode()
	if code {
		r.a.AddWidget(&s.addCode)
		r.stops = append(r.stops, &s.addCode)
	}
	s.addCode.text, s.addCode.icon, s.addCode.ring = "Add IR code", "signal", r.ring
	s.addCode.act = func() { s.insert(document.KindIRCode) }
	for i, t := range stepTools {
		w, id := &s.tools[i], t.id
		w.icon, w.flat, w.ring = t.icon, true, r.ring
		if all {
			r.a.AddWidget(w)
			r.stops = append(r.stops, w)
		}
		state := s.actions.state(r.c, id)
		w.off = state.off
		w.hint, w.keys = state.hint(r.c, id)
		if id == cmdDelete {
			w.hint = "Remove"
		}
		w.act = func() { s.actions.run(r.c, id) }
	}
	r.place(func(p *column) {
		room, u := ringRoom(p.c), p.px(27)
		top := p.take(u) - room
		at := image.Pt(p.left-room, top)
		size := s.add.Measure(p.c, guigui.Constraints{})
		p.put(&s.add, image.Rectangle{Min: at, Max: at.Add(size)})
		if code {
			at.X += size.X + p.px(6) - 2*room
			p.put(&s.addCode, image.Rectangle{Min: at, Max: at.Add(s.addCode.Measure(p.c, guigui.Constraints{}))})
		}
		width := u + 2*room
		for i := range s.tools {
			x := p.right + room - (len(s.tools)-i)*width
			if all {
				p.put(&s.tools[i], image.Rect(x, top, x+width, top+width))
			}
		}
	})
}

// choices returns the lines of the menu of "Add action".
func (s *steps) choices() []menuItem {
	list := s.doc.Actions()
	// The index after the last action, because Kinds is about an action that
	// goes away.
	kinds, names := s.doc.Kinds(list, len(s.doc.Steps(list)))
	var usual, special []menuItem
	for i, kind := range kinds {
		item := menuItem{text: names[i], act: func() { s.insert(kind) }}
		switch kind {
		case document.KindDevice, document.KindHome, document.KindForward, document.KindBack, document.KindDown, document.KindUp:
			special = append(special, item)
		default:
			usual = append(usual, item)
		}
	}
	if len(special) > 0 {
		usual = append(usual, menuItem{text: "Special", heading: true, rule: true})
	}
	return append(usual, special...)
}

// buildEditor shows the draft.
func (s *steps) buildEditor(r *rows) {
	if lock := s.draft.CodeLock(); s.draft.Kind < 0 && lock != "" {
		r.remark("lock", lock, theme.subtle, theme.subtle)
		return
	}
	if s.draft.Kind < 0 {
		s.buildSignal(r) // A code of a ProntoNEO file has one.
		r.remark("info", "This action cannot change here. You can move it or remove it.", theme.subtle, theme.subtle)
		return
	}
	names := s.buildPickers()
	for i, p := range s.pickers() {
		pick := p.pick
		p.pick = func(i int) {
			if s.settle() {
				pick(i)
			}
		}
		r.picker(names[i], p)
	}
	switch s.draft.Kind {
	case document.KindWait:
		s.buildTime(r)
	case document.KindIRCode:
		s.buildCode(r)
	}
	if missing := s.missing(); missing != "" {
		until := "the list keeps the old one."
		if s.starts() {
			until = "the file does not have it."
		}
		r.remark("warn", missing+" to finish this action. Until then, "+until, theme.warning.fill, theme.ink)
	}
}

func (s *steps) buildTime(r *rows) {
	s.time.build(r.a, "Time", s.entry, secondsText(s.draft.Delay), func(text string) error {
		ms, err := milliseconds(text)
		if err == nil {
			to := s.draft
			to.Delay = ms
			s.use(to)
		}
		return err
	})
	s.time.nudge = func(text string, by int) {
		if ms, err := milliseconds(text); err == nil {
			to := s.draft
			to.Delay = max(0, min(ms+100*by, math.MaxInt32))
			s.use(to)
			s.time.stale = true
		}
	}
	r.fields, r.stops = append(r.fields, &s.time), append(r.stops, &s.time.input)
	unit := r.text("seconds", theme.subtle, 1, false)
	r.row("Time", nil, func(p *column, box image.Rectangle) {
		entry := box
		entry.Max.X = entry.Min.X + p.px(70)
		p.put(&s.time.input, entry)
		box.Min.X = entry.Max.X + p.px(6)
		p.put(unit, box)
	})
	r.failure(&s.time)
}

func (s *steps) buildCode(r *rows) {
	if !s.draft.HasCode() {
		if steps, names := s.doc.CodesToCopy(); len(steps) > 0 {
			s.source.set(names, -1, func(i int) {
				if s.settle() {
					s.replace(steps[i])
				}
			})
			s.source.filters = true
			r.picker("Copy from", &s.source)
		}
	}
	if usbHere {
		s.buildLearn(r)
	}
	s.name.build(r.a, "Name", s.entry, s.draft.CodeName(), func(text string) error {
		to, err := s.draft.WithCodeName(text)
		if err == nil {
			s.use(to)
		}
		return err
	})
	r.field("Name", &s.name, 1, 1)
	r.note("The name does not fill in the code.", theme.subtle)
	if lock := s.draft.CodeLock(); lock != "" {
		r.remark("lock", lock, theme.subtle, theme.subtle)
		s.buildSignal(r)
		return
	}
	kinds, names := s.doc.CodeKinds(), []string{"Pronto Hex"}
	for _, k := range kinds {
		names = append(names, k.Name)
	}
	s.codeKind.set(names, s.form, func(i int) {
		if s.settle() {
			s.entry++
			s.useForm(i)
		}
	})
	r.picker("Kind", &s.codeKind)
	if s.form > 0 {
		for i, f := range kinds[s.form-1].Fields {
			s.buildNumber(r, i, f)
		}
	} else {
		s.buildHex(r)
	}
	if s.missing() == "" { // The signal of the old code would mislead.
		s.buildSignal(r)
	}
}

// buildLearn shows the button that learns a code. It is there for a code that cannot
// change too, because a new code can take its place.
func (s *steps) buildLearn(r *rows) {
	r.a.AddWidget(&s.learn)
	r.stops = append(r.stops, &s.learn)
	s.learn.text, s.learn.icon, s.learn.ring = "Pronto NG over USB…", "signal", r.ring
	s.learn.act = func() {
		if s.settle() {
			s.askLearn()
		}
	}
	r.row("Learn with", nil, func(p *column, box image.Rectangle) {
		box = box.Inset(-ringRoom(p.c))
		box.Max.X = box.Min.X + s.learn.Measure(p.c, guigui.Constraints{}).X
		p.put(&s.learn, box)
	})
}

// take puts a learned code in the draft.
func (s *steps) take(code []byte) error {
	to, err := s.doc.WithLearned(s.draft, code)
	if err == nil {
		s.replace(to)
	}
	return err
}

// replace puts another code in the document. The numbers that the person did not
// finish are for the old one, and would stop it.
func (s *steps) replace(a document.Step) {
	s.digits = nil
	s.use(a)
	s.load()
}

// send puts a command in the document, with the name of the draft.
func (s *steps) send(hex string) error {
	put := s.doc.SetCommand
	if s.starts() {
		put = s.doc.InsertCommand
	}
	err := put(s.at.list, s.at.index, s.draft, hex)
	if err == nil {
		s.first, s.at.index = document.ID{}, s.doc.Step
		s.draft = s.all()[s.at.index]
		s.pause = s.draft.LosesPause(hex)
	}
	return err
}

// buildNumber shows one number of a code. The code goes in the document when it
// has all of them.
func (s *steps) buildNumber(r *rows, i int, of document.CodeField) {
	f, value := &s.numbers[i], ""
	if s.digits[i] >= 0 {
		value = strconv.Itoa(s.digits[i])
	}
	f.build(r.a, of.Name, s.entry, value, func(text string) error {
		n, ok := wholeNumber(text)
		if !ok || n < 0 || n > of.Max {
			return fmt.Errorf("the %s must be a whole number from 0 to %d", strings.ToLower(of.Name), of.Max)
		}
		old := s.digits[i]
		s.digits[i] = n
		if slices.Contains(s.digits, -1) {
			return nil
		}
		hex, err := document.CodeHex(s.form-1, s.digits)
		if err == nil {
			err = s.send(hex)
		}
		if err != nil {
			s.digits[i] = old // The entry keeps the text, and shows why.
		}
		return err
	})
	r.field(of.Name, f, 1, 1)
}

// buildSignal draws what the draft sends, when somebody knows it.
func (s *steps) buildSignal(r *rows) {
	of := s.draft.Signal()
	once, repeat := lengthOf(of.Once), lengthOf(of.Repeat)
	if once+repeat == 0 {
		return
	}
	s.signal.of = of
	r.a.AddWidget(&s.signal)
	r.place(func(p *column) {
		height := s.signal.Measure(p.c, guigui.FixedWidthConstraints(p.right-p.left)).Y
		top := p.take(height)
		p.put(&s.signal, image.Rect(p.left, top, p.right, top+height))
	})
	facts := [][2]string{{"Carrier", carrierText(of)}, {"Length", timeText(once + repeat)}, {"Repeats", "Nothing"}}
	if repeat > 0 {
		facts[2][1] = timeText(repeat)
	}
	for _, f := range facts {
		text := r.text(f[1], theme.ink, 1, false)
		r.row(f[0], nil, func(p *column, box image.Rectangle) { p.put(text, box) })
	}
}

func (s *steps) buildHex(r *rows) {
	s.code.input.SetMultiline(true)
	s.code.input.SetWrapMode(bw.WrapModeNormal)
	s.code.input.mono = true
	s.code.build(r.a, "Pronto Hex", s.entry, s.draft.CodeHex(), s.send)
	s.code.input.SetVerticalAlign(bw.VerticalAlignTop)
	if s.pause { // Above the entry, where a low window shows it too.
		r.remark("info", document.PauseNote, theme.subtle, theme.subtle)
	}
	label := r.field("Pronto Hex", &s.code, 4, 6)
	r.tips = append(r.tips, labelTip{label, "A learned code in Pronto Hex: groups of four hexadecimal digits."})
}

func secondsText(ms int) string { return strconv.FormatFloat(float64(ms)/1000, 'f', -1, 64) }

// milliseconds reads a time in seconds. The file has 32 bits, but Tonto reads
// them as a signed number.
func milliseconds(text string) (int, error) {
	seconds, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	ms := math.Round(seconds * 1000)
	switch {
	case err != nil || !(ms >= 0 && ms <= math.MaxInt32): // The comparisons are also false for NaN.
		return 0, errors.New("the time must be from 0 to 2147483.647 seconds")
	case math.Abs(seconds*1000-ms) > 1e-6:
		return 0, errors.New("the time can have at most three decimals")
	}
	return int(ms), nil
}

// buildPickers fills the pickers, and returns the labels for those of pickers.
func (s *steps) buildPickers() []string {
	d, draft := s.doc, s.draft
	index := s.at.index
	if s.starts() {
		index = len(s.all()) // As choices does, because the list does not have the action.
	}
	kinds, names := d.Kinds(s.at.list, index)
	s.kind.set(names, slices.Index(kinds, draft.Kind), func(i int) {
		s.kept[s.draft.Kind] = keptStep{s.draft, s.within}
		to, ok := s.kept[kinds[i]]
		if !ok {
			to.step = document.NewStep(kinds[i])
		}
		s.entry++
		s.within, s.draft = to.within, to.step
		s.readForm()
		s.use(to.step)
	})

	devices, names := d.DevicesFor(draft.Kind)
	s.device.set(names, slices.Index(devices, draft.Device), func(i int) {
		s.within = document.ID{}
		to := document.NewStep(draft.Kind)
		to.Device, to.Key = devices[i], draft.Key
		s.use(to)
	})
	panelWord := document.Capital(d.Traits().PanelWord)
	labels := []string{"Action", document.Capital(s.ownerWord()), panelWord, "Button"}
	switch draft.Kind {
	case document.KindKey:
		labels = []string{"Action", "Device", "Key"}
	case document.KindFunction:
		labels = []string{"Action", "Device", "Function"}
	}
	if draft.Device.IsZero() {
		s.panel.set(nil, -1, nil)
		s.target.set(nil, -1, nil)
		return labels
	}

	if draft.Kind == document.KindFunction {
		functions, names := d.Functions(draft.Device)
		s.target.set(names, slices.Index(functions, draft.Function), func(i int) {
			to := document.NewStep(draft.Kind)
			to.Device, to.Function = draft.Device, functions[i]
			s.use(to)
		})
		return labels
	}
	panels, names := d.Panels(draft.Device)
	shown := draft.Panel
	if draft.Kind == document.KindButton {
		shown = s.within
	}
	s.panel.set(names, slices.Index(panels, shown), func(i int) {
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
		s.target.set(keys, slices.Index(ids, draft.Key), func(i int) {
			to := document.NewStep(draft.Kind)
			to.Device, to.Key = draft.Device, ids[i]
			s.use(to)
		})
		return labels
	}
	var buttons []document.ID
	names = nil
	if !s.within.IsZero() {
		buttons, names = d.Buttons(s.within)
	}
	s.target.set(names, slices.Index(buttons, draft.Button), func(i int) {
		to := document.NewStep(draft.Kind)
		to.Device, to.Button = draft.Device, buttons[i]
		s.use(to)
	})
	return labels
}

// isStepCommand reports whether a command acts on the selected action while the
// action list has the focus.
func isStepCommand(id commandID) bool {
	switch id {
	case cmdCut, cmdCopy, cmdPaste, cmdDuplicate, cmdDelete, cmdMoveUp, cmdMoveDown:
		return true
	}
	return false
}

// stepState is state for the commands of isStepCommand.
func (w *window) stepState(_ *guigui.Context, id commandID) commandState {
	d := &w.doc
	if w.back == &w.codes.rows && w.codes.rows.at < 0 && id != cmdPaste {
		return commandState{off: true, why: "Select a code first."} // The action of the selection has no row.
	}
	n, full := len(d.Steps(d.Actions())), !w.properties.form.steps.canInsert()
	none := cmp.Or(d.StepNote(d.ShownActions()), "The selected item cannot have actions.")
	if id != cmdCopy && n > 0 && w.properties.form.steps.locked(d.Actions()) {
		return commandState{off: true, why: w.whyNot(d.StepNote(d.Actions()))}
	}
	switch id {
	case cmdCut, cmdCopy, cmdDuplicate:
		if err := d.CanCopyStep(); err != nil {
			return commandState{off: true, why: document.Capital(err.Error()) + "."}
		}
		if id == cmdDuplicate && full {
			return commandState{off: true, why: w.whyNot(none)}
		}
	case cmdPaste:
		why := "Nothing to paste."
		if full {
			why = none
		}
		return commandState{off: !d.CanPasteStep() || full, why: w.whyNot(why)}
	case cmdDelete:
		return commandState{off: n == 0, why: "There is no action to remove."}
	case cmdMoveUp:
		return commandState{off: d.Step <= 0, why: "This action is already the first one."}
	case cmdMoveDown:
		return commandState{off: d.Step+1 >= n, why: "This action is already the last one."}
	}
	return commandState{}
}

// runStep is run for the commands of isStepCommand.
func (w *window) runStep(_ *guigui.Context, id commandID) {
	d, steps := &w.doc, &w.properties.form.steps
	remove := func() error {
		if len(d.Steps(d.Actions())) == 1 && w.back != &w.codes.rows {
			w.focus = &steps.add // The list and its tools go away.
		}
		d.RemoveStep(d.Actions(), d.Step)
		return nil
	}
	move := func(by int) {
		w.change(func() error {
			d.MoveStep(d.Actions(), d.Step, d.Step+by)
			return nil
		})
	}
	switch id {
	case cmdCut:
		w.change(func() error {
			if err := d.CopyStep(); err != nil {
				return err
			}
			w.copiedStep = true
			return remove()
		})
	case cmdCopy:
		w.change(func() error {
			err := d.CopyStep()
			if err == nil { // A copy is not an edit, so hear does not take it.
				w.message, w.copiedStep = "Copied the action", true
			}
			return err
		})
	case cmdPaste:
		w.change(d.PasteStep)
	case cmdDuplicate:
		w.change(d.DuplicateStep)
	case cmdDelete:
		if !steps.settle() { // An unfinished draft goes away with its action.
			return
		}
		if steps.starts() {
			steps.drop()
			return
		}
		w.alter(remove)
	case cmdMoveUp:
		move(-1)
	case cmdMoveDown:
		move(1)
	}
}
