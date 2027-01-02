package desktop

import (
	"errors"
	"strings"

	"github.com/guigui-gui/guigui"

	"github.com/wimpysworld/Prontosaurus/internal/ng"
	"github.com/wimpysworld/Prontosaurus/internal/session"
	"github.com/wimpysworld/Prontosaurus/internal/sif"
)

// learnModels are the grey models, which Learn is made for.
const learnModels = "TSU3000, TSU3500, RU950 and RU960"

// askLearn opens the dialog that learns a code for the selected action.
func (w *window) askLearn() {
	if w.busy() {
		return
	}
	w.askLink(false)
	w.link.send = sendLearn
}

// startLearn lets the remote learn a code, away from the goroutine of the window.
func (w *window) startLearn() {
	v := &w.link
	chosen := v.remote()
	if v.stage != linkAsks || chosen == nil || chosen.Family != ng.Grey { // A press and a key can come in the same tick.
		return
	}
	d, ctx := *chosen, v.startUSB()
	v.hears = false
	go func() {
		log := &session.Log{}
		code, err := func() ([]byte, error) {
			r, err := ng.Open(d, log)
			if err != nil {
				return nil, err
			}
			defer func() { _ = r.Close() }()
			return r.Learn(ctx, func() { v.results <- func() { v.hears = true } })
		}()
		v.results <- func() {
			var o linkOutcome
			switch {
			case ctx.Err() != nil: // The person stopped it, so a code that came then does not count.
				if v.hears {
					o.said = "Stopped. The remote can still wait for a signal."
				}
			case err != nil:
				o = learnOutcome(d, err)
			default:
				if err = w.properties.form.steps.take(code); err != nil {
					o = learnOutcome(d, err)
				} else {
					o.said = "Learned the code."
				}
			}
			w.endLink(log, o)
		}
	}()
}

// buildLearn shows the first step of Learn.
func (v *link) buildLearn(a *guigui.ChildAdder, text linkText) {
	v.tell(a, 1, "This is experimental, and nobody has tested it with a real remote yet.",
		"The Pronto receives the signal of another remote, and Prontosaurus puts the code in the open file. The configuration in the Pronto does not change.")
	text(&v.models, "It is made for the "+learnModels+".", theme.subtle, smallText, false)
}

// learnTexts returns what the remote does now, and what the person must do.
func (v *link) learnTexts() (status, hint string) {
	switch {
	case v.halted:
		return "Stopping…", "This can take some seconds."
	case v.hears:
		return "Point the other remote at the Pronto, and press the button to learn.", "Hold the two remotes close to each other. Prontosaurus waits for one minute."
	}
	return "Waiting for the remote to answer on " + strings.TrimSpace(v.port) + "…", "Keep the cable connected."
}

// learnOutcome returns what the dialog shows when there is no code for the file.
func learnOutcome(d ng.Device, err error) linkOutcome {
	o := linkOutcome{level: 2, title: "No code was learned.", detail: err.Error()}
	switch {
	case errors.Is(err, sif.ErrToggle):
		o.title = "This file cannot hold the code."
		o.text = "The code alternates between two signals, and a Classic file holds only one. Learn the button on the Classic remote itself."
	case errors.Is(err, ng.ErrNoSignal):
		o.text = "The Pronto received no signal that it can learn. Hold the two remotes close to each other, then try again."
	case errors.Is(err, ng.ErrLearns):
		o.text = "The Pronto did not report a result. Disconnect its USB cable, connect it again, then try again. If it fails again, save the log and send it with your report."
	case o.usbFault(d, err):
	default:
		o.text = "Try again. If it fails again, save the log and send it with your report."
	}
	return o
}
