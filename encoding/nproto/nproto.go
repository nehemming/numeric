package nproto

import (
	"fmt"

	"github.com/nehemming/numeric"
	"github.com/nehemming/numeric/n192"
	"google.golang.org/genproto/googleapis/type/decimal"
)

// The lengths of the binary forms.
const (
	size   = 32 // numeric.Numeric
	size24 = 24 // numeric.N192
	size16 = 16 // numeric.N128
)

// New returns a message holding n. Every value has a message, NaN, overflows
// and inexact values included.
func New(n numeric.Numeric) *Numeric {
	x := &Numeric{}
	x.Set(n)

	return x
}

// Set makes x hold n, reusing the bytes x already has. It is for a message
// that is filled, sent and filled again: once x has held a value, Set does
// not allocate.
func (x *Numeric) Set(n numeric.Numeric) {
	x.Value, _ = n.AppendBinary(x.Value[:0]) // AppendBinary never fails
}

// AsNumeric returns the value x holds. A nil message, and one with an empty
// value, is zero.
//
// The error wraps numeric.ErrInvalidBinary if the bytes are not a value the
// library could have written, and the result is then NaN. A value that was
// written as NaN, overflowed or inexact is read as it was written, with a nil
// error.
//
// A value of 24 bytes is read as a numeric.N192 and widened, so that a
// field can change from Numeric24 to Numeric while older writers are still
// in use. A value of 16 bytes is read as a numeric.N128 and widened in the
// same way. Widening is exact, except that an overflow of the narrower type
// becomes NaN, as numeric.N192.Numeric documents.
func (x *Numeric) AsNumeric() (numeric.Numeric, error) {
	b := x.GetValue()
	switch len(b) {
	case 0:
		return numeric.Numeric{}, nil
	case size24:
		n, err := decode24(b)

		return numeric.FromN192(n), err
	case size16:
		n, err := decode16(b)

		return numeric.FromN128(n), err
	default:
		return decode(b)
	}
}

// New24 returns a message holding n. Every value has a message, NaN,
// overflows and inexact values included.
func New24(n numeric.N192) *Numeric24 {
	x := &Numeric24{}
	x.Set(n)

	return x
}

// Set makes x hold n, reusing the bytes x already has. It is for a message
// that is filled, sent and filled again: once x has held a value, Set does
// not allocate.
func (x *Numeric24) Set(n numeric.N192) {
	x.Value, _ = n.AppendBinary(x.Value[:0]) // AppendBinary never fails
}

// AsNumeric24 returns the value x holds. A nil message, and one with an empty
// value, is zero.
//
// The error wraps numeric.ErrInvalidBinary if the bytes are not a value the
// library could have written, and the result is then NaN. A value that was
// written as NaN, overflowed or inexact is read as it was written, with a nil
// error.
//
// A value of 32 bytes is read as a numeric.Numeric and narrowed. If its whole
// part needs more than 18 digits the result is an overflow, with a nil error,
// as numeric.Numeric.Numeric24 documents. A value of 16 bytes is read as a
// numeric.N128 and widened.
func (x *Numeric24) AsNumeric24() (numeric.N192, error) {
	b := x.GetValue()
	switch len(b) {
	case 0:
		return numeric.N192{}, nil
	case size:
		n, err := decode(b)

		return n.N192(), err
	case size16:
		n, err := decode16(b)

		return n192.FromN128(n), err
	default:
		return decode24(b)
	}
}

// NewDecimal returns a google.type.Decimal holding n as plain decimal text,
// such as "-1234.5".
//
// A Decimal has no way to say NaN, overflow or inexact, so for such a value
// the result is nil and the error wraps numeric.ErrNotExact.
func NewDecimal(n numeric.Numeric) (*decimal.Decimal, error) {
	if !n.IsExact() {
		return nil, fmt.Errorf("%w: %s", numeric.ErrNotExact, n)
	}

	return &decimal.Decimal{Value: n.String()}, nil
}

// FromDecimal returns the value of d. A nil message, and one with an empty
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
func FromDecimal(d *decimal.Decimal) (numeric.Numeric, error) {
	s := d.GetValue()
	if s == "" {
		return numeric.Numeric{}, nil
	}

	return numeric.Parse(s)
}

// NewDecimal24 returns a google.type.Decimal holding n as plain decimal text.
//
// A Decimal has no way to say NaN, overflow or inexact, so for such a value
// the result is nil and the error wraps numeric.ErrNotExact.
func NewDecimal24(n numeric.N192) (*decimal.Decimal, error) {
	if !n.IsExact() {
		return nil, fmt.Errorf("%w: %s", numeric.ErrNotExact, n)
	}

	return &decimal.Decimal{Value: n.String()}, nil
}

// FromDecimal24 returns the value of d as a numeric.N192. A nil message,
// and one with an empty value, is zero. In every other respect it is
// FromDecimal for the narrower type: a whole part of more than 18 digits is
// out of range.
func FromDecimal24(d *decimal.Decimal) (numeric.N192, error) {
	s := d.GetValue()
	if s == "" {
		return numeric.N192{}, nil
	}

	return numeric.N192Parse(s)
}

// New128 returns a message holding n. Every value has a message, NaN,
// overflows and inexact values included.
func New128(n numeric.N128) *N128 {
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
	case size:
		n, err := decode(b)
		if err != nil {
			return numeric.N128NaN(), err
		}

		return n.N128(), nil
	case size24:
		n, err := decode24(b)
		if err != nil {
			return numeric.N128NaN(), err
		}

		return n.N128(), nil
	default:
		return decode16(b)
	}
}

// NewDecimal128 returns a google.type.Decimal holding n as plain decimal
// text.
//
// A Decimal has no way to say NaN, overflow or inexact, so for such a value
// the result is nil and the error wraps numeric.ErrNotExact.
func NewDecimal128(n numeric.N128) (*decimal.Decimal, error) {
	if !n.IsExact() {
		return nil, fmt.Errorf("%w: %s", numeric.ErrNotExact, n)
	}

	return &decimal.Decimal{Value: n.String()}, nil
}

// FromDecimal128 returns the value of d as a numeric.N128. A nil message,
// and one with an empty value, is zero. In every other respect it is
// FromDecimal for the narrower type: a whole part of more than 18 digits is
// out of range, and so is a value with more than 18 decimal places.
func FromDecimal128(d *decimal.Decimal) (numeric.N128, error) {
	s := d.GetValue()
	if s == "" {
		return numeric.N128{}, nil
	}

	return numeric.N128Parse(s)
}

// decode16 reads the 16-byte form, giving NaN with the error if b is not one.
func decode16(b []byte) (numeric.N128, error) {
	var n numeric.N128
	if err := n.UnmarshalBinary(b); err != nil {
		return numeric.N128NaN(), err
	}

	return n, nil
}

// decode reads the 32-byte form, giving NaN with the error if b is not one.
func decode(b []byte) (numeric.Numeric, error) {
	var n numeric.Numeric
	if err := n.UnmarshalBinary(b); err != nil {
		return numeric.NaN(), err
	}

	return n, nil
}

// decode24 reads the 24-byte form, giving NaN with the error if b is not one.
func decode24(b []byte) (numeric.N192, error) {
	var n numeric.N192
	if err := n.UnmarshalBinary(b); err != nil {
		return numeric.N192NaN(), err
	}

	return n, nil
}
