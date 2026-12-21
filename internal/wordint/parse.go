package wordint

import (
	"fmt"

	"github.com/nehemming/numeric/internal/base"
)

// ParseSignedString sets z to the magnitude of the decimal integer s: an
// optional '+' or '-', then digits and nothing else. neg reports a '-'.
func ParseSignedString(z []uint64, s string) (neg bool, result int) {
	if len(s) > 0 && (s[0] == '+' || s[0] == '-') {
		neg, s = s[0] == '-', s[1:]
	}
	return neg, ParseString(z, s)
}

// ParseSignedBytes is ParseSignedString for a byte slice, which it does not
// keep.
func ParseSignedBytes(z []uint64, s []byte) (neg bool, result int) {
	if len(s) > 0 && (s[0] == '+' || s[0] == '-') {
		neg, s = s[0] == '-', s[1:]
	}
	return neg, ParseBytes(z, s)
}

// maxErrorEcho is the most of a rejected input an error repeats.
const maxErrorEcho = 64

// ParseError returns the error for a result other than ParseOK, naming the
// text that was refused, or nil for ParseOK.
func ParseError(result int, s string) error {
	var err base.Error
	switch result {
	case ParseOK:
		return nil
	case ParseNoDigits:
		err = base.ErrNoDigitsInInput
	case ParseBadChar:
		err = base.ErrInvalidCharacter
	default:
		err = base.ErrIntegerOutOfRange
	}
	if len(s) > maxErrorEcho {
		return fmt.Errorf("%w: %q... (%d bytes)", err, s[:maxErrorEcho], len(s))
	}
	return fmt.Errorf("%w: %q", err, s)
}

// UnquoteJSON returns the text of a JSON string or number: data without the
// double quotes around it, if it has them. ok is false for a string that is
// not closed or holds an escape, which no integer needs.
func UnquoteJSON(data []byte) (text []byte, ok bool) {
	if len(data) == 0 || data[0] != '"' {
		return data, true
	}
	if len(data) < 2 || data[len(data)-1] != '"' {
		return nil, false
	}
	text = data[1 : len(data)-1]
	for _, c := range text {
		if c == '\\' || c == '"' {
			return nil, false
		}
	}
	return text, true
}
