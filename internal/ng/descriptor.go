package ng

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
)

// DescriptorError is an error of Open: the device does not describe the
// connection that a remote of its family must have. Nothing was sent to it.
type DescriptorError struct {
	Reason string
	Found  string // What the device describes.
}

func (e *DescriptorError) Error() string {
	return fmt.Sprintf("ng: %s, but the device has %s", e.Reason, e.Found)
}

// description is what the descriptors of a device tell about its connection.
type description struct {
	usb     *usbInterface // Nil when it is not known.
	reports reportSizes   // Only of a grey remote.
	family  Family
}

func (d description) String() string {
	text := "no known USB interface"
	if d.usb != nil {
		text = fmt.Sprintf("interface %d of class 0x%02x", d.usb.number, d.usb.class)
		for _, e := range d.usb.endpoints {
			text += fmt.Sprintf(", endpoint 0x%02x %s with %d bytes", e.address, e.kind(), e.packet)
		}
	}
	if d.family == Grey {
		text += ", " + d.reports.String()
	}
	return text
}

type usbInterface struct {
	number, alternate, class byte
	endpoints                []endpoint
}

type endpoint struct {
	address, attributes byte
	packet              int // The largest packet in bytes.
}

func (e endpoint) in() bool   { return e.address&0x80 != 0 }
func (e endpoint) bulk() bool { return e.attributes&3 == 2 }

func (e endpoint) kind() string {
	kind := [...]string{"control", "isochronous", "bulk", "interrupt"}[e.attributes&3]
	if e.in() {
		return kind + " IN"
	}
	return kind + " OUT"
}

// describe reads the descriptors of a device from sysfs. The kernel has them
// already, so nothing goes to the device. When another device has the place of
// d now, it returns ErrGone.
func describe(d Device) (description, error) {
	again, ok := colourDevice(d.dir)
	if d.Family == Grey {
		again, ok = greyDevice(d.dir)
	}
	if !ok || again != d {
		return description{}, ErrGone
	}
	found := description{family: d.Family}
	if d.Family == Colour {
		found.usb = readInterface(d.dir, -1)
		return found, nil
	}
	device, err := filepath.EvalSymlinks(filepath.Join(d.dir, "device"))
	if err != nil {
		return found, ErrGone
	}
	// The HID device is in the folder of its interface, and that is in the folder
	// of the USB device.
	in := filepath.Dir(device)
	if number, err := strconv.ParseUint(attribute(in, "bInterfaceNumber"), 16, 8); err == nil {
		found.usb = readInterface(filepath.Dir(in), int(number))
	}
	data, err := os.ReadFile(filepath.Join(device, "report_descriptor")) //nolint:gosec // The system made the names.
	if err != nil {
		return found, fmt.Errorf("%w: %w", ErrGone, err)
	}
	if found.reports, err = parseReports(data); err != nil {
		return found, &DescriptorError{err.Error(), found.String()}
	}
	return found, nil
}

// check compares the descriptors with the connection that the family has.
func (d description) check() error {
	reason := ""
	switch r := d.reports; {
	case d.family == Grey:
		if r.numbered || r.input != reportSize || r.output != reportSize || r.feature < 1 || r.feature > len(textMode) {
			reason = "a grey remote has reports of 32 bytes without a number, and a feature report of at most 5 bytes"
		}
	case d.usb == nil || len(d.usb.endpoints) < 2 ||
		!d.usb.endpoints[0].bulk() || d.usb.endpoints[0].in() || !d.usb.endpoints[1].bulk() || !d.usb.endpoints[1].in() ||
		// A command must go in one packet, and the standard has no smaller ones.
		d.usb.endpoints[0].packet < 8 || d.usb.endpoints[1].packet < 8:
		reason = "the first endpoints of a colour remote are bulk OUT and bulk IN"
	}
	if reason == "" {
		return nil
	}
	return &DescriptorError{reason, d.String()}
}

// readInterface returns the interface with this number, or the first one for -1.
// It returns nil without one.
func readInterface(dir string, number int) *usbInterface {
	data, err := os.ReadFile(filepath.Join(dir, "descriptors")) //nolint:gosec // The system made the names.
	configuration, parseErr := strconv.ParseUint(attribute(dir, "bConfigurationValue"), 10, 8)
	if err != nil || parseErr != nil {
		return nil
	}
	all := parseInterfaces(data, byte(configuration))
	at := slices.IndexFunc(all, func(i usbInterface) bool {
		return i.alternate == 0 && (number < 0 || int(i.number) == number)
	})
	if at < 0 {
		return nil
	}
	return &all[at]
}

// parseInterfaces returns the interfaces of a configuration in their order. It
// returns nil for damaged descriptors.
func parseInterfaces(data []byte, configuration byte) []usbInterface {
	var all []usbInterface
	active := false
	for len(data) > 0 {
		size := int(data[0])
		if size < 2 || size > len(data) {
			return nil
		}
		d := data[:size]
		data = data[size:]
		switch kind := d[1]; {
		case kind == 2 && size >= 9:
			active = d[5] == configuration
		case !active:
		case kind == 4 && size >= 9:
			all = append(all, usbInterface{number: d[2], alternate: d[3], class: d[5]})
		case kind == 5 && size >= 7 && len(all) > 0:
			last := &all[len(all)-1]
			last.endpoints = append(last.endpoints, endpoint{d[2], d[3], int(binary.LittleEndian.Uint16(d[4:]) & 0x7ff)})
		}
	}
	return all
}

// reportSizes are the sizes of the HID reports in bytes.
type reportSizes struct {
	numbered               bool // The reports have an ID.
	input, output, feature int
}

func (r reportSizes) String() string {
	number := "without a number"
	if r.numbered {
		number = "with a number"
	}
	return fmt.Sprintf("reports %s: input %d, output %d, feature %d bytes", number, r.input, r.output, r.feature)
}

// parseReports adds up the fields of a HID report descriptor.
func parseReports(data []byte) (reportSizes, error) {
	type fields struct{ size, count int } // In bits, and the number of fields.
	var now fields
	var stack []fields
	var r reportSizes
	var input, output, feature int
	for len(data) > 0 {
		prefix := data[0]
		size := int(prefix & 3)
		if size == 3 {
			size = 4
		}
		if prefix == 0xfe || len(data) < 1+size {
			return r, errors.New("the HID report descriptor of a grey remote has only complete short items")
		}
		var value uint32
		for i, b := range data[1 : 1+size] {
			value |= uint32(b) << (8 * i)
		}
		data = data[1+size:]
		switch prefix &^ 3 {
		case 0x74, 0x94: // Report Size and Report Count.
			if value > 0xffff {
				return r, errors.New("a grey remote has small reports")
			}
			if prefix&^3 == 0x74 {
				now.size = int(value)
			} else {
				now.count = int(value)
			}
		case 0x84: // Report ID.
			r.numbered = true
		case 0xa4: // Push.
			stack = append(stack, now)
		case 0xb4: // Pop.
			if len(stack) == 0 {
				return r, errors.New("the HID report descriptor of a grey remote is complete")
			}
			now, stack = stack[len(stack)-1], stack[:len(stack)-1]
		case 0x80:
			input += now.size * now.count
		case 0x90:
			output += now.size * now.count
		case 0xb0:
			feature += now.size * now.count
		}
	}
	r.input, r.output, r.feature = (input+7)/8, (output+7)/8, (feature+7)/8
	return r, nil
}
