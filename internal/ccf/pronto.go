package ccf

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// prontoHeader is the number of words before the data: the type, the
// frequency, and the number of burst pairs that go out once and that repeat.
const prontoHeader = 4

// shortPairs holds the lowest number of repeating pairs of each type that names
// a code instead of its bursts: RC5, RC5x, RC6 and RC6A. The forms come from
// "Pronto IR Formats" in the wiki of hifi-remote.com, and from Marcel Majoor's
// description of the Pronto formats. In real files, most RC5 and RC6 codes have
// two pairs.
var shortPairs = map[uint16]uint16{0x5000: 1, 0x5001: 2, 0x6000: 1, 0x6001: 2}

// ParseProntoHex returns the data of an IRCode for a command in Pronto Hex.
// The error names the wrong word and the correction.
func ParseProntoHex(text string) ([]byte, error) {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return nil, errors.New("this command is empty. Enter its words, such as 0000 006D 0022 0002")
	}
	// Some files store a prefix before the data, so the limit is the lower one.
	if limit := (maxIR - fixedSizes[kindIRCode] - prefixSize) / 2; len(fields) > limit {
		return nil, fmt.Errorf("this command has %d words, and the limit is %d. Use a shorter command", len(fields), limit)
	}
	words := make([]uint16, len(fields))
	data := make([]byte, 0, 2*len(fields))
	for i, f := range fields {
		n, err := strconv.ParseUint(f, 16, 16)
		if err != nil || len(f) != 4 {
			return nil, fmt.Errorf("word %d is %.12q. Use four digits from 0 to 9 and A to F", i+1, f)
		}
		words[i] = uint16(n)
		data = binary.BigEndian.AppendUint16(data, words[i])
	}

	short, isShort := shortPairs[words[0]]
	if !isShort && words[0] != 0x0000 && words[0] != 0x0100 {
		return nil, fmt.Errorf("word 1 is the type %04X. Use a command of the type 0000, 0100, 5000, 5001, 6000 or 6001", words[0])
	}
	if len(words) < prontoHeader {
		return nil, fmt.Errorf("this command needs a header of %d words, and its length is %d. Enter the complete command", prontoHeader, len(words))
	}
	if isShort && (words[2] != 0 || words[3] < short || words[3] > 2) {
		need := "0000 0002"
		if short == 1 {
			need = "0000 0001 or 0000 0002"
		}
		return nil, fmt.Errorf("words 3 and 4 are %04X %04X. A command of the type %04X needs %s", words[2], words[3], words[0], need)
	}
	pairs := int(words[2]) + int(words[3])
	if pairs == 0 {
		return nil, errors.New("words 3 and 4 are both 0000, so this command sends nothing. Enter a command with burst pairs")
	}
	switch need := prontoHeader + 2*pairs; {
	case len(words) < need:
		return nil, fmt.Errorf("this command has %d words, and its header needs %d. Enter the complete command", len(words), need)
	case len(words) > need:
		return nil, fmt.Errorf("this command has %d words, and its header needs %d. Remove the words after word %d, or correct words 3 and 4", len(words), need, need)
	}
	return data, nil
}

// FormatProntoHex returns the data of any IRCode as words of four digits.
func FormatProntoHex(data []byte) string {
	var b strings.Builder
	for i, v := range data {
		if i > 0 && i%2 == 0 {
			b.WriteByte(' ')
		}
		fmt.Fprintf(&b, "%02X", v)
	}
	return b.String()
}
