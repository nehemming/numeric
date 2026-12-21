package nproto

import (
	"fmt"

	"github.com/nehemming/numeric"
	"github.com/nehemming/numeric/i256"
	"github.com/nehemming/numeric/u256"
	"google.golang.org/genproto/googleapis/type/decimal"
)

// The integer messages. Each holds its number in the bytes the type's own
// AppendBinary writes: two's complement, most significant byte first.

// NewI128 returns a message holding v.
func NewI128(v numeric.I128) *I128 {
	x := &I128{}
	x.Set(v)

	return x
}

// Set makes x hold v, reusing the bytes x already has. Once x has held a
// value, Set does not allocate.
func (x *I128) Set(v numeric.I128) {
	x.Value, _ = v.AppendBinary(x.Value[:0]) // AppendBinary never fails
}

// AsI128 returns the value x holds. A nil message, and one with an empty
// value, is zero.
//
// A value of 32 bytes is read as a numeric.I256 and narrowed. If it does not
// fit, the error wraps numeric.ErrIntegerOutOfRange.
//
// A value of any other length is an error wrapping numeric.ErrInvalidBinary.
// The result is zero whenever there is an error.
func (x *I128) AsI128() (numeric.I128, error) {
	b := x.GetValue()
	switch len(b) {
	case 0:
		return numeric.I128{}, nil
	case 32:
		var other numeric.I256
		_ = other.UnmarshalBinary(b) // the length is right
		v, ok := other.I128()
		if !ok {
			return numeric.I128{}, fmt.Errorf("%w: %s as i128.Int", numeric.ErrIntegerOutOfRange, other)
		}

		return v, nil
	}
	var v numeric.I128
	if err := v.UnmarshalBinary(b); err != nil {
		return numeric.I128{}, err
	}

	return v, nil
}

// NewDecimalI128 returns a google.type.Decimal holding v in decimal.
func NewDecimalI128(v numeric.I128) *decimal.Decimal {
	return &decimal.Decimal{Value: v.String()}
}

// FromDecimalI128 returns the value of d. A nil message, and one with an empty
// value, is zero, as google.type.Decimal specifies.
//
// The text must be a whole number written in digits, after an optional
// sign. A Decimal may also carry a decimal point or an exponent; text with
// either is refused, with an error wrapping numeric.ErrInvalidCharacter,
// and not read as the whole number it may stand for. A number that does not
// fit is an error wrapping numeric.ErrIntegerOutOfRange. The result is zero
// whenever there is an error.
func FromDecimalI128(d *decimal.Decimal) (numeric.I128, error) {
	s := d.GetValue()
	if s == "" {
		return numeric.I128{}, nil
	}

	return numeric.I128FromString(s)
}

// NewU128 returns a message holding v.
func NewU128(v numeric.U128) *U128 {
	x := &U128{}
	x.Set(v)

	return x
}

// Set makes x hold v, reusing the bytes x already has. Once x has held a
// value, Set does not allocate.
func (x *U128) Set(v numeric.U128) {
	x.Value, _ = v.AppendBinary(x.Value[:0]) // AppendBinary never fails
}

// AsU128 returns the value x holds. A nil message, and one with an empty
// value, is zero.
//
// A value of 32 bytes is read as a numeric.U256 and narrowed. If it does not
// fit, the error wraps numeric.ErrIntegerOutOfRange.
//
// A value of any other length is an error wrapping numeric.ErrInvalidBinary.
// The result is zero whenever there is an error.
func (x *U128) AsU128() (numeric.U128, error) {
	b := x.GetValue()
	switch len(b) {
	case 0:
		return numeric.U128{}, nil
	case 32:
		var other numeric.U256
		_ = other.UnmarshalBinary(b) // the length is right
		v, ok := other.U128()
		if !ok {
			return numeric.U128{}, fmt.Errorf("%w: %s as u128.UInt", numeric.ErrIntegerOutOfRange, other)
		}

		return v, nil
	}
	var v numeric.U128
	if err := v.UnmarshalBinary(b); err != nil {
		return numeric.U128{}, err
	}

	return v, nil
}

// NewDecimalU128 returns a google.type.Decimal holding v in decimal.
func NewDecimalU128(v numeric.U128) *decimal.Decimal {
	return &decimal.Decimal{Value: v.String()}
}

// FromDecimalU128 returns the value of d. A nil message, and one with an empty
// value, is zero, as google.type.Decimal specifies.
//
// The text must be a whole number written in digits, after an optional
// sign. A Decimal may also carry a decimal point or an exponent; text with
// either is refused, with an error wrapping numeric.ErrInvalidCharacter,
// and not read as the whole number it may stand for. A number that does not
// fit is an error wrapping numeric.ErrIntegerOutOfRange. The result is zero
// whenever there is an error.
func FromDecimalU128(d *decimal.Decimal) (numeric.U128, error) {
	s := d.GetValue()
	if s == "" {
		return numeric.U128{}, nil
	}

	return numeric.U128FromString(s)
}

// NewI256 returns a message holding v.
func NewI256(v numeric.I256) *I256 {
	x := &I256{}
	x.Set(v)

	return x
}

// Set makes x hold v, reusing the bytes x already has. Once x has held a
// value, Set does not allocate.
func (x *I256) Set(v numeric.I256) {
	x.Value, _ = v.AppendBinary(x.Value[:0]) // AppendBinary never fails
}

// AsI256 returns the value x holds. A nil message, and one with an empty
// value, is zero.
//
// A value of 16 bytes is read as a numeric.I128 and widened, so that a field
// can change from I128 to I256 while older writers are still in use.
//
// A value of any other length is an error wrapping numeric.ErrInvalidBinary.
// The result is zero whenever there is an error.
func (x *I256) AsI256() (numeric.I256, error) {
	b := x.GetValue()
	switch len(b) {
	case 0:
		return numeric.I256{}, nil
	case 16:
		var other numeric.I128
		_ = other.UnmarshalBinary(b) // the length is right
		return i256.FromI128(other), nil
	}
	var v numeric.I256
	if err := v.UnmarshalBinary(b); err != nil {
		return numeric.I256{}, err
	}

	return v, nil
}

// NewDecimalI256 returns a google.type.Decimal holding v in decimal.
func NewDecimalI256(v numeric.I256) *decimal.Decimal {
	return &decimal.Decimal{Value: v.String()}
}

// FromDecimalI256 returns the value of d. A nil message, and one with an empty
// value, is zero, as google.type.Decimal specifies.
//
// The text must be a whole number written in digits, after an optional
// sign. A Decimal may also carry a decimal point or an exponent; text with
// either is refused, with an error wrapping numeric.ErrInvalidCharacter,
// and not read as the whole number it may stand for. A number that does not
// fit is an error wrapping numeric.ErrIntegerOutOfRange. The result is zero
// whenever there is an error.
func FromDecimalI256(d *decimal.Decimal) (numeric.I256, error) {
	s := d.GetValue()
	if s == "" {
		return numeric.I256{}, nil
	}

	return numeric.I256FromString(s)
}

// NewU256 returns a message holding v.
func NewU256(v numeric.U256) *U256 {
	x := &U256{}
	x.Set(v)

	return x
}

// Set makes x hold v, reusing the bytes x already has. Once x has held a
// value, Set does not allocate.
func (x *U256) Set(v numeric.U256) {
	x.Value, _ = v.AppendBinary(x.Value[:0]) // AppendBinary never fails
}

// AsU256 returns the value x holds. A nil message, and one with an empty
// value, is zero.
//
// A value of 16 bytes is read as a numeric.U128 and widened, so that a field
// can change from U128 to U256 while older writers are still in use.
//
// A value of any other length is an error wrapping numeric.ErrInvalidBinary.
// The result is zero whenever there is an error.
func (x *U256) AsU256() (numeric.U256, error) {
	b := x.GetValue()
	switch len(b) {
	case 0:
		return numeric.U256{}, nil
	case 16:
		var other numeric.U128
		_ = other.UnmarshalBinary(b) // the length is right
		return u256.FromU128(other), nil
	}
	var v numeric.U256
	if err := v.UnmarshalBinary(b); err != nil {
		return numeric.U256{}, err
	}

	return v, nil
}

// NewDecimalU256 returns a google.type.Decimal holding v in decimal.
func NewDecimalU256(v numeric.U256) *decimal.Decimal {
	return &decimal.Decimal{Value: v.String()}
}

// FromDecimalU256 returns the value of d. A nil message, and one with an empty
// value, is zero, as google.type.Decimal specifies.
//
// The text must be a whole number written in digits, after an optional
// sign. A Decimal may also carry a decimal point or an exponent; text with
// either is refused, with an error wrapping numeric.ErrInvalidCharacter,
// and not read as the whole number it may stand for. A number that does not
// fit is an error wrapping numeric.ErrIntegerOutOfRange. The result is zero
// whenever there is an error.
func FromDecimalU256(d *decimal.Decimal) (numeric.U256, error) {
	s := d.GetValue()
	if s == "" {
		return numeric.U256{}, nil
	}

	return numeric.U256FromString(s)
}
