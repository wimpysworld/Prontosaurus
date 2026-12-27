package desktop

import (
	"image"
	"strings"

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
		if v.command(c) {
			return guigui.HandleInputByWidget(v)
		}
		return f(c, b)
	})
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
	setText(&v.empty, v.hint, theme.subtle, 1, false)
	v.empty.SetVerticalAlign(bw.VerticalAlignMiddle)
	c.SetPassthrough(&v.empty, true)
	return nil
}

// shape returns the place of the icon and the bounds of the view.
func (v *entry) shape(c *guigui.Context, r image.Rectangle) (icon, view image.Rectangle) {
	u := bw.UnitSize(c)
	view = r.Inset(int(2 * c.Scale())) // The widest border.
	if v.icon == "" && !v.locked {
		return image.Rectangle{}, view
	}
	size := 14 * u / 27
	icon.Min = r.Min.Add(image.Pt(8*u/27, (r.Dy()-size)/2))
	icon.Max = icon.Min.Add(image.Pt(size, size))
	view.Min.X = icon.Max.X
	return icon, view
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
	x, y float64         // How far the text is scrolled.
	room image.Rectangle // What entryText returned for the last layout.
	size image.Point     // Of the text, at least that of room.
}

func (v *entryView) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(&v.text)
	t := &v.text
	t.SetSelectable(true) // Also when it cannot change.
	t.SetKeepTailingSpace(t.WrapMode() == textwidget.WrapModeNone)
	t.SetFontSize(bw.FontSize(c))
	t.SetLineHeight(float64(bw.LineHeight(c)))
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
