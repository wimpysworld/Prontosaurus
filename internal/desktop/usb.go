package desktop

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/classic"
	"github.com/wimpysworld/Prontosaurus/internal/ng"
	"github.com/wimpysworld/Prontosaurus/internal/session"
)

// usbModels are the remotes that the USB code is made for.
const usbModels = "TSU3000, TSU3500, TSU7000, TSU7500, RU950, RU960, RU980 and RU990"

// usbHere tells whether Prontosaurus can reach a USB remote on this system.
const usbHere = runtime.GOOS == "linux"

func (v *link) identifies() bool { return !v.backup && v.send == sendNothing }

// places returns what the person can choose: the serial ports, and for Identify
// the USB remotes before them.
func (v *link) places() []classic.Port {
	if !v.identifies() {
		return v.ports
	}
	var all []classic.Port
	for _, d := range v.remotes {
		all = append(all, classic.Port{Path: d.Path, Name: d.Name})
	}
	return append(all, v.ports...)
}

// remote returns the chosen USB remote, or nil when the path is not one.
func (v *link) remote() *ng.Device {
	at := slices.IndexFunc(v.remotes, func(d ng.Device) bool { return d.Path == strings.TrimSpace(v.port) })
	if at < 0 {
		return nil
	}
	return &v.remotes[at]
}

// tellsUSB reports whether Back Up must say why a connected USB remote is not in
// its list.
func (v *link) tellsUSB() bool { return v.backup && v.send == sendNothing && len(v.remotes) > 0 }

// identifyUSB opens a USB remote and asks for its identity.
func identifyUSB(ctx context.Context, d ng.Device, log *session.Log) (*ng.Identity, error) {
	r, err := ng.Open(d, log)
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	return r.Identify(ctx)
}

// usbOutcome returns what the dialog shows after Identify of a USB remote.
func usbOutcome(d ng.Device, id *ng.Identity, err error) linkOutcome {
	if err == nil {
		return linkOutcome{
			title: "A Pronto NG remote answered on " + d.Path + ".",
			text:  "This is experimental, and nobody has tested it with a real remote yet. Save the log and send it with a report, so that we can check the replies.",
			facts: usbFacts(id),
		}
	}
	o := linkOutcome{level: 2, detail: err.Error()}
	var other *ng.DescriptorError
	switch {
	case errors.Is(err, ng.ErrPermission):
		o.title = "You do not have permission to use " + d.Path + "."
		o.text = "This computer needs the udev rule of Prontosaurus. The packages for Debian, Fedora and Arch Linux install it. When the rule is there, connect the remote again. For NixOS and Flatpak, read the page Connect-a-Remote of the wiki:"
		o.command = "github.com/wimpysworld/Prontosaurus/wiki/Connect-a-Remote" // Short, so that it fits.
	case errors.Is(err, ng.ErrBusy):
		o.title = "Another program uses " + d.Path + "."
		o.text = "Close the other program, then try again. A virtual machine or another Pronto editor can hold the remote."
	case errors.Is(err, ng.ErrGone):
		o.title = "The remote is not connected now."
		o.text = "Connect the remote, press Try Again, and choose it from the list."
	case errors.Is(err, ng.ErrNoAnswer):
		o.title = "The remote did not answer."
		o.text = "Check that the remote is on. Disconnect its USB cable, connect it again, then try again."
	case errors.Is(err, ng.ErrLost):
		o.title = "The remote went away during the work."
		o.text = "The USB cable came loose. Connect it again, then try again."
	case errors.As(err, &other):
		o.title = "Prontosaurus does not know the USB connection of this remote."
		o.text = "Nothing was sent to the remote. Save the log and send it with your report."
	default:
		o.title = "Prontosaurus cannot identify the remote."
		o.text = "Try again. If it fails again, save the log and send it with your report."
	}
	return o
}

func usbFacts(id *ng.Identity) [][2]string {
	const unknown = "Not known. The log has the reply."
	battery, size := unknown, unknown
	if id.Battery >= 0 {
		battery = strconv.Itoa(id.Battery) + " (nobody knows the scale)"
	}
	if id.Size >= 0 {
		size = sizeText(id.Size)
	}
	facts := [][2]string{{"Model", id.Model}, {"Battery number", battery}, {"Configuration size", size}}
	if id.Family == ng.Colour && id.Size >= 0 {
		facts = append(facts, [2]string{"Start address", fmt.Sprintf("0x%08x", id.Start)})
	}
	return facts
}
