package ng

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

const (
	// eraseUnit is the smallest area that the remote erases, from the start of the
	// memory. It does not check the address or the size.
	eraseUnit = 0x20000
	maxErase  = 0x80000 // In one frameErase.
	// eraseLimit keeps each erase in the NAND flash, which ends at 0x2000000. The
	// NOR flash after it also holds the infrared database.
	eraseLimit = 127 * eraseUnit
	maxWrite   = 4000   // The most data in one frameWrite.
	maxSum     = 0xfffc // The most data for one frameSum.
	// maxFile is our limit, so that a write never needs the NOR flash.
	maxFile = 16_000_000
	// chainEnd is the FF that the remote needs after the configuration. It hangs at
	// each start when zeros of an older configuration are there.
	chainEnd = 4

	// configName is the data of frameFinish. The remote needs the NUL.
	configName = "CF\x00"

	// markAt is the place in the header where the remote marks a configuration as
	// valid. A file from Backup has this mark. We send markNone, because the remote
	// would else accept an incomplete write.
	markAt         = 0x37
	markNone  byte = 0xff
	markValid byte = 0xfd

	leastData = 0x90 // The header, the root record and the version record.

	// writePause is the longest pause in the write mode. The remote leaves the mode
	// after 2 s, and a frame during its restart can hang it.
	writePause = 1500 * time.Millisecond
	// startTime is the longest wait for the start of the application. The emulated
	// remote needed 4.7 s.
	startTime = 12 * time.Second
	// startRest is without a command after the start. With 1 s, a real RU980 was
	// slow to answer the first command, and then kept each command back.
	startRest = 5 * time.Second
)

// writeStarts are the known addresses of the configuration. The boot loader reports
// the start 0, and there an erase aims at the boot loader itself.
var writeStarts = []uint32{0x01000000, 0x01004000}

// writeMode permits the frames and the command of a write. Only Restore and Rescue
// change it. The zero value permits nothing.
type writeMode struct {
	allowed    bool  // To send parkDown or dlcf.
	start, end int64 // The addresses that a frame can erase, write or check.
	last       time.Time

	// The packed block of a grey remote, and how much of it went out.
	block []byte
	sent  int
}

// permits checks each address and size, because the remote does not.
func (w writeMode) permits(number byte, data []byte) bool {
	switch {
	case w.end == 0:
		return false
	case number == frameErase && len(data) == 8:
		return w.holds(data, int64(binary.LittleEndian.Uint32(data[4:])), maxErase)
	case number == frameWrite && len(data) > 4:
		return w.holds(data, int64(len(data)-4), maxWrite)
	case number == frameSum && len(data) == 8:
		return w.holds(data, int64(binary.LittleEndian.Uint32(data[4:])), maxSum)
	case number == frameSum:
		return len(data) == 0
	case number == frameFinish:
		return string(data) == configName
	}
	return false
}

func (w writeMode) holds(data []byte, size, most int64) bool {
	address := int64(binary.LittleEndian.Uint32(data))
	return size >= 1 && size <= most && address >= w.start && address+size <= w.end
}

// checkColour refuses data that is not a complete configuration of a colour remote.
// The remote checks only a part of this, and wrong sizes make it report a wrong
// size of its own.
func checkColour(id *Identity, data []byte) error {
	if knownForm(data, Grey) {
		return ErrFamily
	}
	damaged := func(part string) error { return fmt.Errorf("ng: %w: %s", ErrData, part) }
	if !knownForm(data, Colour) || len(data) < leastData {
		return damaged("it has no complete header")
	}
	if len(data) > maxFile || int64(len(data)+chainEnd) > id.Largest {
		return ErrTooLarge
	}
	if sum(data[:7]) != data[7] || !bytes.Equal(data[8:15], []byte("CF1\xff\xff\xff\xff")) || sum(data[8:15]) != data[15] {
		return damaged("the name in its header is not correct")
	}
	total := uint16(0)
	for _, b := range data[:0x35] {
		total += uint16(b)
	}
	if binary.LittleEndian.Uint16(data[0x35:]) != total {
		return damaged("the check sum of its header is not correct")
	}
	size := func(at int) int { return int(binary.LittleEndian.Uint32(data[at:])) }
	if data[0x2c] != headColour || size(0x2d) != len(data) || size(0x72) != len(data)-headColour || size(0x8c) != len(data)-headColour {
		return damaged("a size in it is not the size of the file")
	}
	if !bytes.HasPrefix(data[headColour:], []byte("PCCF")) || data[headColour+9] != 3 {
		return damaged("its first record is not correct")
	}
	return nil
}

// writeColour is the write of a driver.
func (r *Remote) writeColour(ctx context.Context, id *Identity, data []byte, progress func(s Stage, done, total int)) ([]byte, error) {
	sent := bytes.Clone(data)
	sent[markAt] = markNone
	want := bytes.Clone(data)
	want[markAt] = markValid

	known, err := id.mayWrite()
	if err != nil {
		return nil, err
	}
	r.write.allowed = true
	if err := r.park(ctx, parkDown); err != nil {
		return nil, err
	}
	start, err := r.writeStart(ctx, known)
	if err != nil {
		return nil, err
	}
	// An empty remote can report another start than the one that it uses next.
	if id.Size > 0 && start != id.Start {
		return nil, errors.New("the remote reports two addresses for its configuration")
	}
	// The old configuration must go completely, because the remote reads what
	// follows the new one.
	r.write.start, r.write.end = start, start+min(max(int64(len(sent)+chainEnd), id.Size), eraseLimit)
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// From here on, a stop would leave the remote without a configuration.
	ctx = context.WithoutCancel(ctx)
	failed := r.programColour(ctx, sent, progress)
	if errors.Is(failed, ErrLost) {
		return nil, &UncertainError{Err: failed}
	}
	progress(Restarting, 0, 0)
	began := r.awaitStart(ctx)
	// A remote that goes away at its restart cannot report its start. The
	// comparison then tells whether it accepted the data.
	if failed == nil && (began == nil || errors.Is(began, ErrLost)) {
		return want, nil
	}
	if failed == nil {
		failed = began
	}
	return nil, &UncertainError{Err: failed, Silent: errors.Is(began, ErrNoAnswer)}
}

// writeStart sends the first frame, and returns the address of the configuration.
// Before a write, it must come immediately before the first erase, on the same
// device. The build keeps the erase from each remote that is not one of known, also
// in Rescue.
func (r *Remote) writeStart(ctx context.Context, known ...Restorable) (int64, error) {
	var loaders []uint32
	for _, one := range known {
		loaders = append(loaders, one.loader)
	}
	found, err := r.contact(ctx, loaders...)
	if err != nil {
		return 0, err
	}
	r.write.last = time.Now()
	if !slices.ContainsFunc(known, func(one Restorable) bool {
		return one.loader == found.loader && slices.Contains(one.builds, found.build)
	}) {
		return 0, &VersionError{found.build}
	}
	// The size depends on the infrared database: 0x1c20000 bytes on a real remote,
	// and 0x1d00000 when its firmware finds none.
	if found.size < eraseLimit || !slices.Contains(writeStarts, found.start) {
		return 0, fmt.Errorf("the remote reports the memory %#x of %#x bytes, which is not the known one", found.start, found.size)
	}
	return int64(found.start), nil
}

// step sends a frame of the write mode. It never sends a frame again.
func (r *Remote) step(ctx context.Context, number byte, request []byte) ([]byte, error) {
	longest := writePause
	if r.family == Grey {
		longest = greyPause
		if err := pause(ctx, greyGap); err != nil {
			return nil, err
		}
	}
	// This computer can also stop in the pause above.
	if time.Since(r.write.last) > longest {
		return nil, errors.New("this computer paused too long during the write")
	}
	data, err := r.exchange(ctx, number, request)
	r.write.last = time.Now()
	return data, err
}

// eraseColour erases all that r.write permits.
func (r *Remote) eraseColour(ctx context.Context, erased func(done, total int)) error {
	for at := r.write.start; at < r.write.end; {
		size := min(r.write.end-at, maxErase)
		reply, err := r.step(ctx, frameErase, number32(number32(nil, at), size))
		if err == nil && len(reply) > 0 {
			err = errLength
		}
		if err != nil {
			return fmt.Errorf("after an erase of %d bytes: %w", at-r.write.start, err)
		}
		at += size
		erased(int(at-r.write.start), int(r.write.end-r.write.start))
	}
	r.log.Add("frames %02X erased %d bytes from %#x", frameErase, r.write.end-r.write.start, r.write.start)
	return nil
}

// programColour erases the old configuration, sends the data, and lets the remote
// mark it as valid only when the check sum is correct.
func (r *Remote) programColour(ctx context.Context, data []byte, progress func(s Stage, done, total int)) error {
	progress(Erasing, 0, 0)
	if err := r.eraseColour(ctx, func(done, total int) { progress(Erasing, done, total) }); err != nil {
		return err
	}
	progress(Sending, 0, len(data))
	for done := 0; done < len(data); {
		count := min(len(data)-done, maxWrite)
		if (frameHead+4+count+2)%bulkPacket == 0 {
			count-- // The next frame gets the byte. See sendFrame.
		}
		request := append(number32(nil, r.write.start+int64(done)), data[done:done+count]...)
		if _, err := r.step(ctx, frameWrite, request); err != nil {
			return fmt.Errorf("after %d bytes: %w", done, err)
		}
		done += count
		progress(Sending, done, len(data))
	}
	r.log.Add("frames %02X sent %d bytes", frameWrite, len(data))
	if err := r.checkSum(ctx, data, 0, crc16); err != nil {
		return err
	}
	if _, err := r.step(ctx, frameFinish, []byte(configName)); err != nil {
		return err
	}
	r.log.Add("the remote accepts the configuration")
	return nil
}

// checkSum compares the check sum of what the remote holds with that of the data.
// The remote does not check the sum of a frame, so only this finds a damaged one. The
// last bytes, as many as tail tells, go in pairs, because 16 bits show each change of
// two bytes but not each change of four.
func (r *Remote) checkSum(ctx context.Context, data []byte, tail int, crc func(uint16, byte) uint16) error {
	want := uint16(0xffff)
	next := func(to int) int {
		if rest := len(data) - tail; to < rest {
			return min(to+maxSum, rest)
		}
		return min(to+2, len(data))
	}
	// The frame without data sets the sum back. Then it runs on from part to part.
	for from, to := 0, 0; ; from, to = to, next(to) {
		var request []byte
		if to > 0 {
			request = number32(number32(nil, r.write.start+int64(from)), int64(to-from))
		}
		for _, b := range data[from:to] {
			want = crc(want, b)
		}
		reply, err := r.step(ctx, frameSum, request)
		if err != nil {
			return fmt.Errorf("the check of %d bytes: %w", to, err)
		}
		if len(reply) != 5 || reply[0] != 0 || binary.LittleEndian.Uint16(reply[1:]) != want {
			return fmt.Errorf("the check sum of the remote is not correct after %d bytes", to)
		}
		if to == len(data) {
			r.log.Add("the check sum of the remote is correct")
			return nil
		}
	}
}

// readBackColour is the read of a driver.
func (r *Remote) readBackColour(ctx context.Context, size int, received func(done int)) ([]byte, error) {
	if err := r.park(ctx, parkUp); err != nil {
		return nil, err
	}
	// The address of an empty remote can change with its first configuration.
	start, err := r.writeStart(ctx, known(Colour)...)
	if err != nil {
		return nil, err
	}
	return r.readColour(ctx, start, size, received)
}

// crc16 adds a byte to a CRC-CCITT with the low bit first.
func crc16(crc uint16, b byte) uint16 {
	crc ^= uint16(b)
	for range 8 {
		if crc&1 != 0 {
			crc = crc>>1 ^ 0x8408
		} else {
			crc >>= 1
		}
	}
	return crc
}

// awaitStart waits until the application of the remote started, and sends nothing,
// because a command during the start can hang the remote until it loses its power.
// The error is ErrNoAnswer without a report, and ErrLost when the device went away.
func (r *Remote) awaitStart(ctx context.Context) error {
	var text []byte
	for deadline := time.Now().Add(startTime); ; {
		left := time.Until(deadline)
		if left <= 0 {
			return fmt.Errorf("the remote did not report its start: %w", ErrNoAnswer)
		}
		part, err := r.stream.read(min(left, pollTime))
		if err != nil {
			r.log.Add("the read failed during the restart: %v", err)
			// It can come back as a new device long before its application starts.
			return errors.Join(err, pause(ctx, time.Until(deadline)))
		}
		text = append(text, part...)
		good := strings.Contains(string(text), "Device Started - OK")
		if !good && !strings.Contains(string(text), "Device Started - NOK") {
			continue
		}
		r.log.Add("the remote started, and it accepts its configuration: %t", good)
		if err := pause(ctx, startRest); err != nil || good {
			return err
		}
		return errors.New("the remote does not accept its configuration")
	}
}

// Rescue erases the start of the configuration of a colour remote that does not
// start any more. The remote must be without power before it, and then on for 20
// seconds without a command. After Rescue, the person must take the battery out
// again, and the remote then starts without a configuration.
func (r *Remote) Rescue(ctx context.Context) error {
	if r.family != Colour {
		return fmt.Errorf("ng: a remote of the %s family has no rescue", r.family)
	}
	old, err := r.receive(ctx, quietTime)
	if err != nil {
		return err
	}
	if bytes.Contains(old, []byte("Device Started")) {
		return fmt.Errorf("ng: %w", ErrStarted)
	}
	// The remote cannot tell its model and its firmware now, but its build does.
	start, err := r.writeStart(ctx, known(Colour)...)
	if err != nil {
		return fmt.Errorf("ng: the rescue did not start: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// One unit has the header. Without it, the remote does not read the rest.
	r.write.start, r.write.end = start, start+eraseUnit
	if err := r.eraseColour(context.WithoutCancel(ctx), func(int, int) {}); err != nil {
		return fmt.Errorf("ng: the rescue failed: %w", err)
	}
	return nil
}
