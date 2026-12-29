package ng

import (
	"errors"
	"fmt"
	"io"
	"runtime"
	"slices"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// writeTime limits one transfer to a colour remote. Linux has its own limit for
// a grey one.
const writeTime = time.Second

// The requests of linux/hidraw.h and linux/usbdevice_fs.h. The numbers are those
// of x86 and ARM. Another processor can refuse them, and then nothing is sent.
const (
	setFeature       = 3<<30 | (1+uint(len(textMode)))<<16 | 'H'<<8 | 0x06
	claimInterface   = 2<<30 | 4<<16 | 'U'<<8 | 15
	releaseInterface = 2<<30 | 4<<16 | 'U'<<8 | 16
	bulkTransfer     = 3<<30 | uint(unsafe.Sizeof(bulk{}))<<16 | 'U'<<8 | 2
)

// bulk is struct usbdevfs_bulktransfer.
type bulk struct {
	endpoint, length, timeout uint32 // The timeout is in milliseconds.
	data                      unsafe.Pointer
}

// connect opens the node of a device after its check.
func connect(d Device, found description) (stream, error) {
	fd, err := unix.Open(d.Path, unix.O_RDWR|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, openError(d.Path, err)
	}
	// Between the check and unix.Open, another device can get the same node. When
	// the description is still the same here, the node is the device or it is gone.
	again, err := describe(d)
	if err == nil && again.String() != found.String() {
		err = ErrGone
	}
	if err != nil {
		_ = unix.Close(fd)
		return nil, err
	}
	if d.Family == Grey {
		if err = setMode(fd, textMode); err == nil {
			return &hidStream{fd}, nil
		}
	} else {
		number := uint32(found.usb.number)
		if _, err = control(fd, claimInterface, unsafe.Pointer(&number)); err == nil {
			return &bulkStream{fd, number, found.usb.endpoints[0], found.usb.endpoints[1]}, nil
		}
	}
	_ = unix.Close(fd)
	return nil, openError(d.Path, err)
}

func openError(path string, err error) error {
	switch {
	case errors.Is(err, unix.EACCES), errors.Is(err, unix.EPERM):
		err = fmt.Errorf("%w: %w", ErrPermission, err)
	case errors.Is(err, unix.EBUSY):
		err = fmt.Errorf("%w: %w", ErrBusy, err)
	case errors.Is(err, unix.ENOENT), errors.Is(err, unix.ENODEV), errors.Is(err, unix.ENXIO):
		err = fmt.Errorf("%w: %w", ErrGone, err)
	}
	return fmt.Errorf("ng: open %s: %w", path, err)
}

// streamError marks the errors that a device gives after somebody unplugs it.
func streamError(err error) error {
	for _, gone := range []error{unix.ENODEV, unix.ESHUTDOWN, unix.ENXIO, unix.EIO, unix.EPROTO} {
		if errors.Is(err, gone) {
			return fmt.Errorf("%w: %w", ErrLost, err)
		}
	}
	return err
}

// control calls ioctl, and again after a signal. A signal ends a bulk transfer
// of one packet only when the packet did not go.
func control(fd int, request uint, argument unsafe.Pointer) (int, error) {
	for {
		n, _, code := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), uintptr(request), uintptr(argument))
		switch code {
		case 0:
			return int(n), nil
		case unix.EINTR:
		default:
			return 0, code
		}
	}
}

// setMode sends a feature report to a grey remote.
func setMode(fd int, mode [5]byte) error {
	report := append([]byte{0}, mode[:]...) // The number 0 of the report comes first.
	_, err := control(fd, setFeature, unsafe.Pointer(&report[0]))
	return err
}

// hidStream is the connection to a grey remote.
type hidStream struct{ fd int }

func (s *hidStream) loaderMode() error {
	for _, mode := range loaderModes {
		if err := setMode(s.fd, mode); err != nil {
			return streamError(err)
		}
	}
	return nil
}

func (s *hidStream) write(p []byte) error {
	for part := range slices.Chunk(p, reportData) {
		report := packReport(part)
		n, err := unix.Write(s.fd, report[:])
		if err == nil && n != len(report) {
			err = io.ErrShortWrite
		}
		if err != nil {
			return streamError(err)
		}
	}
	return nil
}

func (s *hidStream) read(limit time.Duration) ([]byte, error) {
	for deadline := time.Now().Add(limit); ; {
		left := max(time.Until(deadline), 0)
		ready := []unix.PollFd{{Fd: int32(s.fd), Events: unix.POLLIN}} //nolint:gosec // A small number.
		n, err := unix.Poll(ready, int((left+time.Millisecond-1)/time.Millisecond))
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return nil, streamError(err)
		}
		if n == 0 {
			return nil, nil
		}
		if ready[0].Revents&unix.POLLIN == 0 { // Only an error or a hang-up.
			return nil, ErrLost
		}
		report := make([]byte, reportSize)
		if n, err = unix.Read(s.fd, report); err != nil {
			return nil, streamError(err)
		}
		data, err := unpackReport(report[:n])
		if err != nil || len(data) > 0 {
			return data, err
		}
		if left == 0 { // Reports without data do not extend the limit.
			return nil, nil
		}
	}
}

func (s *hidStream) close() error { return unix.Close(s.fd) }

// bulkStream is the connection to a colour remote.
type bulkStream struct {
	fd      int
	number  uint32 // Of the interface.
	out, in endpoint
}

// transfer sends or receives at most one packet. A longer one can lose data at
// its time limit, because Linux then drops the packets that came before.
func (s *bulkStream) transfer(e endpoint, p []byte, limit time.Duration) (int, error) {
	b := bulk{uint32(e.address), uint32(len(p)), uint32(max(limit.Milliseconds(), 1)), unsafe.Pointer(&p[0])} //nolint:gosec // At most one packet. The limit 0 means none.
	n, err := control(s.fd, bulkTransfer, unsafe.Pointer(&b))
	runtime.KeepAlive(p)
	return n, err
}

func (s *bulkStream) write(p []byte) error {
	if len(p) > s.out.packet {
		return fmt.Errorf("ng: a command of %d bytes does not fit in a packet of %d", len(p), s.out.packet)
	}
	n, err := s.transfer(s.out, p, writeTime)
	switch {
	case errors.Is(err, unix.ETIMEDOUT):
		return fmt.Errorf("%w: it did not take a command", ErrNoAnswer)
	case err != nil:
		return streamError(err)
	case n != len(p):
		return io.ErrShortWrite
	}
	return nil
}

func (s *bulkStream) read(limit time.Duration) ([]byte, error) {
	p := make([]byte, s.in.packet)
	for deadline := time.Now().Add(limit); ; {
		n, err := s.transfer(s.in, p, time.Until(deadline))
		if err != nil && !errors.Is(err, unix.ETIMEDOUT) {
			return nil, streamError(err)
		}
		if n > 0 {
			return p[:n], nil
		}
		if !time.Now().Before(deadline) { // An empty packet does not end the wait.
			return nil, nil
		}
	}
}

func (s *bulkStream) loaderMode() error { return nil }

func (s *bulkStream) close() error {
	_, err := control(s.fd, releaseInterface, unsafe.Pointer(&s.number))
	return errors.Join(err, unix.Close(s.fd))
}
