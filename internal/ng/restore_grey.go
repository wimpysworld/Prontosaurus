package ng

import (
	"bytes"
	"compress/flate"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/adler32"
	"slices"
	"time"

	"github.com/wimpysworld/Prontosaurus/internal/ngdata"
)

const (
	// maxGrey leaves room for the end of the chain in the configuration memory.
	maxGrey = maxRU - chainEnd
	// greySector is the smallest area that the remote erases.
	greySector = 0x10000
	// greyBlock is the most data in one frameProgram. The remote unpacks only a
	// window of 16 KB, and in a smaller block no copy can come from farther away.
	greyBlock = 0x4000
	greyPiece = 1018 // The most data in one frameWrite.
	// greyHead is written last. Without it, the remote starts without a
	// configuration. With a part of the configuration after it, the remote can hang.
	greyHead = 42

	// greyRest is without a command before the erase. The remote can still have a
	// change of its settings to store, and the erase could make it lose them.
	greyRest = 5 * time.Second
	// greyPause is the longest pause in the write mode. After 0.4 s, the remote
	// erases the start of the configuration again and restarts.
	greyPause = 300 * time.Millisecond
	// greyAsk is between two frameContact during the erase. After the erase, the
	// remote gives up when it hears nothing for 0.4 s, and 0.5 s was too long in
	// the emulator. greyErase limits the wait, as in the Philips editor.
	greyAsk   = 250 * time.Millisecond
	greyErase = 3 * time.Minute
	// greyGap is before each frame, because the Philips editor never wrote without
	// a pause. greyLimit is the longest wait for a reply, also as in the editor.
	greyGap   = 30 * time.Millisecond
	greyLimit = 20 * time.Second
	// greyQuiet is without a byte after an error. Each byte would delay the
	// restart of the remote.
	greyQuiet = 3 * time.Second
)

// permitsGrey is permits for a grey remote. The data of frameWrite can only be the
// next part of the block that load made.
func (w writeMode) permitsGrey(number byte, data []byte) bool {
	switch {
	case w.end == 0:
		return false
	case number == frameSetup:
		return bytes.Equal(data, make([]byte, 8))
	case number == frameWrite && len(data) > 4:
		return len(data) <= 4+greyPiece && binary.LittleEndian.Uint32(data) == uint32(w.sent) && //nolint:gosec // Less than a block.
			bytes.HasPrefix(w.block[w.sent:], data[4:])
	case number == frameProgram:
		return len(data) == 0 && w.sent > 0 && w.sent == len(w.block)
	case number == frameSum && len(data) == 8:
		return w.holds(data, int64(binary.LittleEndian.Uint32(data[4:])), maxSum)
	case number == frameSum, number == frameLeave:
		return len(data) == 0
	}
	return false
}

// load packs the next block. It is the only place that sets an address for
// frameProgram, and the remote does not check it.
func (w *writeMode) load(address int64, content []byte) error {
	if address < w.start || address+int64(len(content)) > w.end || len(content) > greyBlock {
		return errors.New("a block is outside of the configuration")
	}
	// The remote refuses the header of compress/zlib, which tells a window of 32 KB.
	packed := bytes.NewBuffer([]byte{0x68, 0x81})
	z, err := flate.NewWriter(packed, flate.DefaultCompression)
	if err != nil {
		return err
	}
	if _, err := z.Write(content); err != nil {
		return err
	}
	if err := z.Close(); err != nil {
		return err
	}
	stream := binary.BigEndian.AppendUint32(packed.Bytes(), adler32.Checksum(content))
	w.block, w.sent = append(number32(number32(nil, address), int64(len(stream))), stream...), 0
	return nil
}

// greyConfig returns the configuration in a file: a chain of parts, each with its
// size. The first part has its size in its root record, and a change on the remote
// adds others. Backup adds one FF, which is not a part.
func greyConfig(data []byte) (config []byte, first int, err error) {
	damaged := fmt.Errorf("ng: %w: a size in it is not correct", ErrData)
	const root = 0x3a
	if len(data) < root+4 {
		return nil, 0, damaged
	}
	size := int64(binary.LittleEndian.Uint32(data[root:]))
	first = int(size)
	for end := int64(0); ; size = int64(binary.LittleEndian.Uint32(data[end:])) {
		if end += size; size < 4 || end > int64(len(data)) {
			return nil, 0, damaged
		}
		rest := data[end:]
		if len(rest) == 0 || len(rest) == 1 && rest[0] == 0xff {
			return data[:end], first, nil
		}
		if len(rest) < 4 {
			return nil, 0, damaged
		}
	}
}

// checkGrey refuses data that is not a complete configuration of a grey remote. The
// remote follows each offset in it without a check, and can hang on a wrong one.
func checkGrey(id *Identity, data []byte) error {
	if knownForm(data, Colour) {
		return ErrFamily
	}
	if !knownForm(data, Grey) {
		return fmt.Errorf("ng: %w: it has no known header", ErrData)
	}
	if len(data) > maxGrey+1 {
		return ErrTooLarge
	}
	config, first, err := greyConfig(data)
	if err != nil {
		return err
	}
	if len(config) > maxGrey {
		return ErrTooLarge
	}
	// This follows the offsets. Its error can hold a text of the owner.
	if _, _, err := ngdata.Convert(config[:first], "012"); err != nil {
		return fmt.Errorf("ng: %w: a record in it is damaged or not known", ErrData)
	}
	// The remote erases only the sectors of the old configuration, or all when it
	// is empty. It hangs when zeros of an older one follow the new one.
	sector := func(size int64) int64 { return (size - 1) / greySector }
	size := int64(len(config))
	if end := sector(size + chainEnd); end > sector(size) && !id.empty() && end > sector(id.Size-1) {
		return fmt.Errorf("ng: %w: it ends where the remote does not erase the next bytes", ErrData)
	}
	return nil
}

// writeGrey is the write of a driver.
func (r *Remote) writeGrey(ctx context.Context, id *Identity, data []byte, progress func(s Stage, done, total int)) ([]byte, error) {
	config, _, err := greyConfig(data)
	if err != nil {
		return nil, err
	}
	if err := pause(ctx, greyRest); err != nil {
		return nil, err
	}
	// The remote can sleep after the rest, and it erases as much as its size tells.
	if err := r.wake(ctx); err != nil {
		return nil, err
	}
	size, err := r.query(ctx, gcfi)
	if err != nil {
		return nil, err
	}
	now := Identity{Family: Grey}
	if err := now.parseSize(size); err != nil {
		return nil, err
	}
	if now.Size != id.Size || now.Largest != id.Largest {
		return nil, ErrChanged
	}

	// From here on, a stop would leave the remote without a configuration.
	ctx = context.WithoutCancel(ctx)
	progress(Erasing, 0, 0)
	r.write.allowed = true
	reply, err := r.request(ctx, dlcf, answerTime)
	if err == nil && reply == nak {
		return nil, fmt.Errorf("the remote does not accept %s", dlcf)
	}
	if err == nil && reply != "ACK\n\r" {
		err = fmt.Errorf("the reply to %s is not the known one", dlcf)
	}
	if err == nil {
		err = r.programGrey(ctx, config, progress)
	}
	if err != nil && !errors.Is(err, ErrLost) {
		err = errors.Join(err, pause(ctx, greyQuiet))
	}
	if err != nil {
		return nil, &UncertainError{Err: err}
	}

	progress(Restarting, 0, 0)
	for deadline := time.Now().Add(startPause); time.Now().Before(deadline); {
		// The start text comes with another speed, so it is not readable here.
		if _, err := r.stream.read(min(time.Until(deadline), pollTime)); err != nil {
			r.log.Add("the read failed during the restart: %v", err)
			_ = pause(ctx, time.Until(deadline)) // The context has no end.
		}
	}
	return config, nil
}

// programGrey waits for the end of the erase and sends the configuration. The
// first bytes go last, so that the remote never holds a valid start before the
// rest is complete and correct.
func (r *Remote) programGrey(ctx context.Context, config []byte, progress func(s Stage, done, total int)) error {
	if err := r.awaitErase(ctx); err != nil {
		return err
	}
	r.write.start, r.write.end = greyStart, greyStart+int64(len(config)+chainEnd)
	info, err := r.step(ctx, frameSetup, make([]byte, 8))
	if err != nil {
		return err
	}
	if string(info) != "\xf0\xff\x00\x00BILZ" {
		return errors.New("the block size or the compression of the remote is not known")
	}

	// The sums include the bytes that must be FF after the configuration.
	full := append(bytes.Clone(config), bytes.Repeat([]byte{0xff}, chainEnd)...)
	headless := append(bytes.Repeat([]byte{0xff}, greyHead), full[greyHead:]...)
	progress(Sending, 0, len(config))
	for done := 0; done < len(config); {
		count := min(len(config)-done, greyBlock)
		if err := r.programBlock(ctx, greyStart+int64(done), headless[done:done+count]); err != nil {
			return fmt.Errorf("after %d bytes: %w", done, err)
		}
		done += count
		progress(Sending, done, len(config))
	}
	r.log.Add("frames %02X and %02X wrote %d bytes", frameWrite, frameProgram, len(config))
	if err := r.checkSum(ctx, headless, crcGrey); err != nil {
		return err
	}
	if err := r.programBlock(ctx, greyStart, config[:greyHead]); err != nil {
		return fmt.Errorf("the first bytes: %w", err)
	}
	if err := r.checkSum(ctx, full, crcGrey); err != nil {
		return err
	}
	if _, err := r.step(ctx, frameLeave, nil); err != nil {
		return err
	}
	r.log.Add("the remote restarts with the configuration")
	return nil
}

// awaitErase asks until the remote answers. During the erase it hears nothing. A
// damaged reply counts as none, because this question changes nothing.
func (r *Remote) awaitErase(ctx context.Context) error {
	if err := r.stream.loaderMode(); err != nil {
		return fmt.Errorf("cannot set the connection for the write: %w", err)
	}
	for begin := time.Now(); ; {
		data, err := r.exchange(ctx, frameContact, nil)
		if err == nil {
			known := known(Grey)
			found, err := r.answered(data, known.loader)
			if err != nil {
				return err
			}
			if found.build != known.build {
				return &VersionError{found.build}
			}
			r.log.Add("the remote answers after an erase of %d ms", time.Since(begin).Milliseconds())
			break
		}
		if errors.Is(err, ErrLost) || time.Since(begin) > greyErase {
			return err
		}
		if !errors.Is(err, ErrNoAnswer) {
			r.log.Add("ask again: %v", err)
			if _, err := r.receive(ctx, quietTime); err != nil {
				return err
			}
		}
	}
	// A second answer can come when the first one was late.
	_, err := r.receive(ctx, quietTime)
	r.write.last = time.Now()
	return err
}

// programBlock sends a packed block, and the remote writes it to its flash.
func (r *Remote) programBlock(ctx context.Context, address int64, content []byte) error {
	if err := r.write.load(address, content); err != nil {
		return err
	}
	for part := range slices.Chunk(r.write.block, greyPiece) {
		if _, err := r.step(ctx, frameWrite, append(number32(nil, int64(r.write.sent)), part...)); err != nil {
			return err
		}
		r.write.sent += len(part)
	}
	_, err := r.step(ctx, frameProgram, nil)
	r.write.block, r.write.sent = nil, 0
	return err
}

// readBackGrey is the read of a driver. The remote restarts after it.
func (r *Remote) readBackGrey(ctx context.Context, size int, received func(done int)) ([]byte, error) {
	if err := r.startGrey(ctx, known(Grey).loader); err != nil {
		return nil, err
	}
	return r.readGrey(ctx, greyStart, size, received)
}

// crcGrey adds a byte to a CRC with the high bit first. The byte enters after the
// step, as in the firmware.
func crcGrey(crc uint16, b byte) uint16 {
	step := crc & 0xff00
	for range 8 {
		if step&0x8000 != 0 {
			step = step<<1 ^ 0x1021
		} else {
			step <<= 1
		}
	}
	return (crc<<8 | uint16(b)) ^ step
}
