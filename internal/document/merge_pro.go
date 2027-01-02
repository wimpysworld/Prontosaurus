package document

import (
	"cmp"
	"errors"
	"fmt"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/xcf"
)

var (
	errMergeModel  = errors.New("the two Professional files are for different models. Choose a file for the same model")
	errMergeEditor = errors.New("a file of a newer version of ProntoEdit Professional cannot go into one of an older version")
	errMergePro41  = errors.New("a Professional file of version 4.1 merges only with another one of that version")
)

func (f *professional) cannotMerge(from format) error {
	other, ok := from.(*professional)
	switch {
	case !ok && ofProfessional(from):
		return errMergePro41
	case !ok:
		return errMergeFamily
	case f.file.Type != other.file.Type:
		return errMergeModel
	case !f.file.Holds(other.file):
		return errMergeEditor
	}
	return nil
}

func (f *professional) merge(from format, chosen []ID) (first Part, summary MergeSummary, undo changes, err error) {
	other := from.(*professional)
	added, undo, err := f.file.MergeActivities(other.file, chosenIn[*xcf.Activity](other, chosen))
	if err != nil || len(added.Activities) == 0 {
		return Part{}, summary, undo, err
	}
	for _, d := range added.Devices {
		summary.Left = append(summary.Left, LeftBehind{Place: label(f.name(idOf(d))), Reason: "This device comes across too, because an action uses it."})
	}
	for _, x := range added.Extenders {
		if x.HasAddress() { // Never show the address itself.
			summary.Left = append(summary.Left, LeftBehind{Place: label(x.Name.Value), Reason: "This extender comes across too, with its network address."})
		}
	}
	for _, l := range added.Left {
		names := make([]string, len(l.Where))
		for n, r := range l.Where {
			if k, ok := r.(*xcf.Key); ok {
				names[n] = professionalKeyName(k)
			} else {
				names[n] = label(other.title(ID{r}))
			}
		}
		place := strings.Join(names, " › ")
		if l.Action != nil {
			summary.Left = append(summary.Left, leftAction(place, other.actionText(l.Action).String(), l.Why))
		} else {
			summary.Left = append(summary.Left, LeftBehind{place, l.What + " stays behind, because " + l.Why + ".", true})
		}
	}

	summary.Images = added.Images
	seen := map[string]bool{} // A linked button has the actions of its key.
	actions := func(all []*xcf.Action) {
		for _, a := range all {
			switch {
			case seen[a.ID]:
			case a.Device.Target != nil:
				summary.Codes++
			case a.Activity.Target != nil:
				summary.Links++
			}
			seen[a.ID] = true
		}
	}
	var items func(all []*xcf.Item)
	items = func(all []*xcf.Item) {
		for _, i := range all {
			if i.Kind != xcf.ItemGroup {
				summary.Controls++
			}
			actions(i.Actions)
			items(i.Items)
		}
	}
	for _, a := range added.Activities {
		actions(a.Actions)
		for _, p := range a.Pages {
			items(p.Items)
		}
		for _, k := range a.Keys {
			if k.Kind == xcf.KeyFirm {
				summary.Controls++
			}
			actions(k.Actions)
		}
	}
	return Part{Device: idOf(added.Activities[0])}, summary, undo, f.full()
}

func professionalKeyName(k *xcf.Key) string {
	return cmp.Or(professionalKeys[k.KeyID.Value], fmt.Sprintf("Hard key %d", k.KeyID.Value))
}
