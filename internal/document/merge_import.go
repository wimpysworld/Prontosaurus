package document

import (
	"errors"
	"fmt"
	"image/color"
	"math"
	"slices"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/panel"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
	"github.com/wimpysworld/Prontosaurus/internal/sif"
)

// maxImport is more controls than the text of a Pronto NG file can hold. In a
// hostile Classic file, many panels can share one frame.
const maxImport = 40000

// The limits of a delay in a Pronto NG file, in milliseconds.
const minPageDelay, maxPageDelay = 100, 32000

// pageKeys holds the KeyID for each hard key of a Classic remote. The keys under
// the screen become the firm keys, because both have labels.
var pageKeys = [...]int{
	ccf.KeyFarLeft: 4, ccf.KeyLeft: 5, ccf.KeyRight: 6, ccf.KeyFarRight: 7,
	ccf.KeyVolumeUp: 8, ccf.KeyVolumeDown: 9, ccf.KeyChannelUp: 10, ccf.KeyChannelDown: 11, ccf.KeyMute: 17,
}

// importer makes the records of a Pronto NG file from those of a Classic file.
type importer struct {
	to   *ng
	from *classic

	// The first new record of each Classic one, and the Classic device of each.
	devices map[*ccf.Device]*pcf.Device
	pages   map[*ccf.Panel]*pcf.Page
	items   map[any]*pcf.Item
	home    map[any]*ccf.Device

	images  map[iconUse]*pcf.Bitmap // Nil for an image that Prontosaurus cannot read.
	lists   []importedList
	summary MergeSummary
	// Controls with a font of 18 points, and controls that a frame or the edge of
	// the screen cuts off.
	large, cut int
	// Codes that lose the pause after their last pulse.
	pauses int
}

type iconUse struct {
	icon *ccf.Icon
	use  string
}

// importedList is an action list and the place for its actions.
type importedList struct {
	from  *ccf.ActionList
	to    *pageList
	place string
}

// importClassic does what merge does, for a Classic file.
func (f *ng) importClassic(from *classic, chosen []*ccf.Device) (first Part, summary MergeSummary, undo changes, err error) {
	// Only these change in the open file. The functions of the operations below
	// would keep a table for each new control.
	undo = changes{
		keep(&f.file.Settings), keep(&f.file.Bitmaps), keep(&f.file.Items), keep(&f.file.Keys),
		keep(&f.file.Pages), keep(&f.file.Devices), keep(&f.file.FirstDevice),
	}
	if all := f.file.DeviceChain(f.file.FirstDevice.Target); len(all) > 0 {
		undo = append(undo, keep(&all[len(all)-1].Next))
	}
	items := len(f.file.Items)
	m := &importer{
		to: f, from: from,
		devices: map[*ccf.Device]*pcf.Device{}, pages: map[*ccf.Panel]*pcf.Page{}, items: map[any]*pcf.Item{},
		home: map[any]*ccf.Device{}, images: map[iconUse]*pcf.Bitmap{},
	}
	for _, d := range chosen {
		m.device(d)
		if m.full() {
			return Part{}, summary, undo, errors.New("the file has no space for the controls of these devices. Choose fewer devices")
		}
	}
	// An action can name a later device, so the actions come last.
	m.actions()

	s := &m.summary
	s.Controls = len(f.file.Items) - items
	idle := 0
	for _, i := range f.file.Items[items:] {
		if i.Kind == pcf.ItemButton && len(i.ActionList.Target.Actions) == 0 {
			idle++
		}
	}
	for _, n := range []struct {
		count  int
		format string
	}{
		{m.large, "Controls with 16 points instead of 18: %d. A Pronto NG file has no larger font."},
		{idle, "Buttons without actions: %d. A Pronto NG remote shows such a button in grey."},
		{m.cut, "Controls that a frame or the edge of the screen no longer cuts off: %d."},
		{m.pauses, "Codes that lose the pause after their last pulse: %d. A Pronto NG file does not store it for a code that does not repeat."},
	} {
		if n.count > 0 {
			s.Left = append(s.Left, LeftBehind{Place: "All chosen devices", Reason: fmt.Sprintf(n.format, n.count)})
		}
	}
	if len(chosen) > 0 {
		first.Device = idOf(m.devices[chosen[0]])
	}
	return first, *s, undo, f.file.Full()
}

// full counts what stays behind too, so a small damaged file cannot fill the
// memory with it.
func (m *importer) full() bool { return len(m.to.file.Items)+len(m.summary.Left) > maxImport }

func (m *importer) leave(place, what, why string) {
	m.summary.Left = append(m.summary.Left, LeftBehind{place, what + " stays behind, because " + why + ".", true})
}

func (m *importer) device(old *ccf.Device) {
	place := spell(textOf(old.Name))
	d, _ := m.to.file.AddDevice(pageText(textOf(old.Name)))
	m.devices[old], m.home[old] = d, old
	for i, icon := range []*ccf.Icon{old.IconUnselected, old.IconSelected} {
		if icon != nil {
			m.leave(place, []string{"The normal icon", "The selected icon"}[i], "a Pronto NG device has no icon")
		}
	}
	if old.RFExtender != 0 {
		m.leave(place, "The RF extender", "an import copies no radio settings. Choose it again after the import")
	}

	m.list(old.Actions, &d.ActionList, place)
	keys := map[int]*pcf.Key{}
	for _, k := range keysIn(d) {
		keys[k.KeyID.Value] = k
	}
	for i, name := range m.from.file.KeyNames() {
		k := keys[pageKeys[i]]
		if own := keyName(old, i); own != nil {
			k.Label.Target.Raw.Value = pageText(textOf(*own))
		}
		m.list(old.Keys[i], &k.ActionList, place+" › "+Capital(name)+" key")
	}

	for p := old.FirstPanel; p != nil; p = p.Next {
		name := pageText(textOf(p.Name))
		page := d.FirstPage.Target // AddDevice made it.
		if p == old.FirstPanel {
			page.Name.Target.Raw.Value = name
		} else {
			page, _ = m.to.file.AddPage(d, name)
		}
		page.Hidden.Value = p.Hidden
		if m.pages[p] == nil {
			m.pages[p], m.home[p] = page, old
		}
		m.panel(old, p, page, place+" › "+spell(textOf(p.Name)))
		if m.full() { // The caller refuses the import.
			return
		}
	}
}

func (m *importer) panel(d *ccf.Device, p *ccf.Panel, page *pcf.Page, place string) {
	controls := panel.Place(p)
	if len(controls) == panel.Limit {
		m.leave(place, fmt.Sprintf("Each control after the first %d", panel.Limit), "Prontosaurus shows no more on one panel")
	}
	for _, c := range controls {
		m.control(d, page, c, place)
	}
}

func (m *importer) control(d *ccf.Device, page *pcf.Page, c panel.Control, place string) {
	frame, button := c.Child.Frame, c.Child.Button
	kind, record := pcf.ItemPanel, any(frame)
	if button != nil {
		kind, record = pcf.ItemButton, button
	}
	name := m.from.name(idOf(c.Child))
	place += " › " + spell(name)
	if at := c.Bounds.Min; min(at.X, at.Y) < math.MinInt16 || max(at.X, at.Y, c.Bounds.Dx(), c.Bounds.Dy()) > math.MaxInt16 {
		m.leave(place, "This control", "its position or size is out of the range of a Pronto NG file")
		return
	}
	if c.Visible != c.Bounds.Intersect(panel.PageBounds) {
		m.cut++
	}

	i, _ := m.to.file.AddItem(page, kind, pageText(name))
	if first := m.items[record]; first != nil { // The Classic file has the control in several places.
		own := i.Record
		*i = *first
		i.Record = own
	} else {
		m.items[record], m.home[record] = i, d
		m.look(i, idOf(c.Child), place)
	}
	i.Position.Value, i.Size.Value = pcf.Point(c.Bounds.Min), pcf.Size{Width: c.Bounds.Dx(), Height: c.Bounds.Dy()}
	if panel.Points(*fontOf(idOf(c.Child))) > pageFonts[len(pageFonts)-1].Size {
		m.large++
	}
	if button != nil {
		m.list(button.Actions, &i.ActionList, place)
	}
}

// look gives a new item the font, the colours and the images of a control.
func (m *importer) look(i *pcf.Item, control ID, place string) {
	points := panel.Points(*fontOf(control))
	for _, font := range pageFonts {
		if font.Size <= points {
			i.Font.Value = font
		}
	}
	states := m.from.states(control)
	for state := range states[:min(2, len(states))] { // The two that the screen shows.
		for _, ink := range []bool{true, false} {
			_, c := m.from.colour(control, state, ink)
			*pageColour(idOf(i), state, ink) = m.colour(c)
		}
	}

	if i.Kind == pcf.ItemPanel {
		if b := m.image(control, false, "panel", place, "The image"); b != nil {
			i.Bitmaps = []pcf.Ref[pcf.Bitmap]{{Target: b}}
		}
		return
	}
	normal, _ := iconOf(control, false)
	pressed, _ := iconOf(control, true)
	i.BitmapNormal.Target = m.image(control, false, "normal", place, "The normal image")
	switch {
	case *pressed == nil:
	case i.BitmapNormal.Target == nil:
		m.leave(place, "The pressed image", "a Pronto NG button cannot have it without a normal image")
	case (*pressed).Width > (*normal).Width || (*pressed).Height > (*normal).Height:
		m.leave(place, "The pressed image", "it is larger than the normal image")
	default:
		i.BitmapPressed.Target = m.image(control, true, "pressed", place, "The pressed image")
	}
	b := control.record.(*ccf.Child).Button
	for state := 2; state < len(states); state++ {
		at := panel.State(b, state%2 == 1) ^ ccf.ActiveUnselected // As in colorsOf.
		if icon := b.States[at].Icon; icon != nil && icon != *normal && icon != *pressed {
			m.leave(place, fmt.Sprintf("The image for the state “%s”", states[state]), "a Pronto NG button has no such state")
		}
	}
}

// colour returns a colour that the remote of the open file has.
func (m *importer) colour(c color.Color) pcf.Color {
	if m.to.greys() > 0 {
		c = pageGreys.Convert(color.GrayModel.Convert(c))
	}
	stored := color.RGBAModel.Convert(c).(color.RGBA)
	return pcf.Color{R: stored.R, G: stored.G, B: stored.B}
}

// image returns the new image for the one that a control shows, or nil. Each use
// of a Classic image makes one.
func (m *importer) image(control ID, pressed bool, use, place, what string) *pcf.Bitmap {
	icon, _ := iconOf(control, pressed)
	if *icon == nil {
		return nil
	}
	key := iconUse{*icon, use}
	made, ok := m.images[key]
	if !ok {
		if img, err := m.from.picture(control, pressed); err == nil {
			if made, err = m.to.newBitmap(img); err != nil {
				made = nil
			}
		}
		if made != nil {
			images := &m.to.file.Bitmaps
			*images = append(slices.Clip(*images), made)
			m.summary.Images++
		}
		m.images[key] = made
	}
	if made == nil {
		m.leave(place, what, "Prontosaurus cannot read it")
	}
	return made
}

func (m *importer) list(from *ccf.ActionList, to *pageList, place string) {
	if from != nil && len(from.Actions) > 0 {
		m.lists = append(m.lists, importedList{from, to, place})
	}
}

// actions fills the action lists.
func (m *importer) actions() {
	made := map[*ccf.ActionList]*pcf.ActionList{}
	var lists []*pageList
	for _, l := range m.lists {
		n := made[l.from]
		if n == nil {
			n = &pcf.ActionList{}
			made[l.from] = n
			for _, old := range l.from.Actions {
				a, why := m.action(&old)
				if why != "" {
					m.summary.Left = append(m.summary.Left, leftAction(l.place, m.from.actionText(&old).String(), why))
					continue
				}
				n.Actions = append(n.Actions, pcf.Ref[pcf.Action]{Target: &a})
			}
		}
		if len(n.Actions) > 0 || l.to.Target != nil { // A key without actions has no list.
			l.to.Target = n
		}
		lists = append(lists, l.to)
	}
	pcf.Unshare(lists)
}

// action returns a new action, or says why the old one stays behind.
func (m *importer) action(old *ccf.Action) (a pcf.Action, why string) {
	switch {
	case old.IsSpecialJump(), old.Type == ccf.ActionMarantzJump, old.Type == ccf.ActionBeep, old.Type == ccf.ActionDeviceAlias:
		return a, "Prontosaurus knows no Pronto NG action that does the same"
	case old.Type == ccf.ActionIRCode && old.IRCode != nil && isDatabaseCode(old.IRCode):
		return a, "it comes from the code database of the Classic remote, so the file does not hold its signal"
	case old.Type == ccf.ActionDelay && (old.P2 < minPageDelay || old.P2 > maxPageDelay):
		return a, "a delay in a Pronto NG file is from 0.1 to 32 seconds"
	}
	why, link := mergeLost(old, uses{home: m.home}, m.from.file)
	if why != "" {
		return a, why
	}
	if link {
		m.summary.Links++
	}
	switch old.Type {
	case ccf.ActionIRCode:
		hex := ccf.FormatProntoHex(old.IRCode.Data)
		code, err := sif.FromHex(hex)
		if err != nil {
			return a, err.Error()
		}
		if losesPause(hex, code) {
			m.pauses++
		}
		a.Kind, a.Code.Value = pcf.ActionIRCode, pcf.CodeText(code)
		if name := pageText(textOf(old.IRCode.Name)); len(name) > 0 {
			a.Name.Target = &pcf.String{Raw: pcf.Value[[]byte]{Value: name}}
		}
		m.summary.Codes++
	case ccf.ActionDelay:
		a.Kind, a.Delay.Value = pcf.ActionDelay, int(old.P2)
	case ccf.ActionButtonAlias:
		a.Kind, a.Button.Target, a.Device.Target = pcf.ActionButtonAlias, m.items[old.Button], m.devices[m.home[old.Button]]
	case ccf.ActionJump:
		a.Kind, a.Page.Target, a.Device.Target = pcf.ActionJump, m.pages[old.Panel], m.devices[m.home[old.Panel]]
	case ccf.ActionKeyAlias:
		a.Kind, a.KeyID.Value, a.Device.Target = pcf.ActionKeyAlias, pageKeys[old.P2], m.devices[old.Device]
	}
	return a, ""
}
