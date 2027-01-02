// Package desktop holds the window of the editor.
package desktop

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wimpysworld/Prontosaurus/internal/appearance"
	"github.com/wimpysworld/Prontosaurus/internal/document"
	"github.com/wimpysworld/Prontosaurus/internal/gallery"
	"github.com/wimpysworld/Prontosaurus/internal/settings"
)

const appName = "Prontosaurus"

// Run opens the window and returns when it closes. It opens the configuration
// at path, unless path is empty.
func Run(version, path string) error {
	w := &window{left: leftWidth, right: rightWidth}
	w.question.version = version
	w.canvas.screen.marks = marks{step: 8, snapsGrid: true, snapsGuides: true}
	w.settings, w.noSettings = settings.Path()
	w.gallery.list.sets = gallery.Sets()
	_ = w.readGallery() // The gallery shows the error.
	kept := settings.Load(w.settings)
	w.showRecent(kept.Recent)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w.theme = kept.Theme
	w.followSystem(ctx)
	ebiten.SetPreferredColorMode(w.colorMode())
	if path != "" {
		w.openPath(path)
	}
	ebiten.SetWindowClosingHandled(true)
	return guigui.Run(w, &guigui.RunOptions{
		Title:          appName,
		RunGameOptions: &ebiten.RunGameOptions{X11ClassName: "prontosaurus", X11InstanceName: "prontosaurus"},
		WindowSize:     image.Pt(1280, 760), WindowMinSize: image.Pt(940, 560), AppScale: 1.125,
	})
}

// followSystem finds the colour mode of a Linux desktop. Without a preferred
// mode, Guigui runs gsettings to find it.
func (w *window) followSystem(ctx context.Context) {
	w.system = ebiten.PreferredColorMode() // GUIGUI_COLOR_MODE sets it.
	if runtime.GOOS != "linux" || w.system != ebiten.ColorModeUnknown {
		return
	}
	w.system = ebiten.ColorModeLight
	w.dark = appearance.Watch(ctx)
	if w.theme != settings.System {
		return
	}
	// A portal that runs answers at once, and then the window does not change
	// its colours after it opens.
	select {
	case dark, open := <-w.dark:
		w.hearSystem(dark, open)
	case <-time.After(200 * time.Millisecond):
	}
}

func (w *window) hearSystem(dark, open bool) {
	switch {
	case !open:
		w.dark = nil
	case dark:
		w.system = ebiten.ColorModeDark
	default:
		w.system = ebiten.ColorModeLight
	}
}

func (w *window) colorMode() ebiten.ColorMode {
	switch w.theme {
	case settings.Mocha:
		return ebiten.ColorModeDark
	case settings.Latte:
		return ebiten.ColorModeLight
	default:
		return w.system
	}
}

// The default widths of the side panes, in the pixels of the design.
const (
	leftWidth  = 240
	rightWidth = 340
)

type window struct {
	guigui.DefaultWidget
	doc        document.Document
	loading    <-chan loaded       // Nil when no file is on its way.
	notice     notice              // The last message about the file. It has no title when there is none.
	refused    guigui.Widget       // The entry that refusal is about, or nil.
	refusal    string              // The text of the notice for it.
	message    string              // The last message of the status line.
	heard      uint64              // The value of Edits that message belongs to.
	recent     []recentFile        // The last one first.
	checked    <-chan []recentFile // Tells which recent files are missing.
	theme      settings.Theme      // The choice of the person.
	system     ebiten.ColorMode    // For settings.System.
	dark       <-chan bool         // Tells what the desktop prefers. Nil when nothing more comes.
	settings   string              // The path of the settings file.
	noSettings error               // Why there is no such path.

	actions    actions
	bar        menubar
	tools      toolbar
	leftTabs   paneTabs
	structure  structure
	gallery    galleryPane // In place of structure when inGallery is set.
	inGallery  bool
	canvas     canvas
	codes      codesView // In place of canvas when inCodes is set.
	inCodes    bool
	script     scriptView // In place of canvas when inScript is set.
	inScript   bool
	copiedStep bool // The last copy was an action, not a control.
	properties properties
	status     statusbar
	banner     banner // Shows notice.
	readOnly   banner // Stays while a read-only file is open.
	start      start  // In place of the panes while no file is open.
	problems   problems
	trial      trial         // The state of the preview.
	trail      trail         // In place of properties during the preview.
	listOpen   bool          // The person wants to see problems.
	listed     problemSource // What problems shows.
	menu       menu          // The models, the parts to add, or the commands for a line of the tree.
	question   question
	merge      merge
	link       link
	modal      modal // Shows question, merge or link.
	quit       bool

	left, right           int // The widths that the person wants, in the pixels of the design.
	leftOff, rightOff     bool
	leftSplit, rightSplit splitter
	areas                 areas // From the last Layout.

	back  guigui.Widget // The last stop with the focus. A menu and the question give it back.
	focus guigui.Widget // Gets the focus at the next tick, unless it is nil.
	away  bool          // The focus is in the canvas or the right pane.
	// The focus ring appears with the first Tab, so a person who uses the
	// pointer never sees it.
	ring bool
}

func (w *window) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteBool(w.ring)
	k.WriteUint64(w.doc.Revision)
	k.WriteBool(w.doc.Changed)
	k.WriteString(w.notice.title)
	k.WriteString(w.notice.text)
	k.WriteBool(w.listOpen)
	k.WriteBool(w.waits())
	for _, f := range w.recent {
		k.WriteString(f.Path)
		k.WriteBool(f.missing)
	}
	k.WriteString(w.message)
	k.WriteBool(w.away)
	k.WriteBool(w.unfinished()) // The Save tool comes before the entries.
	k.WriteBool(w.leftOff)
	k.WriteBool(w.inGallery)
	k.WriteBool(w.inCodes)
	k.WriteBool(w.inScript)
	k.WriteBool(w.rightOff)
	k.WriteBool(w.previews())
	k.WriteInt(w.left)
	k.WriteInt(w.right)
	k.WriteBool(ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)) // For divide.
}

func (w *window) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	if runtime.GOOS == "linux" {
		// Without a preferred mode, Guigui runs gsettings or xfconf-query.
		c.SetPreferredKeyBindingMode(guigui.KeyBindingModeControlDefault)
	}
	usePalette(c.ColorMode())
	c.SetButtonInputReceptive(w, true) // For the keys before anything has the focus.
	w.actions = actions{state: w.state, run: w.run}

	a.AddWidget(&w.bar)
	a.AddWidget(&w.tools)
	left, right := w.sides()
	if left {
		a.AddWidget(&w.leftTabs)
		a.AddWidget(w.leftPane())
	}
	switch {
	case w.doc.File().IsZero():
		a.AddWidget(&w.start)
	case w.inCodes:
		a.AddWidget(&w.codes)
	case w.inScript:
		a.AddWidget(&w.script)
	default:
		a.AddWidget(&w.canvas)
	}
	if right {
		a.AddWidget(w.rightPane())
	}
	w.buildMessages(a)
	a.AddWidget(&w.status)
	// The splitters come after the panes that they cover.
	if left {
		a.AddWidget(&w.leftSplit)
	}
	if right {
		a.AddWidget(&w.rightSplit)
	}
	a.AddWidget(&w.menu)

	w.doc.Settle = w.settle
	w.structure.doc, w.canvas.doc, w.properties.doc = &w.doc, &w.doc, &w.doc
	w.buildScript() // The status line shows the place of its caret.
	w.buildBars(c)
	w.buildSplitters(c)
	w.structure.tree.ring, w.structure.tree.idle = w.ring, w.away
	w.structure.tree.menu = func(at image.Point) {
		if w.previews() {
			return
		}
		w.back = &w.structure.tree // The commands are for the tree from now on.
		w.menu.show(w.actions.items(c, treeMenu), image.Rectangle{Min: at, Max: at})
	}
	w.structure.tree.accept = func() bool { return w.accept(w.commitFields()) }
	name := &w.structure.tree.name
	name.turn, name.input.command = w.turn, w.command
	w.buildCanvas(c)
	w.buildGallery(c)
	w.buildCodes(c)
	w.buildPreview()
	w.buildStart(c)
	form := &w.properties.form
	form.importImage, form.exportImage = w.importImage, w.exportImage
	form.turn, form.change, form.hide = w.turn, w.change, w.hide
	form.aim = func(at guigui.Widget) { w.focus = at }
	steps := &form.steps
	steps.settle, steps.aim = func() bool { return w.accept(w.commitFields()) }, form.aim
	steps.askLearn = w.askLearn
	steps.actions = actions{state: w.stepState, run: w.runStep}
	steps.offer = func(items []menuItem) {
		w.menu.back = &steps.add // It can have the focus for the first time.
		w.menu.show(items, form.bounds[&steps.add].Add(form.corner).Inset(ringRoom(c)))
	}
	form.offer = func(at *control, items []menuItem) {
		w.menu.back = at // As above.
		w.menu.showFiltered(items, form.bounds[at].Add(form.corner).Inset(ringRoom(c)))
	}
	form.command, w.structure.filter.command = w.command, w.command
	w.canvas.screen.ring, form.ring = w.ring, w.ring
	w.canvas.strip.actions, w.canvas.strip.ring = &w.actions, w.ring
	w.menu.back = w.back
	w.buildQuestion()
	w.buildMerge()
	w.buildLink()
	var dialog guigui.Widget = &w.question
	switch {
	case w.merge.waits():
		dialog = &w.merge
	case w.link.waits():
		dialog = &w.link
	}
	w.modal.set(dialog, w.waits())
	a.AddWidget(&w.modal) // Above all else.
	return nil
}

func (w *window) buildStart(c *guigui.Context) {
	v := &w.start
	v.create, v.example = w.askModel, w.openExample
	v.open = func() { w.run(c, cmdOpen) }
	v.recent, v.pick, v.forget, v.ring = w.recent, w.openPath, w.forget, w.ring
}

// leftPane returns what the left pane shows under its tabs.
func (w *window) leftPane() guigui.Widget {
	if w.inGallery {
		return &w.gallery
	}
	return &w.structure
}

// rightPane returns what the right pane shows.
func (w *window) rightPane() guigui.Widget {
	if w.previews() {
		return &w.trail
	}
	return &w.properties
}

// sides reports which side panes are in view. The start screen has none.
func (w *window) sides() (left, right bool) {
	open := !w.doc.File().IsZero()
	return open && !w.leftOff, open && !w.rightOff
}

func (w *window) buildBars(c *guigui.Context) {
	open := !w.doc.File().IsZero()
	w.bar.actions, w.bar.back, w.bar.recent = &w.actions, w.back, w.recentItems()
	w.bar.file, w.bar.state, w.bar.changed = "", "Saved", w.doc.Changed || open && w.unfinished()
	switch {
	case !open:
	case w.doc.ReadOnly() != "":
		w.bar.state = "Read-only"
	case w.bar.changed:
		w.bar.state = "Changed"
	case w.doc.Path == "":
		w.bar.state = "New"
	}

	w.tools.actions, w.tools.ring = &w.actions, w.ring
	w.leftTabs.actions, w.leftTabs.ring, w.leftTabs.chosen = &w.actions, w.ring, cmdStructurePane
	if w.inGallery {
		w.leftTabs.chosen = cmdGallery
	}
	w.tools.create = w.askModel
	w.tools.add = func(anchor image.Rectangle) { w.menu.show(w.actions.items(c, addMenu), anchor) }

	s := &w.status
	s.open, s.message = open, w.message
	if w.previews() && w.message == "" {
		s.message = "Preview: the file does not change"
	}
	if w.inScript && w.message == "" {
		s.message = "Prontosaurus does not run scripts"
	}
	s.list = func() { w.run(c, cmdProblems) }
	s.choose = nil
	if len(w.doc.Remotes()) > 1 && !w.state(c, cmdRemote).off {
		s.choose = func() { w.run(c, cmdRemote) }
	}
	s.problems, s.level = "No problems", 0
	s.name, s.selection, s.zoom, s.model = "", "", "", ""
	if !open {
		return
	}
	w.bar.file = w.doc.FileName()
	faults, warnings := w.doc.CountProblems()
	switch n := faults + warnings; {
	case n == 1:
		s.problems, s.level = "1 problem", 1
	case n > 1:
		s.problems, s.level = fmt.Sprintf("%d problems", n), 1
	}
	if faults > 0 {
		s.level = 2
	}
	if w.inScript {
		s.selection = w.script.caretText()
	} else if n := len(w.doc.SelectedControls()); n > 1 {
		s.selection = fmt.Sprintf("%d controls", n)
	} else if control := w.doc.Selected(); !control.IsZero() {
		at, size := w.doc.Bounds(control)
		s.selection = fmt.Sprintf("%d, %d · %d × %d", at.X, at.Y, size.X, size.Y)
		if name := strings.Join(strings.Fields(w.doc.Name(control)), " "); name != "" {
			s.name, s.selection = name, name+" · "+s.selection
		}
	} else if key, ok := w.doc.Key(); ok {
		s.selection = strings.Join(strings.Fields(key.Text()+" of "+w.doc.Name(w.doc.Device)), " ")
	}
	s.model = w.doc.RemoteText()
	if w.showsCanvas() {
		s.zoom = zoomText(w.canvas.screen.zoom)
	}
}

func (w *window) buildSplitters(c *guigui.Context) {
	u := bw.UnitSize(c)
	w.leftSplit.move = func(x int) {
		want := max(180, min((x+lineWidth(c)-w.areas.body.Min.X)*27/u, 400))
		got, _ := w.widths(c, want, w.right)
		w.left = got * 27 / u
	}
	w.rightSplit.move = func(x int) {
		want := max(280, min((w.areas.body.Max.X-x)*27/u, 480))
		_, got := w.widths(c, w.left, want)
		w.right = got * 27 / u
	}
	w.leftSplit.reset = func() { w.left = leftWidth }
	w.rightSplit.reset = func() { w.right = rightWidth }
}

// widths returns the widths of the side panes in device pixels.
func (w *window) widths(c *guigui.Context, left, right int) (l, r int) {
	u := bw.UnitSize(c)
	showLeft, showRight := w.sides()
	if !showLeft {
		left = 0
	}
	if !showRight {
		right = 0
	}
	return paneWidths(c, w.areas.body.Dx(), left*u/27, right*u/27)
}

// askModel shows the models that a new file can be for.
func (w *window) askModel(anchor image.Rectangle) {
	items, last := []menuItem{{text: "Choose the model of your remote", heading: true}}, ""
	for i, name := range document.Models() {
		family, screen := document.ModelFacts(i)
		if family != last {
			items, last = append(items, menuItem{text: family, heading: true, rule: true}), family
		}
		items = append(items, menuItem{text: name, keys: screen, act: func() { w.newFile(i) }})
	}
	w.menu.show(items, anchor)
}

// askRemote shows the models that the open file can be for.
func (w *window) askRemote(anchor image.Rectangle) {
	remotes := w.doc.Remotes()
	items := []menuItem{{text: w.doc.RemoteFacts(), heading: true}}
	for _, m := range remotes {
		items = append(items, menuItem{
			text: m.Name + " · " + m.Limit, checked: len(remotes) == 1 || m.Name == w.doc.Remote(),
			act: func() {
				w.message = ""
				w.doc.SetRemote(m.Name)
				w.remember()
			},
		})
	}
	w.menu.show(items, anchor)
}

// panes returns the stops of the left pane, the canvas, the right pane and the
// list of problems. The start screen is in the place of the canvas.
func (w *window) panes() [4][]guigui.Widget {
	var panes [4][]guigui.Widget
	if w.doc.File().IsZero() {
		panes[1] = w.start.stops()
		return panes
	}
	if !w.leftOff {
		panes[0] = append(w.leftTabs.stops(), w.structure.stops()...)
		if w.inGallery {
			panes[0] = append(w.leftTabs.stops(), w.gallery.stops()...)
		}
	}
	switch {
	case w.inCodes:
		panes[1] = w.codes.stops()
	case w.inScript:
		panes[1] = w.script.stops()
	case w.showsCanvas():
		panes[1] = append(w.canvas.strip.stops(), &w.canvas.screen)
	}
	if !w.rightOff {
		panes[2] = w.properties.form.stops
		if w.previews() {
			panes[2] = w.trail.stops()
		}
	}
	if w.showsProblems() {
		panes[3] = w.problems.stops()
	}
	return panes
}

// stops returns the widgets in the order that Tab visits them.
func (w *window) stops() []guigui.Widget {
	panes, stops := w.panes(), w.tools.stops()
	for _, v := range w.banners() {
		stops = append(stops, v.stops()...)
	}
	return slices.Concat(stops, panes[0], panes[1], panes[2], panes[3])
}

// fields returns the entries in view for what is in the document.
func (w *window) fields() []*field {
	if w.doc.File().IsZero() { // The form keeps the entries of the closed file.
		return nil
	}
	var fields []*field
	if !w.rightOff && !w.previews() {
		fields = append(fields, w.properties.form.fields...)
	}
	if w.inScript {
		fields = append(fields, &w.script.text)
	}
	if !w.leftOff && !w.inGallery && w.structure.tree.renames {
		fields = append(fields, &w.structure.tree.name)
	}
	return fields
}

// unfinished reports whether an entry has text that is not in the document.
func (w *window) unfinished() bool {
	return slices.ContainsFunc(w.fields(), func(f *field) bool { return !f.stale && f.input.Value() != f.value })
}

// commitEntries puts an unfinished entry in the document. When one is not
// valid, it returns the first widget to correct and what to do there.
func (w *window) commitEntries() (guigui.Widget, string) {
	if at, problem := w.commitFields(); at != nil {
		return at, problem
	}
	return w.unfinishedStep()
}

// unfinishedStep returns the widget where an action waits for a target, or nil.
func (w *window) unfinishedStep() (guigui.Widget, string) {
	steps := &w.properties.form.steps
	if w.doc.File().IsZero() || w.rightOff || w.previews() || steps.doc == nil { // Nil before the first build.
		return nil, ""
	}
	at, missing := steps.unfinished()
	return at, missing + " to finish the action, or press Esc to drop this change."
}

// commitFields is commitEntries without the choices for an action.
func (w *window) commitFields() (guigui.Widget, string) {
	for _, f := range w.fields() {
		if !f.stale { // The next build replaces its text.
			f.input.CommitWithCurrentInputValue()
		}
	}
	return w.wrongField()
}

// wrongField returns the first entry whose last commit failed, or nil.
func (w *window) wrongField() (guigui.Widget, string) {
	for _, f := range w.fields() {
		if f.failure != "" {
			return &f.input, fmt.Sprintf("Correct the entry “%s” first. %s", f.name, f.failure)
		}
	}
	return nil, ""
}

// turn undoes the last edit, or does it again.
func (w *window) turn(again bool) {
	if !w.settle() {
		return
	}
	act, can := w.doc.Undo, w.doc.CanUndo()
	if again {
		act, can = w.doc.Redo, w.doc.CanRedo()
	}
	if !can {
		return
	}
	w.edit(act)
}

// edit runs what can change the selection and the lines of the tree.
func (w *window) edit(act func()) {
	w.canvas.screen.press = press{} // A drag must not repeat the move.
	w.message = ""
	act()
	w.properties.form.steps.at = stepPosition{} // Load the draft again.
	w.structure.tree.reveal()
}

// settle puts the entries in the document. When one is not valid, it shows why,
// moves the focus there and returns false.
func (w *window) settle() bool { return w.accept(w.commitEntries()) }

func (w *window) accept(at guigui.Widget, problem string) bool {
	if at != nil {
		w.refuse(at, "An entry is not finished.", problem)
	}
	return at == nil
}

// refuse shows a message about an entry until that entry is good.
func (w *window) refuse(at guigui.Widget, title, text string) {
	w.notice = notice{level: 2, title: title, text: text}
	w.refused, w.refusal, w.focus = at, text, at
}

// refusalOf returns why an entry is still not good, or an empty string. After
// Esc, it can be another reason than before.
func (w *window) refusalOf(at guigui.Widget) string {
	if wrong, problem := w.wrongField(); wrong == at {
		return problem
	}
	if step, problem := w.unfinishedStep(); step == at {
		return problem
	}
	return ""
}

// change runs an edit of the structure and shows its result. The edit can select
// another part, and a wrong entry would then go away.
func (w *window) change(act func() error) {
	if w.settle() {
		w.alter(act)
	}
}

func (w *window) alter(act func() error) {
	w.edit(func() {
		w.notice = notice{}
		if err := act(); err != nil {
			w.notice = failure("make", "this change", document.Explain(err, false))
		}
	})
}

// remove deletes the selection. It asks first when an action needs it.
func (w *window) remove() {
	if !w.settle() {
		return
	}
	if len(w.doc.Roots()) > 0 {
		w.removeControls(w.doc.DeleteControls)
		return
	}
	part := w.doc.Part()
	act := func() {
		w.alter(func() error { return w.doc.DeletePart(part) })
		w.focus = &w.structure.tree // The control for this can go away.
	}
	uses := w.doc.Uses(part)
	if len(uses) == 0 {
		act()
		return
	}
	kind := strings.ToLower(w.doc.Subject().Place) // Such as "macro group".
	if !part.Panel.IsZero() {
		kind = w.doc.Traits().PanelWord
	}
	w.question.askRemove(1, kind, w.doc.Name(part.Record()), uses, act)
}

func (w *window) HandleButtonInput(c *guigui.Context, _ *guigui.WidgetBounds) guigui.HandleInputResult {
	pressed, shift := inpututil.IsKeyJustPressed, ebiten.IsKeyPressed(ebiten.KeyShift)
	mac := c.KeyBindingMode() == guigui.KeyBindingModeCommand
	switch {
	case pressed(ebiten.KeyTab):
		w.step(c, [][]guigui.Widget{w.stops()}, shift)
	case pressed(ebiten.KeyF6):
		panes := w.panes()
		if !w.doc.File().IsZero() {
			slices.Reverse(panes[1]) // Go to the remote, the script or the codes, not to the tools above them.
		}
		if n := len(w.leftTabs.stops()); len(panes[0]) > 0 { // The same for the tabs of the left pane.
			panes[0] = slices.Concat(panes[0][n:], panes[0][:n])
		}
		w.step(c, panes[:], shift)
	case pressed(ebiten.KeyF10) && shift:
		if tree := &w.structure.tree; c.IsFocusedOrHasFocusedDescendant(tree) && w.doc.Part() != (document.Part{}) {
			w.ring = true
			if at := tree.at(); len(tree.nodes) > 0 && w.doc.List == 0 && len(w.doc.Roots()) == 0 && tree.isSelected(tree.nodes[at]) {
				tree.choose(at) // As a press of the right button does.
			}
			tree.menu(tree.menuPoint())
		}
	case pressed(ebiten.KeyF10) && !mac, pressed(ebiten.KeyF2) && mac && ebiten.IsKeyPressed(ebiten.KeyControl):
		w.ring = true
		w.bar.open(0)
	default:
		if !w.command(c) {
			return guigui.HandleInputResult{}
		}
	}
	return guigui.HandleInputByWidget(w)
}

// command runs the command whose key went down in this tick, and reports
// whether there is one.
func (w *window) command(c *guigui.Context) bool {
	id, ok := pressedCommand(c)
	if !ok {
		return false
	}
	if id == cmdDeselect && w.previews() {
		id = cmdPreview // Esc stops it.
	}
	if w.typing(c) {
		if !commands[id].chords(c)[0].primary || isTextKey(id) {
			return false // These keys are for the text.
		}
		w.commitEntries() // As when a menu takes the focus.
	}
	typing := w.typing(c)
	switch s := w.state(c, id); {
	case !s.off:
		w.run(c, id)
		w.ring = w.ring || w.focus != nil
	case s.why != "" && !typing && !w.doc.File().IsZero(): // Without a file, the status line already says so.
		w.message = s.why
	}
	return true
}

// typing reports whether an entry has the focus.
func (w *window) typing(c *guigui.Context) bool {
	return slices.ContainsFunc(append(w.properties.form.entries(), &w.structure.filter, &w.structure.tree.name.input, &w.gallery.search, &w.codes.search, &w.script.text.input, &w.script.reader), func(v *entry) bool {
		return c.IsFocusedOrHasFocusedDescendant(v)
	})
}

// step moves the focus. In one group, it goes to the next stop. With more
// groups, it goes to the first stop of the next group that has one.
func (w *window) step(c *guigui.Context, groups [][]guigui.Widget, back bool) {
	if len(groups) == 1 {
		stops := groups[0]
		groups = nil
		for _, v := range stops {
			groups = append(groups, []guigui.Widget{v})
		}
	}
	groups = slices.DeleteFunc(groups, func(stops []guigui.Widget) bool { return len(stops) == 0 })
	if len(groups) == 0 {
		return
	}
	next, step := 0, 1
	if back {
		next, step = len(groups)-1, -1
	}
	if at := slices.IndexFunc(groups, func(stops []guigui.Widget) bool {
		return slices.ContainsFunc(stops, c.IsFocusedOrHasFocusedDescendant)
	}); at >= 0 {
		next = (at + step + len(groups)) % len(groups)
	}
	w.ring = true
	focusOn(c, groups[next][0])
}

func focusOn(c *guigui.Context, v guigui.Widget) {
	c.SetFocused(v, true)
	switch v := v.(type) {
	case *entry:
		if !v.plain {
			v.SelectAll()
		}
	case *tree:
		if len(v.nodes) > 0 {
			v.bringIntoView(v.at()) // The ring is there.
		}
	case *tiles:
		if len(v.shown) > 0 {
			v.choose(max(v.at(), 0))
		}
	}
}

func (w *window) Tick(c *guigui.Context, _ *guigui.WidgetBounds) error {
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		w.ring = false
	}
	if w.waits() {
		w.menu.hide()
		w.bar.menu.hide()
	} else if stops := w.stops(); slices.ContainsFunc(stops, c.IsFocusedOrHasFocusedDescendant) {
		stop := stops[slices.IndexFunc(stops, c.IsFocusedOrHasFocusedDescendant)]
		if stop != w.back {
			w.doc.EndDrag() // A series of Up and Down in one entry is one step of the history.
		}
		w.back = stop
		panes := w.panes()
		w.away = slices.Contains(panes[1], w.back) || slices.Contains(panes[2], w.back) || slices.Contains(panes[3], w.back)
	} else if w.focus == nil && w.back != nil && !slices.Contains(stops, w.back) && !w.menu.shown() && !w.bar.menu.shown() {
		w.focus = &w.structure.tree // An edit or another file took the widget away.
		if steps := &w.properties.form.steps; steps.edits(w.back) && slices.Contains(stops, guigui.Widget(&steps.list)) {
			w.focus = &steps.list
		}
		if w.doc.File().IsZero() {
			w.focus = w.start.stops()[0]
		}
	}
	form, tree := &w.properties.form, &w.structure.tree
	if tree.renames && w.focus == nil && !c.IsFocusedOrHasFocusedDescendant(&tree.name.input) && tree.accept() {
		tree.renames = false
	}
	if w.refused != nil {
		if now := w.refusalOf(w.refused); now != w.refusal {
			if w.notice.text == w.refusal { // Another message stays.
				w.notice.text = now
				if now == "" {
					w.notice = notice{}
				}
			}
			w.refusal = now
		}
		if w.refusal == "" {
			w.refused = nil
		}
	}
	for _, p := range append(form.pickers(), &w.gallery.from) {
		if p.shown() && !slices.Contains(w.stops(), guigui.Widget(p)) {
			p.hide() // It would open again with the picker.
		}
	}
	select {
	case o := <-w.loading:
		w.finish(o)
	default:
	}
	select {
	case w.recent = <-w.checked:
	default:
	}
	select {
	case dark, open := <-w.dark:
		w.hearSystem(dark, open)
		c.SetPreferredColorMode(w.colorMode())
	default:
	}
	if files := ebiten.DroppedFiles(); files != nil {
		w.openFile(func() (string, error) { return dropped(files) })
	}
	w.hear()
	w.showCode(c)
	w.tickLink()
	if ebiten.IsWindowBeingClosed() && !w.busy() {
		w.close()
	}
	if w.quit {
		return ebiten.Termination
	}
	if w.focus != nil {
		if w.inGallery && w.focus == guigui.Widget(&w.structure.tree) {
			w.focus = &w.gallery.list
		}
		if stops := w.stops(); !slices.Contains(stops, w.focus) {
			w.focus = stops[0] // Its pane or its item went away.
		}
		focusOn(c, w.focus)
		w.focus = nil
	}
	return nil
}

// inActions reports whether the action list or one of its controls has the
// focus. A menu that is open does not change this, but the list can be gone.
func (w *window) inActions() bool {
	steps := &w.properties.form.steps
	in := w.back == &w.codes.rows || w.back == &steps.list || w.back == &steps.add || w.back == &steps.addCode || steps.edits(w.back)
	for i := range steps.tools {
		in = in || w.back == &steps.tools[i]
	}
	return in && slices.Contains(w.stops(), w.back)
}

// forStep reports whether a command acts on an action. With the codes in view,
// Paste puts a copied action in the button that the person chose in the tree.
func (w *window) forStep(id commandID) bool {
	return isStepCommand(id) && w.inActions() || id == cmdPaste && w.inCodes && w.copiedStep
}

// state returns what a command is now, with its words for the open file.
func (w *window) state(c *guigui.Context, id commandID) commandState {
	s := w.stateOf(c, id)
	switch {
	case !s.off || w.previews(): // The preview has its own reason.
	case w.doc.File().IsZero() && id != cmdExportGallery && id != cmdSaveLog:
		s.why = w.whyNot("")
	case id >= cmdZoomIn && id <= cmdGridSize && (w.inCodes || w.inScript):
		s.why = "Show the Layout view first."
	case id >= cmdZoomIn && id <= cmdGridSize && !w.showsCanvas():
		s.why = "Show a " + w.doc.Traits().PanelWord + " first."
	}
	if id.textFor(w.doc.Traits()) != commands[id].text {
		s.text = id.textFor(w.doc.Traits())
	}
	return s
}

func (w *window) stateOf(c *guigui.Context, id commandID) commandState {
	if w.previews() && !staysOn(id) {
		return commandState{off: true, why: "Stop the preview first."}
	}
	if w.forStep(id) {
		return w.stepState(c, id)
	}
	d := &w.doc
	if id == cmdDelete && w.inLibraries() { // The key must not delete the selection.
		remove := &w.properties.form.libraries.remove
		return commandState{off: remove.off, why: remove.hint}
	}
	file, shown := !d.File().IsZero(), w.showsCanvas()
	add := func(kind document.PartKind) commandState {
		kinds, _ := d.Adds()
		return commandState{off: !slices.Contains(kinds, kind), why: w.whyNot(d.CannotAdd(kind))}
	}
	theme := func(t settings.Theme) commandState {
		return commandState{checked: w.theme == t}
	}
	move := func(down bool, why string) commandState {
		_, ok := d.Neighbour(down)
		return commandState{off: !ok, why: w.whyNot(why)}
	}
	forPart := func(may bool) commandState {
		why := "The selected item does not allow this."
		if !w.forPart() {
			why = "Select an item first."
		} else if len(d.Others) > 0 {
			why = "A selected control does not allow this."
		}
		return commandState{off: !may || !w.forPart(), why: w.whyNot(why)}
	}
	switch id {
	case cmdNew, cmdOpen, cmdQuit, cmdIdentify, cmdBackUp, cmdShortcuts, cmdOpenExample, cmdAbout:
		return commandState{}
	case cmdWrite:
		return w.writeState()
	case cmdRestore:
		return commandState{off: !usbHere, why: "Restore sends a backup to a Pronto NG over USB, and works only on Linux."}
	case cmdSaveLog:
		return commandState{off: w.link.log == nil, why: "There is no log yet. Identify or back up a remote first."}
	case cmdSave: // A new file is not on the disk yet.
		return commandState{off: !file || !d.Changed && d.Path != "" && !w.unfinished(), why: w.whyNot("There are no changes to save.")}
	case cmdSaveAs, cmdFind, cmdConfig, cmdClose:
		return commandState{off: !file}
	case cmdRemote:
		return commandState{off: len(d.Remotes()) == 0, why: "Prontosaurus cannot change the model of this file."}
	case cmdImportCodes, cmdExportCodes:
		return w.codeListState(id == cmdImportCodes)
	case cmdMerge:
		return commandState{off: !file || d.ReadOnly() != "", why: w.whyNot("")}
	case cmdImportGallery, cmdGalleryFolder:
		return commandState{off: !file, why: w.whyNot("")}
	case cmdExportGallery:
		return commandState{off: len(w.gallery.list.own) == 0, why: "You have no items of your own."}
	case cmdAddToGallery:
		return w.addToGalleryState()

	case cmdUndo:
		return commandState{off: !d.CanUndo(), why: "Nothing to undo."}
	case cmdRedo:
		return commandState{off: !d.CanRedo(), why: "Nothing to redo."}
	case cmdDuplicate:
		return forPart(d.Rights().Copy)
	case cmdDelete:
		return forPart(d.Rights().Delete)
	case cmdDeselect:
		step, _ := w.unfinishedStep()
		_, key := d.Key()
		return commandState{off: len(d.Roots()) == 0 && !key && step == nil, why: "Nothing is selected."}
	case cmdRename:
		return commandState{off: !d.CanRename(), why: w.whyNot("The selected item has no name that can change.")}
	case cmdHide:
		return commandState{off: !d.Rights().Hide, checked: d.Hidden(), why: w.whyNot("You cannot hide the selected item.")}
	case cmdMoveUp:
		return move(false, "The selected item cannot move up from here.")
	case cmdMoveDown:
		return move(true, "The selected item cannot move down from here.")

	case cmdLayout:
		return commandState{off: !file, checked: file && !w.inScript && !w.inCodes}
	case cmdScript:
		return commandState{off: !d.Traits().Scripts, checked: w.inScript, why: "This kind of file has no scripts."}
	case cmdCodes:
		return commandState{off: !file, checked: w.inCodes}
	case cmdPreview:
		return commandState{off: !file, checked: w.previews(), why: w.whyNot("")}
	case cmdPreviewAgain:
		return commandState{off: !w.previews(), why: "Start the preview first."}
	case cmdStructurePane:
		return commandState{off: !file, checked: !w.leftOff && !w.inGallery}
	case cmdGallery:
		return commandState{off: !file, checked: !w.leftOff && w.inGallery}
	case cmdPropertiesPane:
		return commandState{off: !file, checked: !w.rightOff}
	case cmdProblems:
		return commandState{off: !file, checked: w.showsProblems()}
	case cmdZoomIn:
		return commandState{off: !shown || w.canvas.screen.zoom >= maxZoom, why: "This is the largest size."}
	case cmdZoomOut, cmdActualSize:
		return commandState{off: !shown || w.canvas.screen.zoom <= 1, why: "This is the smallest size."}
	case cmdZoomFit:
		return commandState{off: !shown}
	case cmdRemoteOutline:
		return commandState{off: !shown, checked: !w.canvas.screen.plain}
	case cmdPressedImages:
		return commandState{off: !shown, checked: d.Pressed}
	case cmdThemeSystem:
		return theme(settings.System)
	case cmdThemeMocha:
		return theme(settings.Mocha)
	case cmdThemeLatte:
		return theme(settings.Latte)

	case cmdAddDevice:
		s := add(document.PartDevice)
		if why := d.CannotAddDevice(); why != "" {
			s.why = w.whyNot(why)
		}
		return s
	case cmdAddMacroGroup:
		return add(document.PartMacroGroup)
	case cmdAddPanel:
		return add(document.PartPanel)
	case cmdAddFrame:
		return add(document.PartFrame)
	case cmdAddButton:
		return add(document.PartButton)
	case cmdAddTimer:
		why := d.CannotAddTimer()
		return commandState{off: why != "", why: why}
	case cmdAddAction:
		s := commandState{off: !file || w.properties.form.doc == nil || !w.properties.form.steps.canInsert(), why: w.whyNot("The selected item cannot have actions.")}
		if list := d.Actions(); s.off && !list.IsZero() && d.StepNote(list) != "" {
			s.why = w.whyNot(d.StepNote(list))
		}
		return s
	}
	return w.arrangeState(id)
}

// whyNot returns why a tool is off. The reason is for a file that can change.
func (w *window) whyNot(reason string) string {
	switch {
	case w.doc.File().IsZero():
		return "No file is open."
	case w.doc.ReadOnly() != "":
		return "This file is read-only."
	}
	return reason
}

// run runs a command that is not off.
func (w *window) run(c *guigui.Context, id commandID) {
	if w.forStep(id) {
		w.runStep(c, id)
		return
	}
	part, form := w.doc.Part(), &w.properties.form
	add := func(kind document.PartKind) { w.change(func() error { return w.doc.AddPart(kind) }) }
	move := func(down bool) {
		if slot, ok := w.doc.Neighbour(down); ok {
			w.change(func() error { return w.doc.MovePart(part, slot) })
		}
	}
	screen := &w.canvas.screen
	switch id {
	case cmdNew:
		w.askModel(w.tools.boxes[toolNew])
	case cmdOpen:
		w.openFile(choose(configurations("Open a configuration", "bin").Load))
	case cmdSave:
		w.saveFile(false, func() {})
	case cmdSaveAs:
		w.saveFile(true, func() {})
	case cmdRemote:
		w.askRemote(w.status.remote)
	case cmdMerge:
		w.mergeFile()
	case cmdImportCodes:
		w.importCodes()
	case cmdExportCodes:
		w.exportCodes()
	case cmdImportGallery:
		w.importGallery()
	case cmdGalleryFolder:
		w.importGalleryFolder()
	case cmdExportGallery:
		w.exportGallery()
	case cmdAddToGallery:
		w.addToGallery()
	case cmdConfig:
		if w.doc.SelectFile() {
			w.rightOff = false
			w.structure.tree.reveal()
		}
	case cmdClose:
		if !w.busy() {
			w.closeFile()
		}
	case cmdQuit:
		if !w.busy() {
			w.close()
		}

	case cmdUndo:
		w.turn(false)
	case cmdRedo:
		w.turn(true)
	case cmdDuplicate:
		w.duplicate()
	case cmdDelete:
		if w.inLibraries() {
			form.libraries.remove.act()
			return
		}
		w.remove()
	case cmdDeselect:
		if step, _ := w.unfinishedStep(); step != nil {
			form.steps.drop()
		} else {
			w.doc.SelectControl(-1)
			w.structure.tree.reveal() // After a hard key, the panel can be in a closed branch.
		}
	case cmdRename:
		w.rename()
	case cmdHide:
		w.hide()
	case cmdMoveUp:
		move(false)
	case cmdMoveDown:
		move(true)
	case cmdFind:
		w.leftOff, w.inGallery, w.focus = false, false, &w.structure.filter

	case cmdLayout, cmdScript, cmdCodes:
		w.turnView(id)
	case cmdPreview:
		if w.previews() {
			w.stopPreview()
		} else {
			w.startPreview()
		}
	case cmdPreviewAgain:
		w.previewAgain()
	case cmdStructurePane, cmdGallery:
		if on := w.state(c, id).checked; !on {
			w.showLeft(id == cmdGallery)
		} else if w.settle() { // As for the other pane, because of a rename.
			w.leftOff = true
			w.focus = w.back // It can be in the pane.
		}
	case cmdPropertiesPane:
		// A pane that is not in view must not hold a wrong entry.
		if !w.settle() {
			return
		}
		w.rightOff = !w.rightOff
		w.focus = w.back
	case cmdProblems:
		w.listOpen = !w.listOpen
	case cmdZoomIn:
		screen.setZoom(screen.zoom + 1)
	case cmdZoomOut:
		screen.setZoom(screen.zoom - 1)
	case cmdZoomFit:
		screen.fit, screen.centre = true, true
	case cmdActualSize:
		screen.setZoom(1)
	case cmdRemoteOutline:
		screen.plain = !screen.plain
	case cmdPressedImages:
		w.doc.SetPressed(!w.doc.Pressed)
	case cmdThemeSystem:
		w.useTheme(c, settings.System)
	case cmdThemeMocha:
		w.useTheme(c, settings.Mocha)
	case cmdThemeLatte:
		w.useTheme(c, settings.Latte)

	case cmdAddDevice:
		add(document.PartDevice)
	case cmdAddMacroGroup:
		add(document.PartMacroGroup)
	case cmdAddPanel:
		add(document.PartPanel)
	case cmdAddFrame:
		add(document.PartFrame)
	case cmdAddButton:
		add(document.PartButton)
	case cmdAddTimer:
		w.change(func() error { return w.doc.AddTimer(time.Now()) })
	case cmdAddAction:
		if w.settle() {
			_, actions := form.titles()
			form.unfold(actions)
			w.inScript = false // Its right pane has no actions.
			w.rightOff, w.focus, form.steps.asks = false, &form.steps.add, true
		}

	case cmdIdentify:
		w.askLink(false)
	case cmdBackUp:
		w.askLink(true)
	case cmdWrite:
		w.askWrite()
	case cmdRestore:
		w.askRestore()
	case cmdSaveLog:
		w.saveLog()

	case cmdShortcuts:
		w.question.tell(tellsKeys)
	case cmdOpenExample:
		w.openExample()
	case cmdAbout:
		w.question.tell(tellsAbout)

	default:
		w.arrange(id)
	}
}

// rename opens an entry over the selected line of the tree.
func (w *window) rename() {
	if !w.settle() {
		return
	}
	left := &w.structure
	left.tree.reveal()
	if w.leftOff, w.inGallery = false, false; !left.tree.startRename() {
		left.tree.clear()             // The filter hides the line.
		if !left.tree.startRename() { // The list is too long for the line.
			form := &w.properties.form
			first, _ := form.titles()
			form.unfold(first)
			w.inScript = false // Its right pane has no name.
			w.rightOff, w.focus = false, &form.name.input
			return
		}
	}
	w.focus = &left.tree.name.input
}

// hide hides the selection on the remote, or shows it again.
func (w *window) hide() {
	part, hidden := w.doc.Part(), w.doc.Hidden()
	w.change(func() error {
		w.doc.SetHidden(part, !hidden)
		return nil
	})
}

// useTheme changes the colours, and keeps the choice for the next session.
func (w *window) useTheme(c *guigui.Context, t settings.Theme) {
	w.theme = t
	c.SetPreferredColorMode(w.colorMode())
	w.message = ""
	w.keep(func(s *settings.Settings) { s.Theme = t })
}

// areas are the parts of the window from the top. The messages and the list of
// problems take their room from the panes.
type areas struct {
	bar, tools, messages, body, problems, status image.Rectangle
	left, middle, right                          image.Rectangle // The parts of body.
}

func lineWidth(c *guigui.Context) int { return max(1, int(c.Scale())) }

func (w *window) divide(c *guigui.Context, r image.Rectangle) {
	u := bw.UnitSize(c)
	a := &w.areas
	messages, problems := a.messages.Dy(), a.problems.Dy()
	// A press can close a message or change the problems, and the panes must not
	// move under the pointer while it is down.
	if !ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
		messages, problems = 0, 0
		for _, v := range w.banners() {
			_, height := v.place(c, r.Dx(), func(guigui.Widget, image.Rectangle) {})
			messages += height
		}
		if w.showsProblems() {
			// The messages can leave little room, and the panes need some of it.
			most := min(240*u/27, r.Dy()/2, r.Dy()-7*u/2-messages-200*u/27)
			problems = max(120*u/27, min(w.problems.height(c, r.Dx()), most))
		}
	}
	*a = areas{r, r, r, r, r, r, r, r, r}
	a.bar.Max.Y = r.Min.Y + u
	a.tools.Min.Y = a.bar.Max.Y
	a.tools.Max.Y = a.tools.Min.Y + 3*u/2
	a.messages.Min.Y, a.messages.Max.Y = a.tools.Max.Y, a.tools.Max.Y+messages
	a.status.Min.Y = r.Max.Y - u
	a.problems.Min.Y, a.problems.Max.Y = a.status.Min.Y-problems, a.status.Min.Y
	a.body.Min.Y, a.body.Max.Y = a.messages.Max.Y, a.problems.Min.Y
	left, right := w.widths(c, w.left, w.right)
	a.left, a.middle, a.right = a.body, a.body, a.body
	a.left.Max.X = a.body.Min.X + left
	a.right.Min.X = a.body.Max.X - right
	a.middle.Min.X, a.middle.Max.X = a.left.Max.X, a.right.Min.X
}

func (w *window) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	w.divide(c, b.Bounds())
	a, line := &w.areas, lineWidth(c)
	l.LayoutWidget(&w.bar, a.bar)
	tools := a.tools
	tools.Max.Y -= line
	l.LayoutWidget(&w.tools, tools)
	message := a.messages
	for _, v := range w.banners() {
		_, height := v.place(c, message.Dx(), func(guigui.Widget, image.Rectangle) {})
		message.Max.Y = message.Min.Y + height
		l.LayoutWidget(v, message)
		message.Min.Y = message.Max.Y
	}
	l.LayoutWidget(&w.start, a.body)
	l.LayoutWidget(&w.canvas, a.middle)
	l.LayoutWidget(&w.codes, a.middle)
	l.LayoutWidget(&w.script, a.middle)
	l.LayoutWidget(&w.problems, a.problems)
	l.LayoutWidget(&w.status, a.status)
	l.LayoutWidget(&w.menu, image.Rectangle{Min: a.bar.Min, Max: a.bar.Min})
	split := func(v *splitter, x int) { // The x of its line.
		width := v.Measure(c, guigui.Constraints{}).X
		x -= width / 2
		l.LayoutWidget(v, image.Rect(x, a.body.Min.Y, x+width, a.body.Max.Y))
	}
	showLeft, showRight := w.sides()
	if showLeft {
		left := a.left
		left.Max.X -= line
		tabs := left
		tabs.Max.Y = tabs.Min.Y + 11*bw.UnitSize(c)/9
		l.LayoutWidget(&w.leftTabs, tabs)
		left.Min.Y = tabs.Max.Y
		l.LayoutWidget(w.leftPane(), left)
		split(&w.leftSplit, left.Max.X)
	}
	if showRight {
		right := a.right
		right.Min.X += line
		l.LayoutWidget(w.rightPane(), right)
		split(&w.rightSplit, a.right.Min.X)
	}
	l.LayoutWidget(&w.modal, image.Rectangle{Min: a.bar.Min, Max: a.bar.Min})
}

func (w *window) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	fill := func(r image.Rectangle, clr color.Color) {
		vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy()), clr, false)
	}
	a, line := &w.areas, lineWidth(c)
	fill(b.Bounds(), theme.chrome)
	fill(a.middle, theme.paper)
	fill(image.Rect(a.tools.Min.X, a.tools.Max.Y-line, a.tools.Max.X, a.tools.Max.Y), theme.line)
	showLeft, showRight := w.sides()
	if showLeft {
		fill(image.Rect(a.left.Max.X-line, a.body.Min.Y, a.left.Max.X, a.body.Max.Y), theme.line)
	}
	if showRight {
		fill(image.Rect(a.right.Min.X, a.body.Min.Y, a.right.Min.X+line, a.body.Max.Y), theme.line)
	}
}
