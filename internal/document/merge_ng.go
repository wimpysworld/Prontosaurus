package document

import (
	"slices"
	"strconv"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

func (f *ng) cannotMerge(from format) error {
	_, old := from.(*classic)
	other, ok := from.(*ng)
	switch {
	case f.pro41() != (ok && other.pro41()) && ofProfessional(f) && ofProfessional(from):
		return errMergePro41
	case ofProfessional(f) != ofProfessional(from):
		return errMergeFamily
	case !old && !ok:
		return errMergeOther
	case f.pro41():
		if f.file.Variant.Type != other.file.Variant.Type {
			return errMergeModel
		}
		return nil
	case old && f.neo(), !old && f.file.Variant.Family() != other.file.Variant.Family():
		return errMergeFamily
	case f.neo():
		return f.cannotMergeNEO(other)
	}
	const version3, newest = "003.000", "003.001"
	to := f.file.Variant
	if old {
		if to.Version != version3 && to.Version != newest {
			return errMergeImport
		}
		return nil
	}
	source := other.file.Variant
	switch {
	case to.Grey() != source.Grey():
		return errMergeColour
	case to.Version != source.Version && min(to.Version, source.Version) < version3:
		return errMergeOld
	case to.Version < version3 && to.Type != source.Type:
		return errMergeKeys
	case source.Version == newest && to.Version != newest:
		return errMergeNew
	}
	return nil
}

// cannotMergeNEO is cannotMerge for two files of one family.
func (f *ng) cannotMergeNEO(from *ng) error {
	to, source := f.file.Variant, from.file.Variant
	// The TSU500 and the RU930 have the same keys and screen, but not the same codes.
	alike := func(v pcf.Variant) bool { return v.Type == "000" || v.Type == "002" }
	switch {
	case to.Type != source.Type && (!alike(to) || !alike(source)):
		return errMergeKeys
	case f.file.PageSize() != from.file.PageSize():
		return errMergePage
	case to.Version < source.Version: // The newer one has more elements.
		return errMergeNewer
	}
	return nil
}

func (f *ng) merge(from format, chosen []ID) (first Part, summary MergeSummary, undo changes, err error) {
	if other, ok := from.(*classic); ok {
		return f.importClassic(other, chosenIn[*ccf.Device](other, chosen))
	}
	other := from.(*ng)
	devices := chosenIn[*pcf.Device](other, chosen)
	channel, images, items, keys := f.channel(), len(f.file.Bitmaps), len(f.file.Items), len(f.file.Keys)
	added, left, undo, err := f.file.MergeDevices(other.file, devices)
	if err != nil || len(added) == 0 {
		return Part{}, summary, undo, err
	}

	for _, l := range left {
		names := make([]string, len(l.Where))
		for n, r := range l.Where {
			if k, ok := r.(*pcf.Key); ok {
				names[n] = other.hardKey(k).Text()
			} else {
				names[n] = label(other.title(ID{r}))
			}
		}
		place := strings.Join(names, " › ")
		if l.Action != nil {
			summary.Left = append(summary.Left, leftAction(place, other.pageActionText(l.Action).String(), l.Why))
		} else {
			summary.Left = append(summary.Left, LeftBehind{place, l.What + " stays behind, because " + l.Why + ".", true})
		}
	}
	summary.Images, summary.Controls = len(f.file.Bitmaps)-images, len(f.file.Items)-items
	seen := map[*pcf.Action]bool{}
	add := func(list pageList) {
		for _, r := range pageSteps(idOf(&list)) {
			switch a := r.Target; {
			case seen[a]:
			case a.SendsCode():
				summary.Codes++
			case a.Device.Target != nil:
				summary.Links++
			}
			seen[r.Target] = true
		}
	}
	for _, i := range f.file.Items[items:] {
		add(i.ActionList)
	}
	for _, k := range f.file.Keys[keys:] {
		add(k.ActionList)
	}
	for _, d := range added {
		add(d.ActionList)
		s := d.Settings.Target
		if s != nil && s.HasNetX() { // Never show the address itself.
			summary.Left = append(summary.Left, LeftBehind{Place: spell(labelOf(d.Name)), Reason: "This device comes across with the network address of its extender."})
		}
		if channel < 0 || !usesRadio(s) {
			continue
		}
		if theirs := hexIndex(s.Channel.Value, channelCount); theirs != channel {
			summary.Left = append(summary.Left, channelNote(spell(labelOf(d.Name)), channel, theirs))
			s.Channel.Value = strconv.Itoa(channel) // The settings are new, so no undo needs the old value.
		}
	}
	return Part{Device: idOf(added[0])}, summary, undo, f.file.Full()
}

// chosenIn returns the chosen devices in the order of the tree.
func chosenIn[T any](from format, chosen []ID) []T {
	var devices []T
	rows := from.rows()
	for _, i := range mergeRows(from, rows) {
		if d := rows[i].Device; slices.Contains(chosen, d) {
			devices = append(devices, d.record.(T))
		}
	}
	return devices
}
