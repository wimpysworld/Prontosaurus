package desktop

import (
	"errors"
	"testing"

	"github.com/wimpysworld/Prontosaurus/internal/ng"
)

// A restore that takes another remote after a restart erases a configuration that
// nobody chose. The other remote is alone in the list while the chosen one is
// still away.
func TestRestartTakesNoOtherRemote(t *testing.T) {
	chosen := ng.Device{Path: "/dev/bus/usb/001/007", Family: ng.Colour}
	other := ng.Device{Path: "/dev/bus/usb/001/008", Family: ng.Colour}
	again := ng.Device{Path: "/dev/bus/usb/001/009", Family: ng.Colour}
	seek := &seeker{chosen: chosen}
	for _, step := range []struct {
		name string
		now  []ng.Device
		want ng.Device
		err  error
	}{
		{"both", []ng.Device{other, chosen}, chosen, nil},
		{"only the other one", []ng.Device{other}, ng.Device{}, ng.ErrGone},
		{"the chosen one with a new path", []ng.Device{other, again}, ng.Device{}, errTwo},
		{"the chosen one alone", []ng.Device{again}, again, nil},
	} {
		if got, err := seek.find(step.now); got != step.want || !errors.Is(err, step.err) {
			t.Errorf("%s: got %q and %v, want %q and %v", step.name, got.Path, err, step.want.Path, step.err)
		}
	}
}

// A write that starts with a file for another model puts a configuration in the
// remote that it cannot use. A yes must not count then, and no question may come.
func TestWriteRefusesFileForAnotherModel(t *testing.T) {
	v := &link{results: make(chan func(), 1)}
	answer := make(chan linkAnswer, 1)
	answer <- linkAnswer{yes: true}
	target := ng.Target{Identity: &ng.Identity{Model: "RU980"}, Empty: true}
	_, err := v.confirmRaw(t.Context(), target, "TSU7000", answer)
	if !errors.As(err, new(*modelError)) || len(v.results) > 0 {
		t.Errorf("the error is %v, and %d questions came", err, len(v.results))
	}
}
