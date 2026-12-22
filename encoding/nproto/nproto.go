package nproto

import (
	"fmt"

	"github.com/nehemming/numeric"
	"github.com/nehemming/numeric/n192"
	"google.golang.org/genproto/googleapis/type/decimal"
)

// The lengths of the binary forms.
const (
	sizeN256 = 32 // numeric.Numeric
	sizeN192 = 24 // numeric.N192
	sizeN128 = 16 // numeric.N128
)

// NewN256 returns a message holding n. Every value has a message, NaN, overflows
// and inexact values included.
func NewN256(n numeric.Numeric) *N256 {
	x := &N256{}
	x.Set(n)

	return x
}

// Set makes x hold n, reusing the bytes x already has. It is for a message
// that is filled, sent and filled again: once x has held a value, Set does
// not allocate.
func (x *N256) Set(n numeric.Numeric) {
	x.Value, _ = n.AppendBinary(x.Value[:0]) // AppendBinary never fails
}

// AsN256 returns the value x holds. A nil message, and one with an empty
// value, is zero.
//
// The error wraps numeric.ErrInvalidBinary if the bytes are not a value the
// library could have written, and the result is then NaN. A value that was
// written as NaN, overflowed or inexact is read as it was written, with a nil
// error.
//
// A value of 24 bytes is read as a numeric.N192 and widened, so that a
// field can change from N192 to N256 while older writers are still
// in use. A value of 16 bytes is read as a numeric.N128 and widened in the
// same way. A truncated N128 becomes approximate because its missing
// digits span many N256 steps. An overflow of either width becomes NaN.
func (x *N256) AsN256() (numeric.Numeric, error) {
	b := x.GetValue()
	switch len(b) {
	case 0:
		return numeric.Numeric{}, nil
	case sizeN192:
		n, err := decodeN192(b)

		return numeric.FromN192(n), err
	case sizeN128:
		n, err := decodeN128(b)

		return numeric.FromN128(n), err
	default:
		return decodeN256(b)
	}
}

// NewN192 returns a message holding n. Every value has a message, NaN,
// overflows and inexact values included.
func NewN192(n numeric.N192) *N192 {
	x := &N192{}
	x.Set(n)

	return x
}

// Set makes x hold n, reusing the bytes x already has. It is for a message
// that is filled, sent and filled again: once x has held a value, Set does
// not allocate.
func (x *N192) Set(n numeric.N192) {
	x.Value, _ = n.AppendBinary(x.Value[:0]) // AppendBinary never fails
}

// AsN192 returns the value x holds. A nil message, and one with an empty
// value, is zero.
//
// The error wraps numeric.ErrInvalidBinary if the bytes are not a value the
// library could have written, and the result is then NaN. A value that was
// written as NaN, overflowed or inexact is read as it was written, with a nil
// error.
//
// A value of 32 bytes is read as a numeric.Numeric and narrowed. If its whole
// part needs more than 18 digits the result is an overflow, with a nil error,
// as numeric.Numeric.N192 documents. A value of 16 bytes is read as a
// numeric.N128 and widened. A truncated N128 becomes approximate.
func (x *N192) AsN192() (numeric.N192, error) {
	b := x.GetValue()
	switch len(b) {
	case 0:
		return numeric.N192{}, nil
	case sizeN256:
		n, err := decodeN256(b)

		return n.N192(), err
	case sizeN128:
		n, err := decodeN128(b)

		return n192.FromN128(n), err
	default:
		return decodeN192(b)
	}
}

// NewDecimalN256 returns a google.type.Decimal holding n as plain decimal text,
// such as "-1234.5".
//
// A Decimal has no way to say NaN, overflow or inexact, so for such a value
// the result is nil and the error wraps numeric.ErrNotExact.
func NewDecimalN256(n numeric.Numeric) (*decimal.Decimal, error) {
	if !n.IsExact() {
		return nil, fmt.Errorf("%w: %s", numeric.ErrNotExact, n)
	}

	return &decimal.Decimal{Value: n.String()}, nil
}

// FromDecimalN256 returns the value of d. A nil message, and one with an empty
// value, is zero, as google.type.Decimal specifies.
//
// The text is read as numeric.Parse reads it, which accepts every form a
// Decimal allows: an optional sign, digits with an optional decimal point,
// and an optional exponent. ASCII white space around the number is ignored,
// which a Decimal does not provide for and which changes no value. Only a
// value the type holds exactly is accepted.
// For one that is out of range or has more than 36 decimal places the error
// wraps numeric.ErrNotExact, and for text that is not a number it wraps
// numeric.ErrParseFormatNumeric. The result is NaN whenever there is an
// error.
//
// To accept a value with too many decimal places and have it truncated and
// marked inexact, pass d.GetValue() to numeric.FromString instead.
func FromDecimalN256(d *decimal.Decimal) (numeric.Numeric, error) {
	s := d.GetValue()
	if s == "" {
		return numeric.Numeric{}, nil
	}

	return numeric.Parse(s)
}

// NewDecimalN192 returns a google.type.Decimal holding n as plain decimal text.
//
// A Decimal has no way to say NaN, overflow or inexact, so for such a value
// the result is nil and the error wraps numeric.ErrNotExact.
func NewDecimalN192(n numeric.N192) (*decimal.Decimal, error) {
	if !n.IsExact() {
		return nil, fmt.Errorf("%w: %s", numeric.ErrNotExact, n)
	}

	return &decimal.Decimal{Value: n.String()}, nil
}

// FromDecimalN192 returns the value of d as a numeric.N192. A nil message,
// and one with an empty value, is zero. In every other respect it is
// FromDecimalN256 for the narrower type: a whole part of more than 18 digits is
// out of range.
func FromDecimalN192(d *decimal.Decimal) (numeric.N192, error) {
	s := d.GetValue()
	if s == "" {
		return numeric.N192{}, nil
	}

	return numeric.N192Parse(s)
}

// NewN128 returns a message holding n. Every value has a message, NaN,
// overflows and inexact values included.
func NewN128(n numeric.N128) *N128 {
	x := &N128{}
	x.Set(n)

	return x
}

// Set makes x hold n, reusing the bytes x already has. Once x has held a
// value, Set does not allocate.
func (x *N128) Set(n numeric.N128) {
	x.Value, _ = n.AppendBinary(x.Value[:0]) // AppendBinary never fails
}

// AsN128 returns the value x holds. A nil message, and one with an empty
// value, is zero.
//
// The error wraps numeric.ErrInvalidBinary if the bytes are not a value the
// library could have written, and the result is then NaN.
//
// A value of 24 or 32 bytes is read as the wider type and narrowed, with a
// nil error: a whole part of more than 18 digits becomes an overflow, and
// decimal places past the 18th are cut off and the result marked inexact.
func (x *N128) AsN128() (numeric.N128, error) {
	b := x.GetValue()
	switch len(b) {
	case 0:
		return numeric.N128{}, nil
	case sizeN256:
		n, err := decodeN256(b)
		if err != nil {
			return numeric.N128NaN(), err
		}

		return n.N128(), nil
	case sizeN192:
		n, err := decodeN192(b)
		if err != nil {
			return numeric.N128NaN(), err
		}

		return n.N128(), nil
	default:
		return decodeN128(b)
	}
}

// NewDecimalN128 returns a google.type.Decimal holding n as plain decimal
// text.
//
// A Decimal has no way to say NaN, overflow or inexact, so for such a value
// the result is nil and the error wraps numeric.ErrNotExact.
func NewDecimalN128(n numeric.N128) (*decimal.Decimal, error) {
	if !n.IsExact() {
		return nil, fmt.Errorf("%w: %s", numeric.ErrNotExact, n)
	}

	return &decimal.Decimal{Value: n.String()}, nil
}

// FromDecimalN128 returns the value of d as a numeric.N128. A nil message,
// and one with an empty value, is zero. In every other respect it is
// FromDecimalN256 for the narrower type: a whole part of more than 18 digits is
// out of range, and so is a value with more than 18 decimal places.
func FromDecimalN128(d *decimal.Decimal) (numeric.N128, error) {
	s := d.GetValue()
	if s == "" {
		return numeric.N128{}, nil
	}

	return numeric.N128Parse(s)
}

// decodeN128 reads the 16-byte form, giving NaN with the error if b is not one.
func decodeN128(b []byte) (numeric.N128, error) {
	var n numeric.N128
	if err := n.UnmarshalBinary(b); err != nil {
		return numeric.N128NaN(), err
	}

	return n, nil
}

// decode reads the 32-byte form, giving NaN with the error if b is not one.
func decodeN256(b []byte) (numeric.Numeric, error) {
	var n numeric.Numeric
	if err := n.UnmarshalBinary(b); err != nil {
		return numeric.NaN(), err
	}

	return n, nil
}

// decodeN192 reads the 24-byte form, giving NaN with the error if b is not one.
func decodeN192(b []byte) (numeric.N192, error) {
	var n numeric.N192
	if err := n.UnmarshalBinary(b); err != nil {
		return numeric.N192NaN(), err
	}

	return n, nil
}
