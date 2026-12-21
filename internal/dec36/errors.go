package dec36

import "github.com/nehemming/numeric/internal/base"

// The errors and rounding modes are shared with every other numeric type of
// the module. They are defined, and documented, in internal/base.
const (
	ErrParseFormatNumeric       = base.ErrParseFormatNumeric
	ErrMultipleUnderflowSymbols = base.ErrMultipleUnderflowSymbols
	ErrMultipleOverflowSymbols  = base.ErrMultipleOverflowSymbols
	ErrMultipleMinusSigns       = base.ErrMultipleMinusSigns
	ErrMultiplePlusSigns        = base.ErrMultiplePlusSigns
	ErrInvalidDecimalPoint      = base.ErrInvalidDecimalPoint
	ErrMultipleExponents        = base.ErrMultipleExponents
	ErrMultipleExponentSigns    = base.ErrMultipleExponentSigns
	ErrNoExponentValue          = base.ErrNoExponentValue
	ErrNoDigitsInInput          = base.ErrNoDigitsInInput
	ErrInvalidCharacter         = base.ErrInvalidCharacter
	ErrIntegerOutOfRange        = base.ErrIntegerOutOfRange
	ErrFloatOutOfRange          = base.ErrFloatOutOfRange
	ErrInvalidBinary            = base.ErrInvalidBinary
	ErrNotExact                 = base.ErrNotExact
)

// RoundMode selects how Round and Quantize treat the digits they discard.
type RoundMode = base.RoundMode

// The rounding modes.
const (
	RoundTowards  = base.RoundTowards
	RoundAway     = base.RoundAway
	RoundHalfDown = base.RoundHalfDown
	RoundHalfUp   = base.RoundHalfUp
	RoundHalfEven = base.RoundHalfEven
	RoundCeiling  = base.RoundCeiling
	RoundFloor    = base.RoundFloor
)
