package document

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
	"github.com/wimpysworld/Prontosaurus/internal/sif"
)

// Code is one use of an infrared code: one action of a button, a key, a device
// or a timer.
type Code struct {
	ActionPlace
	Name   string // The name of the code, or of its button or key when it has none. It can have line ends.
	Kind   string // "Learned", "RC5", "RC5x", "RC6", "NEC", "Database" or "Unknown".
	Signal Signal
	step   Step
}

// ActionPlace is where an action of a button, a key, a device or a timer is.
type ActionPlace struct {
	Device string
	Place  string // Such as "Main › Power".
	at     Selection
}

// Signal is what a code sends. It has no times when nobody knows them. The uses of
// one code can share the lists, so do not change them.
type Signal struct {
	Carrier      float64         // In hertz, or 0.
	Once, Repeat []time.Duration // On and off in turn.
}

// codeFormat is the part of format for a list of codes.
type codeFormat interface {
	// addCodes puts a button for each code on new hidden panels at the end of a
	// device, and returns the first panel.
	addCodes(device ID, codes []namedCode) (Part, changes, error)
}

// namedCode is a line of a list, in the form that the file stores.
type namedCode struct {
	name, data []byte
	short      bool // The file does not store its last pause.
}

// The new buttons have the size of the button that AddPart makes for a Classic
// panel.
const (
	codeWidth, codeHeight = 80, 30
	codeColumns           = 3
)

// maxCodes limits the lines of a list.
const maxCodes = 10000

const databaseLock = "This code comes from a code database, so the file does not hold its signal. You can copy it only inside this file."

// isDatabaseCode reports whether a Classic code is a place in the code database.
func isDatabaseCode(c *ccf.IRCode) bool { return bytes.HasPrefix(c.Data, []byte{0x80, 0x00}) }

// CodeLock says in one sentence or two why the code of an action cannot change,
// or returns an empty string.
func (s Step) CodeLock() string {
	switch {
	case s.page.Kind == pcf.ActionDatabaseCode, s.page.Kind == "" && s.code != nil && isDatabaseCode(s.code):
		return databaseLock
	case s.page.Kind == pcf.ActionDeviceCode:
		return "The remote finds this code in its database, with the function of this button or key. To use the code again, copy the button, or duplicate the device of the key."
	case s.page.Kind == pcf.ActionIRCode && s.HasCode():
		if _, err := s.learnedHex(); err != nil {
			return Capital(err.Error()) + "."
		}
	}
	return ""
}

func (s Step) cannotCopy() error {
	switch {
	case s.page.Kind == pcf.ActionDeviceCode: // On another control, it would send another function.
		return errors.New(strings.TrimSuffix(s.CodeLock(), "."))
	case s.Kind < 0 && s.page.Kind == "":
		return errors.New("Prontosaurus cannot copy this kind of action yet") //nolint:staticcheck // It starts with a name.
	}
	return nil
}

// learnedHex returns a code of a Pronto NG file in Pronto Hex.
func (s Step) learnedHex() (string, error) {
	code, err := s.page.CodeBytes()
	if err != nil {
		return "", err
	}
	return sif.ToHex(code)
}

// WithLearned returns an IR code with the code that a Pronto NG learned. A Pronto NG
// file gets the same bytes, because Pronto Hex cannot hold each code.
func (d *Document) WithLearned(s Step, code []byte) (Step, error) {
	if _, err := sif.Words(code); err != nil {
		return s, err
	}
	page := pcf.Action{Kind: pcf.ActionIRCode, Code: pcf.Value[string]{Value: pcf.CodeText(code)}}
	if _, ok := d.format.(*ng); !ok {
		as := Step{Kind: KindIRCode, page: page}
		hex, ok := as.listHex()
		if !ok {
			return s, sif.ErrToggle // Words accepts the code, so nothing else can be the reason.
		}
		data, err := ccf.ParseProntoHex(hex)
		if err != nil {
			return s, err
		}
		s.code = &ccf.IRCode{Name: s.code.Name, Data: data}
		return s, nil
	}
	if s.page.Kind == "" {
		s.page, s.name = page, string(pageText(s.CodeName()))
	}
	s.page.Code = page.Code
	return s, nil
}

// Signal returns what an action sends.
func (s Step) Signal() Signal {
	if s.page.Kind != "" {
		code, err := s.page.CodeBytes()
		if err != nil {
			return Signal{}
		}
		return signalOf(sif.Words(code))
	}
	if s.code == nil {
		return Signal{}
	}
	if d := s.code.Data; len(d)%2 == 0 && (bytes.HasPrefix(d, []byte{0, 0}) || bytes.HasPrefix(d, []byte{1, 0})) {
		words := make([]uint16, len(d)/2)
		for i := range words {
			words[i] = binary.BigEndian.Uint16(d[2*i:])
		}
		return signalOf(words, nil)
	}
	code, err := sif.FromHex(s.CodeHex())
	if err != nil {
		return Signal{}
	}
	return signalOf(sif.Words(code))
}

// signalOf reads the words of the long form of Pronto Hex.
func signalOf(words []uint16, err error) Signal {
	const header, clock = 4, 241.246 // The clock is in nanoseconds.
	if err != nil || len(words) < header || words[1] == 0 {
		return Signal{}
	}
	once, repeat := 2*int(words[2]), 2*int(words[3])
	if len(words) != header+once+repeat {
		return Signal{}
	}
	unit := float64(words[1]) * clock
	times := func(words []uint16) []time.Duration {
		out := make([]time.Duration, len(words))
		for i, w := range words {
			out[i] = time.Duration(float64(w) * unit)
		}
		return out
	}
	s := Signal{Once: times(words[header : header+once]), Repeat: times(words[header+once:])}
	if words[0] == 0 { // The other type has no carrier.
		s.Carrier = float64(time.Second) / unit
	}
	return s
}

var kindWords = map[string]string{
	"0000": "Learned", "0100": "Learned", "5000": "RC5", "5001": "RC5x", "6000": "RC6", "900A": "NEC", "8000": "Database",
}

func (s Step) codeKind() string {
	switch s.page.Kind {
	case pcf.ActionDatabaseCode, pcf.ActionDeviceCode:
		return "Database"
	}
	word, _, _ := strings.Cut(s.CodeHex(), " ")
	if word == "" && s.Signal().Carrier > 0 { // A code that alternates between two signals.
		word = "0000"
	}
	return cmp.Or(kindWords[word], "Unknown")
}

// Codes returns each use of an infrared code in the open file, in the order of
// the tree.
func (d *Document) Codes() []Code {
	if d.format == nil {
		return nil
	}
	codes, _ := d.codesIn(d.Rows)
	return codes
}

// codeSource is all that decides what a code sends. A hostile file can use one long
// code many times.
type codeSource struct {
	code       *ccf.IRCode
	text, kept string
}

func (s Step) source() codeSource { return codeSource{s.code, s.page.Code.Value, s.page.Kept} }

// codeChoices are the codes that an action can copy, and a label for each.
type codeChoices struct {
	steps  []Step
	labels []string
}

// CodesToCopy returns the codes of the open file that an action can copy, in the
// order of the tree. The label of each has its first place, because many learned
// codes have the same name.
func (d *Document) CodesToCopy() (steps []Step, labels []string) {
	if d.format == nil {
		return nil, nil
	}
	found := d.shownCodes.get(scriptPlace{edits: d.Edits}, func() (found codeChoices) {
		type use struct {
			name, device string
			source       codeSource
			function     string // Of a database code, which has no source.
			database     *pcf.Settings
		}
		seen := map[use]bool{}
		d.walk(d.Rows, func(at ActionPlace, owner string, s Step) {
			if s.Kind != KindIRCode && s.page.Kind == "" || s.Kind == KindIRCode && !s.HasCode() || s.cannotCopy() != nil {
				return
			}
			name := label(cmp.Or(s.CodeName(), owner))
			of := use{name, at.Device, s.source(), s.page.FunctionID.Value, s.page.Settings.Target}
			if seen[of] {
				return
			}
			seen[of] = true
			s.Device = ID{} // An IR code needs none.
			found.steps = append(found.steps, s)
			found.labels = append(found.labels, name+" ("+at.Device+" › "+at.Place+")")
		})
		return found
	})
	return found.steps, found.labels
}

// GoesTo returns each action that goes to a panel, in the order of the tree. An
// action that goes home or to the next panel is not one of them.
func (d *Document) GoesTo(p ID) []ActionPlace {
	if d.format == nil || p.IsZero() {
		return nil
	}
	return d.shownJumps.get(scriptPlace{d.Edits, Part{Panel: p}, 0}, func() (places []ActionPlace) {
		d.walk(d.Rows, func(at ActionPlace, _ string, s Step) {
			if s.Kind == KindPanel && s.Panel == p {
				places = append(places, at)
			}
		})
		return places
	})
}

// codesIn returns the codes of some rows, and what walk returns.
func (d *Document) codesIn(rows []Row) (codes []Code, all bool) {
	signals := map[codeSource]Signal{}
	all = d.walk(rows, func(at ActionPlace, owner string, s Step) {
		if s.Kind == KindIRCode || s.page.Kind != "" {
			from := s.source()
			signal, ok := signals[from]
			if !ok {
				signal = s.Signal()
				signals[from] = signal
			}
			codes = append(codes, Code{
				ActionPlace: at, Name: cmp.Or(s.CodeName(), owner), Kind: s.codeKind(), Signal: signal, step: s,
			})
		}
	})
	return codes, all
}

// walk visits each action of some rows, with the name of its button, key, device
// or timer. It returns false when it stopped early, because a hostile file can
// share its records between many panels.
func (d *Document) walk(rows []Row, visit func(at ActionPlace, owner string, s Step)) (all bool) {
	examined, seen := 0, map[ID]bool{}
	all = true
	add := func(device, place, owner string, list ID, at Selection) {
		if examined > maxExamined {
			all = false
			return
		}
		steps := d.format.steps(list)
		examined += 1 + len(steps)
		for i, s := range steps {
			at.Step = i
			visit(ActionPlace{device, place, at}, owner, s)
		}
	}
	for _, r := range rows {
		if examined > maxExamined {
			return false
		}
		if !r.Selectable() {
			continue
		}
		at := Selection{Device: r.Device, Panel: r.Panel, Control: -1}
		if r.Kind != NodePanel {
			if isTimer(r.Device) {
				for i, place := range []string{"At the start", "At the end"} {
					at.List = i
					add(r.Text, place, d.Name(r.Device), d.format.list(r.Device, i), at)
				}
				continue
			}
			add(r.Text, "The device itself", d.Name(r.Device), d.format.list(r.Device, 0), at)
			for _, k := range d.format.hardKeys(r.Device) {
				at.List = k.List
				add(r.Text, k.Name, cmp.Or(k.Label, k.Name), d.format.list(r.Device, k.List), at)
			}
			continue
		}
		device := "Macro editor"
		if !r.Device.IsZero() {
			device = label(d.Name(r.Device))
		}
		for i, c := range d.format.place(r.Panel) {
			examined++
			button := d.format.button(recordOf(c))
			if button.IsZero() || seen[button] {
				continue
			}
			seen[button] = true
			at.Control = i
			name := d.Name(button)
			add(device, r.Text+" › "+label(name), name, d.format.list(button, 0), at)
		}
	}
	return all
}

// SelectAction selects an action, and its button, key, device or timer. It
// reports whether the selection could change.
func (d *Document) SelectAction(p ActionPlace) bool {
	if d.format == nil || !d.Settled() {
		return false
	}
	if p.at.Device != d.Device || p.at.Panel != d.Panel {
		d.Show(p.at.Device, p.at.Panel)
	}
	if p.at.Panel.IsZero() {
		d.selectList(p.at.List)
	} else {
		d.selectControl(p.at.Control)
	}
	d.Step = p.at.Step
	return true
}

// IsSelectedCode reports whether the selection is the action of a code.
func (d *Document) IsSelectedCode(c Code) bool {
	return len(d.Others) == 0 && c.at.Device == d.Device && c.at.Panel == d.Panel && c.at.List == d.List &&
		c.at.Control == d.Control && c.at.Step == d.Step
}

// ExportCodes returns a function that writes the codes of a device to a list with
// one name and one code on each line. That function can run on another goroutine.
// left is the number of codes that a list cannot hold.
func (d *Document) ExportCodes(device ID) (write func(path string) error, left int) {
	fail := func(text string) func(string) error { return func(string) error { return errors.New(text) } }
	if d.format == nil || device.IsZero() || isTimer(device) {
		return fail("select a device first"), 0
	}
	if ofProfessional(d.format) {
		return fail(errProfessionalCode.Error()), 0
	}
	rows := slices.DeleteFunc(slices.Clone(d.Rows), func(r Row) bool { return r.Device != device })
	codes, all := d.codesIn(rows)
	if !all {
		return fail("this device has too many controls for a list"), 0
	}
	var out bytes.Buffer
	w := csv.NewWriter(&out)
	seen := map[[2]string]bool{}
	for _, c := range codes {
		hex, ok := c.step.listHex()
		if !ok {
			left++
			continue
		}
		if line := [2]string{c.Name, hex}; !seen[line] {
			seen[line] = true
			_ = w.Write(line[:]) // Flush keeps the error, and a buffer has none.
		}
	}
	if len(seen) > maxCodes {
		return fail(fmt.Sprintf("this device has more than %d codes, and a list cannot hold them", maxCodes)), 0
	}
	w.Flush()
	return func(path string) error {
		return reason(ccf.WriteChecked(path, out.Bytes(), nil, func([]byte) error { return nil }))
	}, left
}

// listHex returns a code in a form that both kinds of file accept, or false. The
// type 900A is not in Classic files, so it gets its long form.
func (s Step) listHex() (string, bool) {
	if s.CodeLock() != "" {
		return "", false
	}
	hex := s.CodeHex()
	if s.page.Kind != "" && strings.HasPrefix(hex, "900A") {
		code, _ := s.page.CodeBytes() // The Pronto Hex comes from the same bytes.
		words, err := sif.Words(code)
		if err != nil {
			return "", false
		}
		var data []byte
		for _, w := range words {
			data = binary.BigEndian.AppendUint16(data, w)
		}
		hex = ccf.FormatProntoHex(data)
	}
	_, err := ccf.ParseProntoHex(hex)
	return hex, err == nil
}

// CannotListCodes says in one sentence why this kind of file cannot get codes from
// a list for the selected device, or cannot export its own, or returns an empty
// string.
func (d *Document) CannotListCodes(imports bool) string {
	if ofProfessional(d.format) {
		return errProfessionalCode.Error() + "."
	}
	if d.showsProject() {
		return "Prontosaurus does not show the infrared codes of a TSU9200 project."
	}
	if imports && !d.Device.IsZero() && !d.IsTimer() && d.ReadOnly() == "" && !d.CanImportCodes(d.Device) {
		return errNEOCode.Error() + "." // It is true for each kind of file.
	}
	return ""
}

// CannotExportCodes says why the selected device has nothing for a list, or returns
// an empty string.
func (d *Document) CannotExportCodes() string {
	if why := d.CannotListCodes(false); why != "" {
		return why
	}
	if d.Device.IsZero() || d.IsTimer() {
		return "Select a device first."
	}
	return d.noCodes.get(scriptPlace{d.Edits, Part{Device: d.Device}, 0}, func() string {
		rows := slices.DeleteFunc(slices.Clone(d.Rows), func(r Row) bool { return r.Device != d.Device })
		codes, all := d.codesIn(rows)
		if !all || slices.ContainsFunc(codes, func(c Code) bool { _, ok := c.step.listHex(); return ok }) {
			return ""
		}
		return "This device has no infrared code that a list can hold."
	})
}

// CanImportCodes reports whether ImportCodes can add codes to a device.
func (d *Document) CanImportCodes(device ID) bool {
	f, ok := d.format.(*ng)
	return d.format != nil && !ofProfessional(d.format) && (!ok || !f.neo()) && d.ReadOnly() == "" && !device.IsZero() && !isTimer(device) &&
		slices.ContainsFunc(d.Rows, func(r Row) bool { return r.Device == device })
}

// PauseNote says what an edit or an import of a code can change.
const PauseNote = "This kind of file does not store the pause after the last pulse of a code that does not repeat."

// LosesPause reports whether the code of the step has another last pause than the
// Pronto Hex that it was made from.
func (s Step) LosesPause(hex string) bool {
	if s.page.Kind == "" { // A Classic file has the words of the Pronto Hex.
		return false
	}
	code, err := s.page.CodeBytes()
	return err == nil && losesPause(hex, code)
}

func losesPause(hex string, code []byte) bool {
	from := strings.Fields(hex)
	words, err := sif.Words(code)
	if err != nil || len(from) != len(words) || len(words) < 4 || words[0] != 0 || words[3] != 0 {
		return false
	}
	last, err := strconv.ParseUint(from[len(from)-1], 16, 16)
	return err == nil && uint16(last) != words[len(words)-1]
}

// ImportCodes returns a function that reads and checks a list from ExportCodes.
// That function can run on another goroutine, so it does not use the document.
// The function that it returns adds the codes to the device on new hidden panels,
// as one step of the history. Its note says what the file does not store, or is
// empty.
func (d *Document) ImportCodes(device ID) func(path string) (func() (note string, err error), error) {
	file := d.format
	f, inNG := file.(*ng)
	if inNG && f.neo() {
		return func(string) (func() (string, error), error) { return nil, errNEOCode }
	}
	if ofProfessional(file) {
		return func(string) (func() (string, error), error) { return nil, errProfessionalCode }
	}
	return func(path string) (func() (string, error), error) {
		data, err := read(path)
		if err != nil {
			return nil, err
		}
		codes, err := readCodes(data, inNG)
		if err != nil {
			return nil, err
		}
		return func() (note string, err error) {
			switch {
			case d.format != file: // Another file can open first.
				return "", nil
			case !d.CanImportCodes(device):
				return "", errors.New("the device of the import cannot get codes. Select a device, then import the list again")
			case !d.Settled():
				return "", errors.New("an entry is not complete. Correct it, then import the list again")
			}
			if err := d.alter(func() (Part, changes, error) { return file.addCodes(device, codes) }); err != nil {
				return "", err
			}
			d.Message = "Imported " + count(len(codes), "code")
			if slices.ContainsFunc(codes, func(c namedCode) bool { return c.short }) {
				note = PauseNote
			}
			return note, nil
		}, nil
	}
}

// readCodes reads a complete list, or names the first line that is wrong.
func readCodes(data []byte, inNG bool) ([]namedCode, error) {
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte("\ufeff"))))
	r.FieldsPerRecord = -1 // The check below has a better message.
	var codes []namedCode
	for {
		fields, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		var quotes *csv.ParseError
		if errors.As(err, &quotes) {
			return nil, fmt.Errorf("line %d: its quotes are not complete. Put the name in quotes, and write each quote in the name twice", quotes.StartLine)
		}
		if err != nil {
			return nil, err
		}
		if len(fields) == 1 && strings.TrimSpace(fields[0]) == "" {
			continue
		}
		line, _ := r.FieldPos(0)
		if len(fields) != 2 {
			return nil, fmt.Errorf("line %d: it has %s. Use a name, a comma and the Pronto Hex", line, count(len(fields), "value"))
		}
		if len(codes) == maxCodes {
			return nil, fmt.Errorf("line %d: the limit of a list is %d codes. Divide the list", line, maxCodes)
		}
		c, err := newNamedCode(fields[0], inNG)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		parse := ccf.ParseProntoHex
		if inNG {
			parse = sif.FromHex
		}
		if c.data, err = parse(fields[1]); err != nil {
			line, _ = r.FieldPos(1) // A name can have several lines.
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		c.short = inNG && losesPause(fields[1], c.data)
		codes = append(codes, c)
	}
	if len(codes) == 0 {
		return nil, errors.New("this list has no codes")
	}
	return codes, nil
}

func newNamedCode(name string, inNG bool) (namedCode, error) {
	if inNG {
		_, err := latin1(name)
		return namedCode{name: pageText(name)}, err
	}
	s, err := newString(name)
	if s == nil {
		return namedCode{}, err
	}
	return namedCode{name: s.Raw}, nil
}

func (f *classic) addCodes(device ID, codes []namedCode) (first Part, undo changes, err error) {
	const rows = 7
	var button ccf.Button
	n := 0
	for page := range slices.Chunk(codes, codeColumns*rows) {
		n++
		at, added, err := f.addPart(PartPanel, Part{Device: device})
		undo = append(undo, added...)
		if err != nil {
			return first, undo, err
		}
		if n == 1 {
			// AddPart looks at the whole file, so the other buttons are copies.
			made, added, err := f.addPart(PartButton, at)
			undo = append(undo, added...)
			if err != nil {
				return first, undo, err
			}
			first, button = at, *made.Control.record.(*ccf.Child).Button
		}
		p := at.Panel.record.(*ccf.Panel)
		p.Name, p.Hidden, p.Children = newName(fmt.Sprintf("Codes %d", n)), true, nil
		for i, c := range page {
			b := button
			if b.Name = nil; len(c.name) > 0 {
				b.Name = &ccf.String{Raw: c.name}
			}
			b.Actions = &ccf.ActionList{Actions: []ccf.Action{{Type: ccf.ActionIRCode, IRCode: &ccf.IRCode{Name: b.Name, Data: c.data}}}}
			p.Children = append(p.Children, ccf.Child{
				Type: ccf.ChildButton, X: int16(i % codeColumns * codeWidth), Y: int16(i / codeColumns * codeHeight), Button: &b, //nolint:gosec // The panel limits them.
			})
		}
	}
	return first, undo, nil
}

func (f *ng) addCodes(device ID, codes []namedCode) (first Part, undo changes, err error) {
	const rows = 10
	n := 0
	for page := range slices.Chunk(codes, codeColumns*rows) {
		n++
		p, added := f.file.AddPage(device.record.(*pcf.Device), fmt.Appendf(nil, "Codes %d", n))
		undo = append(undo, added...)
		p.Hidden.Value = true
		if n == 1 {
			first = Part{Device: device, Panel: idOf(p)}
		}
		for i, c := range page {
			item, added := f.file.AddItem(p, pcf.ItemButton, c.name)
			undo = append(undo, added...)
			item.Position.Value = pcf.Point{X: i % codeColumns * codeWidth, Y: i / codeColumns * codeHeight}
			item.Size.Value = pcf.Size{Width: codeWidth, Height: codeHeight}
			var a pcf.Action
			a.Kind, a.Code.Value = pcf.ActionIRCode, pcf.CodeText(c.data)
			if len(c.name) > 0 {
				a.Name.Target = &pcf.String{Raw: pcf.Value[[]byte]{Value: c.name}}
			}
			item.ActionList.Target.Actions = []pcf.Ref[pcf.Action]{{Target: &a}}
		}
	}
	return first, undo, f.file.Full()
}

// CodeKind is a kind of code that a person can enter as numbers.
type CodeKind struct {
	Name   string
	Fields []CodeField
}

// CodeField is one number of such a code. The lowest value is 0.
type CodeField struct {
	Name string
	Max  int
}

// codeForm is the Pronto Hex of a kind.
type codeForm struct {
	CodeKind
	header string // Its first word is the type.
}

// codeKinds holds the forms from Marcel Majoor's description of the Pronto
// formats. The numbers follow the header, and zeros fill the last pair.
var codeKinds = []codeForm{
	{CodeKind{"RC5", []CodeField{{"System", 31}, {"Command", 127}}}, "5000 0000 0000 0001"},
	{CodeKind{"RC6", []CodeField{{"System", 255}, {"Command", 255}}}, "6000 0000 0000 0001"},
	{CodeKind{"RC5x", []CodeField{{"System", 31}, {"Command", 127}, {"Data", 63}}}, "5001 0000 0000 0002"},
}

// CodeKinds returns the kinds that a person can enter as numbers.
func CodeKinds() []CodeKind {
	kinds := make([]CodeKind, len(codeKinds))
	for i, k := range codeKinds {
		kinds[i] = k.CodeKind
	}
	return kinds
}

// CodeKinds returns the kinds from the function CodeKinds that the open file can
// hold.
func (d *Document) CodeKinds() []CodeKind {
	kinds := CodeKinds()
	if _, ok := d.format.(*classic); !ok {
		kinds = kinds[:2] // Only a Classic file holds RC5x.
	}
	return kinds
}

// CodeNumbers returns the index in CodeKinds and the numbers of a code in Pronto
// Hex. The index is -1 for a code that the numbers cannot tell in full.
func CodeNumbers(hex string) (kind int, numbers []int) {
	data, err := ccf.ParseProntoHex(hex)
	if err != nil {
		return -1, nil
	}
	word := ccf.FormatProntoHex(data[:2])
	kind = slices.IndexFunc(codeKinds, func(k codeForm) bool { return strings.HasPrefix(k.header, word) })
	if kind < 0 {
		return -1, nil
	}
	fields := codeKinds[kind].Fields
	for i := 8; i < len(data); i += 2 { // After the header.
		n := int(binary.BigEndian.Uint16(data[i:]))
		switch at := len(numbers); {
		case at < len(fields) && n <= fields[at].Max:
			numbers = append(numbers, n)
		case at < len(fields) || n != 0:
			return -1, nil
		}
	}
	return kind, numbers
}

// CodeHex returns the Pronto Hex for the numbers of a kind.
func CodeHex(kind int, numbers []int) (string, error) {
	if kind < 0 || kind >= len(codeKinds) || len(numbers) != len(codeKinds[kind].Fields) {
		return "", errors.New("this code needs a number for each field")
	}
	k := codeKinds[kind]
	hex := k.header
	for i, f := range k.Fields {
		if numbers[i] < 0 || numbers[i] > f.Max {
			return "", fmt.Errorf("the %s must be from 0 to %d", strings.ToLower(f.Name), f.Max)
		}
		hex += fmt.Sprintf(" %04X", numbers[i])
	}
	if len(numbers)%2 != 0 {
		hex += " 0000"
	}
	return hex, nil
}

// pageText returns a name as a Pronto NG file stores it, with both characters for
// the end of a line. The caller checks the characters.
func pageText(name string) []byte {
	raw, _ := latin1(strings.NewReplacer("\r\n", "\r\n", "\n", "\r\n").Replace(name))
	return raw
}

// pageName does the reverse.
func pageName(raw []byte) string {
	s := pcf.String{Raw: pcf.Value[[]byte]{Value: raw}}
	return labelOf(pcf.Ref[pcf.String]{Target: &s})
}
