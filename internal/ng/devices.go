package ng

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// Family is one of the two kinds of Pronto NG remotes. Each has its own
// connection.
type Family int

const (
	Grey   Family = iota + 1 // TSU3000, TSU3500, RU950 and RU960.
	Colour                   // TSU7000, TSU7500, RU980 and RU990.
)

func (f Family) String() string {
	if f == Colour {
		return "colour"
	}
	return "grey"
}

// Device is a remote that is connected to this computer.
type Device struct {
	Path   string // The node, such as /dev/hidraw3 or /dev/bus/usb/001/007.
	Family Family
	ID     string // The USB ID, such as 0471:0225.
	Name   string // For a list.
	dir    string // Its folder in sysfs.
}

// Devices lists the connected remotes. It reads only sysfs and opens no device.
// Only Linux has a list.
func Devices() ([]Device, error) {
	if runtime.GOOS != "linux" {
		return nil, nil
	}
	return devices("/sys/bus/usb/devices", "/sys/class/hidraw")
}

// devices reads the colour remotes from the directory usb, and the grey ones
// from the directory hid.
func devices(usb, hid string) ([]Device, error) {
	var found []Device
	for _, from := range []struct {
		root string
		read func(dir string) (Device, bool)
	}{{usb, colourDevice}, {hid, greyDevice}} {
		entries, err := os.ReadDir(from.root)
		if errors.Is(err, fs.ErrNotExist) {
			continue // The kernel has no such devices.
		}
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if d, ok := from.read(filepath.Join(from.root, e.Name())); ok {
				found = append(found, d)
			}
		}
	}
	return found, nil
}

func colourDevice(dir string) (Device, bool) {
	if attribute(dir, "idVendor") != "0471" || attribute(dir, "idProduct") != "0225" {
		return Device{}, false
	}
	bus, busErr := strconv.Atoi(attribute(dir, "busnum"))
	number, numberErr := strconv.Atoi(attribute(dir, "devnum"))
	if busErr != nil || numberErr != nil {
		return Device{}, false
	}
	path := fmt.Sprintf("/dev/bus/usb/%03d/%03d", bus, number)
	return Device{path, Colour, "0471:0225", "Pronto NG with a colour screen", dir}, true
}

// greyDevice takes the ID from the name of the HID device, such as
// 0003:0471:160F.0001. The file uevent has the ID too, but also the serial
// number, which nothing here reads.
func greyDevice(dir string) (Device, bool) {
	device, err := filepath.EvalSymlinks(filepath.Join(dir, "device"))
	if err != nil {
		return Device{}, false
	}
	name, _, _ := strings.Cut(strings.ToLower(filepath.Base(device)), ".")
	id, ok := strings.CutPrefix(name, "0003:") // The bus is USB.
	if !ok || id != "0471:160f" && id != "0471:1600" {
		return Device{}, false
	}
	return Device{"/dev/" + filepath.Base(dir), Grey, id, "Pronto NG with a grey screen", dir}, true
}

// attribute reads a text file of sysfs, or returns an empty text without one.
func attribute(dir, name string) string {
	data, err := os.ReadFile(filepath.Join(dir, name)) //nolint:gosec // The system made the names.
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}
