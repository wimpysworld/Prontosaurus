package desktop

import (
	"image"
	"slices"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/basicwidget/basicwidgetdraw"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// A menubar shows the menus, and the name and the state of the open file.
type menubar struct {
	guigui.DefaultWidget
	actions *actions      // Its state runs in Build while a menu is open.
	back    guigui.Widget // Gets the focus when a menu closes.
	file    string        // The name of the open file, or empty.
	state   string        // "Changed", "Read-only" or "Saved".
	changed bool          // Show the mark of a changed file.
	recent  []menuItem    // The last files, for the File menu.

	titles     [len(menuTitles)]bw.Text
	places     [len(menuTitles)]image.Rectangle
	name, note bw.Text
	mark       image.Rectangle
	menu       menu
	at         int         // The last menu that opened.
	cursor     image.Point // A pointer that rests does not open a menu.
}

// open opens a menu of the bar by its index.
func (v *menubar) open(i int) {
	v.at = i
	v.menu.show(nil, v.places[i]) // Build supplies the items.
}

func (v *menubar) isOpen() bool { return v.menu.shown() }

func (v *menubar) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteBool(v.isOpen())
	k.WriteInt(v.at)
	k.WriteString(v.file)
	k.WriteString(v.state)
	k.WriteBool(v.changed)
}

func (v *menubar) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	for i := range v.titles {
		t := &v.titles[i]
		a.AddWidget(t)
		c.SetPassthrough(t, true)
		setText(t, menuTitles[i], theme.ink, 1, false)
		t.SetVerticalAlign(bw.VerticalAlignMiddle)
	}
	if v.file != "" {
		a.AddWidget(&v.name)
		a.AddWidget(&v.note)
	}
	setText(&v.name, v.file, theme.ink, 1, v.changed)
	setText(&v.note, v.state, theme.subtle, 0.875, false)
	v.name.SetEllipsisString("…")
	v.name.SetVerticalAlign(bw.VerticalAlignMiddle)
	v.note.SetVerticalAlign(bw.VerticalAlignMiddle)

	a.AddWidget(&v.menu)
	v.menu.back = v.back
	v.menu.side = func(step int) { v.open((v.at + step + len(barMenus)) % len(barMenus)) }
	if v.isOpen() {
		// A command can change while its menu is open: an entry that loses the
		// focus to the menu makes an edit to undo.
		items := v.actions.items(c, barMenus[v.at])
		if v.at == 0 && len(v.recent) > 0 { // After New… and Open….
			heading := menuItem{text: "Recent files", heading: true}
			items = slices.Concat(items[:2], []menuItem{heading}, v.recent, items[2:])
		}
		v.menu.set(items)
	}
	return nil
}

func (v *menubar) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	u, r := bw.UnitSize(c), b.Bounds()
	x := r.Min.X + u/9
	for i := range v.titles {
		width := v.titles[i].Measure(c, guigui.Constraints{}).X
		v.places[i] = image.Rect(x, r.Min.Y, x+width+2*(u/3), r.Max.Y)
		l.LayoutWidget(&v.titles[i], image.Rect(x+u/3, r.Min.Y, x+u/3+width, r.Max.Y))
		x = v.places[i].Max.X
	}
	v.menu.top.keep = r
	l.LayoutWidget(&v.menu, r)
	if v.file == "" {
		return
	}

	dot := 8 * u / 27
	note := r
	note.Max.X -= u/9 + u/3
	note.Min.X = note.Max.X - v.note.Measure(c, guigui.Constraints{}).X
	name := r
	name.Max.X = note.Min.X - u/3
	name.Min.X = max(name.Max.X-v.name.Measure(c, guigui.Constraints{}).X, x+u/3+dot+u/3)
	l.LayoutWidget(&v.note, note)
	l.LayoutWidget(&v.name, name)
	at := image.Pt(name.Min.X-u/3-dot, r.Min.Y+(r.Dy()-dot)/2)
	v.mark = image.Rectangle{Min: at, Max: at.Add(image.Pt(dot, dot))}
}

func (v *menubar) HandlePointingInput(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	cursor := image.Pt(ebiten.CursorPosition())
	moved := cursor != v.cursor
	v.cursor = cursor
	if !b.IsHitAtCursor() {
		return guigui.HandleInputResult{}
	}
	over := -1
	for i, r := range v.places {
		if cursor.In(r) {
			over = i
		}
	}
	same := over < 0 || over == v.at
	switch pressed := inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft); {
	case pressed && v.isOpen() && same:
		v.menu.close(c)
	case pressed && over >= 0, moved && v.isOpen() && !same:
		v.open(over)
	default:
		return guigui.HandleInputResult{}
	}
	return guigui.HandleInputByWidget(v)
}

func (v *menubar) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	r := b.Bounds()
	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy()), theme.bar, false)
	if v.isOpen() {
		basicwidgetdraw.DrawRoundedRect(c, dst, v.places[v.at], theme.selection.wash, 2*bw.UnitSize(c)/9)
	}
	if v.changed && v.file != "" {
		basicwidgetdraw.DrawRoundedRect(c, dst, v.mark, theme.guide.fill, v.mark.Dx()/2)
	}
}
