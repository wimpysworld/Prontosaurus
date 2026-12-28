package sif

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// The times of the codes with a short form: NEC in carrier periods, and the
// others in the units of the table.
const (
	necClock = 0x6d
	necZero  = 0x15
	necOne   = 0x40
	necMark  = 0x16
	necFrame = 0x100a

	rc5Unit = 0x20
	rc6Unit = 0x10
)

const (
	maxCode    = 119 // The longest code that the editor writes, in bytes.
	minOff     = 250 // The shortest off time, in microseconds.
	toggleTail = 0xa8
)

// FromHex returns the learned code for a command in Pronto Hex.
func FromHex(hex string) ([]byte, error) {
	fields := strings.Fields(hex)
	nec := len(fields) > 0 && strings.EqualFold(fields[0], "900A")
	if nec {
		// ParseProntoHex refuses this type, because no Classic file has it. The
		// rules for the other words are those of a learned command.
		fields[0] = "0000"
	}
	data, err := ccf.ParseProntoHex(strings.Join(fields, " "))
	if err != nil {
		return nil, err
	}
	words := make([]int, len(data)/2)
	for i := range words {
		words[i] = int(binary.BigEndian.Uint16(data[2*i:]))
	}
	kind, clock, body := words[0], words[1], words[4:]
	switch {
	case nec:
		if clock != necClock || words[2] != 0 || words[3] != 1 {
			return nil, fmt.Errorf("words 2 to 4 are %04X %04X %04X. A command of the type 900A needs 006D 0000 0001", clock, words[2], words[3])
		}
		once, repeat := necTimes(body)
		return encodeLearned(necClock, once, repeat)
	case kind == typeRC5 || kind == typeRC6:
		return encodeToggle(kind, clock, body)
	case kind == typeLearned:
		return encodeLearned(clock, body[:2*words[2]], body[2*words[2]:])
	}
	return nil, fmt.Errorf("an NG file cannot hold a command of the type %04X. Use a command of the type 0000, 5000, 6000 or 900A", kind)
}

// necTimes returns the times of an NEC code, whose four bytes go out from the
// lowest bit.
func necTimes(data []int) (once, repeat []int) {
	once = []int{0x157, 0xab}
	for _, w := range data {
		for _, b := range []int{w >> 8, w & 0xff} {
			for i := range 8 {
				space := necZero
				if b>>i&1 == 1 {
					space = necOne
				}
				once = append(once, necMark, space)
			}
		}
	}
	// The last off time fills the frame.
	fill := func(times []int) []int {
		rest := necFrame
		for _, t := range times {
			rest -= t
		}
		return append(times, rest)
	}
	return fill(append(once, necMark)), fill([]int{0x157, 0x55, necMark})
}

func encodeToggle(kind, clock int, body []int) ([]byte, error) {
	if clock != 0 && (clock < 0x71 || clock > 0x73) {
		return nil, fmt.Errorf("word 2 is %04X. A command of the type %04X needs 0000, 0071, 0072 or 0073", clock, kind)
	}
	system, command := body[0], body[1]
	maxSystem, maxCommand := 31, 127
	if kind == typeRC6 {
		maxSystem, maxCommand = 255, 255
	}
	if system > maxSystem || command > maxCommand {
		return nil, fmt.Errorf("words 5 and 6 are %04X %04X. A command of the type %04X needs at most %04X %04X", system, command, kind, maxSystem, maxCommand)
	}
	if slices.ContainsFunc(body[2:], func(w int) bool { return w != 0 }) {
		return nil, fmt.Errorf("words 7 and 8 are %04X %04X. An NG file holds one command, so use 0000 0000", body[2], body[3])
	}

	c := learned{period: 0x65, tail: toggleTail, table: []byte{rc5Unit, 2 * rc5Unit}}
	unit, levels := rc5Unit, rc5Levels
	if kind == typeRC6 {
		c.period, c.table = 0x64, []byte{rc6Unit, 2 * rc6Unit, 3 * rc6Unit, 6 * rc6Unit}
		unit, levels = rc6Unit, rc6Levels
	}
	for toggle := range 2 {
		var v variant
		for _, n := range runs(levels(system, command, toggle)) {
			v.repeat = append(v.repeat, event{value: slices.Index(c.table, byte(n*unit))}) //nolint:gosec // At most 6 units of 16.
		}
		c.variants = append(c.variants, v)
	}
	return c.bytes(flagsToggle), nil
}

// rc5Levels returns one level for each half of a bit. A one is off, then on.
func rc5Levels(system, command, toggle int) []int {
	bits := 1<<13 | (1-command>>6)<<12 | toggle<<11 | system<<6 | command&0x3f
	var levels []int
	for i := 13; i >= 0; i-- {
		b := bits >> i & 1
		levels = append(levels, 1-b, b)
	}
	return levels
}

// rc6Levels returns one level for each half of a bit. A one is on, then off, and
// the toggle bit has twice the length.
func rc6Levels(system, command, toggle int) []int {
	levels := []int{1, 1, 1, 1, 1, 1, 0, 0, 1, 0, 0, 1, 0, 1, 0, 1, toggle, toggle, 1 - toggle, 1 - toggle}
	for i := 15; i >= 0; i-- {
		b := (system<<8 | command) >> i & 1
		levels = append(levels, b, 1-b)
	}
	return levels
}

// runs returns the lengths of the on and off times, from the first on time to
// the last one.
func runs(levels []int) []int {
	levels = levels[slices.Index(levels, 1):]
	var lengths []int
	for i, l := range levels {
		if i == 0 || l != levels[i-1] {
			lengths = append(lengths, 0)
		}
		lengths[len(lengths)-1]++
	}
	if levels[len(levels)-1] == 0 {
		lengths = lengths[:len(lengths)-1]
	}
	return lengths
}

// encodeLearned returns the code for the times of a command, in words.
func encodeLearned(clock int, onceWords, repeatWords []int) ([]byte, error) {
	c := learned{period: divide(clock*prontoClock, periodUnit)}
	if c.period < minPeriod || c.period > 0xff {
		return nil, fmt.Errorf("word 2 is %04X, and an NG file cannot hold this carrier. Use a carrier from 15 to 400 kHz", clock)
	}

	// The form counts in whole microseconds before it uses the units of the table.
	times := make([]int, 0, len(onceWords)+len(repeatWords))
	for _, w := range slices.Concat(onceWords, repeatWords) {
		times = append(times, (w*clock*prontoClock+500)/1000)
	}
	last := len(times) - 1 // The last off time is not in the stream.
	unit := c.period * periodUnit
	entry := func(t int) int { return divide(1000*t, unit) }
	for i := 1; i < len(times); i += 2 {
		if times[i] >= minOff || i == last && len(repeatWords) == 0 {
			continue
		}
		// The on time before a short off time gives the difference. That is only
		// right when both entries of the table stay the same.
		on := times[i-1] + times[i] - minOff
		if on < 0 || entry(on) != entry(times[i-1]) || entry(minOff) != entry(times[i]) {
			return nil, fmt.Errorf("word %d is an off time below %d microseconds, which an NG file cannot hold. Use a longer time", 4+i+1, minOff)
		}
		times[i-1], times[i] = on, minOff
	}

	fits := func(t int) bool { return 2000*t < 509*unit } // The entry is below 255.
	counted := times
	if len(repeatWords) > 0 {
		counted = times[:last]
	}
	table := timeTable(counted, fits)
	if len(table) > maxTable {
		return nil, fmt.Errorf("this command has %d different times, and the limit of an NG file is %d. Use a simpler command", len(table), maxTable)
	}
	for _, t := range table {
		c.table = append(c.table, byte(entry(t))) //nolint:gosec // The table has only times that fit.
	}

	events := make([]event, last)
	for i, t := range times[:last] {
		if fits(t) {
			events[i].value = slices.Index(table, t)
			continue
		}
		v, err := gapByte(t)
		if err != nil {
			return nil, err
		}
		events[i] = event{gap: true, value: v}
	}
	v := variant{once: events}
	if len(repeatWords) > 0 {
		v.once, v.repeat = events[:len(onceWords)], events[len(onceWords):]
		tail, err := gapByte(times[last])
		if err != nil {
			return nil, err
		}
		c.tail = tail
	}
	c.variants = []variant{v}

	code := c.bytes(flagsPlain)
	if len(code) > maxCode {
		return nil, fmt.Errorf("this command needs %d bytes, and the limit of an NG file is %d. Use a shorter command", len(code), maxCode)
	}
	return code, nil
}

// timeTable returns the different times that fit, the most used one first. The
// exchange of two entries is part of the order that files have, so a stable sort
// gives other bytes.
func timeTable(times []int, fits func(int) bool) []int {
	var table []int
	counts := map[int]int{}
	for _, t := range times {
		if !fits(t) {
			continue
		}
		if counts[t] == 0 {
			table = append(table, t)
		}
		counts[t]++
	}
	for i := range table {
		most := i
		for j := i + 1; j < len(table); j++ {
			if counts[table[j]] > counts[table[most]] {
				most = j
			}
		}
		table[i], table[most] = table[most], table[i]
	}
	return table
}

// gapByte returns the byte for a gap in microseconds.
func gapByte(t int) (int, error) {
	t *= 1000
	if t <= 0x7f*shortGap {
		v := divide(t, shortGap)
		if v == 0 {
			// As the last off time, a zero tells that the code does not repeat.
			return 0, errors.New("the last off time is below 281 microseconds, which an NG file cannot hold. Use a longer time")
		}
		if 10*max(v*shortGap-t, t-v*shortGap) > t {
			return 0, fmt.Errorf("an off time of %d microseconds changes by more than 10 per cent in an NG file. Use %d", t/1000, divide(v*shortGap, 1000))
		}
		return v, nil
	}
	v := divide(t, longGap)
	if v > 0x7f {
		return 0, errors.New("this command has a gap above 285 milliseconds, which an NG file cannot hold. Use a shorter gap")
	}
	return 0x80 | v, nil
}

// bitWriter writes the bits of each byte from the lowest one.
type bitWriter struct {
	data []byte
	used int // The number of bits.
	ones int // The data bits that are 1 since the last other bit.
}

func (w *bitWriter) raw(v, n int) {
	for i := range n {
		if w.used%8 == 0 {
			w.data = append(w.data, 0)
		}
		w.data[w.used/8] |= byte(v>>i&1) << (w.used % 8)
		w.used++
	}
}

// symbol writes data. Four bits that are 1 look like the start of a control, so
// controlOnes follows them.
func (w *bitWriter) symbol(v, width int) {
	for i := range width {
		b := v >> i & 1
		w.raw(b, 1)
		w.ones = (w.ones + 1) * b
		if w.ones == 4 {
			w.raw(controlOnes, 4)
			w.ones = 0
		}
	}
}

func (w *bitWriter) control(v int) {
	w.raw(v<<4|0xf, 8)
	w.ones = 0
}

// bytes returns the code with its header.
func (c *learned) bytes(flags byte) []byte {
	width, widthControl := 4, controlWidth4
	switch {
	case len(c.table) <= 2:
		width, widthControl = 1, controlWidth1
	case len(c.table) <= 4:
		width, widthControl = 2, controlWidth2
	}
	var w bitWriter
	write := func(events []event) {
		for _, e := range events {
			if e.gap {
				w.symbol(0, width)
				w.control(controlGap)
				w.raw(e.value, 8)
			} else {
				w.symbol(e.value, width)
			}
		}
	}
	for i, v := range c.variants {
		if i > 0 {
			w.symbol(0, width)
		}
		w.control(controlStart)
		w.control(widthControl)
		write(v.once)
		if len(v.repeat) > 0 {
			if len(c.variants) == 1 { // The codes with two variants omit it.
				w.symbol(0, width)
			}
			w.control(controlRepeat)
			write(v.repeat)
		}
	}
	w.symbol(0, width)
	w.control(controlEnd)
	header := []byte{0, formByte, flags, byte(len(c.table)), byte(c.period), byte(c.tail)} //nolint:gosec // Each caller limits them.
	return slices.Concat(header, c.table, w.data)
}
