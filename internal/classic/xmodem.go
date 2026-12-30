package classic

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// The bytes of XMODEM with a CRC, from the specification.
const (
	soh   = 0x01 // Starts a block of 128 bytes.
	stx   = 0x02 // Starts a block of 1024 bytes.
	eot   = 0x04
	ack   = 0x06
	nak   = 0x15
	can   = 0x18
	start = 'C' // Asks for blocks with a CRC.
)

const (
	// Tonto waits 30 seconds for the first block.
	startTries = 20
	// blockTime is our own limit for the next block. Tonto waits for more than 30
	// seconds.
	blockTime = 7500 * time.Millisecond
	// maxRepeats and stopTime are our own limits. No source gives one.
	maxRepeats = 10
	stopTime   = 5 * time.Second
	// maxExtra is the largest padding of the last block.
	maxExtra = 1023
	// requestTime is how long Tonto waits before it sends the first block.
	requestTime = 12 * time.Second
	sendTries   = 6 // For one block, as in Tonto.
	// checksumField is the place in the header of the offset of the checksum.
	checksumField = 40
)

// transfer is the state of one reception.
type transfer struct {
	size int // From the remote.
	data []byte
	last int  // The size of the last block.
	next byte // The number of the next block.

	// These counts are for the log.
	large, small, repeats, skipped int
}

// length finds the length without the padding. The boolean is false when the
// data is not complete.
func (t *transfer) length() (int, bool) {
	// The header holds the offset of the checksum, which ends the file. A correct
	// checksum there proves the length, but only the last block has padding. More
	// bytes than that are data that this application does not know.
	if len(t.data) >= checksumField+4 {
		end := int64(binary.BigEndian.Uint32(t.data[checksumField:]))
		if end >= checksumField+4 && end+2 <= int64(len(t.data)) && end+2 > int64(len(t.data)-t.last) &&
			ccf.CRC16(t.data[:end]) == binary.BigEndian.Uint16(t.data[end:]) {
			return int(end) + 2, true
		}
	}
	return t.size, len(t.data) >= t.size
}

// repeated reports whether a block is the last one again. The remote sends it
// again when it missed the ACK.
func (t *transfer) repeated(number byte, block []byte) bool {
	if number != t.next-1 || !bytes.HasSuffix(t.data, block) || t.repeats == maxRepeats {
		return false
	}
	t.repeats++
	return true
}

// receive reads a configuration of this size, and logs the counts.
func (r *Remote) receive(ctx context.Context, size int, progress func(done, total int)) ([]byte, error) {
	began := time.Now()
	t := &transfer{size: size, next: 1}
	err := r.receiveBlocks(ctx, t, progress)
	r.log.Add("received %d bytes in %d ms, and the remote reported %d: %d blocks of 1024, %d blocks of 128, %d repeats, %d other bytes before block 1",
		len(t.data), time.Since(began).Milliseconds(), size, t.large, t.small, t.repeats, t.skipped)
	if err != nil {
		return nil, err
	}
	length, _ := t.length()
	if length != size {
		r.log.Add("the header gives a length of %d bytes with a correct checksum", length)
	}
	return r.withChecksum(t.data[:length:length]), nil
}

// withChecksum adds the checksum that a remote leaves out. A real RU940 reports
// and sends a configuration whose header puts the checksum directly after the
// last byte, and the bytes there are not the checksum. The CRC of each block has
// already proved the data.
func (r *Remote) withChecksum(data []byte) []byte {
	if len(data) < checksumField+4 || int64(binary.BigEndian.Uint32(data[checksumField:])) != int64(len(data)) {
		return data
	}
	r.log.Add("the remote sent no correct checksum after the %d bytes, so the copy gets a computed one", len(data))
	return binary.BigEndian.AppendUint16(data, ccf.CRC16(data))
}

// receiveBlocks returns an error at the first damaged block, because Majoor
// found that the remote ignores a NAK for one.
func (r *Remote) receiveBlocks(ctx context.Context, t *transfer, progress func(done, total int)) error {
	first, err := r.startTransfer(ctx, t)
	for ; err == nil; first, err = r.readByte(ctx, blockTime) {
		blockSize := 128
		switch first {
		case soh:
		case stx:
			blockSize = 1024
		case eot:
			if _, complete := t.length(); !complete {
				return fmt.Errorf("the remote sent %d of %d bytes", len(t.data), t.size)
			}
			return r.finish(ctx, t)
		case can:
			return errors.New("the remote cancelled the transfer")
		default:
			return fmt.Errorf("byte 0x%02x does not start a block", first)
		}

		number, block, err := r.readBlock(ctx, blockSize)
		if err != nil {
			return err
		}
		switch {
		case number == t.next && len(t.data)+blockSize > t.size+maxExtra:
			return fmt.Errorf("the remote sent more than %d bytes", t.size+maxExtra)
		case number == t.next:
			t.data = append(t.data, block...)
			t.last = blockSize
			t.next++
			if blockSize == 128 {
				t.small++
			} else {
				t.large++
			}
			if progress != nil {
				progress(min(len(t.data), t.size), t.size)
			}
		case !t.repeated(number, block):
			return fmt.Errorf("block %d came instead of block %d", number, t.next)
		}
		if err := r.send(ack); err != nil {
			return err
		}
	}
	return err
}

// finish confirms the end mark. Both sides do that with a NAK and a second EOT.
// All bytes are here already, so only a cancellation is an error.
func (r *Remote) finish(ctx context.Context, t *transfer) error {
	err := r.send(nak)
	for err == nil {
		var first byte
		if first, err = r.readByte(ctx, blockTime); err != nil {
			break
		}
		blockSize := 128
		switch first {
		case eot:
			if err = r.send(ack); err == nil {
				return nil
			}
			continue
		case soh:
		case stx:
			blockSize = 1024
		default:
			err = fmt.Errorf("byte 0x%02x came after the end mark", first)
			continue
		}
		number, block, blockErr := r.readBlock(ctx, blockSize)
		switch {
		case blockErr != nil:
			err = blockErr
		case t.repeated(number, block): // The NAK looked like one for the last block.
			err = r.send(ack)
		default:
			err = fmt.Errorf("block %d came after the end mark", number)
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	r.log.Add("all bytes are here, but the end has no confirmation: %v", err)
	return nil
}

// startTransfer asks for the first block and returns its first byte. It skips
// other bytes, such as an echo of the command.
func (r *Remote) startTransfer(ctx context.Context, t *transfer) (byte, error) {
	for range startTries {
		if err := r.send(start); err != nil {
			return 0, err
		}
		for {
			first, err := r.readByte(ctx, replyTime)
			if errors.Is(err, errTimeout) {
				break
			}
			if err != nil || slices.Contains([]byte{soh, stx, eot, can}, first) {
				return first, err
			}
			if t.skipped++; t.skipped > maxReply {
				return 0, fmt.Errorf("%d bytes came, but no block", t.skipped)
			}
		}
	}
	return 0, errTimeout
}

// readBlock reads the part of a block after its first byte.
func (r *Remote) readBlock(ctx context.Context, size int) (byte, []byte, error) {
	buf := make([]byte, 2+size+2)
	if err := r.read(ctx, buf, replyTime); err != nil {
		return 0, nil, err
	}
	number, block := buf[0], buf[2:2+size]
	if number^buf[1] != 0xff {
		return 0, nil, errors.New("a block number is damaged")
	}
	if ccf.CRC16(block) != binary.BigEndian.Uint16(buf[2+size:]) {
		return 0, nil, fmt.Errorf("block %d is damaged", number)
	}
	return number, block, nil
}

// sendBlocks waits for the request of the remote and sends a configuration.
// After each block it calls progress with the number of bytes.
func (r *Remote) sendBlocks(ctx context.Context, data []byte, progress func(done int)) error {
	if err := r.awaitRequest(ctx); err != nil {
		return err
	}
	size, began := len(data), time.Now()
	defer func() {
		r.log.Add("sent %d of %d bytes in %d ms", size-len(data), size, time.Since(began).Milliseconds())
	}()
	for number := byte(1); len(data) > 0; number++ {
		kind, blockSize := byte(stx), 1024
		if len(data) < blockSize {
			kind, blockSize = soh, 128
		}
		block := make([]byte, blockSize) // Tonto also pads the last block with zeros.
		sent := copy(block, data)
		packet := slices.Concat([]byte{kind, number, ^number}, block)
		packet = binary.BigEndian.AppendUint16(packet, ccf.CRC16(block))
		if err := r.deliver(ctx, packet...); err != nil {
			return fmt.Errorf("block %d: %w", number, err)
		}
		data = data[sent:]
		progress(size - len(data))
	}
	return nil
}

// awaitRequest waits for the "C" of the remote. It skips a late answer to a wake
// signal and an echo of the command. Tonto skips all bytes, but a remote that
// does not expect blocks could read them as commands.
func (r *Remote) awaitRequest(ctx context.Context) error {
	for deadline, skipped := time.Now().Add(requestTime), 0; ; skipped++ {
		first, err := r.readByte(ctx, time.Until(deadline))
		switch {
		case err != nil:
			return fmt.Errorf("no request for the first block: %w", err)
		case first == start:
			r.log.Add("the remote asks for the first block, after %d other bytes", skipped)
			return nil
		case !strings.ContainsRune(answers+"dl ccf\r\n", rune(first)):
			return fmt.Errorf("byte 0x%02x came instead of a request for the first block", first)
		}
	}
}

// deliver sends a block or an EOT until the remote confirms it. It sends again
// only after a NAK, because no source says how the remote treats a block that it
// has already accepted.
func (r *Remote) deliver(ctx context.Context, packet ...byte) error {
	for range sendTries {
		if err := r.send(packet...); err != nil {
			return err
		}
		deadline := time.Now().Add(blockTime)
		reply, err := r.readByte(ctx, blockTime)
		for err == nil && reply == start {
			// The remote can ask again before it sees the first block. Majoor also
			// saw this byte in the place of an ACK, but it does not prove one.
			r.log.Add("skip a request that came as a reply")
			reply, err = r.readByte(ctx, time.Until(deadline))
		}
		switch {
		case err != nil:
			return err
		case reply == ack:
			return nil
		case reply == can:
			return errors.New("the remote cancelled the transfer")
		case reply != nak:
			return fmt.Errorf("the reply 0x%02x is not valid", reply)
		}
		if len(packet) > 1 { // The remote always refuses the first EOT.
			r.log.Add("the remote refused block %d", packet[1])
		}
	}
	return fmt.Errorf("the remote refused it %d times", sendTries)
}

// abort cancels a transfer and discards input until the remote is silent, as
// Tonto does. It ignores errors, because the transfer has failed already.
func (r *Remote) abort() {
	if r.send(can, can, can, can, can) != nil {
		return
	}
	discarded := 0
	defer func() { r.log.Add("cancelled the transfer and discarded %d bytes", discarded) }()
	buf := make([]byte, 1024)
	silent := time.Now().Add(replyTime)
	for stop := time.Now().Add(stopTime); time.Now().Before(stop); {
		n, err := r.port.Read(buf)
		if err != nil {
			return
		}
		discarded += n
		if n > 0 {
			silent = time.Now().Add(replyTime)
		} else if time.Now().After(silent) {
			return
		}
	}
}
