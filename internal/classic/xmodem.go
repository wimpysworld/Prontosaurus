package classic

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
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
	// blockTime is the wait for the next block, as in Tonto.
	blockTime = 7500 * time.Millisecond
	// maxRepeats and stopTime are our own limits. No source gives one.
	maxRepeats = 10
	stopTime   = 5 * time.Second
)

// receive reads a configuration of this size. It returns an error at the first
// damaged block, because Majoor found that the remote ignores a NAK for one.
func (r *Remote) receive(ctx context.Context, size int) ([]byte, error) {
	var data []byte
	next, repeats, ended := byte(1), 0, false
	first, err := r.startTransfer(ctx)
	for ; err == nil; first, err = r.readByte(ctx, blockTime) {
		blockSize := 128
		switch {
		case first == eot && !ended:
			// Both sides confirm the end with a NAK and a second EOT.
			ended = true
			if err := r.send(nak); err != nil {
				return nil, err
			}
			continue
		case first == eot && len(data) < size:
			return nil, fmt.Errorf("the remote sent %d of %d bytes", len(data), size)
		case first == eot:
			// The sources do not give the value of the padding in the last
			// block, so only the size from the remote can remove it.
			return data[:size], r.send(ack)
		case first == can:
			return nil, errors.New("the remote cancelled the transfer")
		case ended || first != soh && first != stx:
			return nil, fmt.Errorf("byte 0x%02x does not start a block", first)
		case first == stx:
			blockSize = 1024
		}

		number, block, err := r.readBlock(ctx, blockSize)
		if err != nil {
			return nil, err
		}
		switch {
		case number == next && len(data) >= size:
			return nil, fmt.Errorf("the remote sent more than %d bytes", size)
		case number == next:
			data = append(data, block...)
			next++
		case number == next-1 && bytes.HasSuffix(data, block) && repeats < maxRepeats:
			// The remote missed the ACK and sent the block again.
			repeats++
		default:
			return nil, fmt.Errorf("block %d came instead of block %d", number, next)
		}
		if err := r.send(ack); err != nil {
			return nil, err
		}
	}
	return nil, err
}

// startTransfer asks for the first block and returns its first byte.
func (r *Remote) startTransfer(ctx context.Context) (byte, error) {
	for range startTries {
		if err := r.send(start); err != nil {
			return 0, err
		}
		first, err := r.readByte(ctx, replyTime)
		if !errors.Is(err, errTimeout) {
			return first, err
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

// abort cancels a transfer and discards input until the remote is silent, as
// Tonto does. It ignores errors, because the transfer has failed already.
func (r *Remote) abort() {
	if r.send(can, can, can, can, can) != nil {
		return
	}
	buf := make([]byte, 1024)
	silent := time.Now().Add(replyTime)
	for stop := time.Now().Add(stopTime); time.Now().Before(stop); {
		n, err := r.port.Read(buf)
		if err != nil {
			return
		}
		if n > 0 {
			silent = time.Now().Add(replyTime)
		} else if time.Now().After(silent) {
			return
		}
	}
}
