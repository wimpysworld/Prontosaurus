package document

import (
	"maps"
	"slices"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

func (f *classic) cannotMerge(from format) error {
	other, ok := from.(*classic)
	pages, isNG := from.(*ng)
	switch {
	case isNG && pages.file.Variant.Family() == pcf.NG:
		return errMergeNG
	case isNG, ofProfessional(from):
		return errMergeFamily
	case !ok:
		return errMergeOther
	case f.file.HasColor() != other.file.HasColor():
		return errMergeColour
	}
	return nil
}

func (f *classic) merge(from format, chosen []ID) (first Part, summary MergeSummary, undo changes, err error) {
	other := from.(*classic)
	c := &copier{made: map[any]any{}}
	// A file with the copies only, so that survey finds nothing else.
	copies := &ccf.File{}
	to, source := &copies.Header, &other.file.Header
	to.Capability = f.file.Header.Capability
	for _, list := range []struct{ from, to **ccf.Device }{{&source.FirstDevice, &to.FirstDevice}, {&source.FirstMacro, &to.FirstMacro}} {
		end := list.to
		for d := *list.from; d != nil; d = d.Next {
			if c.made[d] == nil && slices.Contains(chosen, idOf(d)) {
				*end = c.device(d)
				if first.Device.IsZero() {
					first.Device = idOf(*end)
				}
				end = &(*end).Next
			}
		}
	}
	c.link()
	found, err := survey(copies)
	if err != nil {
		return Part{}, summary, nil, err
	}

	emptied := map[*ccf.ActionList]bool{}
	for _, o := range found.lists {
		var actions []ccf.Action
		for _, a := range o.list.Actions {
			why, link := mergeLost(&a, found, f.file)
			if why != "" {
				summary.Left = append(summary.Left, leftAction(other.ownerText(o), other.actionText(&a).String(), why))
				continue
			}
			if link {
				summary.Links++
			}
			// Without its device, P1 would be an address in the other file.
			if a.IsSpecialJump() && found.home[a.Device] == nil {
				a.Device, a.P1 = nil, 0
			}
			actions = append(actions, a)
		}
		emptied[o.list] = len(actions) == 0 && len(o.list.Actions) > 0
		o.list.Actions = actions
	}
	c.detach(emptied, f.file.HasPrefix())

	for record := range found.home {
		switch record.(type) {
		case *ccf.Frame, *ccf.Button:
			summary.Controls++
		}
	}
	for _, made := range c.made {
		switch made.(type) {
		case *ccf.Icon:
			summary.Images++
		case *ccf.IRCode:
			summary.Codes++
		}
	}
	open, _ := f.file.RFChannel()
	theirs, _ := other.file.RFChannel()
	for _, start := range []*ccf.Device{to.FirstDevice, to.FirstMacro} {
		for d := start; d != nil; d = d.Next {
			if d.RFExtender != 0 && open != theirs {
				summary.Left = append(summary.Left, channelNote(label(textOf(d.Name)), int(open)-1, int(theirs)-1))
			}
		}
	}

	h := &f.file.Header
	for _, list := range []struct{ first, added **ccf.Device }{{&h.FirstDevice, &to.FirstDevice}, {&h.FirstMacro, &to.FirstMacro}} {
		if *list.added != nil {
			end := linkTo(list.first, nextDevice, nil)
			undo = append(undo, keep(end))
			*end = *list.added
		}
	}
	undo, _, err = f.settle(undo) // It gives each link the device that has its target.
	return first, summary, undo, err
}

// mergeLost says why a copied action stays behind, or returns an empty string. It
// also tells whether the action has a target. The uses are those of the copies.
func mergeLost(a *ccf.Action, copies uses, file *ccf.File) (why string, link bool) {
	var target any
	var missing bool
	switch {
	case a.IsSpecialJump():
		return "", false
	case a.Type == ccf.ActionIRCode && a.IRCode == nil:
		return "its code is not in that file", false
	case a.Type == ccf.ActionIRCode && isDatabaseCode(a.IRCode) && (a.IRCode.Prefix != nil) != file.HasPrefix():
		return "its code database belongs to another type of remote", false
	case a.Type == ccf.ActionIRCode && a.P1 == 0, a.Type == ccf.ActionDelay, a.Type == ccf.ActionBeep:
		return "", false
	case a.Type == ccf.ActionTimer:
		return "it needs a timer, and a merge does not copy timers", false
	case a.Type == ccf.ActionButtonAlias:
		target, missing = a.Button, a.Button == nil
	case a.Type == ccf.ActionJump, a.Type == ccf.ActionMarantzJump:
		target, missing = a.Panel, a.Panel == nil
	case a.Type == ccf.ActionKeyAlias:
		target, missing = a.Device, a.Device == nil || int64(a.P2) >= int64(len(file.KeyNames()))
	case a.Type == ccf.ActionDeviceAlias:
		target, missing = a.Device, a.Device == nil
	default:
		return "it can have a link that Prontosaurus does not know", false
	}
	switch {
	case missing:
		return "its target is not in that file", false
	case copies.home[target] == nil:
		return "its target is not in the devices that you merge", false
	}
	return "", true
}

// detach gives the copies their own strings, images and IR codes without a Span,
// because the encoder would take it for a place in this file. It also removes the
// lists that lost all their actions, as setActions does, and each prefix of an IR
// code when this file has no place for it.
func (c *copier) detach(emptied map[*ccf.ActionList]bool, prefixed bool) {
	text := func(s **ccf.String) { *s = once(c, *s, func(x *ccf.String) { x.Span = ccf.Span{} }) }
	icon := func(i **ccf.Icon) { *i = once(c, *i, func(x *ccf.Icon) { x.Span = ccf.Span{} }) }
	list := func(l **ccf.ActionList) {
		if emptied[*l] {
			*l = nil
		}
	}
	for _, made := range slices.Collect(maps.Values(c.made)) { // The loop adds to the map.
		switch r := made.(type) {
		case *ccf.Device:
			text(&r.Name)
			text(&r.LeftKeyName)
			text(&r.RightKeyName)
			text(&r.FarLeftKeyName)
			text(&r.FarRightKeyName)
			icon(&r.IconUnselected)
			icon(&r.IconSelected)
			list(&r.Actions)
			for i := range r.Keys {
				list(&r.Keys[i])
			}
		case *ccf.Panel:
			text(&r.Name)
		case *ccf.Frame:
			text(&r.Name)
			icon(&r.Icon)
		case *ccf.Button:
			text(&r.Name)
			text(&r.IDTag)
			for i := range r.States {
				icon(&r.States[i].Icon)
			}
			list(&r.Actions)
		case *ccf.ActionList:
			for i := range r.Actions {
				a := &r.Actions[i]
				a.IRCode = once(c, a.IRCode, func(x *ccf.IRCode) {
					x.Span = ccf.Span{}
					if !prefixed {
						x.Prefix = nil
					}
					text(&x.Name)
				})
			}
		}
	}
}
