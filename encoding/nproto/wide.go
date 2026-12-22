package nproto

import (
	"fmt"

	"github.com/nehemming/numeric"
	"github.com/nehemming/numeric/n384"
	"github.com/nehemming/numeric/n512"
	"google.golang.org/genproto/googleapis/type/decimal"
)

// NewN384 returns a message holding n. Every value has a message, NaN, overflows
// and inexact values included.
func NewN384(n n384.Numeric) *N384 {
	x := &N384{}
	x.Set(n)

	return x
}

// Set makes x hold n, reusing the bytes x already has. Once x has held a
// value, Set does not allocate.
func (x *N384) Set(n n384.Numeric) {
	x.Value, _ = n.AppendBinary(x.Value[:0]) // AppendBinary never fails
}

// AsN384 returns the value x holds. A nil message, and one with an empty
// value, is zero.
//
// The error wraps numeric.ErrInvalidBinary if the bytes are not a 48-byte
// value the library could have written, and the result is then NaN. A value
// written as NaN, overflowed or inexact is read as it was written, with a nil
// error.
func (x *N384) AsN384() (n384.Numeric, error) {
	b := x.GetValue()
	if len(b) == 0 {
		return n384.Numeric{}, nil
	}
	var n n384.Numeric
	if err := n.UnmarshalBinary(b); err != nil {
		return n384.NaN(), err
	}

	return n, nil
}

// NewDecimalN384 returns a google.type.Decimal holding n as plain decimal text.
//
// A Decimal has no way to say NaN, overflow or inexact, so for such a value
// the result is nil and the error wraps numeric.ErrNotExact.
func NewDecimalN384(n n384.Numeric) (*decimal.Decimal, error) {
	if !n.IsExact() {
		return nil, fmt.Errorf("%w: %s", numeric.ErrNotExact, n)
	}

	return &decimal.Decimal{Value: n.String()}, nil
}

// FromDecimalN384 returns the value of d. A nil message, and one with an empty
// value, is zero, as google.type.Decimal specifies.
//
// The text is read as n384.Parse reads it. A value out of range, with more
// than 72 decimal places, or that is not a number is an error, and the result
// is NaN.
func FromDecimalN384(d *decimal.Decimal) (n384.Numeric, error) {
	s := d.GetValue()
	if s == "" {
		return n384.Numeric{}, nil
	}

	return n384.Parse(s)
}

// NewN512 returns a message holding n. Every value has a message, NaN, overflows
// and inexact values included.
func NewN512(n n512.Numeric) *N512 {
	x := &N512{}
	x.Set(n)

	return x
}

// Set makes x hold n, reusing the bytes x already has. Once x has held a
// value, Set does not allocate.
func (x *N512) Set(n n512.Numeric) {
	x.Value, _ = n.AppendBinary(x.Value[:0]) // AppendBinary never fails
}

// AsN512 returns the value x holds. A nil message, and one with an empty
// value, is zero.
//
// The error wraps numeric.ErrInvalidBinary if the bytes are not a 64-byte
// value the library could have written, and the result is then NaN. A value
// written as NaN, overflowed or inexact is read as it was written, with a nil
// error.
func (x *N512) AsN512() (n512.Numeric, error) {
	b := x.GetValue()
	if len(b) == 0 {
		return n512.Numeric{}, nil
	}
	var n n512.Numeric
	if err := n.UnmarshalBinary(b); err != nil {
		return n512.NaN(), err
	}

	return n, nil
}

// NewDecimalN512 returns a google.type.Decimal holding n as plain decimal text.
//
// A Decimal has no way to say NaN, overflow or inexact, so for such a value
// the result is nil and the error wraps numeric.ErrNotExact.
func NewDecimalN512(n n512.Numeric) (*decimal.Decimal, error) {
	if !n.IsExact() {
		return nil, fmt.Errorf("%w: %s", numeric.ErrNotExact, n)
	}

	return &decimal.Decimal{Value: n.String()}, nil
}

// FromDecimalN512 returns the value of d. A nil message, and one with an empty
// value, is zero, as google.type.Decimal specifies.
//
// The text is read as n512.Parse reads it. A value out of range, with more
// than 72 decimal places, or that is not a number is an error, and the result
// is NaN.
func FromDecimalN512(d *decimal.Decimal) (n512.Numeric, error) {
	s := d.GetValue()
	if s == "" {
		return n512.Numeric{}, nil
	}

	return n512.Parse(s)
}
