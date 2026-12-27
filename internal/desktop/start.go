package desktop

import (
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/basicwidget/basicwidgetdraw"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wimpysworld/Prontosaurus/internal/settings"
)

type recentFile struct {
	settings.File
	missing bool
}

// start fills the window while no file is open.
type start struct {
	guigui.DefaultWidget
	create        func(anchor image.Rectangle) // Asks for the model.
	open, example func()
	recent        []recentFile
	pick, forget  func(path string)
	ring          bool
	top           int // The height of the message bar over the screen.

	title, about      bw.Text
	buttons           [3]choice
	hint              bw.Text
	heading           bw.Text
	none, later       bw.Text // In place of the rows.
	rows              guigui.WidgetSlice[*choice]
	anchor, drop, box image.Rectangle // From the last Layout.
}

func (v *start) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteBool(v.ring)
	k.WriteInt(len(v.recent))
	for _, f := range v.recent {
		k.WriteString(f.Path)
		k.WriteString(f.Model)
		k.WriteInt64(f.Opened.Unix())
		k.WriteBool(f.missing)
	}
}

func (v *start) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(&v.title)
	a.AddWidget(&v.about)
	setText(&v.title, appName, theme.ink, 2, true)
	v.title.SetVerticalAlign(bw.VerticalAlignMiddle)
	setNote(&v.about, "Edit the layout of a Philips Pronto remote. You do not need the remote.")

	create, open, example := &v.buttons[0], &v.buttons[1], &v.buttons[2]
	create.icon, create.name, create.note = "new", "New configuration…", "Choose the model of your remote"
	create.side[0], create.primary, create.act = keyText(c, cmdNew), true, func() { v.create(v.anchor) }
	open.icon, open.name, open.note = "open", "Open…", "A configuration file from this computer"
	open.side[0], open.act = keyText(c, cmdOpen), v.open
	example.icon, example.name, example.note = "star", "Open the example", "A small layout that you can change freely"
	example.act = v.example
	for i := range v.buttons {
		a.AddWidget(&v.buttons[i])
		v.buttons[i].ring = v.ring
	}
	a.AddWidget(&v.hint)
	setText(&v.hint, "You can also drop a file on this window.", theme.subtle, 1, false)
	v.hint.SetVerticalAlign(bw.VerticalAlignMiddle)

	a.AddWidget(&v.heading)
	setText(&v.heading, "Recent files", theme.ink, 1, true)
	v.heading.SetVerticalAlign(bw.VerticalAlignMiddle)
	if len(v.recent) == 0 {
		a.AddWidget(&v.none)
		a.AddWidget(&v.later)
		setText(&v.none, "No recent files", theme.ink, 1, true)
		setText(&v.later, "Files that you open appear here.", theme.subtle, 1, false)
		v.none.SetHorizontalAlign(bw.HorizontalAlignCenter)
		v.later.SetHorizontalAlign(bw.HorizontalAlignCenter)
	}
	v.rows.SetLen(len(v.recent))
	home, _ := os.UserHomeDir()
	for i, w := range v.rows.All() {
		a.AddWidget(w)
		f := v.recent[i]
		w.row, w.first, w.last, w.ring = true, i == 0, i == len(v.recent)-1, v.ring
		w.name, w.note = filepath.Base(f.Path), folderText(f.Path, home)
		w.icon, w.rest, w.act = "file", "", func() { v.pick(f.Path) }
		w.side = [2]string{f.Model, dateText(f.Opened.Local(), time.Now())}
		if f.missing {
			w.icon, w.rest, w.act = "warn", " is no longer at this place.", nil
			w.side = [2]string{}
		}
		w.remove.act = func() { v.forget(f.Path) }
	}
	return nil
}

// folderText returns the folder of a file, with ~ for the home folder.
func folderText(path, home string) string {
	dir := filepath.Dir(path)
	if rest, ok := strings.CutPrefix(dir, home); ok && home != "" && (rest == "" || os.IsPathSeparator(rest[0])) {
		return "~" + rest
	}
	return dir
}

func dateText(t, now time.Time) string {
	is := func(day time.Time) bool { return t.Year() == day.Year() && t.YearDay() == day.YearDay() }
	switch {
	case is(now):
		return "Today, " + t.Format("15:04")
	case is(now.AddDate(0, 0, -1)):
		return "Yesterday"
	case t.Year() == now.Year():
		return t.Format("2 January")
	}
	return t.Format("2 January 2006")
}

// stops returns the widgets in the order that Tab visits them.
func (v *start) stops() []guigui.Widget {
	stops := []guigui.Widget{&v.buttons[0], &v.buttons[1], &v.buttons[2]}
	for i, w := range v.rows.All() {
		if i < len(v.recent) && v.recent[i].missing {
			stops = append(stops, &w.remove)
		} else {
			stops = append(stops, w)
		}
	}
	return stops
}

func (v *start) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	u, r, room := bw.UnitSize(c), b.Bounds(), ringRoom(c)
	left := 360 * u / 27
	right := min(560*u/27, r.Dx()-4*u-left)
	x := r.Min.X + (r.Dx()-left-2*u-right)/2
	about := v.about.Measure(c, guigui.FixedWidthConstraints(left)).Y
	title, drop := 34*u/27, 50*u/27
	height := title + u/3 + about + u/3 + u/2 + 3*(2*u+u/3) + u/2 + drop
	top := r.Min.Y + max(v.top+u/3, min(2*u, r.Dy()-height))

	y := top
	l.LayoutWidget(&v.title, image.Rect(x, y, x+left, y+title))
	y += title + u/3
	l.LayoutWidget(&v.about, image.Rect(x, y, x+left, y+about))
	y += about + u/3 + u/2
	for i := range v.buttons {
		box := image.Rect(x, y, x+left, y+2*u)
		l.LayoutWidget(&v.buttons[i], box.Inset(-room))
		if i == 0 {
			v.anchor = box
		}
		y += 2*u + u/3
	}
	y += u / 2
	v.drop = image.Rect(x, y, x+left, y+drop)
	hint := v.drop
	hint.Min.X += u/2 + 2*u/3 + u/3
	l.LayoutWidget(&v.hint, hint)

	x += left + 2*u
	l.LayoutWidget(&v.heading, image.Rect(x, top, x+right, top+u))
	y = top + u + 2*u/9
	line := lineWidth(c)
	v.box = image.Rect(x, y, x+right, y+2*line+2*u*len(v.recent))
	if len(v.recent) == 0 {
		v.box.Max.Y = y + 2*u + 2*u + 2*u/9
		stack(c, l, v.box, 2*u/9, &v.none, &v.later)
	}
	for i, w := range v.rows.All() {
		at := y + line + 2*u*i
		l.LayoutWidget(w, image.Rect(x+line, at, x+right-line, at+2*u))
	}
}

func (v *start) Draw(c *guigui.Context, _ *guigui.WidgetBounds, dst *ebiten.Image) {
	u := bw.UnitSize(c)
	border(c, dst, v.box, theme.edge, 2*u/9, 1)
	dashedBorder(c, dst, v.drop, theme.edge, u/3)
	icon := v.drop
	icon.Min.X += u / 2
	icon.Max.X = icon.Min.X + 2*u/3
	drawIconIn(c, dst, "drop", icon, theme.subtle)
}

// dashedBorder draws each dash as a line of its own, because a stroke of
// Ebitengine has no dashes.
func dashedBorder(c *guigui.Context, dst *ebiten.Image, r image.Rectangle, clr color.Color, radius int) {
	var path vector.Path
	x0, y0, x1, y1 := float32(r.Min.X)+0.75, float32(r.Min.Y)+0.75, float32(r.Max.X)-0.75, float32(r.Max.Y)-0.75
	corner, dash := float32(radius), float32(bw.UnitSize(c))/6
	side := func(ax, ay, bx, by float32) {
		dx, dy := bx-ax, by-ay
		length := max(dx, dy)
		n := max(1, int(length/(2*dash)))
		for i := range n { // The dash is in the middle of its part of the side.
			from, to := (float32(i)+0.25)/float32(n), (float32(i)+0.75)/float32(n)
			path.MoveTo(ax+dx*from, ay+dy*from)
			path.LineTo(ax+dx*to, ay+dy*to)
		}
	}
	side(x0+corner, y0, x1-corner, y0)
	side(x0+corner, y1, x1-corner, y1)
	side(x0, y0+corner, x0, y1-corner)
	side(x1, y0+corner, x1, y1-corner)
	for i, at := range [][2]float32{{x1 - corner, y1 - corner}, {x0 + corner, y1 - corner}, {x0 + corner, y0 + corner}, {x1 - corner, y0 + corner}} {
		from := float64(i)*math.Pi/2 + math.Pi/6
		sin, cos := math.Sincos(from)
		path.MoveTo(at[0]+corner*float32(cos), at[1]+corner*float32(sin))
		path.Arc(at[0], at[1], corner, float32(from), float32(from+math.Pi/6), vector.Clockwise)
	}
	var op vector.DrawPathOptions
	op.AntiAlias = true
	op.ColorScale.ScaleWithColor(clr)
	vector.StrokePath(dst, &path, &vector.StrokeOptions{Width: float32(1.5 * c.Scale())}, &op)
}

// stack puts the texts that are not empty under each other, in the middle of
// the height of a box.
func stack(c *guigui.Context, l *guigui.ChildLayouter, box image.Rectangle, gap int, texts ...*bw.Text) {
	height := -gap
	for _, t := range texts {
		if t.Value() != "" {
			height += gap + t.Measure(c, guigui.Constraints{}).Y
		}
	}
	y := box.Min.Y + (box.Dy()-height)/2
	for _, t := range texts {
		if t.Value() != "" {
			size := t.Measure(c, guigui.Constraints{}).Y
			l.LayoutWidget(t, image.Rect(box.Min.X, y, box.Max.X, y+size))
			y += size + gap
		}
	}
}

// A choice is a large button or a recent file: an icon, a name above a line of
// small text, and small texts at the right. The bounds of a button include the
// room for the focus ring.
type choice struct {
	guigui.DefaultWidget
	icon        string
	name, rest  string // The name is bold, and the rest of its line is not.
	note        string
	side        [2]string
	act         func() // Nil for a file that is missing, which has remove.
	primary     bool
	row         bool // A line of the recent files.
	first, last bool // The row is at an end of the list, which has round corners.
	ring        bool

	texts  [4]bw.Text // The name, the note and the two at the side.
	remove control
	over   bool
}

func (v *choice) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteString(v.icon)
	for _, on := range []bool{v.act == nil, v.primary, v.row, v.first, v.last, v.ring} {
		k.WriteBool(on)
	}
}

func (v *choice) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	ink, subtle := theme.ink, theme.ink // Subtle ink is too weak on a button.
	switch {
	case v.primary:
		ink, subtle = theme.onTone, theme.onTone
	case v.row:
		subtle = theme.subtle
	}
	setLead(&v.texts[0], v.name, v.rest, ink, subtle)
	setText(&v.texts[1], v.note, subtle, 0.875, false)
	setText(&v.texts[2], v.side[0], ink, 0.875, false)
	setText(&v.texts[3], v.side[1], subtle, 0.875, false)
	for i := range v.texts {
		t := &v.texts[i]
		if t.Value() == "" {
			continue
		}
		a.AddWidget(t)
		c.SetPassthrough(t, true)
		if i < 2 {
			t.SetEllipsisString("…")
		} else {
			t.SetHorizontalAlign(bw.HorizontalAlignEnd)
		}
	}
	if v.act == nil {
		a.AddWidget(&v.remove)
	}
	v.remove.text, v.remove.ring = "Remove from the list", v.ring
	return nil
}

// box returns the bounds without the room for the focus ring.
func (v *choice) box(c *guigui.Context, b *guigui.WidgetBounds) image.Rectangle {
	if v.row {
		return b.Bounds()
	}
	return b.Bounds().Inset(ringRoom(c))
}

func (v *choice) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	u, r := bw.UnitSize(c), v.box(c, b)
	gap := u / 2
	if v.row {
		gap = u / 3
	}
	left, right := r, r
	left.Min.X += u/2 + 2*u/3 + gap
	right.Max.X -= u / 2
	width := max(v.texts[2].Measure(c, guigui.Constraints{}).X, v.texts[3].Measure(c, guigui.Constraints{}).X)
	right.Min.X = right.Max.X - width
	if v.act == nil {
		size, room := v.remove.Measure(c, guigui.Constraints{}), ringRoom(c)
		at := image.Pt(r.Max.X-u/3+room-size.X, r.Min.Y+(r.Dy()-size.Y)/2)
		l.LayoutWidget(&v.remove, image.Rectangle{Min: at, Max: at.Add(size)})
		right.Min.X = at.X + room
	}
	left.Max.X = right.Min.X - gap
	stack(c, l, left, 0, &v.texts[0], &v.texts[1])
	stack(c, l, right, 0, &v.texts[2], &v.texts[3])
}

func (v *choice) isOver(c *guigui.Context, b *guigui.WidgetBounds) bool {
	return v.act != nil && b.IsHitAtCursor() && image.Pt(ebiten.CursorPosition()).In(v.box(c, b))
}

func (v *choice) Tick(c *guigui.Context, b *guigui.WidgetBounds) error {
	if over := v.isOver(c, b); over != v.over {
		v.over = over
		guigui.RequestRedraw(v)
	}
	return nil
}

func (v *choice) HandlePointingInput(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	if !v.isOver(c, b) || !inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		return guigui.HandleInputResult{}
	}
	c.SetFocused(v, true)
	v.act()
	return guigui.HandleInputByWidget(v)
}

func (v *choice) HandleButtonInput(*guigui.Context, *guigui.WidgetBounds) guigui.HandleInputResult {
	pressed := inpututil.IsKeyJustPressed
	if v.act == nil || !pressed(ebiten.KeyEnter) && !pressed(ebiten.KeyNumpadEnter) && !pressed(ebiten.KeySpace) {
		return guigui.HandleInputResult{}
	}
	v.act()
	return guigui.HandleInputByWidget(v)
}

func (v *choice) CursorShape(c *guigui.Context, b *guigui.WidgetBounds) (ebiten.CursorShapeType, bool) {
	return ebiten.CursorShapePointer, v.isOver(c, b)
}

func (v *choice) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	u, r := bw.UnitSize(c), v.box(c, b)
	radius, ink := 2*u/9, theme.ink
	switch {
	case v.primary:
		ink = theme.onTone
		basicwidgetdraw.DrawRoundedRect(c, dst, r, theme.accent.text, radius)
	case v.row && v.over:
		sharp := basicwidgetdraw.Corners{TopStart: !v.first, TopEnd: !v.first, BottomStart: !v.last, BottomEnd: !v.last}
		basicwidgetdraw.DrawRoundedRectWithSharpCorners(c, dst, r, theme.rowHover, radius, sharp)
	case !v.row:
		surface := theme.raised
		if v.over {
			surface = theme.hover
		}
		basicwidgetdraw.DrawRoundedRect(c, dst, r, surface, radius)
		border(c, dst, r, theme.edge, radius, 1)
	}
	if v.act == nil {
		ink = theme.warning.fill
	}
	drawIconIn(c, dst, v.icon, image.Rect(r.Min.X+u/2, r.Min.Y, r.Min.X+u/2+2*u/3, r.Max.Y), ink)
	if v.ring && c.IsFocused(v) {
		if !v.row {
			radius += ringRoom(c)
		}
		border(c, dst, b.Bounds(), theme.selection.fill, radius, 2)
	}
}
