package desktop

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"

	"github.com/hajimehoshi/dialog"

	"github.com/wimpysworld/Prontosaurus/internal/classic"
	"github.com/wimpysworld/Prontosaurus/internal/ng"
	"github.com/wimpysworld/Prontosaurus/internal/session"
)

// usbModels are the remotes that the USB code is made for.
const usbModels = "TSU3000, TSU3500, TSU7000, TSU7500, RU950, RU960, RU980 and RU990"

// usbHere tells whether Prontosaurus can reach a USB remote on this system.
const usbHere = runtime.GOOS == "linux"

// noBackup is part of each failure of Back Up.
const noBackup = "No backup was saved."

// takesUSB reports whether the person can choose a USB remote.
func (v *link) takesUSB() bool { return usbHere && (v.send == sendNothing || v.sendsUSB()) }

// places returns what the person can choose: the serial ports, and for Identify
// and Back Up the USB remotes before them. Restore over USB takes no serial port.
func (v *link) places() []classic.Port {
	if !v.takesUSB() {
		return v.ports
	}
	var all []classic.Port
	for _, d := range v.remotes {
		all = append(all, classic.Port{Path: d.Path, Name: d.Name})
	}
	if v.sendsUSB() {
		return all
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

// warnsUSB reports whether the first step shows the warning of usbWarning.
func (v *link) warnsUSB() bool { return v.backup && v.takesUSB() && v.remote() != nil }

// usbWarning returns what a person must know before a backup of a USB remote.
func usbWarning(f ng.Family) (title, rest string) {
	if f == ng.Colour {
		return "Charge the battery first, and leave it in during the backup.",
			"The remote can repair a block of its storage during a read, as it also does in normal use. When the power fails at that moment, that block is lost."
	}
	return "The remote restarts after the backup, and its clock can lose the time.",
		"Charge the battery first, and leave it in during the backup. The read uses only commands that erase nothing."
}

// usbTexts returns what a backup of a USB remote does now, and what the person
// must know about it. The progress covers two reads.
func (v *link) usbTexts() (status, hint string) {
	const alone = "A large configuration can take many minutes. Leave the remote alone, because it does not react to its keys during the read. Keep the cable connected and the battery in."
	if v.chooses.Load() {
		return "Choose a name for the backup in the file chooser.", "The read starts after that."
	}
	if v.percent() < 0 {
		return "Waiting for the remote to answer on " + strings.TrimSpace(v.port) + "…", alone
	}
	status = "First read: copying the configuration from the remote…"
	if v.percent() >= 50 {
		status = "Second read: comparing the configuration with the first read…"
	}
	return status, fmt.Sprintf("%d of %d KiB for both reads. ", v.done.Load()>>10, (v.total.Load()+1023)>>10) + alone
}

// reachUSB opens a USB remote and does the work: a backup to file, or the
// questions of Identify when file is empty.
func reachUSB(ctx context.Context, d ng.Device, file string, log *session.Log, progress func(done, total int)) (*ng.Identity, error) {
	r, err := ng.Open(d, log)
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	if file == "" {
		return r.Identify(ctx)
	}
	return r.Backup(ctx, file, progress)
}

// workUSB identifies the remote or backs it up. Back Up first checks that the read
// can start, and then asks for the file. An outcome without a title has nothing to
// show.
func (v *link) workUSB(ctx context.Context, d ng.Device, backup bool, log *session.Log, progress func(done, total int)) linkOutcome {
	file := ""
	id, err := reachUSB(ctx, d, file, log, progress)
	if err == nil && backup {
		if err = id.CanBackUp(); err != nil {
			log.Add("the read cannot start: %v", err)
		}
	}
	if err == nil && backup && ctx.Err() == nil {
		v.chooses.Store(true)
		file, err = choose(dialog.File().Title("Back up the remote to a file").Filter("Raw Pronto NG data (*.bin)", "bin", "BIN").SetStartFile(startName(id.Model, "bin")).Save)()
		v.chooses.Store(false)
		if errors.Is(err, dialog.ErrCancelled) { // The dialog asks for the remote again.
			return linkOutcome{}
		}
		if err != nil {
			return linkOutcome{level: 2, title: "Prontosaurus cannot open the file chooser.", text: "Nothing was copied from the remote. " + noBackup, detail: err.Error()}
		}
		id, err = reachUSB(ctx, d, file, log, progress)
	}
	if ctx.Err() != nil && (err != nil || backup && file == "") && !errors.As(err, new(*ng.FormError)) {
		return linkOutcome{} // A stop is not a failure, unless a file is there.
	}
	return usbOutcome(d, backup, file, id, err)
}

// usbOutcome returns what the dialog shows after the work with a USB remote. The
// file is the backup, or empty when there is none.
func usbOutcome(d ng.Device, backup bool, file string, id *ng.Identity, err error) linkOutcome {
	if err == nil && backup {
		o := linkOutcome{
			title: "The backup is complete.",
			text:  "The file holds the raw data of the remote. Keep it in a safe place. Open makes a converted copy of it, but some configurations do not convert yet.",
			facts: append([][2]string{{"Model", id.Model}}, fileFacts(file)...),
			file:  file,
		}
		if id.Family == ng.Colour {
			o.facts = append(o.facts, startFact(id))
		} else {
			o.text += " The remote now restarts. Check its clock after that."
		}
		return o
	}
	if err == nil {
		o := linkOutcome{title: "A Pronto NG remote answered on " + d.Path + ".", facts: usbFacts(id), battery: id.Battery}
		o.level, o.text = usbReady(id)
		return o
	}
	o := linkOutcome{level: 2, detail: err.Error()}
	var other *ng.DescriptorError
	var version *ng.VersionError
	var form *ng.FormError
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
	case errors.Is(err, ng.ErrCable):
		o.title = "The USB connection of the remote needs a new start."
		o.text = "Take the USB cable out of the remote, put it in again, then try again."
	case errors.Is(err, ng.ErrNoAnswer):
		o.title = "The remote did not answer."
		o.text = "Check that the remote is on. Disconnect its USB cable, connect it again, then try again."
	case errors.Is(err, ng.ErrLost):
		o.title = "The remote went away during the work."
		o.text = "The USB cable came loose. Connect it again, then try again."
	case errors.As(err, &other):
		o.title = "Prontosaurus does not know the USB connection of this remote."
		o.text = "Nothing was sent to the remote. Save the log and send it with your report."
	case errors.As(err, &version):
		o.title = "Prontosaurus does not know the firmware of this remote."
		o.text = "On this kind of remote, Back Up works only with the firmware " + usbFirmware(d.Family) + ". The read did not start. Save the log and send it with your report."
		found := version.Version
		if found == "" {
			found = "Not known."
		}
		o.facts = [][2]string{{"Firmware", found}}
	case errors.As(err, &form):
		o.level = 1
		o.title = "Prontosaurus does not know the data of this remote."
		o.text = "The copy is in the file below, so that it cannot replace a good backup. Keep it, save the log, and send only the log with your report."
		o.facts = fileFacts(form.Path)
	case errors.Is(err, ng.ErrBattery):
		o.title = "The battery is too low, or its level is not known."
		o.text = "A backup needs battery level 2 or more of 6. Charge the remote, then try again. If it fails again, save the log and send it with your report."
	case errors.Is(err, ng.ErrWorks):
		o.title = "The remote is busy."
		o.text = "It does an action of its own. Wait until that ends, then try again."
	case errors.Is(err, ng.ErrDiffer):
		o.title = "The two reads of the remote are not the same."
		o.text = "Try again, and leave the remote alone during the read. If it fails again, save the log and send it with your report."
	case errors.Is(err, ng.ErrSave):
		o.title = "Prontosaurus cannot save the copy."
		o.text = "The disk is full, or you cannot write to this folder. Make free space or choose another folder, then try again."
	default:
		o.title = "Prontosaurus cannot identify the remote."
		if backup {
			o.title = "Prontosaurus cannot back up the remote."
		}
		o.text = "Try again. If it fails again, save the log and send it with your report."
	}
	if backup && form == nil {
		o.text = noBackup + " " + o.text // First, because a text can end with a colon.
	}
	// ErrCable comes before the read mode, so the remote shows its normal screen already.
	if errors.Is(err, ng.ErrStopped) && !errors.Is(err, ng.ErrCable) {
		o.text += " The remote returns to its normal screen by itself. Wait until it does, for at least 10 seconds, before you try again."
	}
	return o
}

// usbReady tells after Identify whether Back Up accepts the remote.
func usbReady(id *ng.Identity) (level int, text string) {
	err := id.CanBackUp()
	switch {
	case err == nil && id.Battery == ng.MinBattery:
		return 1, "Back Up accepts this remote, but the battery is at the lowest level for it. Charge the remote first."
	case err == nil:
		return 0, "Back Up accepts this remote."
	case errors.As(err, new(*ng.VersionError)):
		return 1, "Back Up does not accept this remote. It works only with the firmware " + usbFirmware(id.Family) + "."
	case errors.Is(err, ng.ErrBattery):
		return 1, "Back Up does not accept this remote now. It needs battery level 2 or more of 6. Charge the remote first."
	}
	return 1, "Back Up does not accept this remote, because the size of its configuration is not known or not possible. Save the log and send it with a report."
}

// usbFirmware returns the versions that Back Up accepts for a family.
func usbFirmware(f ng.Family) string {
	all := ng.Firmware(f)
	last := len(all) - 1
	text := strings.Join(all[:last], ", ") + " and " + all[last]
	if f == ng.Colour {
		text += ", each with the Boot version of its Philips updater"
	}
	return text
}

func usbFacts(id *ng.Identity) [][2]string {
	const unknown = "Not known. The log has the reply."
	battery, size, version := unknown, unknown, unknown
	if id.Battery >= 0 {
		battery = batteryText(id.Battery)
	}
	if id.Size >= 0 {
		size = sizeText(id.Size)
		if id.Largest > 0 {
			size += fmt.Sprintf(" of %d KiB", id.Largest>>10)
		}
	}
	if id.Firmware != "" {
		version = id.Firmware
	}
	if id.Boot != "" {
		version += ", " + id.Boot
	}
	facts := [][2]string{{"Model", id.Model}, {"Firmware", version}, {batteryFact, battery}, {"Configuration size", size}}
	if id.Made != "" {
		facts = append(facts, [2]string{"Date and time", id.Made})
	}
	if id.Family == ng.Colour && id.Size >= 0 {
		facts = append(facts, startFact(id))
	}
	return facts
}

func startFact(id *ng.Identity) [2]string {
	return [2]string{"Start address", fmt.Sprintf("0x%08x", id.Start)}
}
