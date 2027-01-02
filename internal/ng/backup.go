package ng

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// The errors of Backup that a person can correct.
var (
	// ErrBattery tells that the battery is too low for a read, or that its level
	// is not known.
	ErrBattery = errors.New("the battery level is too low")
	// ErrWorks tells that a colour remote is busy with an action of its own.
	ErrWorks = errors.New("the remote is busy")
	// ErrDiffer tells that the two reads are not the same.
	ErrDiffer = errors.New("the two reads of the configuration are not the same")
	// ErrStopped marks each failure and each cancellation after the read started.
	// The remote then needs some seconds to return to its normal screen.
	ErrStopped = errors.New("the backup stopped after the read started")
	// ErrSave tells that the disk did not take a complete copy.
	ErrSave = errors.New("cannot save the copy")
)

// VersionError tells that nobody analysed the firmware of the remote. Backup
// then stops before the read starts, and Restore before the erase. The version is
// empty when the reply has an unknown form.
type VersionError struct{ Version string }

func (e *VersionError) Error() string {
	return fmt.Sprintf("ng: the transfer is not known for the firmware %q", e.Version)
}

// FormError tells that both reads are the same, but that the data is not a known
// configuration. Backup looks only at its start, and Restore also at the rest. A
// colour remote does not report a read error, so the data can be wrong. Path is the
// new file that holds it. No other file is changed.
type FormError struct{ Path string }

func (e *FormError) Error() string { return "the data is not a known configuration" }

const (
	// MinBattery is the level that Backup needs. The Philips updater needs it before
	// it writes.
	MinBattery = 2
	// MaxBattery is the highest level that a remote reports.
	MaxBattery = 6

	greyStart = 0x00c00000 // The address of the configuration of a grey remote.
	// The largest configurations of the grey models.
	maxTSU = 2359296
	maxRU  = 2162688
	// maxColour limits the memory that a wrong number can take. It is our limit,
	// because a colour remote reports its own.
	maxColour = 64 << 20

	// restTime is without a command before the read mode starts. Within about two
	// seconds, a remote saves what a person changed on it.
	restTime  = 3 * time.Second
	parkTime  = 5 * time.Second        // The longest wait for the reply to PARK UP.
	busyTime  = 500 * time.Millisecond // Between two PARK UP.
	parkTries = 4

	streamHead = 8 // The bytes before the packed data of a block.
)

var (
	// bootForm finds the version of the boot loader in a GBOV reply.
	bootForm = regexp.MustCompile(`Boot V[0-9]+(\.[0-9]+)*[0-9A-Za-z]*`)
	// appForm is a complete GAPV reply with the version. Without the end, a part
	// of the version can be missing.
	appForm = regexp.MustCompile(`^\s*(?:ACK\s+)?(App\. [0-9]+(?:\.[0-9]+)*)\s+$`)
)

// Backup reads the configuration of the remote two times, and saves it in path
// when both reads are the same. It replaces an existing file only then. The file
// holds the bytes of the remote, and it is not a PCF. After each part it calls
// progress with the received bytes and the bytes of both reads. That function
// must return at once, because a grey remote restarts after a pause of 0.4 s.
//
// A grey remote restarts after the read. A colour remote returns to its normal
// screen.
func (r *Remote) Backup(ctx context.Context, path string, progress func(done, total int)) (*Identity, error) {
	id, err := r.Identify(ctx)
	if err != nil {
		return nil, err
	}
	known, size, err := id.mayRead()
	if err != nil {
		r.log.Add("the read does not start: %v", err)
		return nil, err
	}
	if err := pause(ctx, restTime); err != nil {
		return nil, err
	}
	data, err := r.readTwice(ctx, known.loader, id.Start, size, progress)
	if err == nil {
		err = ctx.Err() // The person stopped at the last byte.
	}
	if errors.Is(err, ErrWorks) {
		return nil, fmt.Errorf("ng: %w", err) // The read did not start.
	}
	if err != nil {
		r.log.Add("the read failed: %v", err)
	} else {
		err = r.save(path, data)
	}
	if err != nil {
		return nil, fmt.Errorf("ng: %w: %w", ErrStopped, err)
	}
	return id, nil
}

// firmware is a version of a remote whose code for the read was analysed.
type firmware struct {
	app string // From GAPV.
	// boot comes from GBOV. It is empty for a grey remote, because the code for
	// the read of these is not in the boot loader.
	boot   string
	loader uint32 // In the reply to frameContact.
}

// readable has each firmware for which the read was compared, step by step, with
// the first analysis. Those were App. 3.9.12 and App. 3.8.17. Older firmware has
// another loader, which no Philips updater holds, so it stays out.
//
// App. 3.4.16 and App. 3.7.7 of a colour remote stay out too. When the read meets
// a bad page of the flash, these lose the next change that the remote stores, and
// they report no error.
var readable = map[Family][]firmware{
	Grey: {
		{"App. 3.6.7", "", 423},
		{"App. 3.9.8", "", 431},
		{"App. 3.9.12", "", 431},
	},
	Colour: {
		{"App. 3.8.11", "Boot V4.30", 430},
		{"App. 3.8.14", "Boot V4.30", 430},
		{"App. 3.8.16", "Boot V4.30", 430},
		{"App. 3.8.17", "Boot V4.31", 431},
	},
}

// Firmware returns the versions that Backup accepts for a family. Each one of a
// colour remote also needs its own version of the boot loader.
func Firmware(f Family) []string {
	var all []string
	for _, known := range readable[f] {
		all = append(all, known.app)
	}
	return all
}

// CanBackUp returns the error that stops Backup before the read, or nil.
func (id *Identity) CanBackUp() error {
	_, _, err := id.mayRead()
	return err
}

// mayRead refuses a remote for which the read is not known or not safe. It returns
// the firmware, and the size of the configuration.
func (id *Identity) mayRead() (firmware, int, error) {
	if id.Size < 0 {
		return firmware{}, 0, errors.New("ng: a read needs the size of the configuration")
	}
	at := slices.IndexFunc(readable[id.Family], func(known firmware) bool { return known.app == id.Firmware })
	if at < 0 {
		return firmware{}, 0, &VersionError{id.Firmware}
	}
	known := readable[id.Family][at]
	if id.Boot != known.boot {
		found := id.Boot
		if found == "" {
			found = "without a boot version"
		}
		return firmware{}, 0, &VersionError{id.Firmware + " " + found}
	}
	largest := int64(maxRU)
	if strings.HasPrefix(id.Model, "TSU") {
		largest = maxTSU
	}
	smallest := int64(2) // The read of a grey remote leaves out the last byte.
	if id.Family == Colour {
		smallest, largest = headColour, min(id.Largest+headColour, maxColour)
	}
	if id.Battery < MinBattery || id.Battery > MaxBattery {
		return firmware{}, 0, fmt.Errorf("ng: %w: a read needs %d or more, and the level is %d", ErrBattery, MinBattery, id.Battery)
	}
	size := id.Size
	// largest is never more than maxColour, but CodeQL sees only the constant.
	if size < smallest || size > largest || size > maxColour || id.Start+size > 1<<32 {
		return firmware{}, 0, fmt.Errorf("ng: the size of the configuration is %d bytes, and a read needs %d to %d", size, smallest, largest)
	}
	return known, int(size), nil
}

// readTwice starts the read mode, and reads the configuration two times in one
// session. It sends nothing after the last read, because no command ends the
// mode.
func (r *Remote) readTwice(ctx context.Context, loader uint32, address int64, size int, progress func(done, total int)) ([]byte, error) {
	start, read := r.startColour, r.readColour
	if r.family == Grey {
		start, read, size = r.startGrey, r.readGrey, size-1
	}
	if err := start(ctx, loader); err != nil {
		return nil, err
	}
	var reads [2][]byte
	for i := range reads {
		r.log.Add("read %d of %d, %d bytes", i+1, len(reads), size)
		data, err := read(ctx, address, size, func(done int) {
			progress(i*size+done, len(reads)*size)
		})
		if err != nil {
			return nil, err
		}
		reads[i] = data
	}
	if !bytes.Equal(reads[0], reads[1]) {
		return nil, ErrDiffer
	}
	data := reads[0]
	if r.family == Grey {
		data = append(data, 0xff) // The editor never asks for the last byte either.
		r.log.Add("the last byte is always FF, and does not come from the remote")
	}
	r.log.Add("both reads are the same")
	return data, nil
}

// knownForm tells whether the data starts as the configurations that we know.
func knownForm(data []byte, family Family) bool {
	if family == Colour {
		return bytes.HasPrefix(data, []byte("SEGHEAD"))
	}
	return bytes.HasPrefix(data, []byte("PCCF")) && len(data) > 9 && data[9] == 2
}

// startGrey brings a grey remote into the read mode. It sends ULCF again only
// after a complete NAK, because the remote then did not take it.
func (r *Remote) startGrey(ctx context.Context, loader uint32) error {
	reply, err := r.request(ctx, ulcf, answerTime)
	if err == nil && reply == nak {
		reply, err = r.request(ctx, ulcf, answerTime)
	}
	if err != nil {
		return err
	}
	if strings.TrimRight(reply, " \r\n") != "ACK" {
		return errors.New("the remote does not accept ULCF")
	}
	// The first frame must come 100 to 200 ms after the ACK. The silence that ends
	// the reply is the first 100 ms.
	if err := r.stream.loaderMode(); err != nil {
		return fmt.Errorf("cannot set the connection for the read: %w", err)
	}
	if _, err := r.contact(ctx, loader); err != nil {
		return err
	}
	info, err := r.exchange(ctx, frameInfo, nil)
	if err != nil {
		return err
	}
	if len(info) != 8 || binary.LittleEndian.Uint32(info) != blockSize || string(info[4:]) != "ELR_" {
		return errors.New("the block size or the compression of the remote is not known")
	}
	return nil
}

// startColour brings a colour remote into the read mode.
func (r *Remote) startColour(ctx context.Context, loader uint32) error {
	if err := r.park(ctx, parkUp); err != nil {
		return err
	}
	_, err := r.contact(ctx, loader)
	return err
}

// park sends parkUp or parkDown to a colour remote, until it is not busy. It sends
// nothing to a remote that keeps commands back: a later session would start the
// read or the write mode then, and the next commands could hang the remote.
func (r *Remote) park(ctx context.Context, c command) error {
	if r.holds {
		return fmt.Errorf("%s was not sent: %w", c, ErrCable)
	}
	for try := range parkTries {
		if try > 0 {
			if err := pause(ctx, busyTime); err != nil {
				return err
			}
		}
		reply, err := r.request(ctx, c, parkTime)
		// The remote can still hold the command. Or it did not take the command,
		// because its USB buffers are full, and a new connection ends that too.
		if errors.Is(err, ErrNoAnswer) {
			return fmt.Errorf("%w: %w", ErrCable, err)
		}
		if err != nil {
			return err
		}
		if strings.Contains(reply, "BUSY") {
			continue
		}
		if refused(reply) || !strings.Contains(reply, "ACK") {
			return fmt.Errorf("the remote does not accept %s", c)
		}
		return nil
	}
	return ErrWorks
}

// request sends a command that starts the read or the write mode. The log does not
// get the text of an unknown reply, because it can hold a part of the
// configuration.
func (r *Remote) request(ctx context.Context, c command, limit time.Duration) (string, error) {
	if err := r.send(c); err != nil {
		return "", err
	}
	data, err := r.receive(ctx, limit)
	if err != nil {
		return "", err
	}
	if len(data) == 0 {
		return "", fmt.Errorf("%s: %w", c, ErrNoAnswer)
	}
	reply := string(data)
	switch word := strings.TrimRight(reply, " \r\n"); word {
	case "ACK", "NAK", "BUSY":
		r.log.Add("reply %s", word)
	default:
		r.log.Add("reply of %d bytes with another text", len(reply))
	}
	return reply, nil
}

// loaderInfo is what a loader reports about the firmware and its flash.
type loaderInfo struct {
	loader      uint32
	build       string
	start, size uint32
}

// contact sends the first frame and checks who answers. The information is empty
// when the reply has an unknown form.
func (r *Remote) contact(ctx context.Context, loaders ...uint32) (loaderInfo, error) {
	data, err := r.exchange(ctx, frameContact, nil)
	if err != nil {
		return loaderInfo{}, err
	}
	return r.answered(data, loaders...)
}

// answered checks the reply to frameContact. The version must be one of loaders.
func (r *Remote) answered(data []byte, loaders ...uint32) (loaderInfo, error) {
	r.log.Add("frame %02X gives %d bytes", frameContact, len(data))
	if len(data) < 5 || data[0] != 0 || !slices.Contains(loaders, binary.LittleEndian.Uint32(data[1:])) {
		return loaderInfo{}, errors.New("the status or the version of the loader is not the known one")
	}
	// The start and the size of the flash follow the names of the processor and of
	// the build. Each name has its length before it.
	at, name := 5, 0
	for range 2 {
		if at < len(data) {
			name = at + 1
			at = name + int(data[at])
		}
	}
	var found loaderInfo
	if len(data) == at+8 && name > 0 {
		found = loaderInfo{binary.LittleEndian.Uint32(data[1:]), string(data[name:at]), binary.LittleEndian.Uint32(data[at:]), binary.LittleEndian.Uint32(data[at+4:])}
	}
	if r.family == Grey && found.start != greyStart {
		return loaderInfo{}, errors.New("the flash of the remote does not start at the known address")
	}
	r.build = found.build
	return found, nil
}

// readGrey reads size bytes from the start of the flash. Between two frames it
// must do nothing slow, because the remote restarts after a pause of 0.4 s.
func (r *Remote) readGrey(ctx context.Context, _ int64, size int, received func(done int)) ([]byte, error) {
	data := make([]byte, 0, size+1) // The caller adds the last byte.
	for len(data) < size {
		begin := time.Now()
		block, packed, err := r.readBlock(ctx, greyStart+len(data), min(size-len(data), blockSize))
		if err != nil {
			return nil, fmt.Errorf("after %d bytes: %w", len(data), err)
		}
		data = append(data, block...)
		r.log.Add("frames %02X and %02X give %d bytes, packed %d, in %d ms, now %d of %d",
			framePack, framePacked, len(block), packed, time.Since(begin).Milliseconds(), len(data), size)
		received(len(data))
	}
	return data, nil
}

// readBlock reads one block of a grey remote. It also returns the packed size.
func (r *Remote) readBlock(ctx context.Context, address, size int) (block []byte, packed int, err error) {
	// The reply is a ratio, which nothing here needs.
	ratio, err := r.exchange(ctx, framePack, number32(number32(nil, int64(address)), int64(size)))
	if err != nil {
		return nil, 0, err
	}
	if len(ratio) != 4 {
		return nil, 0, errLength
	}
	// The first part gives the length of the stream.
	stream, err := r.exchange(ctx, framePacked, number16(number32(nil, 0), maxPart))
	if err != nil {
		return nil, 0, err
	}
	if len(stream) <= streamHead {
		return nil, 0, errLength
	}
	// The code needs at most 4 bytes for 3.
	length := binary.LittleEndian.Uint32(stream[4:])
	if limit := size + size/3 + 8; int64(length) > int64(limit) {
		return nil, 0, fmt.Errorf("the remote reports a packed block of more than %d bytes", limit)
	}
	total := streamHead + int(length)
	if len(stream) != min(total, maxPart) {
		return nil, 0, errLength
	}
	for len(stream) < total {
		count := min(total-len(stream), maxPart)
		part, err := r.exchange(ctx, framePacked, number16(number32(nil, int64(len(stream))), count))
		if err != nil {
			return nil, 0, err
		}
		if len(part) != count {
			return nil, 0, errLength
		}
		stream = append(stream, part...)
	}
	block, err = expand(stream[streamHead:], size)
	return block, int(length), err
}

// expand reverses the run-length code ELR_ of one complete block. After three
// equal bytes, a count of further equal bytes follows, modulo 256, and then the
// byte again for each full 256. At the end of the block, a run of three has no
// count, and a count of 0 has one of these bytes less.
func expand(packed []byte, size int) ([]byte, error) {
	errSize := errors.New("a block does not have the requested size")
	block := make([]byte, 0, size)
	run := 0
	for i := 0; i < len(packed); i++ {
		b := packed[i]
		if run > 0 && b != block[len(block)-1] {
			run = 0
		}
		block = append(block, b)
		run++
		if run < 3 || i+1 == len(packed) {
			continue
		}
		i++
		more := int(packed[i])
		short := more == 0
		for i+1 < len(packed) && packed[i+1] == b {
			i++
			more += 256
		}
		if short && i+1 == len(packed) {
			more += 256
		}
		if len(block)+more > size {
			return nil, errSize
		}
		block = append(block, bytes.Repeat([]byte{b}, more)...)
		run = 0
	}
	if len(block) != size {
		return nil, errSize
	}
	return block, nil
}

// readColour reads size bytes from the address start.
func (r *Remote) readColour(ctx context.Context, start int64, size int, received func(done int)) ([]byte, error) {
	const lines = 20 // In the log, one for each 5 percent.
	data := make([]byte, 0, size)
	begin, line := time.Now(), 0
	for len(data) < size {
		count := min(size-len(data), maxRead)
		if (frameHead+7+count+2)%bulkPacket == 0 {
			count-- // The next frame gets the byte. See bulkPacket.
		}
		request := number16(number32(nil, start+int64(len(data))), count)
		reply, err := r.exchange(ctx, frameRead, request)
		if err == nil && (len(reply) != 1+len(request)+count || reply[0] != 0 || !bytes.Equal(reply[1:1+len(request)], request)) {
			err = errors.New("the reply does not have the status, the address and the length of the request")
		}
		if err != nil {
			return nil, fmt.Errorf("after %d bytes: %w", len(data), err)
		}
		data = append(data, reply[1+len(request):]...)
		if now := len(data) * lines / size; now > line {
			line = now
			r.log.Add("frames %02X give %d of %d bytes in %d ms", frameRead, len(data), size, time.Since(begin).Milliseconds())
		}
		received(len(data))
	}
	return data, nil
}

// save writes the copy. Data with an unknown start gets a file of its own, because
// it must not replace a good copy. The log gets only the name of the file, because
// its path can hold the name of the person.
func (r *Remote) save(path string, data []byte) error {
	known := knownForm(data, r.family)
	if !known {
		r.log.Add("the data does not start as a known configuration")
		path = ccf.FreeName(path + ".unknown")
	}
	// WriteChecked compares the file with the data, and nothing else is known
	// about its form.
	if err := ccf.WriteChecked(path, data, nil, func([]byte) error { return nil }); err != nil {
		r.log.Add("cannot save %q: %s", filepath.Base(path), saveFault(err))
		return fmt.Errorf("%w: %w", ErrSave, err)
	}
	r.log.Add("saved %d bytes in %q", len(data), filepath.Base(path))
	if !known {
		return &FormError{path}
	}
	return nil
}

// saveFault describes an error of WriteChecked without the path.
func saveFault(err error) string {
	var path *fs.PathError
	var link *os.LinkError
	switch {
	case errors.As(err, &path):
		return fmt.Sprintf("%s: %v", path.Op, path.Err)
	case errors.As(err, &link):
		return fmt.Sprintf("%s: %v", link.Op, link.Err)
	}
	for _, known := range []error{ccf.ErrCopy, ccf.ErrReadOnly, ccf.ErrNotRegular} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	return fmt.Sprintf("an error of the type %T", err)
}

func pause(ctx context.Context, length time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(length):
		return nil
	}
}
