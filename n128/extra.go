package n128 //nolint:revive // the package comment is in doc.go, which is generated

import (
	"encoding/binary"
	"fmt"

	"github.com/nehemming/numeric/internal/dec36"
)

// The methods here are the ones this type does not take, as it does the
// rest, from the arithmetic it shares with package n192.

// Truncate returns n with every digit after the given number of decimal
// places discarded. It is Round(places, RoundTowards).
func (n Numeric) Truncate(places int) Numeric {
	return n.Round(places, RoundTowards)
}

// RoundSignificant returns n rounded to the given number of significant
// digits using mode: 123.456 to two digits is 120, and 0.05049 to two is
// 0.05. It is Round at the decimal place that many digits below the leading
// digit of n, and treats marked values, NaN and overflow exactly as Round
// does. Zero has no leading digit and is returned as it is. Fewer than one
// digit gives NaN.
//
// Rounding up can carry into a new leading digit, as 9.96 to two digits
// gives 10; the result is then exact to one digit fewer than asked, never
// more.
func (n Numeric) RoundSignificant(digits int, mode RoundMode) Numeric {
	switch {
	case digits < 1:
		return NaN()
	case n.IsNaN() || n.HasOverflow():
		return n.Round(0, mode)
	case n.IsZero():
		return n
	}
	// The leading digit is Precision digits above the last place in use.
	top := n.Precision() - n.Scale() - 1
	// No value has more than 36 digits, and asking for more must not
	// overflow the subtraction below.
	digits = min(digits, 36)
	return n.Round(digits-1-top, mode)
}

// fracDigits is the number of decimal places the type holds.
const fracDigits = 18

// StringFixed returns n rounded half away from zero to places decimal places
// and written with exactly that many, so 1.5 at two places is "1.50". places
// is held between zero and the number of decimal places the type holds. The
// '~' marker of a finite value is not written, and a result that is all
// zeros has no minus sign. A value that rounds up past
// the range is written as the limit of the range, a 1 followed by zeros. NaN
// and an overflow are written as String writes them.
func (n Numeric) StringFixed(places int) string {
	w := n.v.Wide()
	if w.HasOverflow() {
		// The wider type would write its own limit, which has more places.
		return w.String()
	}
	return w.StringFixed(min(places, fracDigits))
}

// AppendFixed appends the text StringFixed would return to b. It does not
// allocate if b has room.
func (n Numeric) AppendFixed(b []byte, places int) []byte {
	w := n.v.Wide()
	if w.HasOverflow() {
		b, _ = w.AppendText(b) // AppendText never fails
		return b
	}
	return w.AppendFixed(b, min(places, fracDigits))
}

// binarySize is the length of the binary encoding.
const binarySize = 16

// AppendBinary implements encoding.BinaryAppender. The encoding is the 16
// bytes of the value: its two 64-bit words, each big-endian, as the package
// documentation lays them out. It is the same on every platform.
func (n Numeric) AppendBinary(b []byte) ([]byte, error) {
	w0, w1 := n.v.Words()
	return binary.BigEndian.AppendUint64(binary.BigEndian.AppendUint64(b, w0), w1), nil
}

// MarshalBinary implements encoding.BinaryMarshaler. See AppendBinary.
func (n Numeric) MarshalBinary() ([]byte, error) {
	return n.AppendBinary(make([]byte, 0, binarySize))
}

// UnmarshalBinary implements encoding.BinaryUnmarshaler. It rejects data of
// the wrong length, or with a field out of range, with an error wrapping
// ErrInvalidBinary, leaving n unchanged. Data that is in range but not what
// AppendBinary writes, such as a negative exact zero, is accepted as the
// value it stands for.
func (n *Numeric) UnmarshalBinary(data []byte) error {
	if len(data) != binarySize {
		return fmt.Errorf("%w: got %d bytes, want %d", ErrInvalidBinary, len(data), binarySize)
	}
	v, ok := dec36.N128FromWords(binary.BigEndian.Uint64(data), binary.BigEndian.Uint64(data[8:]))
	if !ok {
		return fmt.Errorf("%w: a field is out of range", ErrInvalidBinary)
	}
	n.v = v
	return nil
}
