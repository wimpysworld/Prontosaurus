package desktop

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/basicwidget/basicwidgetdraw"
	"github.com/guigui-gui/guigui/textwidget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wimpysworld/Prontosaurus/internal/document"
)

// field is a text entry for one value of the selection. It commits with Enter
// and when it loses the focus.
type field struct {
	input   entry
	tool    *control // At the right of the entry, or nil.
	problem *remark  // Shows failure, or nil.
	name    string   // For the message about a wrong entry.
	owner   any      // What the entry belongs to.
	value   string   // The value in the document when the entry last agreed with it.
	failure string   // Why the last commit changed nothing.
	stale   bool     // The next build loads the kept value.
	dropped bool     // Esc dropped a refused script, and Undo can bring it back.
	caret   int      // Where the caret was in the dropped script.
	turn    func(again bool)
	leave   func()                    // Runs when Esc has nothing to restore.
	nudge   func(text string, by int) // Counts a number up or down, or nil.
	end     func(keep bool)           // Enter or Esc ends the entry, or nil when it stays.
	code    bool                      // A script: Enter and Tab are for the text, and Esc drops only a refused text.
}

// build shows value. It keeps an unfinished or a wrong entry until it gets
// another owner or another value. set puts a new entry in the document.
func (f *field) build(a *guigui.ChildAdder, name string, owner any, value string, set func(text string) error) {
	a.AddWidget(&f.input)
	f.name = name
	if f.owner != owner || f.value != value || f.stale {
		// Unlike ForceSetValue, this also clears the undo history, which can
		// hold the entry for another owner. No handler is present yet.
		if f.owner == owner {
			f.input.reload(value)
		} else {
			f.input.load(value)
		}
		f.owner, f.value, f.failure, f.stale, f.dropped = owner, value, "", false, false
	}
	f.input.OnValueChanged(func(_ *guigui.Context, text string, committed bool) {
		if !committed {
			if f.code {
				f.failure = "" // Esc must not drop a corrected script.
			}
			return
		}
		f.failure = ""
		if text == f.value {
			return // The file can hold a value that set refuses.
		}
		if err := set(text); err != nil {
			f.failure = document.Capital(err.Error()) + "."
			return
		}
		// Guigui joins what the person types before and after a commit in one
		// step of the undo history. Without a new history, that step would go
		// back to a text from before the commit.
		f.value, f.stale = text, true
	})
	f.input.OnHandleButtonInput(func(c *guigui.Context, _ *guigui.WidgetBounds) guigui.HandleInputResult {
		// Guigui takes these keys even when the entry has nothing to undo.
		if undo, redo := shortcutHistory(c); undo || redo {
			unfinished := f.input.Value() != f.value
			switch {
			case undo && unfinished:
				f.input.Undo()
			case undo && f.dropped:
				// Undo selects the whole text, which the next key would replace.
				f.input.Undo()
				f.input.view.text.SetSelection(f.caret, f.caret)
				f.dropped = false
			case redo && f.input.CanRedo():
				f.input.Redo()
			case !unfinished:
				f.turn(redo)
			}
			return guigui.HandleInputByWidget(&f.input)
		}
		if f.code && (f.failure == "" || !inpututil.IsKeyJustPressed(ebiten.KeyEscape)) {
			if f.input.locked || !repeats(ebiten.KeyTab) || modified() {
				return guigui.HandleInputResult{}
			}
			f.input.view.text.ReplaceValueAtSelection("\t")
			return guigui.HandleInputByWidget(&f.input)
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
			if f.end != nil {
				f.end(false)
				return guigui.HandleInputByWidget(&f.input)
			}
			if f.code {
				_, f.caret = f.input.view.text.Selection()
				f.input.view.text.ForceSetValue(f.value) // It also commits.
				f.dropped = true
				return guigui.HandleInputByWidget(&f.input)
			}
			if f.failure == "" && f.input.Value() == f.value {
				f.leave()
			}
			f.failure, f.stale = "", true
			return guigui.HandleInputByWidget(&f.input)
		}
		if by := numberStep(); by != 0 && f.nudge != nil {
			f.nudge(f.input.Value(), by)
			return guigui.HandleInputByWidget(&f.input)
		}
		enter := inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter)
		if !enter || ebiten.IsKeyPressed(ebiten.KeyShift) {
			return guigui.HandleInputResult{}
		}
		f.input.CommitWithCurrentInputValue()
		if f.end != nil {
			f.end(true)
		}
		return guigui.HandleInputByWidget(&f.input)
	})
	f.input.SetVerticalAlign(bw.VerticalAlignMiddle)
	f.input.SetError(f.failure != "")
}

// numberStep returns 1 for the Up key, -1 for Down, and 0 for all others.
func numberStep() int {
	if modified() {
		return 0
	}
	switch {
	case repeats(ebiten.KeyUp):
		return 1
	case repeats(ebiten.KeyDown):
		return -1
	}
	return 0
}

// axes are the numbers of the place of a control, in the order of
// document.Axis. The unit is beside the entry.
var axes = [...]struct{ unit, name, inText string }{
	{"X", "X", "X"}, {"Y", "Y", "Y"}, {"W", "Width", "the width"}, {"H", "Height", "the height"},
}

// artwork has the controls for one image.
type artwork struct{ remove, choose, export control }

// controls returns them in the order that Tab visits them.
func (w *artwork) controls() []*control { return []*control{&w.remove, &w.choose, &w.export} }

// form shows the selection in groups, and edits what can change. It is as wide
// as the pane.
type form struct {
	guigui.DefaultWidget
	doc    *document.Document
	turn   func(again bool) // Undoes the last edit, or does it again.
	change func(act func() error)
	hide   func()                // Hides the selection on the remote, or shows it.
	aim    func(w guigui.Widget) // Gives a widget the focus at the next tick.
	scroll *scroller             // The view that contains the form.

	offer func(at *control, items []menuItem) // Opens a menu with a filter.

	importImage, exportImage func(control document.ID, pressed bool)

	script    *scriptView // Not nil in the Script view, which has its own groups.
	libraries libraries
	// importLibrary adds a library when the ID is zero. If not, it replaces that one.
	importLibrary func(library document.ID)
	exportLibrary func(l document.Library)

	rows
	groups pool[*group]
	closed map[groupKey]bool // For the session.
	head   title
	bottom rule

	sendWith [2]control // Infrared and RF extender.
	track    track
	channel  picker

	name           field
	symbol         control // Puts a symbol in the label.
	numbers        [len(axes)]field
	move, extender picker
	hidden         check
	font, state    picker
	colours        [2]picker // Text and background.
	alignment      picker
	idle           int                 // The index of a state that the canvas does not show, or 0.
	images         [2]artwork          // Normal and pressed. A frame or a panel has only the first.
	settings       map[string]*setting // By the label of the field.
	ends           lines               // The two action lists of a timer.
	steps          steps
	keys           lines // The hard keys of a device, or the actions that go to a panel.
	key            int   // The row of keys that the arrow keys are on, or -1.
	tip            tip
	focused        guigui.Widget // The last stop that scroll brought into view.
	seen           image.Rectangle
	bounds         map[guigui.Widget]image.Rectangle // From the corner of the form.
	corner         image.Point                       // In the window.
}

// groupKey names a group. Each kind of selection has its own groups.
type groupKey struct {
	kind    document.NodeKind
	several bool
	title   string
}

func (v *form) groupKey(title string) groupKey {
	s := v.doc.Subject()
	return groupKey{s.Kind, s.Count > 1, title}
}

// titles returns the first group of the selection, which has the name, and the
// group with its actions.
func (v *form) titles() (first, actions string) {
	d := v.doc
	_, key := d.Key()
	switch {
	case len(d.SelectedControls()) > 0:
		return "Content", "Actions"
	case !d.Panel.IsZero():
		return document.Capital(d.Traits().PanelWord), ""
	case key:
		return "Key", "Actions"
	case d.IsTimer():
		return "Timer", "Actions"
	case d.Device.IsZero():
		return "Model", ""
	}
	word := d.DeviceWord()
	return document.Capital(word), "When the " + word + " is chosen"
}

// unfold opens a group.
func (v *form) unfold(title string) { delete(v.closed, v.groupKey(title)) }

func (v *form) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteUint64(v.doc.Revision)
	for _, f := range v.fields {
		k.WriteString(f.failure)
	}
}

// pickers returns every picker, also those that the selection does not show.
func (v *form) pickers() []*picker {
	s := &v.steps
	all := []*picker{&v.move, &v.extender, &v.channel, &v.font, &v.state, &v.colours[0], &v.colours[1], &v.alignment, &s.kind, &s.device, &s.panel, &s.target, &s.source, &s.codeKind}
	for _, w := range v.settings {
		all = append(all, &w.choice)
	}
	return all
}

// entries returns the entries in view, also those that cannot change.
func (v *form) entries() []*entry {
	var entries []*entry
	for _, f := range v.fields {
		entries = append(entries, &f.input)
	}
	for i := range v.facts.used {
		entries = append(entries, v.facts.all.At(i))
	}
	return entries
}

// group adds a group. fill adds its rows while it is open.
func (v *form) group(title, count string, fill func()) {
	key, w := v.groupKey(title), v.groups.next()
	v.a.AddWidget(w)
	v.stops = append(v.stops, w)
	w.title, w.count, w.ring, w.open = title, count, v.ring, !v.closed[key]
	w.turn = func() {
		if !v.doc.Settled() { // A closed group must not hold a wrong entry.
			return
		}
		if v.closed == nil {
			v.closed = map[groupKey]bool{}
		}
		v.closed[key] = !v.closed[key]
	}
	v.place(func(p *column) {
		side := p.px(27) / 2
		height := w.Measure(p.c, guigui.FixedWidthConstraints(p.right-p.left+2*side)).Y
		p.gap = 0
		top := p.take(height)
		p.put(w, image.Rect(p.left-side, top, p.right+side, top+height))
		p.gap = 0
	})
	if w.open {
		fill()
		v.end()
	}
}

// end adds the space under the rows of a group.
func (v *form) end() {
	v.place(func(p *column) { p.y, p.gap = p.y+p.px(27)/2, 0 })
}

func (v *form) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	d := v.doc
	v.begin(c, a)
	v.groups.used = 0
	v.head.set(d.Subject())
	if v.script != nil {
		v.head.icon = "script"
	}
	a.AddWidget(&v.head)
	v.place(func(p *column) {
		side := p.px(27) / 2
		height := v.head.Measure(p.c, guigui.FixedWidthConstraints(p.right-p.left+2*side)).Y
		p.put(&v.head, image.Rect(p.left-side, p.y, p.right+side, p.y+height))
		p.y += height
	})
	part, several := d.Part(), len(d.SelectedControls()) > 1
	if list, fault := d.ProblemsOf(part.Record()); list != "" && !several {
		icon, mark := "warn", theme.warning.fill
		if fault {
			icon, mark = "error", theme.failure.fill
		}
		v.remark(icon, list, mark, theme.ink)
		v.end()
	}

	v.steps.shown = false
	if v.script != nil {
		v.buildScript()
	} else {
		v.buildGroups(part, several)
	}
	if !v.steps.shown {
		v.steps.at = stepPosition{}
	}
	a.AddWidget(&v.bottom)
	v.place(func(p *column) {
		side, line := p.px(27)/2, lineWidth(p.c)
		p.put(&v.bottom, image.Rect(p.left-side, p.y, p.right+side, p.y+line))
		p.y += line + side
	})
	if d.ReadOnly() != "" {
		v.remark("lock", "You can read and copy every value. The fields come back when Prontosaurus can save this kind of file.", theme.subtle, theme.subtle)
		v.end()
	}
	for _, f := range v.fields {
		f.turn, f.leave, f.input.command = v.turn, v.steps.drop, v.command
	}
	if v.tip.shown() {
		a.AddWidget(&v.tip)
	}
	return nil
}

// buildGroups shows the properties of the selection.
func (v *form) buildGroups(part document.Part, several bool) {
	d := v.doc
	first, actions := v.titles()
	device, button := d.ShownDevice(), d.Button()
	_, key := d.Key()
	if !several {
		v.group(first, "", func() {
			v.buildFirst(part, key)
			v.buildSettings(part, d.TimerFields())
			v.buildSettings(part, partFields(d, document.InFirst))
		})
	}
	if fields := d.SystemFields(); part == (document.Part{}) && len(fields) > 0 {
		v.group("System", "", func() { v.buildSettings(part, fields) })
	}
	if list := d.ShownActions(); !list.IsZero() && (!button.IsZero() || !device.IsZero()) {
		n, ends := len(d.Steps(list)), d.TimerActions()
		if len(ends) > 0 {
			n = ends[0] + ends[1]
		}
		v.group(actions, strconv.Itoa(n), func() {
			v.buildEnds(ends)
			v.steps.build(&v.rows)
		})
	}
	if several && d.Rights().Place || !part.Control.IsZero() {
		v.group("Position and size", "", func() { v.buildPlace(part, several) })
	}
	if !part.Control.IsZero() {
		v.group("Appearance", "", func() {
			v.buildLook(part.Control)
			v.factsOf(d, document.InLook)
			v.buildImages(part.Control)
		})
	}
	radio, ok := d.Radio(device)
	fixed := slices.ContainsFunc(d.Facts(), func(f document.Fact) bool { return f.In == document.InSending })
	switch {
	case key:
	case ok:
		v.group("Sending", "", func() { v.buildSending(device, radio) })
	case fixed: // A remote without a radio.
		v.group("Sending", "", func() { v.factsOf(d, document.InSending) })
	}
	if !part.Panel.IsZero() && part.Control.IsZero() && !several {
		places := d.GoesTo(part.Panel)
		v.group("Buttons that go to this "+d.Traits().PanelWord, strconv.Itoa(len(places)), func() { v.buildJumps(places) })
	}
	if keys := d.HardKeys(); !device.IsZero() && !key && len(keys) > 0 {
		v.group("Hard keys", strconv.Itoa(len(keys)), func() { v.buildKeys(keys) })
	}
}

// buildFirst shows the name of the selection and what belongs to it.
func (v *form) buildFirst(part document.Part, key bool) {
	d := v.doc
	control := !part.Control.IsZero()
	if key { // The name is under the key that has it.
		v.factsOf(d, document.InFirst)
	}
	v.buildName(part)
	if !key {
		v.factsOf(d, document.InFirst)
	}
	if d.Rights().Hide {
		v.a.AddWidget(&v.hidden)
		v.stops = append(v.stops, &v.hidden)
		v.hidden.text, v.hidden.on, v.hidden.ring, v.hidden.act = "Hide on the remote", d.Hidden(), v.ring, v.hide
		v.row("", nil, func(p *column, box image.Rectangle) {
			box.Min.X -= ringRoom(p.c)
			box.Max.X = min(box.Max.X, box.Min.X+v.hidden.Measure(p.c, guigui.Constraints{}).X)
			p.put(&v.hidden, box)
		})
	}
	if !control {
		v.buildMove(part)
	}
}

func (v *form) buildName(part document.Part) {
	d, label := v.doc, "Name"
	control := !part.Control.IsZero()
	if control {
		label = "Label"
	}
	name := d.SelectionName()
	if !d.CanRename() {
		// Facts has the name, but not the one that a read-only file could change.
		selected, key := d.Key()
		if d.ReadOnly() != "" && part != (document.Part{}) && (!key || selected.Nameable) {
			v.fact(label, cmp.Or(name, "None"), true)
		}
		return
	}
	// Without the lines, an entry would change a name that has some.
	v.name.input.SetMultiline(control && !d.Traits().OneLine || strings.Contains(name, "\n"))
	type owner struct {
		part document.Part
		list int
	}
	old, of := v.name.owner, owner{part, d.List}
	v.name.build(v.a, label, of, name, d.RenameSelection)
	if old != of { // Before the person moves the caret, a symbol goes to the end.
		v.name.input.view.text.SetSelectionWithSide(len(name), len(name), textwidget.SelectionSideNone, false)
	}
	v.name.tool = nil
	if symbols, ok := d.Symbols(); ok {
		v.name.tool = &v.symbol
		v.buildSymbol(symbols)
	}
	v.field(label, &v.name, 1, 4)
	if control && !d.Traits().OneLine {
		v.note(keySigns(v.c, "Shift+Enter")+" starts a second line.", theme.subtle)
	}
	if !hasGlyphs(name) {
		v.note("The tree and the preview cannot show some of these letters. The file keeps them.", theme.subtle)
	}
}

// buildSymbol shows the button that opens the symbols of the font.
func (v *form) buildSymbol(symbols []document.Symbol) {
	w := &v.symbol
	w.icon, w.opens, w.ring = "power", true, v.ring
	w.off, w.hint = len(symbols) == 0, "Add a symbol"
	if w.off {
		w.hint = "This font has no symbols. Choose another font first."
	}
	w.act = func() {
		items := make([]menuItem, len(symbols))
		for i, s := range symbols {
			items[i] = menuItem{text: s.Name, picture: ebiten.NewImageFromImage(s.Picture), act: func() { v.addSymbol(s.Letter) }}
		}
		v.offer(w, items)
	}
}

// addSymbol puts a letter at the caret of the label. A selection stays, because Tab
// selects the whole label.
func (v *form) addSymbol(letter string) {
	text := &v.name.input.view.text
	_, at := text.Selection()
	text.SetSelection(at, at)
	text.ReplaceValueAtSelection(letter)
	text.CommitWithCurrentInputValue()
}

// hasGlyphs reports whether the font of the window has each letter of a text.
func hasGlyphs(s string) bool {
	face := &text.GoTextFace{Source: bw.DefaultFaceSourceEntry().FaceSource, Size: 16}
	return !slices.ContainsFunc(text.AppendLazyGlyphs(nil, s, face, nil), func(g text.LazyGlyph) bool {
		r, _ := utf8.DecodeRuneInString(s[g.StartIndexInBytes:])
		return g.GID == 0 && unicode.IsGraphic(r)
	})
}

func (v *form) buildMove(part document.Part) {
	if !v.doc.Rights().Move {
		return
	}
	slots, names := v.doc.Slots()
	v.move.set(names, -1, func(i int) {
		v.change(func() error { return v.doc.MovePart(part, slots[i]) })
	})
	v.picker("Move to", &v.move)
}

// buildPlace shows the position and the size of the selected controls.
func (v *form) buildPlace(part document.Part, several bool) {
	d := v.doc
	if d.Rights().Place {
		// The indexes tell one selection of several controls from another.
		type owner struct {
			part     document.Part
			controls string
		}
		of := owner{part, fmt.Sprint(d.Roots())}
		for i := range v.numbers {
			v.buildNumber(document.Axis(i), of)
		}
		v.numberRow("Position", document.AxisX)
		size := v.numberRow("Size", document.AxisWidth)
		if locked := d.SizeLocked(); locked != "" {
			v.note(locked, theme.subtle)
		}
		// Several controls have no single part to ask about.
		note := ""
		if !several {
			note = d.SizeNote(part.Control)
		}
		if note != "" {
			first, rest, more := strings.Cut(strings.ReplaceAll(note, "\n", " "), ". ")
			if more {
				v.tips = append(v.tips, labelTip{size, strings.ReplaceAll(first+". "+rest, ". ", ".\n")})
				first += "."
			}
			v.note(first, theme.subtle)
		}
	} else if d.ReadOnly() != "" {
		at, size := d.Bounds(part.Control)
		v.fact("Position", fmt.Sprintf("X %d   Y %d", at.X, at.Y), true)
		v.fact("Size", fmt.Sprintf("%d × %d", size.X, size.Y), true)
	}
	v.factsOf(d, document.InPlace)
	if !several {
		v.buildMove(part)
	}
}

func (v *form) buildNumber(axis document.Axis, owner any) {
	d, f := v.doc, &v.numbers[axis]
	value := ""
	f.input.hint = "Mixed"
	if n, same := d.Shared(axis); same {
		value, f.input.hint = strconv.Itoa(n), ""
	}
	f.build(v.a, axes[axis].name, owner, value, func(text string) error {
		n, ok := wholeNumber(text)
		if !ok {
			return errors.New(axes[axis].inText + " must be a whole number")
		}
		return d.SetShared(axis, n)
	})
	f.nudge = func(text string, by int) {
		// At the end of the range, the document refuses the step and the value stays.
		if n, ok := wholeNumber(text); ok && d.StepShared(axis, n+by) == nil {
			f.stale = true
		}
	}
	f.input.SetEditable(axis < document.AxisWidth || d.SizeLocked() == "")
}

// wholeNumber reads a number. One that is far too large is still a number, and
// the document names the range.
func wholeNumber(text string) (int, bool) {
	n, err := strconv.ParseInt(strings.TrimSpace(text), 10, 32)
	return int(n), err == nil || errors.Is(err, strconv.ErrRange)
}

// numberRow adds the entries for an axis and the one after it.
func (v *form) numberRow(name string, axis document.Axis) *bw.Text {
	fields := []*field{&v.numbers[axis], &v.numbers[axis+1]}
	units := make([]*bw.Text, len(fields))
	for i, f := range fields {
		units[i] = v.text(axes[int(axis)+i].unit, theme.subtle, 1, false)
		v.fields, v.stops = append(v.fields, f), append(v.stops, &f.input)
	}
	label := v.row(name, nil, func(p *column, box image.Rectangle) {
		gap := p.px(8)
		width := (box.Dx() - gap) / len(fields)
		for i, f := range fields {
			cell := box
			cell.Min.X += i * (width + gap)
			cell.Max.X = cell.Min.X + width
			p.put(units[i], cell)
			cell.Min.X += p.px(20)
			p.put(&f.input, cell)
		}
	})
	for _, f := range fields {
		v.failure(f)
	}
	return label
}

// buildLook shows the font, the colours and the alignment of a control.
func (v *form) buildLook(control document.ID) {
	d := v.doc
	states := d.States(control)
	if len(states) == 0 {
		return
	}
	add := func(name string, w *picker, names []string, current int, set func(control document.ID, i int)) {
		w.set(names, current, func(i int) {
			if d.Settled() {
				set(control, i)
			}
		})
		v.picker(name, w)
	}
	var current int
	current, v.font.other = d.Font(control)
	add("Font", &v.font, d.Fonts(), current, d.SetFont)

	state := v.idle
	if len(states) > 1 {
		if state == 0 && d.Pressed {
			state = 1
		}
		v.state.set(states, state, func(i int) {
			if v.idle = i; i < 2 {
				v.idle = 0
				d.SetPressed(i == 1)
			}
		})
		v.picker("State", &v.state)
		if state >= 2 {
			has := "has actions"
			if len(d.Steps(d.ShownActions())) > 0 {
				has = "has no actions"
			}
			v.note("The screen shows this state when the button "+has+".", theme.subtle)
		}
	}

	names := d.ColourNames()
	for i, name := range []string{"Text", "Background"} {
		w, ink := &v.colours[i], i == 0
		current, w.mark = d.Colour(control, state, ink)
		stored := color.RGBAModel.Convert(w.mark).(color.RGBA)
		w.other = fmt.Sprintf("R %d   G %d   B %d", stored.R, stored.G, stored.B)
		w.grid.palette = d.Palette()
		add(name, w, names, current, func(control document.ID, i int) { d.SetColour(control, state, ink, i) })
	}
	if places := d.Alignments(); places != nil {
		current, v.alignment.other = d.Alignment(control)
		add("Alignment", &v.alignment, places, current, d.SetAlignment)
	}
}

// buildImages shows the two images of a button, or the one of a frame or a
// panel.
func (v *form) buildImages(control document.ID) {
	names := []string{"Image"}
	if !v.doc.Button().IsZero() {
		names = []string{"Normal image", "Pressed image"}
	}
	for i, name := range names {
		if text := v.doc.ImageText(control, i == 1); text != "" {
			v.buildImage(control, name, text, i)
		}
	}
}

func (v *form) buildImage(control document.ID, name, text string, i int) {
	d, w, pressed := v.doc, &v.images[i], i == 1
	has, locked := d.HasImage(control, pressed), d.ReadOnly() != ""
	value := v.text(text, theme.ink, 1, true)
	for _, b := range w.controls() {
		v.a.AddWidget(b)
		v.stops = append(v.stops, b)
		b.ring, b.off, b.hint = v.ring, !has, "There is no image."
	}
	w.remove.icon, w.remove.flat = "trash", true
	w.choose.text, w.export.text = "Import…", "Export…"
	w.choose.off, w.choose.hint = false, ""
	if has {
		w.remove.hint, w.export.hint = "Remove the "+strings.ToLower(name), ""
	}
	if pressed && d.Traits().PressedNeedsNormal && !d.HasImage(control, false) {
		w.choose.off, w.choose.hint = true, "Import a normal image first."
	}
	if locked {
		w.choose.off, w.choose.hint = true, "This file is read-only."
		w.remove.off, w.remove.hint = w.choose.off, w.choose.hint
	}
	w.choose.act = func() { v.importImage(control, pressed) }
	w.export.act = func() { v.exportImage(control, pressed) }
	w.remove.act = func() {
		if d.Settled() {
			d.RemoveImage(control, pressed)
		}
	}

	indent := 8 // As the text of an entry. A read-only file has plain values.
	if locked {
		indent = 0
	}
	// The text is as high as the entries, so that one line is in the middle.
	slack := func(p *column) int { return p.px(27) - bw.LineHeight(p.c) }
	first := func(p *column) int { // The height of the line with the text.
		return max(p.px(27), p.height(value, p.right-p.value()-p.px(indent+27+6))+slack(p))
	}
	v.row(name, func(p *column) int { return first(p) + p.px(6+27) }, func(p *column, box image.Rectangle) {
		room, u, gap := ringRoom(p.c), p.px(27), p.px(6)
		top := box.Min.Y + first(p)
		p.put(value, image.Rect(box.Min.X+p.px(indent), box.Min.Y+slack(p)/2, box.Max.X-u-gap, top))
		p.put(&w.remove, image.Rect(box.Max.X-u, box.Min.Y, box.Max.X, box.Min.Y+u).Inset(-room))
		left, right := box, box
		left.Min.Y, right.Min.Y = top+gap, top+gap
		left.Max.X = box.Min.X + (box.Dx()-gap)/2
		right.Min.X = left.Max.X + gap
		p.put(&w.choose, left.Inset(-room))
		p.put(&w.export, right.Inset(-room))
	})
}

// buildSending shows how a device sends, and the radio channel of the file.
func (v *form) buildSending(device document.ID, radio document.Radio) {
	if len(radio.Channels) == 0 {
		v.buildExtender(device, radio)
		return
	}
	d, ways := v.doc, [...]string{"Infrared", "RF extender"}
	way := min(radio.Extender, 1)
	if locked := d.ReadOnly() != ""; locked || radio.Reason != "" {
		if radio.Reason != "" {
			v.fact("Send with", "Unknown", locked)
		} else {
			v.fact("Send with", ways[way], locked)
			if way == 1 {
				v.fact("Extender", radio.Extenders[radio.Extender], locked)
			}
		}
		if radio.Channel >= 0 {
			v.fact("Channel", radio.Channels[radio.Channel], locked)
		}
		if radio.Reason != "" {
			v.note(radio.Reason, theme.subtle)
		}
		v.factsOf(d, document.InSending)
		return
	}

	v.a.AddWidget(&v.track)
	for i, text := range ways {
		w := &v.sendWith[i]
		v.a.AddWidget(w)
		v.stops = append(v.stops, w)
		w.text, w.flat, w.ring = text, i != way, v.ring
		w.act = func() {
			if i != way && d.Settled() {
				d.SetRadioExtender(device, i) // 1 is the extender with the ID 0.
			}
		}
	}
	v.row("Send with", nil, func(p *column, box image.Rectangle) {
		p.put(&v.track, box)
		gap := p.px(2)
		box = box.Inset(gap)
		left, right := box, box
		// Both have the same space around the text, also in a narrow pane.
		words := func(i int) int { return v.sendWith[i].label.Measure(p.c, guigui.Constraints{}).X }
		left.Max.X = box.Min.X + (box.Dx()-gap+words(0)-words(1))/2
		right.Min.X = left.Max.X + gap
		p.put(&v.sendWith[0], left.Inset(-ringRoom(p.c)))
		p.put(&v.sendWith[1], right.Inset(-ringRoom(p.c)))
	})
	if way == 1 {
		v.extender.set(radio.Extenders[1:], radio.Extender-1, func(i int) {
			if d.Settled() {
				d.SetRadioExtender(device, i+1)
			}
		})
		v.picker("Extender", &v.extender)
	}
	if way == 1 || radio.Channel >= 0 { // An infrared file can have no channel.
		v.channel.other = "None"
		v.channel.set(radio.Channels, radio.Channel, func(i int) {
			if d.Settled() {
				d.SetChannel(i)
			}
		})
		v.picker("Channel", &v.channel)
		v.note("All devices of this file use this channel.", theme.subtle)
	}
	v.factsOf(d, document.InSending)
}

// buildExtender shows the extender of a device that has no radio channel.
func (v *form) buildExtender(device document.ID, radio document.Radio) {
	d := v.doc
	if locked := d.ReadOnly() != ""; locked {
		v.fact("Extender", radio.Extenders[radio.Extender], locked)
	} else {
		v.extender.set(radio.Extenders, radio.Extender, func(i int) {
			if d.Settled() {
				d.SetRadioExtender(device, i)
			}
		})
		v.picker("Extender", &v.extender)
	}
	v.buildSettings(d.Part(), partFields(d, document.InSending))
	v.factsOf(d, document.InSending)
}

// partFields returns the settings of the selection that belong to a group.
func partFields(d *document.Document, in document.Group) []document.Field {
	return slices.DeleteFunc(d.PartFields(), func(f document.Field) bool { return f.In != in })
}

// track is the ground of a choice of one.
type track struct{ guigui.DefaultWidget }

func (v *track) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	basicwidgetdraw.DrawRoundedRect(c, dst, b.Bounds(), theme.bar, 2*bw.UnitSize(c)/9)
}

// buildKeys shows the hard keys of a device. A click or Enter selects one.
func (v *form) buildKeys(keys []document.HardKey) {
	w := &v.keys
	w.rows = nil
	for _, k := range keys {
		row := line{icon: "key", text: k.Name, note: "No actions"}
		if k.Label != "" {
			row.text += " \u201c" + strings.ReplaceAll(k.Label, "\n", " ") + "\u201d"
			row.faded = [2]int{len(k.Name), len(row.text)}
		}
		switch {
		case k.Actions == 1:
			row.note = "1 action"
		case k.Actions > 1:
			row.note = fmt.Sprintf("%d actions", k.Actions)
		}
		w.rows = append(w.rows, row)
	}
	w.at, w.ring, w.tall = min(v.key, len(keys)-1), v.ring, false
	w.pick = func(i int) { v.key = i }
	w.open = func(i int) {
		v.change(func() error { // This also shows the line of the key in the tree.
			v.doc.SelectList(keys[i].List)
			v.aim(v.stops[0]) // This list goes away.
			return nil
		})
	}
	v.list(w)
}

// maxJumps limits the rows, because the home panel of a file can have hundreds.
const maxJumps = 100

// buildJumps shows the actions that go to a panel. A click or Enter selects one.
func (v *form) buildJumps(places []document.ActionPlace) {
	if len(places) == 0 {
		v.note("No button goes to this "+v.doc.Traits().PanelWord+".", theme.subtle)
		return
	}
	w, shown := &v.keys, places[:min(len(places), maxJumps)]
	w.rows = nil
	for _, p := range shown {
		w.rows = append(w.rows, line{icon: "jump", text: strings.ReplaceAll(p.Place, "\n", " "), note: p.Device})
	}
	w.at, w.ring, w.tall = min(v.key, len(shown)-1), v.ring, true
	w.pick = func(i int) { v.key = i }
	w.open = func(i int) {
		v.change(func() error {
			v.doc.SelectAction(shown[i])
			_, actions := v.titles()
			v.unfold(actions)
			v.aim(v.stops[0]) // This list goes away.
			return nil
		})
	}
	v.list(w)
	if more := len(places) - len(shown); more > 0 {
		v.note(fmt.Sprintf("And %d more.", more), theme.subtle)
	}
}

// list adds a list without a foot.
func (r *rows) list(w *lines) {
	r.a.AddWidget(w)
	r.stops = append(r.stops, w)
	r.place(func(p *column) {
		height := w.Measure(p.c, guigui.FixedWidthConstraints(p.right-p.left)).Y
		top := p.take(height)
		p.put(w, image.Rect(p.left, top, p.right, top+height))
	})
}

// arrange gives put the bounds of each widget and returns the height.
func (v *form) arrange(c *guigui.Context, width int, put func(w guigui.Widget, r image.Rectangle)) int {
	side := bw.UnitSize(c) / 2
	p := &column{c: c, put: put, left: side, right: width - side}
	for _, place := range v.places {
		place(p)
	}
	return p.y
}

func (v *form) Measure(c *guigui.Context, constraints guigui.Constraints) image.Point {
	width, _ := constraints.FixedWidth()
	return image.Pt(width, v.arrange(c, width, func(guigui.Widget, image.Rectangle) {}))
}

func (v *form) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	v.bounds, v.corner = map[guigui.Widget]image.Rectangle{}, b.Bounds().Min
	v.arrange(c, b.Bounds().Dx(), func(w guigui.Widget, r image.Rectangle) {
		v.bounds[w] = r
		l.LayoutWidget(w, r.Add(v.corner))
	})
	l.LayoutWidget(&v.tip, b.Bounds())
}

// reset forgets what the last selection had in view.
func (v *form) reset() { v.focused, v.key, v.idle = nil, -1, 0 }

// Tick scrolls to a widget that gets the focus, because Tab can reach one that
// is out of view. It does so again when that widget moves or gets an error.
func (v *form) Tick(c *guigui.Context, b *guigui.WidgetBounds) error {
	v.showTip(b)
	var focused guigui.Widget
	for _, w := range v.stops {
		if c.IsFocusedOrHasFocusedDescendant(w) {
			focused = w
		}
	}
	r := v.bounds[focused]
	for _, w := range []*lines{&v.steps.list, &v.keys, &v.ends, &v.libraries.list} {
		if focused == w && w.at >= 0 {
			r = w.row(c, w.at).Add(r.Min)
		}
	}
	for _, f := range v.fields {
		if focused == &f.input && f.problem != nil {
			r = r.Union(v.bounds[f.problem])
		}
	}
	if focused != v.focused || r != v.seen {
		v.focused, v.seen = focused, r
		if focused != nil {
			v.scroll.show(r, bw.UnitSize(c)/3)
		}
	} else if add := &v.steps.add; v.steps.asks && focused == add {
		add.act() // The control is in view now, so the menu can open beside it.
	}
	return nil
}

// showTip shows the tooltip of the label under the pointer.
func (v *form) showTip(b *guigui.WidgetBounds) {
	at := image.Pt(ebiten.CursorPosition())
	for _, t := range v.tips {
		if r := v.bounds[t.label].Add(v.corner); at.In(r.Intersect(b.VisibleBounds())) && b.IsHitAtCursor() {
			v.tip.over(true, t.text, "", r)
			return
		}
	}
	v.tip.over(false, "", "", image.Rectangle{})
}
