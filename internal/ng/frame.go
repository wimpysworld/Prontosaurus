package ng

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"time"
)

// The frames of the loader that sendFrame accepts. Other numbers program the
// firmware or restart a remote, and a colour remote obeys them at all times.
const (
	frameContact byte = 0x00 // Who answers.
	frameRead    byte = 0x08 // Data of a colour remote.
	frameInfo    byte = 0x0b // The block size and the compression of a grey remote.
	framePack    byte = 0x0c // A grey remote packs a block.
	framePacked  byte = 0x0d // A part of the packed block.

	// These are only for the write mode. See writeMode.
	frameWrite byte = 0x02 // Data for the remote.
	frameSum   byte = 0x05 // The check sum of what the remote holds.

	// These are only for the write mode of a colour remote.
	frameErased byte = 0x04 // The remote sends it after frameErase.
	frameErase  byte = 0x0e
	frameFinish byte = 0x13 // The remote marks the new configuration as valid.

	// These are only for the write mode of a grey remote.
	frameLeave   byte = 0x03 // It restarts with the new configuration.
	frameSetup   byte = 0x09 // The block size and the compression.
	frameProgram byte = 0x0a // It unpacks the data of frameWrite into its flash.
)

const (
	blockSize = 0xfff0 // The most data in one block of a grey remote.
	maxPart   = 120    // The most data in one framePacked.
	maxRead   = 4000   // The most data in one frameRead.
	// bulkPacket is the size of a USB packet of a colour remote. The firmware
	// has a special case for a reply that ends with a full packet. After such a
	// reply, the next one from a real RU980 was damaged.
	bulkPacket = 64

	frameStart = 0x68
	frameEnd   = 0x16
	// frameByte alone is a refusal. Only a frame of the write mode is accepted with
	// it.
	frameByte = 0x90
	frameHead = 9 // The bytes before the data.
	// maxFrame is the most data in a reply: a frameRead with its status, address
	// and length.
	maxFrame = 7 + maxRead
)

// The errors of a reply have no bytes of it, because these can come from the
// configuration.
var (
	errFrame  = errors.New("the reply is damaged")
	errLength = errors.New("the reply does not have the expected length")
)

// permitted tells whether a remote of the family can get this frame. A remote
// does not check the lengths itself.
func (f Family) permitted(number byte, data []byte) bool {
	switch {
	case number == frameContact, f == Grey && number == frameInfo:
		return len(data) == 0
	case f == Grey && number == framePack && len(data) == 8:
		address, size := binary.LittleEndian.Uint32(data), binary.LittleEndian.Uint32(data[4:])
		return size >= 1 && size <= blockSize && address >= greyStart && address < greyStart+maxTSU
	case f == Grey && number == framePacked && len(data) == 6:
		count := binary.LittleEndian.Uint16(data[4:])
		return count >= 1 && count <= maxPart
	case f == Colour && number == frameRead && len(data) == 6:
		count := binary.LittleEndian.Uint16(data[4:])
		return count >= 1 && count <= maxRead
	}
	return false
}

// sendFrame and send are the only functions that write to a remote. It refuses
// each frame that is not permitted.
func (r *Remote) sendFrame(number byte, data []byte) error {
	writes := r.write.permits
	if r.family == Grey {
		writes = r.write.permitsGrey
	}
	if !r.family.permitted(number, data) && !writes(number, data) {
		return fmt.Errorf("ng: the frame %02X is not permitted for the %s family", number, r.family)
	}
	high, low := byte(len(data)>>8), byte(len(data)) //nolint:gosec // At most 4 + maxWrite.
	frame := append([]byte{frameStart, high, high, low, low, frameStart, 0, 0, number}, data...)
	frame = append(frame, sum(frame[6:]), frameEnd)
	if r.family == Colour && len(frame)%bulkPacket == 0 {
		// The remote would wait for the rest, because only a short packet ends a
		// transfer.
		return fmt.Errorf("ng: the frame %02X would fill its last packet", number)
	}
	return r.stream.write(frame)
}

// exchange sends a frame and returns the data of its reply. It never sends a
// frame again, because a grey remote ignores all bytes after a damaged one, and
// each byte delays its restart.
func (r *Remote) exchange(ctx context.Context, number byte, request []byte) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := r.sendFrame(number, request); err != nil {
		return nil, fmt.Errorf("frame %02X: %w", number, err)
	}
	data, err := r.receiveFrame(ctx, number)
	if err != nil {
		return nil, fmt.Errorf("frame %02X: %w", number, err)
	}
	return data, nil
}

// receiveFrame waits for the reply to the frame with this number.
func (r *Remote) receiveFrame(ctx context.Context, number byte) ([]byte, error) {
	limit := time.Second
	switch number {
	case framePack:
		limit = 5 * time.Second // The remote packs the block before it answers.
	case frameRead:
		limit = 1500 * time.Millisecond // Without a byte.
	case frameWrite, frameSum, frameFinish:
		limit = 2 * time.Second // The remote can erase and program a block before it answers.
	case frameErase:
		limit = 10 * time.Second // The remote erases 32 blocks or more.
	}
	if r.family == Grey && r.write.allowed {
		limit = greyLimit
		if number == frameContact {
			limit = greyAsk
		}
	}
	var reply []byte
	for deadline := time.Now().Add(limit); ; {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		left := time.Until(deadline)
		if left <= 0 && len(reply) == 0 {
			return nil, ErrNoAnswer
		}
		if left <= 0 {
			return nil, fmt.Errorf("the reply stopped after %d bytes", len(reply))
		}
		part, err := r.stream.read(min(left, pollTime))
		if err != nil {
			return nil, err
		}
		if len(part) == 0 {
			continue
		}
		reply = append(reply, part...)
		data, complete, err := unpackFrame(r.family, number, reply)
		if err != nil {
			return nil, fmt.Errorf("%w, after %d bytes of it", err, len(reply))
		}
		if complete {
			return data, nil
		}
		if number == frameRead {
			deadline = time.Now().Add(limit)
		}
	}
}

// unpackFrame checks a reply and returns its data. It returns false for a frame
// that has no end yet.
func unpackFrame(family Family, number byte, reply []byte) (data []byte, complete bool, err error) {
	switch number {
	case frameWrite, frameFinish, frameLeave, frameProgram:
		if len(reply) == 1 && reply[0] == frameByte {
			return nil, true, nil
		}
		return nil, false, errors.New("the remote does not accept the frame")
	case frameErase, frameSum: // The remote accepts it, and answers after the work.
		if reply[0] != frameByte {
			return nil, false, errors.New("the remote does not accept the frame")
		}
		if reply = reply[1:]; len(reply) == 0 {
			return nil, false, nil
		}
		if number == frameErase {
			number = frameErased
		}
	}
	if reply[0] == frameByte {
		return nil, false, errors.New("the remote refuses the frame")
	}
	if reply[0] != frameStart {
		return nil, false, errFrame
	}
	if len(reply) < frameHead {
		return nil, false, nil
	}
	size := int(reply[1])<<8 | int(reply[3])
	if reply[1] != reply[2] || reply[3] != reply[4] || reply[5] != frameStart ||
		reply[6] != 0x80 || reply[7] != 0 || reply[8] != number || size > maxFrame {
		return nil, false, errFrame
	}
	end := frameHead + size
	if number == frameSum && family == Grey { // Another frameByte follows.
		if len(reply) < end+3 {
			return nil, false, nil
		}
		if reply[end+2] != frameByte {
			return nil, false, errFrame
		}
		reply = slices.Delete(reply, end+2, end+3)
	}
	switch {
	case len(reply) < end+2:
		return nil, false, nil
	case len(reply) > end+2:
		return nil, false, errors.New("more data follows the reply")
	}
	summed := reply[6:end]
	if family == Colour && size >= 2 {
		summed = reply[6:frameHead] // The firmware does not add the data.
	}
	if reply[end] != sum(summed) || reply[end+1] != frameEnd {
		return nil, false, errFrame
	}
	return reply[frameHead:end], true, nil
}

func sum(data []byte) (total byte) {
	for _, b := range data {
		total += b
	}
	return total
}

// number32 and number16 append a number to the data of a frame. All callers have
// checked its range.
func number32(data []byte, n int64) []byte {
	return binary.LittleEndian.AppendUint32(data, uint32(n)) //nolint:gosec // See above.
}

func number16(data []byte, n int) []byte {
	return binary.LittleEndian.AppendUint16(data, uint16(n)) //nolint:gosec // See above.
}
