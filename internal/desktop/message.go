package desktop

import (
	"slices"

	"github.com/guigui-gui/guigui"

	"github.com/wimpysworld/Prontosaurus/internal/document"
)

// readOnlyNotice returns the message about a read-only file. Its title is empty
// for another file.
func (w *window) readOnlyNotice() notice {
	if reason := w.doc.ReadOnly(); reason != "" {
		return notice{
			title:  "This file is read-only.",
			text:   "Prontosaurus can show it, but cannot save changes to it. Nothing that you do here changes the file.",
			detail: document.Capital(reason) + ".",
			stays:  true,
		}
	}
	return notice{}
}

// lastingNotice returns the message that stays: the one about the preview, or
// the one about a read-only file.
func (w *window) lastingNotice() notice {
	if w.previews() {
		return notice{
			level: 3, title: "Preview.", text: "Click a button or a key. Nothing is sent.",
			button: "Stop the preview", act: w.stopPreview, stays: true,
		}
	}
	return w.readOnlyNotice()
}

// problemSource is all that the list of problems depends on.
type problemSource struct {
	file  document.ID
	edits uint64
}

// listProblems brings the list up to date. A damaged file can have thousands of
// problems. After an edit, the selected row could name another one.
func (w *window) listProblems() {
	if now := (problemSource{w.doc.File(), w.doc.Edits}); w.listed != now {
		w.listed = now
		w.problems.list, w.problems.at = w.doc.Problems(), -1
	}
}

func (w *window) buildMessages(a *guigui.ChildAdder) {
	if list := &w.problems; w.showsProblems() {
		w.listProblems()
		list.ring, list.pick = w.ring, w.pickProblem
		list.close = func() { w.listOpen = false }
		a.AddWidget(list)
	}
	w.readOnly.notice, w.readOnly.ring = w.lastingNotice(), w.ring
	v := &w.banner
	v.notice, v.ring = w.notice, w.ring
	v.close = func() { w.notice = notice{} }
	for _, v := range w.banners() {
		a.AddWidget(v)
	}
}

// banners returns the message bars in view, from the top. The one that stays is
// the first, so that no message covers "Stop the preview".
func (w *window) banners() []*banner {
	var bars []*banner
	if w.lastingNotice().title != "" {
		bars = append(bars, &w.readOnly)
	}
	if w.notice.title != "" {
		bars = append(bars, &w.banner)
	}
	return bars
}

func (w *window) showsProblems() bool { return w.listOpen && !w.doc.File().IsZero() }

// pickProblem selects the item of a problem.
func (w *window) pickProblem(i int) {
	v := &w.problems
	want := v.list[i]
	v.at = -1
	if !w.settle() {
		return
	}
	w.listProblems() // An entry that lost the focus can have made an edit.
	if i >= len(v.list) || v.list[i] != want {
		if i = slices.Index(v.list, want); i < 0 {
			return
		}
	}
	v.at, w.message = i, ""
	if w.doc.SelectProblem(i) {
		w.structure.tree.reveal()
	} else if want.Place != "The file" {
		w.message = "This item is not in the tree, so Prontosaurus cannot select it."
	}
}

// hear shows in the status line what the last edit did.
func (w *window) hear() {
	if w.heard != w.doc.Edits {
		w.heard, w.message = w.doc.Edits, w.doc.Message
	}
}
