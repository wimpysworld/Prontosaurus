package desktop

import (
	"cmp"
	"fmt"
	"image"
	"strings"
	"unicode/utf8"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/textwidget"
	"github.com/hajimehoshi/ebiten/v2"

	"github.com/wimpysworld/Prontosaurus/internal/document"
)

// scriptView shows the script of the selection in the place of the canvas, or a
// library of its activity for reading.
type scriptView struct {
	guigui.DefaultWidget
	doc     *document.Document
	ring    bool
	turn    func(again bool)
	command func(c *guigui.Context) bool

	library document.ID // In place of the script, or zero.
	of      scriptOwner // The selection when the person chose library.

	owner, place, facts bw.Text
	back                control // Goes from the library to the script.
	text                field
	reader              entry // Shows the library.
	read                readLibrary
	gutter              gutter
	thumb, side         thumb   // Of the lines, and of the width of the longest one.
	note                bw.Text // In place of the text.
	reason              bw.Text // Why the file refused the text, above it.
}

type scriptOwner struct {
	part document.Part
	list int
}

// readLibrary is what the reader shows.
type readLibrary struct {
	id   document.ID
	text string
}

func (v *scriptView) selected() scriptOwner { return scriptOwner{v.doc.Part(), v.doc.List} }

// chosen returns the library that the person reads.
func (v *scriptView) chosen() (document.Library, bool) {
	if v.library.IsZero() || v.of != v.selected() {
		return document.Library{}, false
	}
	for _, l := range v.doc.Libraries() {
		if l.ID == v.library {
			return l, true
		}
	}
	return document.Library{}, false
}

// choose shows a library, or the script with a zero ID.
func (v *scriptView) choose(library document.ID) {
	if v.doc.Settled() {
		v.library, v.of = library, v.selected()
	}
}

// shown returns the text in view, or nil when there is only a note.
func (v *scriptView) shown() *entry {
	if l, ok := v.chosen(); ok {
		if l.NoText != "" {
			return nil
		}
		return &v.reader
	}
	if _, ok := v.doc.Script(); ok {
		return &v.text.input
	}
	return nil
}

// stops returns the widgets in the order that Tab visits them.
func (v *scriptView) stops() []guigui.Widget {
	var stops []guigui.Widget
	if _, ok := v.chosen(); ok {
		stops = append(stops, &v.back)
	}
	if text := v.shown(); text != nil {
		stops = append(stops, text)
	}
	return stops
}

// whyNone says why the selection shows no script.
func (v *scriptView) whyNone() string {
	switch {
	case len(v.doc.Others) > 0:
		return "Select one item to see its script."
	case !hasActivities(v.doc):
		return "This item cannot have a script. Select a page or a button."
	}
	return "This item cannot have a script. Select an activity, a page, a button or a hard key."
}

func (v *scriptView) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	for _, t := range []*bw.Text{&v.owner, &v.place, &v.facts} {
		a.AddWidget(t)
		t.SetVerticalAlign(bw.VerticalAlignMiddle)
		t.SetEllipsisString("…")
	}
	owner, place, facts := "Script", "", []string(nil)
	library, reads := v.chosen()
	script, ok := v.doc.Script()
	for _, w := range []*entry{&v.text.input, &v.reader} {
		w.mono, w.plain, w.bare, w.command = true, true, true, v.command
		w.SetMultiline(true)
	}
	v.reader.SetEditable(false)
	switch {
	case reads:
		owner, place, facts = "Library "+library.Title, library.FileName, []string{"for reading"}
		if library.Title == library.FileName {
			place = ""
		}
		a.AddWidget(&v.back)
		v.back.text, v.back.ring = "Show the script", v.ring
		v.back.act = func() {
			v.choose(document.ID{})
			if text := v.shown(); text != nil {
				c.SetFocused(text, true) // The button goes away.
			}
		}
		if now := (readLibrary{library.ID, library.Text}); v.read != now {
			v.read = now
			v.reader.load(now.text)
		}
		v.reader.OnHandleButtonInput(func(*guigui.Context, *guigui.WidgetBounds) guigui.HandleInputResult {
			return guigui.HandleInputResult{}
		})
		if library.NoText == "" {
			a.AddWidget(&v.reader)
		}
	case ok:
		of := v.selected()
		owner, place = script.Owner, v.path()
		v.text.code, v.text.turn = true, v.turn
		v.text.build(a, "Script", of, script.Text, func(text string) error {
			// Guigui also commits a text that goes away, after another selection.
			if of != v.selected() {
				return nil
			}
			return v.doc.SetScript(text)
		})
		v.text.input.SetVerticalAlign(bw.VerticalAlignTop)
		v.text.input.SetEditable(script.Reason == "")
		if script.Tabs {
			facts = append(facts, "tabs")
		}
		if script.LineEnds != "" {
			facts = append(facts, script.LineEnds+" line ends")
		}
		if script.Reason != "" {
			facts = append(facts, "for reading")
		}
	}
	if text := v.shown(); text != nil {
		n := text.view.text.LineCount()
		lines := fmt.Sprintf("%d lines", n)
		switch {
		case !text.view.text.HasValue():
			lines = "No text"
		case n == 1:
			lines = "1 line"
		}
		facts = append([]string{lines}, facts...)
		v.gutter.view = &text.view
		v.gutter.at, _ = caretOf(text)
		a.AddWidget(&v.gutter)
		c.SetClipChildren(&v.gutter, true)
		for _, t := range []*thumb{&v.thumb, &v.side} {
			a.AddWidget(t)
			c.SetPassthrough(t, true)
		}
	} else {
		facts = nil
		a.AddWidget(&v.note)
		setText(&v.note, cmp.Or(library.NoText, v.whyNone()), theme.ink, 1, true)
		v.note.SetMultiline(true)
		v.note.SetWrapMode(bw.WrapModeNormal)
		v.note.SetHorizontalAlign(bw.HorizontalAlignCenter)
	}
	if v.failure() != "" {
		a.AddWidget(&v.reason)
		setNote(&v.reason, "")
		setText(&v.reason, v.failure(), theme.ink, 1, false)
	}
	setText(&v.owner, owner, theme.ink, 1, true)
	setText(&v.place, place, theme.subtle, 1, false)
	setText(&v.facts, strings.Join(facts, " · "), theme.subtle, smallText, false)
	return nil
}

// failure returns why the last commit of the script in view changed nothing.
func (v *scriptView) failure() string {
	if v.shown() == &v.text.input {
		return v.text.failure
	}
	return ""
}

// path returns where the owner of the script is, such as "Watch TV › Home".
func (v *scriptView) path() string {
	p := v.doc.Part()
	if p.Panel.IsZero() && v.doc.List == 0 {
		return "" // An activity is in the file.
	}
	path := oneLine(v.doc.Name(p.Device))
	if !p.Control.IsZero() {
		path += " › " + oneLine(v.doc.Name(p.Panel))
	}
	return path
}

// caretOf returns the line and the column of the caret, from 0.
func caretOf(v *entry) (line, column int) {
	t := &v.view.text
	start, at := t.Selection()
	if t.ShiftSelectionSide() == textwidget.SelectionSideStart {
		at = start
	}
	line = t.LineIndexFromTextIndexInBytes(at)
	var before strings.Builder
	_, _ = t.WriteValueRangeTo(&before, t.LineStartInBytes(line), at)
	return line, utf8.RuneCountInString(before.String())
}

// caretText returns the place of the caret for the status line.
func (v *scriptView) caretText() string {
	text := v.shown()
	if text == nil {
		return ""
	}
	line, column := caretOf(text)
	return fmt.Sprintf("Line %d, column %d", line+1, column+1)
}

// split returns the places of the header, of the reason for a refused text, and of
// the numbers with the text.
func (v *scriptView) split(c *guigui.Context, r image.Rectangle) (head, reason, body image.Rectangle) {
	head, reason, body = r, r, r
	head.Max.Y = r.Min.Y + 11*bw.UnitSize(c)/9
	reason.Min.Y = head.Max.Y
	reason.Max.Y = reason.Min.Y
	if v.failure() != "" {
		reason.Max.Y += v.reason.Measure(c, guigui.FixedWidthConstraints(v.words(c, reason).Dx())).Y + 4*bw.UnitSize(c)/9
	}
	body.Min.Y = reason.Max.Y
	return head, reason, body
}

// words returns the place of the text in the bar of the reason.
func (v *scriptView) words(c *guigui.Context, bar image.Rectangle) image.Rectangle {
	u := bw.UnitSize(c)
	return image.Rect(bar.Min.X+u/3+u, bar.Min.Y+2*u/9, bar.Max.X-u/3, bar.Max.Y-2*u/9)
}

func (v *scriptView) edge(c *guigui.Context) int { return 2 * lineWidth(c) }

func (v *scriptView) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	u := bw.UnitSize(c)
	head, reason, body := v.split(c, b.Bounds())
	l.LayoutWidget(&v.reason, v.words(c, reason))
	row := head
	row.Min.X += u
	row.Max.X -= u / 3
	if _, ok := v.chosen(); ok {
		size := v.back.Measure(c, guigui.Constraints{})
		at := image.Pt(row.Max.X-size.X+ringRoom(c), row.Min.Y+(row.Dy()-size.Y)/2)
		l.LayoutWidget(&v.back, image.Rectangle{Min: at, Max: at.Add(size)})
		row.Max.X = at.X
	}
	facts := row
	facts.Min.X = max(row.Min.X+row.Dx()/3, row.Max.X-v.facts.Measure(c, guigui.Constraints{}).X)
	l.LayoutWidget(&v.facts, facts)
	row.Max.X = facts.Min.X - u/3
	owner := row
	owner.Max.X = min(row.Max.X, row.Min.X+v.owner.Measure(c, guigui.Constraints{}).X)
	l.LayoutWidget(&v.owner, owner)
	row.Min.X = min(owner.Max.X+2*u/9, row.Max.X)
	l.LayoutWidget(&v.place, row)

	text := v.shown()
	if text == nil {
		note := body.Inset(u / 2)
		note.Max.Y = note.Min.Y + v.note.Measure(c, guigui.FixedWidthConstraints(note.Dx())).Y
		l.LayoutWidget(&v.note, note)
		return
	}
	body = body.Inset(v.edge(c))
	wide := 5 * u / 27
	track := body
	if text.view.size.X > text.view.room.Dx() {
		body.Max.Y -= wide // The last line stays above the bar.
	}
	numbers, words := body, body
	numbers.Max.X = numbers.Min.X + v.gutter.Measure(c, guigui.Constraints{}).X
	words.Min.X = numbers.Max.X + lineWidth(c)
	l.LayoutWidget(text, words)
	l.LayoutWidget(&v.gutter, numbers)
	var bar image.Rectangle
	if at, size := thumbSpan(words.Dy(), text.view.text.LineCount()*bw.LineHeight(c), int(text.view.y), u); size > 0 {
		bar = image.Rect(words.Max.X-wide, words.Min.Y+at, words.Max.X, words.Min.Y+at+size)
	}
	l.LayoutWidget(&v.thumb, bar)
	bar = image.Rectangle{}
	room := entryText(c, words)
	if at, size := thumbSpan(room.Dx(), text.view.size.X, int(text.view.x), u); size > 0 {
		bar = image.Rect(room.Min.X+at, track.Max.Y-wide, room.Min.X+at+size, track.Max.Y)
	}
	l.LayoutWidget(&v.side, bar)
}

// thumbSpan returns the place and the length of the thumb in a room for a whole
// that can be longer, or 0 for the length when the whole is in view.
func thumbSpan(room, whole, at, least int) (start, size int) {
	if room <= 0 || whole <= room {
		return 0, 0
	}
	size = max(room*room/whole, least)
	return (room - size) * min(at, whole-room) / (whole - room), size
}

// HandlePointingInput scrolls the text when the pointer is over the numbers.
func (v *scriptView) HandlePointingInput(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	_, dy := ebiten.ScrollDelta()
	if text := v.shown(); text == nil || !b.IsHitAtCursor() || !text.view.scroll(0, dy*c.DeviceScale()) {
		return guigui.HandleInputResult{}
	}
	return guigui.HandleInputByWidget(v)
}

func (v *scriptView) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteString(v.failure())
	if text := v.shown(); text != nil {
		k.WriteInt(int(text.view.x))
		k.WriteInt(int(text.view.y))
		k.WriteInt(text.view.size.X - text.view.room.Dx())
		line, column := caretOf(text)
		k.WriteInt(line)
		k.WriteInt(column)
	}
}

func (v *scriptView) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	u, line := bw.UnitSize(c), lineWidth(c)
	head, reason, body := v.split(c, b.Bounds())
	fillRect(dst, head, theme.line)
	head.Max.Y -= line
	fillRect(dst, head, theme.chrome)
	icon := "script"
	if _, ok := v.chosen(); ok {
		icon = "book"
	}
	size := 14 * u / 27
	drawIconIn(c, dst, icon, image.Rect(head.Min.X+u/3, head.Min.Y, head.Min.X+u/3+size, head.Max.Y), theme.ink)

	text := v.shown()
	if text == nil {
		return
	}
	if v.failure() != "" {
		fillRect(dst, reason, theme.failure.wash)
		drawIconIn(c, dst, "error", image.Rect(reason.Min.X+u/3, reason.Min.Y, reason.Min.X+u/3+2*u/3, reason.Max.Y), theme.failure.fill)
	}
	numbers := body
	numbers.Max.X = body.Min.X + v.edge(c) + v.gutter.Measure(c, guigui.Constraints{}).X
	fillRect(dst, numbers, theme.chrome)
	fillRect(dst, image.Rect(numbers.Max.X, body.Min.Y, numbers.Max.X+line, body.Max.Y), theme.line)
	at, _ := caretOf(text)
	y := body.Min.Y + v.edge(c) + at*bw.LineHeight(c) - int(text.view.y)
	row := image.Rect(numbers.Max.X+line, y, body.Max.X, y+bw.LineHeight(c))
	fillRect(dst, row.Intersect(body), theme.rowHover)
	switch {
	case v.failure() != "":
		outline(dst, body, theme.failure.fill, 2*line)
	case c.IsFocusedOrHasFocusedDescendant(text):
		outline(dst, body, theme.selection.fill, 2*line)
	}
}

// buildScript connects the view to the window.
func (w *window) buildScript() {
	v, form := &w.script, &w.properties.form
	v.doc, v.ring, v.turn, v.command = &w.doc, w.ring, w.turn, w.command
	form.script = nil
	if w.inScript {
		form.script = v
	}
	form.importLibrary, form.exportLibrary = w.importLibrary, w.exportLibrary
}
