package desktop

import (
	"image"
	"strings"
	"unicode/utf8"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/basicwidget/basicwidgetdraw"
	"github.com/guigui-gui/guigui/textwidget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// entry is a text entry with the colours of the theme. Guigui's own TextInput
// draws a well and a focus ring in fixed colours. An entry that cannot change
// is plain text beside a lock.
type entry struct {
	guigui.DefaultWidget
	hint string // Shows while the entry is empty.
	icon string // An icon before the text, or empty.
	mono bool   // The text has the font for Pronto Hex.
	bare bool   // An entry that cannot change has no lock, as in a read-only file.
	// plain is for a large text. The owner draws its ground and its border, and the
	// keyboard does not select all of it. Page Up and Page Down move its caret.
	plain bool
	// command runs a command of the window, and reports whether it did. The text
	// comes after it, because Guigui also takes keys such as Ctrl+Shift+A.
	command func(c *guigui.Context) bool

	view   entryView
	empty  bw.Text // Shows the hint.
	blank  bool    // load put an empty text after a space.
	locked bool
	failed bool
	over   bool
}

func (v *entry) OnValueChanged(f func(c *guigui.Context, text string, committed bool)) {
	v.view.text.OnValueChanged(f)
}

func (v *entry) OnHandleButtonInput(f func(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult) {
	v.view.text.OnHandleButtonInput(func(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
		if v.command(c) || v.plain && v.turnPage(c) {
			return guigui.HandleInputByWidget(v)
		}
		return f(c, b)
	})
}

// turnPage moves the caret by the lines in view for Page Up and Page Down, and
// reports whether one of the keys is down. The widget scrolls to the caret.
func (v *entry) turnPage(c *guigui.Context) bool {
	down, up := repeats(ebiten.KeyPageDown), repeats(ebiten.KeyPageUp)
	if !down && !up || modified() {
		return false
	}
	by := max(v.view.room.Dy()/bw.LineHeight(c), 1)
	if up {
		by = -by
	}
	t := &v.view.text
	line, column := caretOf(v)
	line = min(max(line+by, 0), t.LineCount()-1)
	at, end := t.LineStartInBytes(line), len(v.Value())
	if line+1 < t.LineCount() {
		end = t.LineStartInBytes(line + 1)
	}
	var text strings.Builder
	_, _ = t.WriteValueRangeTo(&text, at, end)
	rest := strings.TrimRight(text.String(), "\r\n")
	for range column { // A shorter line gets the caret at its end.
		_, size := utf8.DecodeRuneInString(rest)
		at, rest = at+size, rest[size:]
	}
	t.SetSelection(at, at)
	return true
}

func (v *entry) Value() string                { return v.view.text.Value() }
func (v *entry) CommitWithCurrentInputValue() { v.view.text.CommitWithCurrentInputValue() }
func (v *entry) SelectAll()                   { v.view.text.SelectAll() }
func (v *entry) Redo() bool                   { return v.view.text.Redo() }
func (v *entry) CanRedo() bool                { return v.view.text.CanRedo() }
func (v *entry) SetMultiline(multiline bool)  { v.view.text.SetMultiline(multiline) }
func (v *entry) SetWrapMode(mode bw.WrapMode) { v.view.text.SetWrapMode(textwidget.WrapMode(mode)) }
func (v *entry) SetError(failed bool)         { v.failed = failed }
func (v *entry) SetEditable(editable bool)    { v.locked = !editable }
func (v *entry) SetVerticalAlign(align bw.VerticalAlign) {
	v.view.text.SetVerticalAlign(textwidget.VerticalAlign(align))
}

// load replaces the text, and clears the undo history. Call it before the
// handler of OnValueChanged is present. Guigui stops the program at the first
// insert after it reads an empty text, so an empty text goes in as an edit.
func (v *entry) load(text string) {
	v.view.x, v.view.y = 0, 0
	v.blank = text == ""
	if v.blank {
		_, _ = v.view.text.ReadValueFrom(strings.NewReader(" "))
		v.view.text.ForceSetValue("")
		return
	}
	_, _ = v.view.text.ReadValueFrom(strings.NewReader(text))
}

// reload does the same, and keeps the scroll position, and the caret or the
// selection. The old text can have the CR LF line ends of a paste, which the
// document changes to LF.
func (v *entry) reload(text string) {
	x, y := v.view.x, v.view.y
	start, end := v.view.text.Selection()
	old := v.Value()
	all := end > start && end-start == len(old)
	if !strings.Contains(text, "\r\n") {
		start -= strings.Count(old[:start], "\r\n")
		end -= strings.Count(old[:end], "\r\n")
	}
	v.load(text)
	v.view.x, v.view.y = x, y // The next layout sets the limits.
	if all {
		v.SelectAll()
		return
	}
	v.view.text.SetSelection(min(start, len(text)), min(end, len(text)))
}

// Undo undoes the last edit, but not the one of load.
func (v *entry) Undo() {
	v.view.text.Undo()
	if v.blank && !v.view.text.CanUndo() {
		v.view.text.Redo()
	}
}

func (v *entry) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteString(v.hint)
	k.WriteString(v.icon)
	k.WriteBool(v.locked)
	k.WriteBool(v.bare)
	k.WriteBool(v.failed)
}

func (v *entry) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	if v.hint != "" && v.view.text.IsVisuallyEmpty() {
		a.AddWidget(&v.empty)
	}
	a.AddWidget(&v.view)
	c.SetClipChildren(&v.view, true)
	c.DelegateFocus(v, &v.view.text)
	v.view.text.SetEditable(!v.locked)
	v.view.mono = v.mono
	setText(&v.empty, v.hint, theme.subtle, 1, false)
	v.empty.SetVerticalAlign(bw.VerticalAlignMiddle)
	c.SetPassthrough(&v.empty, true)
	return nil
}

// shape returns the place of the icon and the bounds of the view.
func (v *entry) shape(c *guigui.Context, r image.Rectangle) (icon, view image.Rectangle) {
	if v.plain {
		return image.Rectangle{}, r
	}
	u := bw.UnitSize(c)
	view = r.Inset(int(2 * c.Scale())) // The widest border.
	if v.icon == "" && (!v.locked || v.bare) {
		return image.Rectangle{}, view
	}
	size := 14 * u / 27
	icon.Min = r.Min.Add(image.Pt(8*u/27, (min(r.Dy(), u)-size)/2)) // Beside the first line.
	icon.Max = icon.Min.Add(image.Pt(size, size))
	view.Min.X = icon.Max.X
	return icon, view
}

// Measure returns the height for all lines of the text.
func (v *entry) Measure(c *guigui.Context, constraints guigui.Constraints) image.Point {
	u := bw.UnitSize(c)
	width, _ := constraints.FixedWidth()
	_, view := v.shape(c, image.Rect(0, 0, width, u))
	var limits guigui.Constraints
	if v.view.text.WrapMode() != textwidget.WrapModeNone {
		limits = guigui.FixedWidthConstraints(entryText(c, view).Dx())
	}
	return image.Pt(width, max(u, v.view.text.Measure(c, limits).Y+u-bw.LineHeight(c)))
}

func (v *entry) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	_, view := v.shape(c, b.Bounds())
	l.LayoutWidget(&v.view, view)
	l.LayoutWidget(&v.empty, entryText(c, view))
}

func (v *entry) Tick(_ *guigui.Context, b *guigui.WidgetBounds) error {
	if over := b.IsHitAtCursor(); v.over != over {
		v.over = over
		guigui.RequestRedraw(v)
	}
	return nil
}

// HandlePointingInput takes a press beside the text, such as on the icon.
func (v *entry) HandlePointingInput(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	if !b.IsHitAtCursor() || !inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		return guigui.HandleInputResult{}
	}
	c.SetFocused(v, true)
	return guigui.HandleInputByWidget(v)
}

func (v *entry) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	if v.plain {
		return
	}
	r, radius := b.Bounds(), 2*bw.UnitSize(c)/9
	edge, width := theme.edge, 1.0
	switch {
	case v.failed:
		edge, width = theme.failure.fill, 2
	case c.IsFocused(&v.view.text):
		edge, width = theme.selection.fill, 2
	case v.over:
		edge = theme.ink
	}
	if !v.locked {
		basicwidgetdraw.DrawRoundedRect(c, dst, r, theme.paper, radius)
	}
	if !v.locked || width > 1 {
		border(c, dst, r, edge, radius, width)
	}
	name := v.icon
	if v.locked {
		name = "lock"
	}
	icon, _ := v.shape(c, r)
	drawIcon(c, dst, name, icon.Min, icon.Dx(), theme.subtle)
}

// entryText returns the part of a view that text fills before it scrolls.
func entryText(c *guigui.Context, view image.Rectangle) image.Rectangle {
	side := 2 * bw.UnitSize(c) / 9
	view.Min.X += side
	view.Max.X -= side
	return view
}

// entryView scrolls the text of an entry and clips it.
type entryView struct {
	guigui.DefaultWidget
	text textwidget.Text
	mono bool            // See entry.
	x, y float64         // How far the text is scrolled.
	room image.Rectangle // What entryText returned for the last layout.
	size image.Point     // Of the text, at least that of room.
}

func (v *entryView) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(&v.text)
	t := &v.text
	t.SetSelectable(true) // Also when it cannot change.
	t.SetKeepTailingSpace(t.WrapMode() == textwidget.WrapModeNone)
	if v.mono {
		setMono(c, t)
	} else {
		t.SetBaseStyle(&textwidget.Style{})
		t.SetFontFamily(nil) // Inter.
		t.SetFontSize(bw.FontSize(c))
		t.SetLineHeight(float64(bw.LineHeight(c)))
	}
	t.SetLanguage(c.FirstLocale())
	t.SetTextColor(theme.ink)
	t.SetSelectionColor(theme.selection.wash)
	t.SetCaretColor(theme.ink)
	t.SetCompositionColors(theme.subtle, theme.ink)
	t.OnScrollDelta(func(_ *guigui.Context, dx, dy float64) { v.scroll(dx, dy) })
	t.OnScrollIntoView(v.follow)
	return nil
}

func (v *entryView) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	v.room = entryText(c, b.Bounds())
	var limits guigui.Constraints
	if v.text.WrapMode() != textwidget.WrapModeNone {
		limits = guigui.FixedWidthConstraints(v.room.Dx())
	}
	v.text.SetWrapWidth(v.room.Dx())
	v.size = v.text.Measure(c, limits)
	v.size = image.Pt(max(v.size.X, v.room.Dx()), max(v.size.Y, v.room.Dy()))
	v.scroll(0, 0) // The text can be shorter now.
	at := v.origin()
	l.LayoutWidget(&v.text, image.Rectangle{Min: at, Max: at.Add(v.size)})
}

func (v *entryView) origin() image.Point { return v.room.Min.Sub(image.Pt(int(v.x), int(v.y))) }

// scroll moves the text by a distance and reports whether it could.
func (v *entryView) scroll(dx, dy float64) bool {
	x, y := v.x, v.y
	v.x = min(max(x-dx, 0), float64(v.size.X-v.room.Dx()))
	v.y = min(max(y-dy, 0), float64(v.size.Y-v.room.Dy()))
	return v.x != x || v.y != y
}

// follow scrolls to the end of the selection that moves. The next layout
// knows the new size of the text, and sets the limits.
func (v *entryView) follow(c *guigui.Context, start, end textwidget.CaretScrollTarget) {
	at := end
	if v.text.ShiftSelectionSide() == textwidget.SelectionSideStart {
		at = start
	}
	x, y := at.X-float64(v.origin().X), 0.0
	for i := range at.LogicalLineIndex {
		y += v.text.LogicalLineHeight(c, i, v.room.Dx())
	}
	v.x = min(max(v.x, x-float64(v.room.Dx())), x)
	v.y = min(max(v.y, y+at.Bottom-float64(v.room.Dy())), y+at.Top)
}

func (v *entryView) HandlePointingInput(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	dx, dy := ebiten.ScrollDelta()
	if !b.IsHitAtCursor() || !v.scroll(dx*c.DeviceScale(), dy*c.DeviceScale()) {
		return guigui.HandleInputResult{} // The panel around the entry can scroll.
	}
	return guigui.HandleInputByWidget(v)
}
