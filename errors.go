package numeric

import "errors"

var (
	// ErrParseFormatNumeric wraps every error returned when text cannot be
	// parsed as a number. Use errors.Is to test for it, or for one of the more
	// specific errors below which it also wraps.
	ErrParseFormatNumeric = errors.New("invalid numeric format")

	// ErrMultipleUnderflowSymbols is returned when more than two '~' markers
	// are present. One marks a truncated value and two an approximate one.
	ErrMultipleUnderflowSymbols = errors.New("multiple underflow symbols (~) not allowed")

	// ErrMultipleOverflowSymbols is returned when more than one '<' marker is present.
	ErrMultipleOverflowSymbols = errors.New("multiple overflow symbols (<) not allowed")

	// ErrMultipleMinusSigns is returned when a '-' follows another sign.
	ErrMultipleMinusSigns = errors.New("multiple sign symbols (-) not allowed")

	// ErrMultiplePlusSigns is returned when a '+' follows another sign.
	ErrMultiplePlusSigns = errors.New("multiple sign symbols (+) not allowed")

	// ErrInvalidDecimalPoint is returned for a second decimal point, or one inside an exponent.
	ErrInvalidDecimalPoint = errors.New("invalid decimal points")

	// ErrMultipleExponents is returned when more than one exponent marker is present.
	ErrMultipleExponents = errors.New("multiple exponents")

	// ErrMultipleExponentSigns is returned when an exponent has more than one sign.
	ErrMultipleExponentSigns = errors.New("multiple exponent signs")

	// ErrNoExponentValue is returned when an exponent marker is not followed by digits.
	ErrNoExponentValue = errors.New("no exponent value")

	// ErrNoDigitsInInput is returned when the input has no mantissa digits.
	ErrNoDigitsInInput = errors.New("no digits in input")

	// ErrInvalidCharacter is returned for any character that cannot appear at that position.
	ErrInvalidCharacter = errors.New("invalid character")

	// ErrIntegerOutOfRange is returned by the range validators for an integer the type cannot hold.
	ErrIntegerOutOfRange = errors.New("integer value out of range for the numeric type")

	// ErrFloatOutOfRange is returned by the range validators for a float the type cannot hold.
	ErrFloatOutOfRange = errors.New("float value out of range for the numeric type")

	// ErrInvalidBinary is returned when binary data is not a valid encoding.
	ErrInvalidBinary = errors.New("invalid numeric binary encoding")

	// ErrNotExact is returned by Parse and ParseBytes for text that is well
	// formed but is not a plain number the type holds exactly: NaN, empty
	// text, a value marked inexact or overflowed, one out of range, or one
	// with more decimal places than the type has.
	ErrNotExact = errors.New("not an exactly representable number")
)

// RoundMode selects how Round and Quantize treat the digits they discard.
// All modes are exact: they never go through a float. A value that is not
// one of the constants below is not a mode, and rounding with it gives NaN.
type RoundMode int

const (
	// RoundTowards rounds toward zero (truncates).
	RoundTowards RoundMode = iota

	// RoundAway rounds away from zero whenever any discarded digit is non-zero.
	RoundAway

	// RoundHalfDown rounds to nearest; a value exactly half way goes toward zero.
	RoundHalfDown

	// RoundHalfUp rounds to nearest; a value exactly half way goes away from
	// zero. This is the rounding most people learn at school.
	RoundHalfUp

	// RoundHalfEven rounds to nearest; a value exactly half way goes to the
	// even neighbour. Also known as banker's rounding.
	RoundHalfEven

	// RoundCeiling rounds toward positive infinity.
	RoundCeiling

	// RoundFloor rounds toward negative infinity.
	RoundFloor
)

// String returns a short name for the mode, or "" if it is not a defined mode.
func (rm RoundMode) String() string {
	switch rm {
	case RoundTowards:
		return "towards"
	case RoundAway:
		return "away"
	case RoundHalfDown:
		return "1/2 down"
	case RoundHalfUp:
		return "1/2 up"
	case RoundHalfEven:
		return "1/2 even"
	case RoundCeiling:
		return "ceiling"
	case RoundFloor:
		return "floor"
	}
	return ""
}
