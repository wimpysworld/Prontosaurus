package document

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

// Radio is the radio setting of a device and of the file. A stored value that
// Prontosaurus does not know is one more option at the end of its list, and it
// is then the present one.
type Radio struct {
	// "Infrared", then the IDs "0" to "9" and "A" to "F". In a Professional file,
	// "No extender" and then the names of its extenders.
	Extenders []string
	Extender  int      // An index in Extenders.
	Channels  []string // "0" to "3".
	Channel   int      // An index in Channels, or -1 when the file has no channel.
	Reason    string   // Why the values cannot change, or empty.
}

const (
	extenderCount = 16
	channelCount  = 4
)

func newRadio() Radio {
	r := Radio{Extenders: []string{"Infrared"}}
	for id := range extenderCount {
		r.Extenders = append(r.Extenders, fmt.Sprintf("%X", id))
	}
	r.Channels = slices.Clone(r.Extenders[1 : channelCount+1])
	return r
}

// unknown adds an option for a stored value, and returns its index.
func unknown(options *[]string, value string) int {
	*options = append(*options, "Unknown ("+cmp.Or(value, "no value")+")")
	return len(*options) - 1
}

// radioFormat is the part of format for the radio settings.
type radioFormat interface {
	radio(device ID) (Radio, bool)
	// The index is one of a known value. A method that changes nothing returns nil.
	setRadioExtender(device ID, index int) changes
	setChannel(index int) changes
}

// Radio returns the radio setting of a device. It returns false when the remote
// has no radio, and for the macro editor.
func (d *Document) Radio(device ID) (Radio, bool) {
	if d.format == nil {
		return Radio{}, false
	}
	return d.format.radio(device)
}

// SetRadioExtender makes one device send by an extender, or infrared with 0. The
// index is one in Radio.Extenders.
func (d *Document) SetRadioExtender(device ID, index int) {
	r, ok := d.Radio(device)
	if !ok || r.Reason != "" || d.ReadOnly() != "" || index == r.Extender || index < 0 || index >= len(r.Extenders) {
		return
	}
	if undo := d.format.setRadioExtender(device, index); len(undo) > 0 {
		d.edited(d.Selection, d.Selection, undo)
		d.Message = d.said("Changed the extender of", Part{Device: device})
	}
}

// SetChannel changes the radio channel of the file, which all its devices use.
// The index is one in Radio.Channels.
func (d *Document) SetChannel(index int) {
	if d.ReadOnly() != "" || index < 0 || index >= channelCount {
		return
	}
	if undo := d.format.setChannel(index); len(undo) > 0 {
		d.edited(d.Selection, d.Selection, undo)
		d.Message = "Changed the RF channel"
	}
}

func (f *classic) radio(device ID) (Radio, bool) {
	d, ok := device.record.(*ccf.Device)
	channel, hasRadio := f.file.RFChannel()
	if !ok || !hasRadio {
		return Radio{}, false
	}
	r := newRadio()
	r.Extender, r.Channel = int(d.RFExtender), int(channel)-1
	if r.Extender > extenderCount {
		r.Extender = unknown(&r.Extenders, strconv.Itoa(r.Extender))
	}
	if channel > channelCount {
		r.Channel = unknown(&r.Channels, strconv.Itoa(int(channel)))
	}
	return r, true
}

func (f *classic) setRadioExtender(device ID, index int) changes {
	d := device.record.(*ccf.Device)
	first := d.RFExtender == 0
	h := &f.file.Header
	for _, list := range []*ccf.Device{h.FirstHome, h.FirstDevice, h.FirstMacro} {
		for o := list; o != nil; o = o.Next {
			first = first && o.RFExtender == 0
		}
	}
	undo := changes{keep(&d.RFExtender)}
	d.RFExtender = uint8(index) //nolint:gosec // SetRadioExtender limits it.
	// ProntoEdit also selects the channel 0 when the radio starts.
	if channel, _ := f.file.RFChannel(); first && channel == 0 {
		undo = append(undo, f.setChannel(0)...)
	}
	return undo
}

func (f *classic) setChannel(index int) changes {
	value := uint8(index + 1) //nolint:gosec // SetChannel limits it.
	if channel, ok := f.file.RFChannel(); !ok || channel == value {
		return nil
	}
	undo := changes{keep(&f.file.Header.ReservedTail)}
	f.file.SetRFChannel(value)
	return undo
}

// hexIndex returns a stored hexadecimal value, or -1 when it is not less than n.
func hexIndex(value string, n int) int {
	i, err := strconv.ParseUint(value, 16, 8)
	if err != nil || int(i) >= n {
		return -1
	}
	return int(i)
}

// usesRadio reports whether settings have both radio values. Real files have
// both or none.
func usesRadio(s *pcf.Settings) bool {
	return s != nil && s.Channel.Value != "" && s.Extender.Value != ""
}

// channel returns the known channel of the first device that has one, or -1.
func (f *ng) channel() int {
	for _, d := range f.file.Devices {
		if s := d.Settings.Target; usesRadio(s) {
			if i := hexIndex(s.Channel.Value, channelCount); i >= 0 {
				return i
			}
		}
	}
	return -1
}

func (f *ng) radio(device ID) (Radio, bool) {
	d, ok := device.record.(*pcf.Device)
	if !ok || f.neo() || f.pro41() {
		return Radio{}, false
	}
	r, s := newRadio(), d.Settings.Target
	switch {
	case s == nil:
		r.Extender, r.Channel = unknown(&r.Extenders, ""), f.channel()
		r.Reason = "The settings of this device are not in the file."
		return r, true
	case s.Channel.Value == "" && s.Extender.Value == "":
		r.Channel = f.channel()
		return r, true
	}
	r.Extender = hexIndex(s.Extender.Value, extenderCount) + 1
	if r.Extender == 0 || !usesRadio(s) {
		r.Extender = unknown(&r.Extenders, s.Extender.Value)
	}
	if r.Channel = hexIndex(s.Channel.Value, channelCount); r.Channel < 0 {
		r.Channel = unknown(&r.Channels, s.Channel.Value)
	}
	return r, true
}

func (f *ng) setRadioExtender(device ID, index int) changes {
	d := device.record.(*pcf.Device)
	if index == 0 {
		return f.file.SetRadio("", "", d)
	}
	channel := cmp.Or(d.Settings.Target.Channel.Value, strconv.Itoa(max(f.channel(), 0)))
	return f.file.SetRadio(channel, strconv.FormatInt(int64(index-1), 16), d)
}

func (f *ng) setChannel(index int) changes {
	var order []*pcf.Settings
	users := map[*pcf.Settings][]*pcf.Device{}
	for _, d := range f.file.Devices {
		s := d.Settings.Target
		// A device can have only one of the two values in a damaged file.
		if s == nil || s.Extender.Value == "" && s.Channel.Value == "" || hexIndex(s.Channel.Value, channelCount) == index {
			continue
		}
		if users[s] == nil {
			order = append(order, s)
		}
		users[s] = append(users[s], d)
	}
	var undo changes
	for _, s := range order {
		undo = append(undo, f.file.SetRadio(strconv.Itoa(index), s.Extender.Value, users[s]...)...)
	}
	return undo
}
