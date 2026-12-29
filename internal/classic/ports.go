package classic

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// Port is a serial port of the computer.
type Port struct {
	Path string
	Name string // The name of the USB adapter, or empty when the system gives none.
}

// Ports lists the serial ports, with the USB adapters first. It opens none of
// them. The serial package has a list too, but that one opens ports on Linux.
func Ports() ([]Port, error) {
	switch runtime.GOOS {
	case "linux":
		return linuxPorts("/sys/class/tty", "/dev")
	case "darwin":
		return macPorts("/dev")
	}
	return nil, nil
}

// linuxPorts reads the names of the ports from the directory sys. The ports are
// in the directory dev.
func linuxPorts(sys, dev string) ([]Port, error) {
	entries, err := os.ReadDir(sys)
	if err != nil {
		return nil, err
	}
	var usb, other []Port
	for _, e := range entries {
		dir := filepath.Join(sys, e.Name())
		device, err := filepath.EvalSymlinks(filepath.Join(dir, "device"))
		if err != nil {
			continue // A virtual terminal, not a port.
		}
		// Linux makes a fixed number of ttyS places. The type 0 is an empty one.
		if strings.HasPrefix(e.Name(), "ttyS") && attribute(dir, "type") == "0" {
			continue
		}
		port := Port{Path: filepath.Join(dev, e.Name())}
		if name, ok := adapterName(device); ok {
			port.Name = name
			usb = append(usb, port)
		} else {
			other = append(other, port)
		}
	}
	return append(usb, other...), nil
}

// adapterName finds the USB device that holds this directory. The result is
// false when there is none.
func adapterName(dir string) (string, bool) {
	for ; dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "idVendor")); err != nil {
			continue
		}
		maker, product := attribute(dir, "manufacturer"), attribute(dir, "product")
		if strings.HasPrefix(strings.ToLower(product), strings.ToLower(maker)) {
			return product, true
		}
		return strings.TrimSpace(maker + " " + product), true
	}
	return "", false
}

// attribute reads a file of sysfs, or returns an empty text without one.
func attribute(dir, name string) string {
	data, err := os.ReadFile(filepath.Join(dir, name)) //nolint:gosec // The system made the names.
	if err != nil {
		return ""
	}
	return strings.Join(strings.Fields(string(data)), " ")
}

// macPorts reads the names of the ports from the directory dev.
func macPorts(dev string) ([]Port, error) {
	entries, err := os.ReadDir(dev)
	if err != nil {
		return nil, err
	}
	var usb, other []Port
	for _, e := range entries {
		name, ok := strings.CutPrefix(e.Name(), "cu.")
		if !ok || strings.HasPrefix(name, "Bluetooth") || slices.Contains([]string{"debug-console", "wlan-debug"}, name) {
			continue
		}
		port := Port{Path: filepath.Join(dev, e.Name())}
		if strings.Contains(strings.ToLower(name), "usb") { // Such as usbserial and SLAB_USBtoUART.
			usb = append(usb, port)
		} else {
			other = append(other, port)
		}
	}
	return append(usb, other...), nil
}
