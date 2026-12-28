// Package sif converts the learned codes of NG files to and from Pronto Hex.
//
// A learned code has a header, a table of times and a stream of bits. The stream
// selects times from the table, and the times are on and off by turns.
package sif

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// The bytes of the header before the table of times.
const (
	headerSize = 6
	formByte   = 0x0f // The second byte of each code.
	maxTable   = 15
	maxRead    = 512 // The longest known code has 122 bytes.
	lostTime   = 15  // The symbol of a time that did not fit into the table.
)

// The flags that files have. The other values have no example.
const (
	flagsPlain       = 0x6c
	flagsToggle      = 0x6e
	flagsUnmodulated = 0x9c
)

// The controls of the stream. Each one follows four bits that are 1.
const (
	controlStart  = 0x3
	controlWidth1 = 0x4
	controlWidth2 = 0x5
	controlMixed  = 0x6
	controlWidth4 = 0x7
	controlRepeat = 0xa
	controlGap    = 0xb
	controlEnd    = 0xd
	controlOnes   = 0xe // Not a control: the four bits are data.
)

// The units of the times, in nanoseconds.
const (
	periodUnit  = 274 // Of the carrier period in the header.
	prontoClock = 241 // Of the frequency word in Pronto Hex.

	shortGap = 2048 * periodUnit
	longGap  = 8192 * periodUnit
)

// minPeriod is the lowest carrier period with these units. Carriers near 455 kHz
// have a lower one and other units, and no file shows them.
const minPeriod = 9

// The types of a command in Pronto Hex.
const (
	typeLearned = 0x0000
	typeRC5     = 0x5000
	typeRC6     = 0x6000
	typeNEC     = 0x900a
)

// ErrToggle tells that a code has two variants that alternate with each press.
var ErrToggle = errors.New("this code alternates between two signals, and Pronto Hex holds only one. The code stays as it is in the file")

var (
	errCut     = errors.New("this learned code is not complete. Learn the code again")
	errDamaged = errors.New("this learned code has data that Prontosaurus cannot read. Learn the code again")
)

// event is one time of the stream.
type event struct {
	gap   bool
	value int // A gap byte, or an index into the table.
}

// variant is one signal: the times that go out once, and those that repeat. The
// last off time is not there, because the header holds it.
type variant struct{ once, repeat []event }

type learned struct {
	period   int
	tail     int // A gap byte: the last off time of the repeat part.
	table    []byte
	variants []variant
}

// bitReader reads the bits of each byte from the lowest one.
type bitReader struct {
	data []byte
	at   int
}

// peek returns n bits at an offset from the position, or false when the data is
// shorter.
func (r *bitReader) peek(offset, n int) (int, bool) {
	from := r.at + offset
	if from+n > 8*len(r.data) {
		return 0, false
	}
	v := 0
	for i := range n {
		v |= int(r.data[(from+i)/8]>>((from+i)%8)&1) << i
	}
	return v, true
}

func parse(code []byte) (*learned, error) {
	if len(code) < headerSize+2 {
		return nil, errCut
	}
	if len(code) > maxRead {
		return nil, errDamaged
	}
	if code[0] != 0 || code[1] != formByte || code[3] > 0x1f {
		return nil, errDamaged
	}
	c := &learned{period: int(code[4]), tail: int(code[5])}
	variants := 1
	switch code[2] {
	case flagsPlain:
	case flagsToggle:
		variants = 2
	case flagsUnmodulated:
		// No file confirms the unit of the gaps in these codes.
		return nil, errors.New("this learned code has no carrier, and Prontosaurus cannot convert its times. The code stays as it is in the file")
	default:
		return nil, errors.New("this learned code has a carrier of an unknown type. Learn the code again")
	}
	if c.period < minPeriod {
		return nil, errors.New("this learned code has a carrier near 455 kHz, which Prontosaurus cannot convert. Use another code")
	}
	size := int(code[3])
	if headerSize+size > len(code) {
		return nil, errCut
	}
	if size > maxTable {
		return nil, errDamaged
	}
	c.table = code[headerSize : headerSize+size]
	if err := c.readStream(&bitReader{data: code[headerSize+size:]}); err != nil {
		return nil, err
	}
	if len(c.variants) != variants {
		return nil, errDamaged
	}
	return c, nil
}

func (c *learned) readStream(r *bitReader) error {
	var (
		part  *[]event // The part that gets the next times.
		bits  []int    // The bits since the last control.
		width int      // The bits of a symbol. Zero before the first width control.
		mixed bool     // A symbol of 3 or more has 4 bits, and any other one has 2.
		lost  bool     // The remote found more times than the table holds.
	)
	// symbols turns the bits before a control into times.
	symbols := func() error {
		if len(bits) == 0 {
			return nil
		}
		// A symbol that is zero stands before a control and is not a time.
		end := len(bits) - width
		if end < 0 || slices.Contains(bits[end:], 1) {
			return errDamaged
		}
		for i := 0; i < end; {
			n, add := width, 0
			if mixed && i+4 <= end && bits[i+2] == 1 && bits[i+3] == 1 {
				n, add = 4, 3
			}
			if i+n > end {
				return errDamaged
			}
			v := 0
			for k := range n {
				if add == 0 || k < 2 {
					v |= bits[i+k] << k
				}
			}
			v += add
			if lost && v == lostTime {
				return errors.New("the remote lost a time when it learned this code. Learn the code again")
			}
			if v >= len(c.table) {
				return errDamaged
			}
			*part = append(*part, event{value: v})
			i += n
		}
		bits = bits[:0]
		return nil
	}

	for {
		next, ok := r.peek(0, 4)
		if !ok {
			return errCut
		}
		if next != 0xf {
			if part == nil || width == 0 {
				return errDamaged
			}
			bits = append(bits, next&1)
			r.at++
			continue
		}
		control, ok := r.peek(4, 4)
		if !ok {
			return errCut
		}
		r.at += 8
		if control == controlOnes {
			if part == nil || width == 0 {
				return errDamaged
			}
			bits = append(bits, 1, 1, 1, 1)
			continue
		}
		if err := symbols(); err != nil {
			return err
		}
		if part == nil && control != controlStart {
			return errDamaged
		}
		switch control {
		case controlStart:
			if len(c.variants) == 2 {
				return errDamaged
			}
			c.variants = append(c.variants, variant{})
			part = &c.variants[len(c.variants)-1].once
			// A zero byte in place of a width tells that a time did not fit.
			if v, ok := r.peek(0, 8); ok && v == 0 {
				r.at += 8
				width, mixed, lost = 4, false, true
			}
		case controlWidth1:
			width, mixed = 1, false
		case controlWidth2:
			width, mixed = 2, false
		case controlMixed:
			width, mixed = 2, true
		case controlWidth4:
			width, mixed = 4, false
		case controlRepeat:
			last := &c.variants[len(c.variants)-1]
			if part == &last.repeat {
				return errDamaged
			}
			part = &last.repeat
		case controlGap:
			v, ok := r.peek(0, 8)
			if !ok {
				return errCut
			}
			r.at += 8
			*part = append(*part, event{gap: true, value: v})
		case controlEnd:
			return nil
		default:
			return errDamaged
		}
	}
}

// divide returns a / b, rounded half up.
func divide(a, b int) int { return (2*a + b) / (2 * b) }

// gapTime returns the time of a gap byte. Its highest bit selects the long unit.
func gapTime(v int) int {
	if v&0x80 != 0 {
		return (v & 0x7f) * longGap
	}
	return v * shortGap
}

// words returns a variant as the words of the long form.
func (c *learned) words(v variant) ([]uint16, error) {
	unit := c.period * periodUnit
	clock := divide(unit, prontoClock)
	convert := func(events []event) []int {
		var words []int
		for _, e := range events {
			if e.gap {
				words = append(words, divide(gapTime(e.value), unit))
			} else {
				words = append(words, divide(int(c.table[e.value])*unit, clock*prontoClock))
			}
		}
		return words
	}

	once, repeat := convert(v.once), convert(v.repeat)
	switch {
	case len(repeat) > 0 || len(once) == 0:
		repeat = append(repeat, divide(gapTime(c.tail), unit))
	case len(once) > 1:
		// The form does not store the last off time of a code that does not repeat.
		// The published conversion writes the first off time in its place.
		once = append(once, once[1])
	default:
		once = append(once, 1)
	}
	if len(once)%2 != 0 || len(repeat)%2 != 0 {
		return nil, errDamaged
	}

	all := slices.Concat([]int{typeLearned, clock, len(once) / 2, len(repeat) / 2}, once, repeat)
	words := make([]uint16, len(all))
	for i, w := range all {
		if w < 0 || w > 0xffff {
			return nil, errors.New("this learned code has a time that is too long for Pronto Hex. Use another code")
		}
		words[i] = uint16(w)
	}
	return words, nil
}

// Words returns a learned code as the words of the long form. For a code with
// two variants, it returns the first one, which is enough for a drawing.
func Words(code []byte) ([]uint16, error) {
	c, err := parse(code)
	if err != nil {
		return nil, err
	}
	return c.words(c.variants[0])
}

// ToHex returns a learned code in the shortest Pronto Hex that FromHex turns
// into the same bytes, or in the long form.
func ToHex(code []byte) (string, error) {
	c, err := parse(code)
	if err != nil {
		return "", err
	}
	words, err := c.words(c.variants[0])
	if err != nil {
		return "", err
	}
	// The short forms are guesses, so only the same bytes confirm one.
	for _, short := range []string{c.asRC5(), c.asRC6(), asNEC(words)} {
		if short == "" {
			continue
		}
		if again, err := FromHex(short); err == nil && slices.Equal(again, code) {
			return short, nil
		}
	}
	if len(c.variants) == 2 {
		return "", ErrToggle
	}
	var data []byte
	for _, w := range words {
		data = binary.BigEndian.AppendUint16(data, w)
	}
	return ccf.FormatProntoHex(data), nil
}

// levels returns the repeat part of the first variant as one level for each unit
// of time. It returns nil for a code that is not a toggle code.
func (c *learned) levels(unit int) []int {
	if len(c.variants) != 2 {
		return nil
	}
	var levels []int
	for i, e := range c.variants[0].repeat {
		if e.gap {
			return nil
		}
		levels = append(levels, slices.Repeat([]int{1 - i%2}, int(c.table[e.value])/unit)...)
	}
	return levels
}

// number returns the bits that start at every second level, highest bit first.
// The levels after the last on time are off.
func number(levels []int, from, bits int) int {
	v := 0
	for i := range bits {
		v <<= 1
		if at := from + 2*i; at < len(levels) {
			v |= levels[at]
		}
	}
	return v
}

func (c *learned) asRC5() string {
	// The first bit is a one, which starts with an off time that the code omits.
	// The second half of each bit then has an even index.
	l := c.levels(rc5Unit)
	if l == nil {
		return ""
	}
	return fmt.Sprintf("%04X 0073 0000 0001 %04X %04X", typeRC5, number(l, 6, 5), (1-number(l, 2, 1))<<6|number(l, 16, 6))
}

func (c *learned) asRC6() string {
	l := c.levels(rc6Unit)
	if l == nil {
		return ""
	}
	const data = 20 // The levels of the leader, the start, the mode and the toggle.
	return fmt.Sprintf("%04X 0073 0000 0001 %04X %04X", typeRC6, number(l, data, 8), number(l, data+16, 8))
}

func asNEC(words []uint16) string {
	const size = 4 + 68 + 4
	if len(words) != size {
		return ""
	}
	var data [4]byte
	for i := range 32 {
		if words[4+3+2*i] > (necZero+necOne)/2 {
			data[i/8] |= 1 << (i % 8)
		}
	}
	return fmt.Sprintf("%04X %04X 0000 0001 %02X%02X %02X%02X", typeNEC, necClock, data[0], data[1], data[2], data[3])
}
