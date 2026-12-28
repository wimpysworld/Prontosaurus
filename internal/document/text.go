package document

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Capital returns a text that starts with a capital letter.
func Capital(s string) string {
	_, n := utf8.DecodeRuneInString(s)
	return strings.ToUpper(s[:n]) + s[n:]
}

// label returns a name for a list, on one line.
func label(name string) string {
	if name == "" {
		return "(no name)"
	}
	return strings.ReplaceAll(name, "\n", " ")
}

func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func latin1(text string) ([]byte, error) {
	var raw []byte
	for _, r := range text {
		if r > 0xff {
			return nil, fmt.Errorf("the remote has no character “%s”. Use another one", strings.Trim(strconv.QuoteRune(r), "'"))
		}
		raw = append(raw, byte(r)) //nolint:gosec // The check above limits r.
	}
	return raw, nil
}
