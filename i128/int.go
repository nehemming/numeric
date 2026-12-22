// Package i128 is a signed integer of 128 bits, held in 16 bytes with no
// pointers.
//
// Each 64-bit word holds one base-2^64 digit. The application chooses
// the unit, such as cents or a token's smallest denomination.
//
// Add, Sub and Mul return the result and a flag indicating whether it
// fits. On overflow they return the low 128 bits and false. The Wrapping
// methods return those bits directly. Division by zero returns zero and false.
//
// Nothing allocates except the methods that must return a new string, byte
// slice or big.Int, and each of the first two has an Append form that does
// not.
//
// Every integer type of this module has a package of its own, named for its
// sign and size, with the same names in each: a type called Int, FromString,
// Sum and the rest. A program that imports this package under a name of its
// own choosing,
//
//	import wide "github.com/nehemming/numeric/i128"
//
// can move to another, such as i256, by changing that one line.
package i128

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"math"
	"math/big"

	"github.com/nehemming/numeric/internal/base"
	"github.com/nehemming/numeric/u128"
)

// Int is a signed 128-bit integer, from -2^127 to 2^127 - 1, in two's
// complement: the same 16 bytes as the unsigned type of package u128, with
// the top bit as the sign. The zero value is the number zero. Int is a plain
// value: copy it, compare it with ==, and use it as a map key.
type Int struct {
	u u128.UInt
}

const (
	// Bits is the size of an Int in bits.
	Bits = u128.Bits
	// Size is the size of an Int, and of its binary encoding, in bytes.
	Size = u128.Size

	typeName = "i128.Int"
)

// The errors, which are the same in every package of this module.
const (
	// ErrNoDigitsInInput is returned for text with no digits.
	ErrNoDigitsInInput = base.ErrNoDigitsInInput
	// ErrInvalidCharacter is returned for text that is not a decimal integer.
	ErrInvalidCharacter = base.ErrInvalidCharacter
	// ErrIntegerOutOfRange is returned for a number the type cannot hold.
	ErrIntegerOutOfRange = base.ErrIntegerOutOfRange
	// ErrInvalidBinary is returned for a binary encoding of the wrong length.
	ErrInvalidBinary = base.ErrInvalidBinary
)

// Zero returns the number zero, which is also the zero value of Int.
func Zero() Int { return Int{} }

// One returns the number one.
func One() Int { return Int{u128.One()} }

// MaxValue returns the largest Int, 2^127 - 1.
func MaxValue() Int { return Int{u128.MaxValue().Rsh(1)} }

// MinValue returns the smallest Int, -2^127.
func MinValue() Int { return Int{u128.One().Lsh(Bits - 1)} }

// FromUint64 returns v as an Int.
func FromUint64(v uint64) Int { return Int{u128.FromUint64(v)} }

// FromInt64 returns v as an Int, and true: every int64 fits. The second
// result is here because the unsigned types need it.
func FromInt64(v int64) (x Int, ok bool) {
	if v < 0 {
		return Int{u128.FromUint64(uint64(-v)).WrappingNeg()}, true
	}
	return Int{u128.FromUint64(uint64(v))}, true
}

// FromU128 returns the unsigned v as an Int. ok is false if v is too large,
// and the result is then v wrapped: the same bits, read as signed.
func FromU128(v u128.UInt) (x Int, ok bool) { return Int{v}, v.Bit(Bits-1) == 0 }

// signed returns the value of the given magnitude, negative if neg, and
// whether it is in range. If it is not, the result is that value wrapped.
func signed(m u128.UInt, neg bool) (Int, bool) {
	if neg {
		x := Int{m.WrappingNeg()}
		return x, x.IsNegative() || m.IsZero()
	}
	return Int{m}, m.Bit(Bits-1) == 0
}

// FromBig returns v as an Int. ok is false, and the result zero, if v is out
// of range.
func FromBig(v *big.Int) (x Int, ok bool) {
	var abs big.Int
	m, ok := u128.FromBig(abs.Abs(v))
	if !ok {
		return Int{}, false
	}
	if x, ok = signed(m, v.Sign() < 0); !ok {
		return Int{}, false
	}
	return x, true
}

// FromFloat64 returns f with its fraction discarded. ok is false, and the
// result zero, if f is NaN or out of range.
func FromFloat64(f float64) (x Int, ok bool) {
	m, ok := u128.FromFloat64(math.Abs(f))
	if !ok {
		return Int{}, false
	}
	if x, ok = signed(m, f < 0); !ok {
		return Int{}, false
	}
	return x, true
}

// FromString reads a decimal integer: digits, after an optional '+' or '-'.
// Anything else is an error, and the result is then zero.
func FromString(s string) (Int, error) {
	digits, neg := s, false
	if len(s) > 0 && (s[0] == '+' || s[0] == '-') {
		digits, neg = s[1:], s[0] == '-'
	}
	if len(digits) > 0 && (digits[0] == '+' || digits[0] == '-') {
		return Int{}, fmt.Errorf("%w: %q", ErrInvalidCharacter, clip(s))
	}
	m, err := u128.FromString(digits)
	if err != nil {
		return Int{}, fmt.Errorf("%w: %q", cause(err), clip(s))
	}
	x, ok := signed(m, neg)
	if !ok {
		return Int{}, fmt.Errorf("%w: %q", ErrIntegerOutOfRange, clip(s))
	}
	return x, nil
}

// clip shortens a rejected input for an error message.
func clip(s string) string {
	if len(s) > 64 {
		return s[:64] + "..."
	}
	return s
}

// cause returns the package error that err, from the unsigned parser, wraps.
func cause(err error) base.Error {
	for _, e := range []base.Error{ErrNoDigitsInInput, ErrIntegerOutOfRange} {
		if errors.Is(err, e) {
			return e
		}
	}
	return ErrInvalidCharacter
}

// FromBytes is FromString for a byte slice. It does not retain b.
func FromBytes(b []byte) (Int, error) {
	digits, neg := b, false
	if len(b) > 0 && (b[0] == '+' || b[0] == '-') {
		digits, neg = b[1:], b[0] == '-'
	}
	if len(digits) > 0 && (digits[0] == '+' || digits[0] == '-') {
		return Int{}, fmt.Errorf("%w: %q", ErrInvalidCharacter, clip(string(b)))
	}
	m, err := u128.FromBytes(digits)
	if err != nil {
		return Int{}, fmt.Errorf("%w: %q", cause(err), clip(string(b)))
	}
	x, ok := signed(m, neg)
	if !ok {
		return Int{}, fmt.Errorf("%w: %q", ErrIntegerOutOfRange, clip(string(b)))
	}
	return x, nil
}

// Parse is FromString. An integer has no inexact form to refuse, so the two
// are the same; both names are here because the decimal packages have both.
func Parse(s string) (Int, error) { return FromString(s) }

// ParseBytes is FromBytes.
func ParseBytes(b []byte) (Int, error) { return FromBytes(b) }

// MustFromString is FromString for text known to be good, such as a
// constant: it panics on an error.
func MustFromString(s string) Int {
	x, err := FromString(s)
	if err != nil {
		panic(err)
	}
	return x
}

// Sum returns the sum of vals, or zero if there are none. ok is false if the
// running total went out of range at any point; the result is then the true
// total wrapped to 128 bits.
func Sum(vals ...Int) (sum Int, ok bool) {
	ok = true
	for i := range vals {
		var fits bool
		sum, fits = sum.Add(vals[i])
		ok = ok && fits
	}
	return sum, ok
}

// U128 returns x as the unsigned type of the same size. ok is false if x is
// negative, and the result is then x wrapped: the same bits, read as
// unsigned.
func (x Int) U128() (v u128.UInt, ok bool) { return x.u, !x.IsNegative() }

// Big returns x as a new big.Int.
func (x Int) Big() *big.Int {
	v := x.magnitude().Big()
	if x.IsNegative() {
		v.Neg(v)
	}
	return v
}

// Add returns x + y, and whether that is in range.
func (x Int) Add(y Int) (sum Int, ok bool) {
	sum = Int{x.u.WrappingAdd(y.u)}
	// It can only go wrong for two of the same sign, and then shows as a
	// result of the other.
	return sum, x.IsNegative() != y.IsNegative() || sum.IsNegative() == x.IsNegative()
}

// WrappingAdd returns x + y wrapped to 128 bits.
func (x Int) WrappingAdd(y Int) Int { return Int{x.u.WrappingAdd(y.u)} }

// Sub returns x - y, and whether that is in range.
func (x Int) Sub(y Int) (diff Int, ok bool) {
	diff = Int{x.u.WrappingSub(y.u)}
	return diff, x.IsNegative() == y.IsNegative() || diff.IsNegative() == x.IsNegative()
}

// WrappingSub returns x - y wrapped to 128 bits.
func (x Int) WrappingSub(y Int) Int { return Int{x.u.WrappingSub(y.u)} }

// Mul returns x * y, and whether that is in range.
func (x Int) Mul(y Int) (product Int, ok bool) {
	m, fits := x.magnitude().Mul(y.magnitude())
	product, ok = signed(m, x.IsNegative() != y.IsNegative())
	return product, ok && fits
}

// WrappingMul returns x * y wrapped to 128 bits.
func (x Int) WrappingMul(y Int) Int { return Int{x.u.WrappingMul(y.u)} }

// DivRem returns the quotient x / y, truncated toward zero, and the
// remainder x % y, which has the sign of x, as Go's own integers divide. ok
// is false, and both results zero, if y is zero. It is also false for the
// one quotient that is out of range, the smallest value divided by -1; the
// results are then that value and zero, as they are for Go's integers.
func (x Int) DivRem(y Int) (q, r Int, ok bool) {
	mq, mr, ok := x.magnitude().DivRem(y.magnitude())
	if !ok {
		return Int{}, Int{}, false
	}
	q, ok = signed(mq, x.IsNegative() != y.IsNegative())
	r, _ = signed(mr, x.IsNegative())
	return q, r, ok
}

// Div returns x / y, truncated toward zero. ok is as for DivRem.
func (x Int) Div(y Int) (q Int, ok bool) {
	q, _, ok = x.DivRem(y)
	return q, ok
}

// Mod returns x % y, which has the sign of x. ok is false, and the result
// zero, if y is zero.
func (x Int) Mod(y Int) (r Int, ok bool) {
	if y.IsZero() {
		return Int{}, false
	}
	_, r, _ = x.DivRem(y)
	return r, true
}

// Neg returns -x, and whether that is in range: it is for every value but
// the smallest.
func (x Int) Neg() (Int, bool) { return signed(x.magnitude(), !x.IsNegative()) }

// WrappingNeg returns -x wrapped to 128 bits, which leaves the smallest
// value as it is.
func (x Int) WrappingNeg() Int { return Int{x.u.WrappingNeg()} }

// Abs returns the absolute value of x, and whether that is in range: it is
// for every value but the smallest.
func (x Int) Abs() (Int, bool) { return signed(x.magnitude(), false) }

// Pow returns x to the power exp, and whether that is in range. Anything to
// the power zero is one.
func (x Int) Pow(exp uint) (power Int, ok bool) {
	m, fits := x.magnitude().Pow(exp)
	power, ok = signed(m, x.IsNegative() && exp&1 != 0)
	return power, ok && fits
}

// And returns the bitwise AND of x and y, in two's complement.
func (x Int) And(y Int) Int { return Int{x.u.And(y.u)} }

// Or returns the bitwise OR of x and y, in two's complement.
func (x Int) Or(y Int) Int { return Int{x.u.Or(y.u)} }

// Xor returns the bitwise exclusive OR of x and y, in two's complement.
func (x Int) Xor(y Int) Int { return Int{x.u.Xor(y.u)} }

// Not returns x with every bit inverted, which is -x - 1.
func (x Int) Not() Int { return Int{x.u.Not()} }

// Lsh returns x shifted left by n bits. Bits shifted out at the top are
// lost, and a shift of 128 or more gives zero.
func (x Int) Lsh(n uint) Int { return Int{x.u.Lsh(n)} }

// Rsh returns x shifted right by n bits, keeping its sign: x divided by two
// to the power n and rounded down. A shift of 128 or more gives zero, or -1
// for a negative x.
func (x Int) Rsh(n uint) Int {
	if x.IsNegative() {
		return Int{x.u.Not().Rsh(n).Not()}
	}
	return Int{x.u.Rsh(n)}
}

// Bit returns bit i of x in two's complement, 0 or 1, counting the least
// significant as bit 0. A bit above the top is 0.
func (x Int) Bit(i uint) uint { return x.u.Bit(i) }

// BitLen returns the number of bits needed to write the absolute value of
// x, which is 0 for zero.
func (x Int) BitLen() int { return x.magnitude().BitLen() }

// TrailingZeros returns the number of zero bits below the lowest set bit of
// x, which is 128 for zero.
func (x Int) TrailingZeros() int { return x.u.TrailingZeros() }

// Cmp compares x and y: -1 if x is less, 0 if they are equal, 1 if x is
// greater.
func (x Int) Cmp(y Int) int {
	if x.IsNegative() != y.IsNegative() {
		if x.IsNegative() {
			return -1
		}
		return 1
	}
	return x.u.Cmp(y.u) // two of the same sign order as their bits do
}

// IsEqual reports whether x equals y. It is the same as ==.
func (x Int) IsEqual(y Int) bool { return x == y }

// IsLessThan reports whether x is less than y.
func (x Int) IsLessThan(y Int) bool {
	if x.IsNegative() != y.IsNegative() {
		return x.IsNegative()
	}
	return x.u.IsLessThan(y.u)
}

// IsLessThanEqual reports whether x is less than or equal to y.
func (x Int) IsLessThanEqual(y Int) bool { return !y.IsLessThan(x) }

// IsGreaterThan reports whether x is greater than y.
func (x Int) IsGreaterThan(y Int) bool { return y.IsLessThan(x) }

// IsGreaterEqual reports whether x is greater than or equal to y.
func (x Int) IsGreaterEqual(y Int) bool { return !x.IsLessThan(y) }

// Min returns the smaller of x and y.
func (x Int) Min(y Int) Int {
	if y.IsLessThan(x) {
		return y
	}
	return x
}

// Max returns the larger of x and y.
func (x Int) Max(y Int) Int {
	if x.IsLessThan(y) {
		return y
	}
	return x
}

// IsZero reports whether x is zero.
func (x Int) IsZero() bool { return x.u.IsZero() }

// Sign returns -1 if x is negative, 0 if it is zero and 1 otherwise.
func (x Int) Sign() int {
	if x.IsNegative() {
		return -1
	}
	return x.u.Sign()
}

// IsNegative reports whether x is below zero.
func (x Int) IsNegative() bool { return x.u.Bit(Bits-1) != 0 }

// IsPositive reports whether x is above zero.
func (x Int) IsPositive() bool { return !x.IsNegative() && !x.u.IsZero() }

// Int64 returns x as an int64, and whether it fits. If it does not, v is the
// low 64 bits of x.
func (x Int) Int64() (v int64, ok bool) {
	low, _ := x.u.Uint64()
	v = int64(low)
	m, fits := x.magnitude().Uint64()
	if x.IsNegative() {
		return v, fits && m <= 1<<63
	}
	return v, fits && m <= math.MaxInt64
}

// Uint64 returns x as a uint64, and whether it fits. If it does not, v is
// the low 64 bits of x.
func (x Int) Uint64() (v uint64, ok bool) {
	v, ok = x.u.Uint64()
	return v, ok && !x.IsNegative()
}

// Float64 returns the float64 nearest to x.
func (x Int) Float64() float64 {
	if x.IsNegative() {
		return -x.magnitude().Float64()
	}
	return x.u.Float64()
}

// String returns x in decimal.
func (x Int) String() string {
	var buf [Size*3 + 2]byte
	b, _ := x.AppendText(buf[:0])
	return string(b)
}

// AppendText implements encoding.TextAppender: it appends x in decimal to b,
// and does not allocate if b has room.
func (x Int) AppendText(b []byte) ([]byte, error) {
	if x.IsNegative() {
		b = append(b, '-')
	}
	return x.magnitude().AppendText(b)
}

// MarshalText implements encoding.TextMarshaler.
func (x Int) MarshalText() ([]byte, error) { return x.AppendText(nil) }

// UnmarshalText implements encoding.TextUnmarshaler. On an error x is left
// as it was.
func (x *Int) UnmarshalText(text []byte) error {
	v, err := FromBytes(text)
	if err != nil {
		return err
	}
	*x = v
	return nil
}

// MarshalJSON implements json.Marshaler. The value is written as a JSON
// string, because a JSON number would be read as a float by most decoders
// and lose digits.
func (x Int) MarshalJSON() ([]byte, error) {
	b := make([]byte, 1, Size*3+4)
	b[0] = '"'
	b, _ = x.AppendText(b)
	return append(b, '"'), nil
}

// MarshalJSONTo implements json.MarshalerTo of encoding/json/v2. Both that
// package and encoding/json call it in preference to MarshalJSON. It writes
// the same JSON string, straight into the encoder's buffer.
func (x Int) MarshalJSONTo(enc *jsontext.Encoder) error {
	b := append(enc.AvailableBuffer(), '"')
	b, _ = x.AppendText(b)
	return enc.WriteValue(append(b, '"'))
}

// UnmarshalJSON implements json.Unmarshaler. It reads a JSON string or a
// JSON number, and leaves x as it was for null or on an error.
func (x *Int) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		return nil
	}
	if n := len(data); n >= 2 && data[0] == '"' && data[n-1] == '"' {
		data = data[1 : n-1]
	}
	return x.UnmarshalText(data)
}

// AppendBinary implements encoding.BinaryAppender. The encoding is the 16
// bytes of the value in two's complement, most significant first. It is the
// same on every platform.
func (x Int) AppendBinary(b []byte) ([]byte, error) { return x.u.AppendBinary(b) }

// MarshalBinary implements encoding.BinaryMarshaler. See AppendBinary.
func (x Int) MarshalBinary() ([]byte, error) { return x.u.MarshalBinary() }

// UnmarshalBinary implements encoding.BinaryUnmarshaler. Data of the wrong
// length is an error wrapping ErrInvalidBinary, and leaves x as it was.
func (x *Int) UnmarshalBinary(data []byte) error { return x.u.UnmarshalBinary(data) }

// Format implements fmt.Formatter.
//
//	%v %s %d   decimal
//	%x %X      hexadecimal, of the absolute value after the sign; with '#',
//	           after 0x
//	%q         decimal in double quotes
//	%#v        i128.Int(decimal)
//
// '+' and ' ' put a sign or a space in front of a number that is not
// negative, and a width pads with spaces on the left, on the right with '-',
// or with zeros after the sign with '0'. Any other verb prints the usual
// %!verb(i128.Int=decimal) notice.
func (x Int) Format(f fmt.State, verb rune) {
	x.magnitude().FormatSigned(f, verb, x.IsNegative(), typeName)
}

// magnitude returns the absolute value of x, which for the smallest value
// is one more than the largest and so is given unsigned.
func (x Int) magnitude() u128.UInt {
	if x.IsNegative() {
		return x.u.WrappingNeg()
	}
	return x.u
}
