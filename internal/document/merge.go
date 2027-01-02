package document

import (
	"errors"
	"fmt"
	"path/filepath"
)

// mergeFormat is the part of format that copies devices of another file.
type mergeFormat interface {
	// cannotMerge says why no device of a file can come into this one.
	cannotMerge(from format) error
	// merge adds copies of the chosen devices to the ends of their lists. It changes
	// nothing that the other file shows or saves. On an error, the changes hold what
	// it did before it failed.
	merge(from format, chosen []ID) (first Part, summary MergeSummary, undo changes, err error)
}

// MergeSource holds a second file while the person chooses devices. It belongs to
// the document that made it. In a Professional file, an activity has the role of a
// device here.
type MergeSource struct {
	format format
	name   string
}

// MergeDevice is a device or a macro group that the person can choose.
type MergeDevice struct {
	ID       ID
	Name     string
	Macro    bool   // A macro group.
	Contents string // Such as "3 panels, 41 buttons".
}

// LeftBehind is something that the merge leaves out, or changes.
type LeftBehind struct {
	Place  string // Such as "Amplifier › Main › Radio".
	Reason string // One sentence.
	Lost   bool   // False for a note, such as another RF channel.
}

// MergeSummary tells what a merge copies and what stays behind.
type MergeSummary struct {
	Controls, Images, Codes, Links int
	Left                           []LeftBehind
}

// CanMerge says why the devices of a file cannot come into this one, or returns
// nil. Load the file for this merge only.
func (d *Document) CanMerge(c Configuration) (*MergeSource, error) {
	s := &MergeSource{format: c.format, name: filepath.Base(c.path)}
	if err := d.cannotMerge(s); err != nil {
		return nil, err
	}
	return s, nil
}

func (d *Document) cannotMerge(s *MergeSource) error {
	if d.format == nil {
		return errors.New("no file is open")
	}
	if reason := d.ReadOnly(); reason != "" {
		return fmt.Errorf("the open file is read-only, because %s", reason)
	}
	return d.format.cannotMerge(s.format)
}

// OfActivities reports whether Devices returns activities.
func (s *MergeSource) OfActivities() bool {
	_, ok := s.format.(*professional)
	return ok
}

// Devices returns what the person can choose, in the order of the tree. The home
// and system devices have special places, so they are not there.
func (s *MergeSource) Devices() []MergeDevice {
	var devices []MergeDevice
	rows := s.format.rows()
	for _, i := range mergeRows(s.format, rows) {
		r, panels := rows[i], 0
		buttons := map[ID]bool{}
		for _, p := range rows[i+1:] { // The panels of a device follow it.
			if p.Panel.IsZero() {
				break
			}
			panels++
			for _, c := range s.format.place(p.Panel) {
				if b := s.format.button(recordOf(c)); !b.IsZero() {
					buttons[b] = true
				}
			}
		}
		devices = append(devices, MergeDevice{
			ID: r.Device, Name: r.Text, Macro: r.Kind == NodeMacroGroup,
			Contents: count(panels, s.format.traits().PanelWord) + ", " + count(len(buttons), "button"),
		})
	}
	return devices
}

// mergeRows returns the indexes of the devices that a merge can copy. The start
// device of a ProntoNEO can be among the other ones.
func mergeRows(f format, rows []Row) []int {
	var devices []int
	section := ""
	for i, r := range rows {
		switch {
		case r.Kind == NodeHeading:
			section = r.Text
		case r.Kind == NodeMacroGroup, r.Kind == NodeActivity && f.rights(Part{Device: r.Device}).Copy, r.Kind == NodeDevice && section != "System" && f.rights(Part{Device: r.Device}).Copy:
			devices = append(devices, i)
		}
	}
	return devices
}

// PreviewMerge returns the summary of a merge. It makes the merge and takes it
// back, so the two cannot differ.
func (d *Document) PreviewMerge(s *MergeSource, chosen []ID) (MergeSummary, error) {
	if err := d.cannotMerge(s); err != nil {
		return MergeSummary{}, err
	}
	_, summary, undo, err := d.format.merge(s.format, chosen)
	undo.back()
	if err != nil {
		return MergeSummary{}, err
	}
	return summary, nil
}

// MergeDevices copies the chosen devices into the document as one step of the
// history, and selects the first new one.
func (d *Document) MergeDevices(s *MergeSource, chosen []ID) error {
	if err := d.cannotMerge(s); err != nil {
		return err
	}
	err := d.alter(func() (Part, changes, error) {
		first, _, undo, err := d.format.merge(s.format, chosen)
		return first, undo, err
	})
	if err == nil {
		what := count(len(chosen), "device")
		if s.OfActivities() {
			what = activities(len(chosen))
		}
		d.Message = "Merged " + what + " from " + s.name
	}
	return err
}

func activities(n int) string {
	if n == 1 {
		return "1 activity"
	}
	return fmt.Sprintf("%d activities", n)
}

func leftAction(place, text, why string) LeftBehind {
	return LeftBehind{place, fmt.Sprintf("The action “%s” stays behind, because %s.", text, why), true}
}

// channelNote tells that a device gets the RF channel of the open file. Every
// device of a file uses the same one. A channel of -1 is none.
func channelNote(place string, open, other int) LeftBehind {
	if open < 0 {
		return LeftBehind{Place: place, Reason: fmt.Sprintf("The open file has no RF channel, and this device used the channel %d, so choose a channel after the merge.", other)}
	}
	return LeftBehind{Place: place, Reason: fmt.Sprintf("This device now uses the RF channel %d of the open file.", open)}
}

var (
	errMergeColour = errors.New("one of the files is for a grey remote, and the other one is for a colour remote. Choose a file for the same kind of remote")
	errMergeNG     = errors.New("a Pronto NG file cannot go into a Classic file. Choose a Classic file")
	errMergeOld    = errors.New("a Pronto NG file of version 001.000 or 002.000 merges only with another one of the same version")
	errMergeNew    = errors.New("a Pronto NG file of version 003.001 cannot go into one of version 003.000")
	errMergeFamily = errors.New("the two files are for different kinds of remote. Choose a file for the same kind of remote")
	errMergeKeys   = errors.New("the two files are for remotes with different hard keys. Choose a file for the same remote")
	errMergePage   = errors.New("the pages of the two files have different widths, because only one of the files shows the tools bar. Choose a file with the same page width")
	errMergeNewer  = errors.New("an iPronto file of version 003.100 cannot go into one of version 003.000")
	errMergeOther  = errors.New("Prontosaurus cannot merge this kind of file yet") //nolint:staticcheck // A name.
	errMergeImport = errors.New("a Classic file can go only into a Pronto NG file of version 003.000 or 003.001")
)
