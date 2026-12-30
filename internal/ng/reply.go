package ng

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	// makerForm finds the number of Philips, and not a part of a longer number.
	makerForm   = regexp.MustCompile(`(^|[^0-9])35243([^0-9]|$)`)
	batteryForm = regexp.MustCompile(`^ACK[ \r\n]*([0-9]{1,9})[ \r\n]*$`)

	errForm = errors.New("the reply does not have the expected form")
	// errDigit refuses a number of GCFI or GVCF that can be wrong: the Philips
	// software drops the character before each CR of these two replies, because the
	// remote sends an LF there.
	errDigit = errors.New("a digit is directly before the end of a value")
)

// models returns the names of the models of a family.
func (f Family) models() []string {
	if f == Colour {
		return []string{"TSU7000", "TSU7500", "RU980", "RU990"}
	}
	return []string{"TSU3000", "TSU3500", "RU950", "RU960"}
}

func refused(reply string) bool { return strings.Contains(reply, "NAK") }

func checkMaker(reply string) error {
	if refused(reply) || !makerForm.MatchString(reply) {
		return errors.New("ng: the remote does not report the maker number of Philips")
	}
	return nil
}

// parseModel finds the one model of the family that the reply names.
func parseModel(reply string, family Family) (string, error) {
	if refused(reply) {
		return "", errors.New("ng: the remote refuses the question about its model")
	}
	model := ""
	for _, name := range family.models() {
		if !strings.Contains(reply, name) {
			continue
		}
		if model != "" {
			return "", errors.New("ng: the remote reports more than one model")
		}
		model = name
	}
	if model == "" {
		return "", fmt.Errorf("ng: the remote does not report a model of the %s family", family)
	}
	return model, nil
}

func parseBattery(reply string) (int, error) {
	match := batteryForm.FindStringSubmatch(reply)
	if match == nil {
		return 0, errForm
	}
	return strconv.Atoi(match[1])
}

// madeForm is the date and the time in a GCFI reply, with a space between them.
var madeForm = regexp.MustCompile(`([0-9]{4})/([0-9]{2})/([0-9]{2})\s+(?:CF_CreationTime )?([0-9]{2}:[0-9]{2}:[0-9]{2})\s*$`)

// parseSize fills in the size of the configuration, the largest size, and for a
// colour remote the place. For a grey remote, it also fills in the date.
func (id *Identity) parseSize(reply string) error {
	if id.Family == Grey {
		items, err := splitItems(reply)
		if err != nil {
			return err
		}
		// The Philips software takes the largest size from a shorter reply. Here
		// that would be a wrong size, because the end of the reply can be lost.
		const last = 10
		if len(items) <= last {
			return errForm
		}
		offset, err := itemNumber(items[last])
		if err != nil {
			return err
		}
		id.Size = offset + 1
		if most, err := itemNumber(items[8]); err == nil && most >= id.Size {
			id.Largest = most
		}
		if made := madeForm.FindStringSubmatch(items[6] + " " + items[7]); made != nil {
			id.Made = made[1] + "-" + made[2] + "-" + made[3] + " " + made[4]
		}
		return nil
	}
	reply, ok := strings.CutPrefix(reply, "ACK")
	if !ok {
		return errForm
	}
	items, err := splitItems(reply)
	if err != nil {
		return err
	}
	if len(items) == 4 && strings.Trim(items[0], " \n") == "" {
		items = items[1:] // ACK has its own end.
	}
	if len(items) != 3 {
		return errForm
	}
	var numbers [3]int64
	for i, item := range items {
		if numbers[i], err = itemNumber(item); err != nil {
			return err
		}
	}
	if numbers[1] > numbers[2]+headColour {
		return errors.New("the size is more than the largest size")
	}
	id.Start, id.Size, id.Largest = numbers[0], numbers[1], numbers[2]
	return nil
}

// splitItems returns the items of a reply, each without the CR at its end. It
// refuses a last item without an end, because the number of items gives their
// meaning.
func splitItems(reply string) ([]string, error) {
	items := strings.Split(reply, "\r")
	last := len(items) - 1
	if strings.Trim(items[last], " \n") != "" {
		return nil, errForm
	}
	return items[:last], nil
}

// itemNumber returns the number in an item. It is the text after the first
// space, or the whole item without a space.
func itemNumber(item string) (int64, error) {
	if item != "" && item[len(item)-1] >= '0' && item[len(item)-1] <= '9' {
		return 0, errDigit
	}
	item = strings.Trim(item, " \n")
	if _, value, ok := strings.Cut(item, " "); ok {
		item = strings.TrimSpace(value)
	}
	number, err := strconv.ParseUint(item, 10, 32)
	if err != nil {
		return 0, errForm
	}
	return int64(number), nil
}
