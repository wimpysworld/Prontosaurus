package document

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

// FieldKind is the control that a Field needs.
type FieldKind int

// The kinds of a Field, with the part of FieldValue that each one uses.
const (
	FieldText   FieldKind = iota // Text.
	FieldTime                    // Text, such as "19:30".
	FieldDate                    // Text, such as "2026-12-27".
	FieldDays                    // Days.
	FieldSwitch                  // On.
	FieldChoice                  // Chosen.
)

// FieldValue is the value of a Field.
type FieldValue struct {
	Text   string
	Days   uint8 // Bit 0 is Monday, and bit 6 is Sunday.
	On     bool
	Chosen int // An index in Field.Options.
}

// Field is one setting of a timer, of the file, or of a device or a hard key of a
// Professional file.
type Field struct {
	Label   string // No two fields of a selection have the same one.
	In      Group
	Kind    FieldKind
	Value   FieldValue
	Options []string
	// Sentences has the two values of a switch, off and on, for when it cannot
	// change. Without them, Label and "Yes" or "No" say it.
	Sentences [2]string
	// Reason says in one sentence why the value cannot change, or is empty. With
	// a reason, Value.Text has the value in words for each kind.
	Reason string

	set func(v FieldValue) (changes, error)
}

const (
	unknownValue = "Prontosaurus does not know this value, so a save keeps it as it is."
	timerNote    = "A timer runs one action at the start and one at the end. It can press a button or a key, or run the actions of a device."
	allDays      = 1<<7 - 1
)

// timerFormat is the part of format for the timers and the system settings.
type timerFormat interface {
	timerFields(timer ID) []Field
	systemFields() []Field
	// in is the shown panel. It is zero when the canvas shows none.
	cannotAddTimer(in Part) string
	addTimer(today time.Time, in Part) (ID, changes, error)
}

// isTimer reports whether an ID in the place of a device names a timer.
func isTimer(id ID) bool {
	switch id.record.(type) {
	case *ccf.Timer, *pcf.Timer:
		return true
	}
	return false
}

// timerRows adds the heading and the rows of the timers.
func timerRows[T any](out []Row, timers []*T, name func(ID) string) []Row {
	if len(timers) > 0 {
		out = append(out, Row{Kind: NodeHeading, Text: "Timers"})
	}
	for _, t := range timers[:min(len(timers), max(0, maxRows-len(out)))] {
		out = append(out, Row{Kind: NodeTimer, Text: label(name(idOf(t))), Device: idOf(t)})
	}
	return out
}

// IsTimer reports whether the selection is a timer.
func (d *Document) IsTimer() bool { return d.format != nil && isTimer(d.Device) }

// TimerActions returns the number of actions at the start and at the end of the
// selected timer, or nothing when the selection is something else.
func (d *Document) TimerActions() []int {
	if !d.IsTimer() {
		return nil
	}
	return []int{len(d.Steps(d.format.list(d.Device, 0))), len(d.Steps(d.format.list(d.Device, 1)))}
}

// TimerFields returns the settings of the selected timer, or nothing when the
// selection is something else.
func (d *Document) TimerFields() []Field {
	if !d.IsTimer() {
		return nil
	}
	return d.unlessLocked(d.format.timerFields(d.Device))
}

// SystemFields returns the settings of the whole file. A Pronto NG file has none,
// because no source tells what they do.
func (d *Document) SystemFields() []Field {
	if d.format == nil {
		return nil
	}
	return d.unlessLocked(d.format.systemFields())
}

// PartFields returns the settings of the selected device or hard key of a
// Professional file, or nothing for any other selection.
func (d *Document) PartFields() []Field {
	if !d.Panel.IsZero() {
		return nil
	}
	switch f := d.format.(type) {
	case *professional:
		return d.unlessLocked(f.partFields(d.Device, d.List))
	case *ng: // Version 4.1.
		return d.unlessLocked(f.keyFields(d.Device, d.List))
	}
	return nil
}

func (d *Document) unlessLocked(fields []Field) []Field {
	if d.ReadOnly() != "" {
		for i := range fields {
			if fields[i].Reason == "" {
				fields[i] = fields[i].fixed("This file cannot change.")
			}
		}
	}
	return fields
}

// SetField changes a setting of the selection, or of the file. The label is that
// of a Field.
func (d *Document) SetField(label string, v FieldValue) error {
	own := d.PartFields()
	fields := slices.Concat(d.TimerFields(), d.SystemFields(), own)
	i := slices.IndexFunc(fields, func(f Field) bool { return f.Label == label })
	if i < 0 {
		return errors.New("the selection has no such setting")
	}
	f := fields[i]
	switch {
	case f.Reason != "":
		return errors.New(strings.TrimSuffix(f.Reason, "."))
	case v == f.Value:
		return nil
	case v.Days > allDays, f.Kind == FieldChoice && (v.Chosen < 0 || v.Chosen >= len(f.Options)):
		return errors.New("this value is out of range")
	}
	undo, err := f.set(v)
	if err != nil || len(undo) == 0 {
		return err
	}
	d.edited(d.Selection, d.Selection, undo)
	d.Message = "Changed the settings of the file"
	if key, ok := d.Key(); ok {
		d.Message = "Changed the " + small(key.Text())
	} else if isTimer(d.Device) || len(own) > 0 {
		d.Message = d.said("Changed", Part{Device: d.Device})
	}
	return nil
}

// CannotAddTimer says in one sentence why the file cannot get a timer, or returns
// an empty string.
func (d *Document) CannotAddTimer() string {
	switch {
	case d.format == nil:
		return "Open a file first."
	case d.ReadOnly() != "":
		return "This file cannot change."
	}
	return d.format.cannotAddTimer(d.shownPart())
}

func (d *Document) shownPart() Part {
	if d.Shown.IsZero() {
		return Part{}
	}
	return Part{Device: d.Device, Panel: d.Shown}
}

// AddTimer adds a timer without actions, and selects it. A Classic timer also gets
// a button on the shown panel. A Pronto NG timer starts on the given day.
func (d *Document) AddTimer(today time.Time) error {
	if reason := d.CannotAddTimer(); reason != "" {
		return errors.New(strings.TrimSuffix(reason, "."))
	}
	err := d.sayDone("Added", d.alter(func() (Part, changes, error) {
		t, undo, err := d.format.addTimer(today, d.shownPart())
		return Part{Device: t}, undo, err
	}))
	if _, ok := d.format.(*classic); ok && err == nil {
		d.Message += " and its button"
	}
	return err
}

// fixed returns the field as one that cannot change.
func (f Field) fixed(reason string) Field {
	f.Reason = reason
	switch f.Kind {
	case FieldDays:
		f.Value.Text = dayText(f.Value.Days)
	case FieldSwitch:
		words := f.Sentences
		if words[0] == "" {
			words = [2]string{"No", "Yes"}
		}
		if f.Value.Text = words[0]; f.Value.On {
			f.Value.Text = words[1]
		}
	case FieldChoice:
		f.Value.Text = f.Options[f.Value.Chosen]
	}
	return f
}

// unknownField shows a stored value that nothing here can read.
func unknownField(label string, kind FieldKind, stored string) Field {
	return Field{Label: label, Kind: kind, Value: FieldValue{Text: stored}, Reason: unknownValue}
}

var dayNames = [7]string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}

func dayText(days uint8) string {
	var names []string
	for i, name := range dayNames {
		if days>>i&1 != 0 {
			names = append(names, name)
		}
	}
	return strings.Join(names, " ")
}

// clock reads the time that a person typed, in minutes after midnight.
func clock(text string) (int, error) {
	t, err := time.Parse("15:04", strings.TrimSpace(text))
	if err != nil {
		return 0, errors.New("a time must be from 00:00 to 23:59, for example 19:30")
	}
	return t.Hour()*60 + t.Minute(), nil
}

func clockText(minutes int) string { return fmt.Sprintf("%02d:%02d", minutes/60, minutes%60) }

// A Classic timer keeps its first action in a list with one place, and its last
// one in another. The ID of such a list names the action itself.

func ofTimer(list ID) bool {
	_, ok := list.record.(*ccf.Action)
	return ok
}

// timerCanRun reports whether ProntoEdit offers a kind of action for a timer.
func timerCanRun(k Kind) bool { return k == KindButton || k == KindKey || k == KindDevice }

func nextTimer(t *ccf.Timer) **ccf.Timer { return &t.Next }

func (f *classic) timers() []*ccf.Timer {
	var all []*ccf.Timer
	for t := f.file.Header.FirstTimer; t != nil; t = t.Next {
		all = append(all, t)
	}
	return all
}

func (f *classic) takeTimer(t *ccf.Timer) changes {
	return takeOut(linkTo(&f.file.Header.FirstTimer, nextTimer, t), nextTimer)
}

// unusedTimers returns the timers that lost their last action of the kind
// ActionTimer. The remote runs each timer of the file, but a person can change
// one there only through such an action.
func (f *classic) unusedTimers(now uses) []*ccf.Timer {
	before, after := f.uses.namedTimers(), now.namedTimers()
	var unused []*ccf.Timer
	for _, t := range f.timers() {
		if before[t] && !after[t] {
			unused = append(unused, t)
		}
	}
	return unused
}

func (u uses) namedTimers() map[*ccf.Timer]bool {
	named := map[*ccf.Timer]bool{}
	for _, o := range u.lists {
		if o.list == nil {
			continue
		}
		for _, a := range o.list.Actions {
			if a.Type == ccf.ActionTimer {
				named[a.Timer] = true
			}
		}
	}
	return named
}

func (f *classic) cannotAddTimer(in Part) string {
	const most = 255 // The number of controls has one byte.
	p, ok := in.Panel.record.(*ccf.Panel)
	switch {
	case !f.file.HasTimers():
		return "This early kind of file has no place for a timer."
	case !ok:
		return "Show a panel first, because the timer needs a button."
	case in.Device.IsZero():
		return "Show a panel of a device first, because the macro editor cannot hold the button of a timer."
	case len(p.Children) >= most:
		return "This panel is full, and the timer needs a button."
	}
	return ""
}

// addTimer also makes a button that names the timer, because ProntoEdit drops a
// timer without one.
func (f *classic) addTimer(_ time.Time, in Part) (ID, changes, error) {
	t := &ccf.Timer{StartTime: 8 * 60, EndTime: 9 * 60}
	undo := putIn(linkTo(&f.file.Header.FirstTimer, nextTimer, nil), nextTimer, t)
	made, added, err := f.addPart(PartButton, in)
	button := made.Control.record.(*ccf.Child).Button
	button.Name = newName("New timer") // The times can change later.
	button.Actions = &ccf.ActionList{Actions: []ccf.Action{{Type: ccf.ActionTimer, Timer: t}}}
	return idOf(t), append(undo, added...), err
}

func (f *classic) timerFields(timer ID) []Field {
	const weekly = 1 << 7
	t := timer.record.(*ccf.Timer)
	var fields []Field
	for _, half := range []struct {
		name    string
		minutes *uint16
		days    *uint8
	}{{"Start", &t.StartTime, &t.StartDays}, {"End", &t.EndTime, &t.EndDays}} {
		at := Field{Label: half.name + " time", Kind: FieldTime, Value: FieldValue{Text: clockText(int(*half.minutes))}}
		at.set = func(v FieldValue) (changes, error) {
			minutes, err := clock(v.Text)
			if err != nil || minutes == int(*half.minutes) {
				return nil, err
			}
			undo := changes{keep(half.minutes)}
			*half.minutes = uint16(minutes) //nolint:gosec // A day has 1440 minutes.
			return undo, nil
		}
		if *half.minutes >= 24*60 {
			at = unknownField(at.Label, FieldTime, strconv.Itoa(int(*half.minutes)))
		}
		setDays := func(days uint8) (changes, error) {
			undo := changes{keep(half.days)}
			*half.days = days
			return undo, nil
		}
		fields = append(fields, at, Field{
			Label: half.name + " days", Kind: FieldDays, Value: FieldValue{Days: *half.days & allDays},
			set: func(v FieldValue) (changes, error) { return setDays(*half.days&weekly | v.Days) },
		}, Field{
			Label: half.name + " every week", Kind: FieldSwitch, Value: FieldValue{On: *half.days&weekly != 0},
			set: func(v FieldValue) (changes, error) {
				if v.On {
					return setDays(*half.days | weekly)
				}
				return setDays(*half.days & allDays)
			},
		})
	}
	return fields
}

func (f *classic) systemFields() []Field {
	h := &f.file.Header
	bit := func(label string, mask uint32) Field {
		return Field{
			Label: label, Kind: FieldSwitch, Value: FieldValue{On: h.Attributes&mask != 0},
			set: func(FieldValue) (changes, error) {
				undo := changes{keep(&h.Attributes)}
				h.Attributes ^= mask
				return undo, nil
			},
		}
	}
	return []Field{
		bit("Configuration is write-protected", 1<<1),
		bit("Home panels are write-protected", 1<<2),
		bit("Factory default", 1<<0).fixed("Only the maker of the remote sets this mark."),
		{Label: "Version", Kind: FieldText, Value: FieldValue{Text: textOf(h.Version)}, Reason: notYet},
	}
}

func (f *ng) systemFields() []Field { return nil }

func (f *ng) cannotAddTimer(Part) string { return f.file.CannotAddTimer() }

// pageDate is the form of a date in a Pronto NG file. The vendor editor always
// writes this prefix.
const pageDate = "000;2006/01/02"

func (f *ng) addTimer(today time.Time, _ Part) (ID, changes, error) {
	t, undo := f.file.AddTimer([]byte("New timer"), today.Format(pageDate))
	return idOf(t), undo, f.file.Full()
}

const (
	repeatNever = iota
	repeatDaily
	repeatWeekly
)

var (
	repeatRates = []string{"NONE", "DAILY", "WEEKLY"}
	repeatNames = []string{"Never", "Every day", "Every week"}
)

// storedTime reads a stored date or time. Another form of the same value counts
// as unknown.
func storedTime(form, text string) (time.Time, bool) {
	t, err := time.Parse(form, text)
	return t, err == nil && t.Format(form) == text
}

// storedDays reads a stored list of days.
func storedDays(text string) (uint8, bool) {
	var days uint8
	for _, name := range strings.Fields(text) {
		i := slices.Index(dayNames[:], name)
		if i < 0 {
			return 0, false
		}
		days |= 1 << i
	}
	return days, true
}

func (f *ng) timerFields(timer ID) []Field {
	t := timer.record.(*pcf.Timer)
	store := func(value *pcf.Value[string], text string) changes {
		undo := changes{keep(value)}
		value.Value = text
		return undo
	}
	onOff := func(label string, value *pcf.Value[string]) Field {
		if value.Value != "true" && value.Value != "false" {
			return unknownField(label, FieldSwitch, value.Value)
		}
		return Field{
			Label: label, Kind: FieldSwitch, Value: FieldValue{On: value.Value == "true"},
			set: func(v FieldValue) (changes, error) { return store(value, strconv.FormatBool(v.On)), nil },
		}
	}
	date := func(label string, value *pcf.Value[string]) Field {
		const form = "2006-01-02"
		old, ok := storedTime(pageDate, value.Value)
		if !ok {
			return unknownField(label, FieldDate, value.Value)
		}
		return Field{
			Label: label, Kind: FieldDate, Value: FieldValue{Text: old.Format(form)},
			set: func(v FieldValue) (changes, error) {
				day, err := time.Parse(form, strings.TrimSpace(v.Text))
				if err != nil {
					return nil, errors.New("a date must have the year, the month and the day, for example 2026-12-27")
				}
				if day.Equal(old) {
					return nil, nil
				}
				return store(value, day.Format(pageDate)), nil
			},
		}
	}
	at := func(label string, value *pcf.Value[string]) Field {
		old, ok := storedTime("15:04:05", value.Value)
		if !ok {
			return unknownField(label, FieldTime, value.Value)
		}
		was := old.Hour()*60 + old.Minute()
		return Field{
			Label: label, Kind: FieldTime, Value: FieldValue{Text: clockText(was)},
			set: func(v FieldValue) (changes, error) {
				minutes, err := clock(v.Text)
				if err != nil || minutes == was { // The same time keeps its seconds.
					return nil, err
				}
				return store(value, clockText(minutes)+":00"), nil
			},
		}
	}

	days, knownDays := storedDays(t.RepeatDays.Value)
	repeat := unknownField("Repeat", FieldChoice, t.RepeatRate.Value)
	rate := slices.Index(repeatRates, t.RepeatRate.Value)
	if rate >= 0 {
		repeat = Field{
			Label: "Repeat", Kind: FieldChoice, Value: FieldValue{Chosen: rate}, Options: repeatNames,
			set: func(v FieldValue) (changes, error) {
				undo := store(&t.RepeatRate, repeatRates[v.Chosen])
				first, ok := storedTime(pageDate, t.StartDate.Value)
				if v.Chosen == repeatWeekly && days == 0 && knownDays && ok { // The remote does this too.
					undo = append(undo, store(&t.RepeatDays, dayNames[(int(first.Weekday())+6)%7])...)
				}
				return undo, nil
			},
		}
	}
	start := date("Start date", &t.StartDate)
	if turn := start.set; turn != nil {
		start.set = func(v FieldValue) (changes, error) {
			undo, err := turn(v)
			first, ok := storedTime(pageDate, t.StartDate.Value)
			if last, known := storedTime(pageDate, t.EndDate.Value); len(undo) > 0 && t.EndDateUsed.Value == "true" && ok && known && last.Before(first) {
				undo = append(undo, store(&t.EndDate, t.StartDate.Value)...)
			}
			return undo, err
		}
	}
	fields := []Field{
		onOff("Active", &t.Active), start, at("Start time", &t.StartTime), at("End time", &t.StopTime), repeat,
	}
	if rate != repeatNever && rate != repeatDaily {
		on := unknownField("Days", FieldDays, t.RepeatDays.Value)
		if knownDays {
			on = Field{
				Label: "Days", Kind: FieldDays, Value: FieldValue{Days: days},
				set: func(v FieldValue) (changes, error) { return store(&t.RepeatDays, dayText(v.Days)), nil },
			}
		}
		fields = append(fields, on)
	}
	if rate != repeatNever {
		used := onOff("Has a last day", &t.EndDateUsed)
		if turn := used.set; turn != nil {
			used.set = func(v FieldValue) (changes, error) {
				undo, err := turn(v)
				first, ok := storedTime(pageDate, t.StartDate.Value)
				if last, known := storedTime(pageDate, t.EndDate.Value); v.On && ok && known && last.Before(first) {
					undo = append(undo, store(&t.EndDate, t.StartDate.Value)...) // Else, the timer never runs.
				}
				return undo, err
			}
		}
		last := date("Last day", &t.EndDate)
		if turn := last.set; turn != nil {
			last.set = func(v FieldValue) (changes, error) {
				undo, err := turn(v)
				first, ok := storedTime(pageDate, t.StartDate.Value)
				if day, known := storedTime(pageDate, t.EndDate.Value); len(undo) > 0 && ok && known && day.Before(first) {
					undo.back()
					return nil, errors.New("the last day must not be before the start date")
				}
				return undo, err
			}
		}
		fields = append(fields, used, last)
	}
	return fields
}
