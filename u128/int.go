// Package u128 is an unsigned integer of 128 bits, held in 16 bytes with no
// pointers.
//
// Arithmetic is checked: Add, Sub, Mul and the rest return the result and
// whether it is the true one, so a result out of range cannot pass
// unnoticed. When it is not, the result is the true one wrapped to 128
// bits, as Go's own integers wrap. The Wrapping methods give that result
// alone, for code that wants it. Division by zero does not panic: it gives
// zero and false.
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
//	import wide "github.com/nehemming/numeric/u128"
//
// can move to another, such as u256, by changing that one line.
package u128

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/big"
	"math/bits"

	"github.com/nehemming/numeric/internal/base"
	"github.com/nehemming/numeric/internal/wordint"
)

// Int is an unsigned 128-bit integer, from 0 to 2^128 - 1. It is two 64-bit
// words, the more significant first. The zero value is the number zero. Int
// is a plain value: copy it, compare it with ==, and use it as a map key.
type Int struct {
	hi, lo uint64
}

const (
	// Bits is the size of an Int in bits.
	Bits = 128
	// Size is the size of an Int, and of its binary encoding, in bytes.
	Size = Bits / 8

	typeName = "u128.Int"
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
func One() Int { return Int{lo: 1} }

// MaxValue returns the largest Int, 2^128 - 1.
func MaxValue() Int { return Int{math.MaxUint64, math.MaxUint64} }

// MinValue returns the smallest Int, which is zero.
func MinValue() Int { return Int{} }

// FromUint64 returns v as an Int.
func FromUint64(v uint64) Int { return Int{lo: v} }

// FromInt64 returns v as an Int. ok is false, and the result zero, if v is
// negative.
func FromInt64(v int64) (x Int, ok bool) {
	if v < 0 {
		return Int{}, false
	}
	return Int{lo: uint64(v)}, true
}

// FromWords returns the Int with the given words, the more significant
// first.
func FromWords(hi, lo uint64) Int { return Int{hi, lo} }

// FromBig returns v as an Int. ok is false, and the result zero, if v is
// negative or too large.
func FromBig(v *big.Int) (x Int, ok bool) {
	if v.Sign() < 0 || v.BitLen() > Bits {
		return Int{}, false
	}
	var b [Size]byte
	v.FillBytes(b[:])
	return Int{binary.BigEndian.Uint64(b[:]), binary.BigEndian.Uint64(b[8:])}, true
}

// FromFloat64 returns f with its fraction discarded. ok is false, and the
// result zero, if f is NaN, negative by one or more, or too large.
func FromFloat64(f float64) (x Int, ok bool) {
	if !(f > -1 && f < 0x1p128) {
		return Int{}, false
	}
	if f < 1 {
		return Int{}, true
	}
	// A float64 of one or more is 53 bits and a shift.
	b := math.Float64bits(f)
	mant := b&(1<<52-1) | 1<<52
	shift := int(b>>52&0x7ff) - 1075
	if shift < 0 {
		return Int{lo: mant >> uint(-shift)}, true
	}
	return Int{lo: mant}.Lsh(uint(shift)), true
}

// FromString reads a decimal integer: digits, after an optional '+'. A '-'
// is accepted only before zero. Anything else is an error, and the result is
// then zero.
func FromString(s string) (Int, error) {
	var z [2]uint64
	neg, result := wordint.ParseSignedString(z[:], s)
	if result == wordint.ParseOK && neg && z[0]|z[1] != 0 {
		result = wordint.ParseOutOfRange
	}
	if result != wordint.ParseOK {
		return Int{}, wordint.ParseError(result, s)
	}
	return Int{z[0], z[1]}, nil
}

// FromBytes is FromString for a byte slice. It does not retain b.
func FromBytes(b []byte) (Int, error) {
	var z [2]uint64
	neg, result := wordint.ParseSignedBytes(z[:], b)
	if result == wordint.ParseOK && neg && z[0]|z[1] != 0 {
		result = wordint.ParseOutOfRange
	}
	if result != wordint.ParseOK {
		return Int{}, wordint.ParseError(result, string(b))
	}
	return Int{z[0], z[1]}, nil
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

// Words returns the two words of x, the more significant first.
func (x Int) Words() (hi, lo uint64) { return x.hi, x.lo }

// Big returns x as a new big.Int.
func (x Int) Big() *big.Int {
	var b [Size]byte
	binary.BigEndian.PutUint64(b[:], x.hi)
	binary.BigEndian.PutUint64(b[8:], x.lo)
	return new(big.Int).SetBytes(b[:])
}

// Add returns x + y, and whether that is in range.
func (x Int) Add(y Int) (sum Int, ok bool) {
	lo, c := bits.Add64(x.lo, y.lo, 0)
	hi, c := bits.Add64(x.hi, y.hi, c)
	return Int{hi, lo}, c == 0
}

// WrappingAdd returns x + y wrapped to 128 bits.
func (x Int) WrappingAdd(y Int) Int {
	lo, c := bits.Add64(x.lo, y.lo, 0)
	hi, _ := bits.Add64(x.hi, y.hi, c)
	return Int{hi, lo}
}

// Sub returns x - y, and whether that is in range: whether y is no larger
// than x.
func (x Int) Sub(y Int) (diff Int, ok bool) {
	lo, b := bits.Sub64(x.lo, y.lo, 0)
	hi, b := bits.Sub64(x.hi, y.hi, b)
	return Int{hi, lo}, b == 0
}

// WrappingSub returns x - y wrapped to 128 bits.
func (x Int) WrappingSub(y Int) Int {
	lo, b := bits.Sub64(x.lo, y.lo, 0)
	hi, _ := bits.Sub64(x.hi, y.hi, b)
	return Int{hi, lo}
}

// Mul returns x * y, and whether that is in range.
func (x Int) Mul(y Int) (product Int, ok bool) {
	hi, lo := bits.Mul64(x.lo, y.lo)
	h1, l1 := bits.Mul64(x.hi, y.lo)
	h2, l2 := bits.Mul64(x.lo, y.hi)
	hi, c1 := bits.Add64(hi, l1, 0)
	hi, c2 := bits.Add64(hi, l2, 0)
	// It fits if nothing landed above the second word: one of the two top
	// words is zero, and neither cross product nor either sum carried out.
	return Int{hi, lo}, (x.hi == 0 || y.hi == 0) && h1|h2|c1|c2 == 0
}

// WrappingMul returns x * y wrapped to 128 bits.
func (x Int) WrappingMul(y Int) Int {
	hi, lo := bits.Mul64(x.lo, y.lo)
	return Int{hi + x.hi*y.lo + x.lo*y.hi, lo}
}

// DivRem returns the quotient x / y and the remainder x % y. ok is false,
// and both results zero, if y is zero.
func (x Int) DivRem(y Int) (q, r Int, ok bool) {
	switch {
	case y.hi == 0 && y.lo == 0:
		return Int{}, Int{}, false
	case x.hi == 0 && y.hi == 0:
		return Int{lo: x.lo / y.lo}, Int{lo: x.lo % y.lo}, true
	case y.hi == 0:
		qh, rem := bits.Div64(0, x.hi, y.lo)
		ql, rem := bits.Div64(rem, x.lo, y.lo)
		return Int{qh, ql}, Int{lo: rem}, true
	}
	xs, ys := [2]uint64{x.hi, x.lo}, [2]uint64{y.hi, y.lo}
	var qs, rs [2]uint64
	wordint.DivRem(qs[:], rs[:], xs[:], ys[:])
	return Int{qs[0], qs[1]}, Int{rs[0], rs[1]}, true
}

// Div returns x / y, discarding the remainder. ok is false, and the result
// zero, if y is zero.
func (x Int) Div(y Int) (q Int, ok bool) {
	q, _, ok = x.DivRem(y)
	return q, ok
}

// Mod returns x % y. ok is false, and the result zero, if y is zero.
func (x Int) Mod(y Int) (r Int, ok bool) {
	_, r, ok = x.DivRem(y)
	return r, ok
}

// Neg returns -x, and whether that is in range: whether x is zero.
func (x Int) Neg() (Int, bool) {
	return x.WrappingNeg(), x.hi|x.lo == 0
}

// WrappingNeg returns -x wrapped to 128 bits: 2^128 - x, or zero for zero.
func (x Int) WrappingNeg() Int {
	lo, b := bits.Sub64(0, x.lo, 0)
	hi, _ := bits.Sub64(0, x.hi, b)
	return Int{hi, lo}
}

// Abs returns x, which is never negative, and true. It is here because the
// signed types have it.
func (x Int) Abs() (Int, bool) { return x, true }

// Pow returns x to the power exp, and whether that is in range. Anything to
// the power zero is one.
func (x Int) Pow(exp uint) (power Int, ok bool) {
	power, ok = One(), true
	for base, fits := x, true; ; {
		if exp&1 != 0 {
			var f bool
			power, f = power.Mul(base)
			ok = ok && f && fits
		}
		if exp >>= 1; exp == 0 {
			return power, ok
		}
		var f bool
		base, f = base.Mul(base)
		fits = fits && f
	}
}

// And returns the bitwise AND of x and y.
func (x Int) And(y Int) Int { return Int{x.hi & y.hi, x.lo & y.lo} }

// Or returns the bitwise OR of x and y.
func (x Int) Or(y Int) Int { return Int{x.hi | y.hi, x.lo | y.lo} }

// Xor returns the bitwise exclusive OR of x and y.
func (x Int) Xor(y Int) Int { return Int{x.hi ^ y.hi, x.lo ^ y.lo} }

// Not returns x with every bit inverted.
func (x Int) Not() Int { return Int{^x.hi, ^x.lo} }

// Lsh returns x shifted left by n bits. Bits shifted out at the top are
// lost, and a shift of 128 or more gives zero.
func (x Int) Lsh(n uint) Int {
	if n >= 64 {
		return Int{hi: x.lo << (n - 64)}
	}
	return Int{x.hi<<n | x.lo>>(64-n), x.lo << n}
}

// Rsh returns x shifted right by n bits. A shift of 128 or more gives zero.
func (x Int) Rsh(n uint) Int {
	if n >= 64 {
		return Int{lo: x.hi >> (n - 64)}
	}
	return Int{x.hi >> n, x.lo>>n | x.hi<<(64-n)}
}

// Bit returns bit i of x, 0 or 1, counting the least significant as bit 0.
// A bit above the top is 0.
func (x Int) Bit(i uint) uint {
	if i >= 64 {
		return uint(x.hi >> (i - 64) & 1)
	}
	return uint(x.lo >> i & 1)
}

// BitLen returns the number of bits needed to write x, which is 0 for zero.
func (x Int) BitLen() int {
	if x.hi != 0 {
		return 64 + bits.Len64(x.hi)
	}
	return bits.Len64(x.lo)
}

// TrailingZeros returns the number of zero bits below the lowest set bit of
// x, which is 128 for zero.
func (x Int) TrailingZeros() int {
	if x.lo != 0 {
		return bits.TrailingZeros64(x.lo)
	}
	return 64 + bits.TrailingZeros64(x.hi)
}

// Cmp compares x and y: -1 if x is less, 0 if they are equal, 1 if x is
// greater.
func (x Int) Cmp(y Int) int {
	switch {
	case x.hi != y.hi:
		if x.hi < y.hi {
			return -1
		}
		return 1
	case x.lo != y.lo:
		if x.lo < y.lo {
			return -1
		}
		return 1
	}
	return 0
}

// IsEqual reports whether x equals y. It is the same as ==.
func (x Int) IsEqual(y Int) bool { return x == y }

// IsLessThan reports whether x is less than y.
func (x Int) IsLessThan(y Int) bool { return x.hi < y.hi || x.hi == y.hi && x.lo < y.lo }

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
func (x Int) IsZero() bool { return x.hi|x.lo == 0 }

// Sign returns 0 if x is zero and 1 otherwise.
func (x Int) Sign() int {
	if x.hi|x.lo == 0 {
		return 0
	}
	return 1
}

// IsNegative reports whether x is below zero, which it never is.
func (x Int) IsNegative() bool { return false }

// IsPositive reports whether x is above zero.
func (x Int) IsPositive() bool { return x.hi|x.lo != 0 }

// Int64 returns x as an int64, and whether it fits. If it does not, v is the
// low 64 bits of x.
func (x Int) Int64() (v int64, ok bool) {
	return int64(x.lo), x.hi == 0 && x.lo <= math.MaxInt64
}

// Uint64 returns x as a uint64, and whether it fits. If it does not, v is
// the low 64 bits of x.
func (x Int) Uint64() (v uint64, ok bool) { return x.lo, x.hi == 0 }

// Float64 returns the float64 nearest to x.
func (x Int) Float64() float64 {
	if x.hi == 0 {
		return float64(x.lo)
	}
	return wordint.Float64([]uint64{x.hi, x.lo})
}

// String returns x in decimal.
func (x Int) String() string {
	var buf [wordint.MaxDecimalLen]byte
	return string(wordint.AppendDecimal(buf[:0], []uint64{x.hi, x.lo}))
}

// AppendText implements encoding.TextAppender: it appends x in decimal to b,
// and does not allocate if b has room.
func (x Int) AppendText(b []byte) ([]byte, error) {
	return wordint.AppendDecimal(b, []uint64{x.hi, x.lo}), nil
}

// MarshalText implements encoding.TextMarshaler.
func (x Int) MarshalText() ([]byte, error) {
	return wordint.AppendDecimal(nil, []uint64{x.hi, x.lo}), nil
}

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
	b := make([]byte, 1, wordint.MaxDecimalLen+2)
	b[0] = '"'
	return append(wordint.AppendDecimal(b, []uint64{x.hi, x.lo}), '"'), nil
}

// UnmarshalJSON implements json.Unmarshaler. It reads a JSON string or a
// JSON number, and leaves x as it was for null or on an error.
func (x *Int) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		return nil
	}
	text, ok := wordint.UnquoteJSON(data)
	if !ok {
		return wordint.ParseError(wordint.ParseBadChar, string(data))
	}
	return x.UnmarshalText(text)
}

// AppendBinary implements encoding.BinaryAppender. The encoding is the 16
// bytes of the value, most significant first. It is the same on every
// platform.
func (x Int) AppendBinary(b []byte) ([]byte, error) {
	return binary.BigEndian.AppendUint64(binary.BigEndian.AppendUint64(b, x.hi), x.lo), nil
}

// MarshalBinary implements encoding.BinaryMarshaler. See AppendBinary.
func (x Int) MarshalBinary() ([]byte, error) {
	return x.AppendBinary(make([]byte, 0, Size))
}

// UnmarshalBinary implements encoding.BinaryUnmarshaler. Data of the wrong
// length is an error wrapping ErrInvalidBinary, and leaves x as it was.
func (x *Int) UnmarshalBinary(data []byte) error {
	if len(data) != Size {
		return fmt.Errorf("%w: got %d bytes, want %d", ErrInvalidBinary, len(data), Size)
	}
	*x = Int{binary.BigEndian.Uint64(data), binary.BigEndian.Uint64(data[8:])}
	return nil
}

// Format implements fmt.Formatter.
//
//	%v %s %d   decimal
//	%x %X      hexadecimal; with '#', after 0x
//	%q         decimal in double quotes
//	%#v        u128.Int(decimal)
//
// '+' and ' ' put a sign or a space in front, and a width pads with spaces
// on the left, on the right with '-', or with zeros with '0'. Any other verb
// prints the usual %!verb(u128.Int=decimal) notice.
func (x Int) Format(f fmt.State, verb rune) {
	wordint.Format(f, verb, false, []uint64{x.hi, x.lo}, typeName)
}

// FormatSigned is Format for the signed type of the same size: it writes
// the number whose magnitude is x, negative if neg, under the given type
// name.
func (x Int) FormatSigned(f fmt.State, verb rune, neg bool, name string) {
	wordint.Format(f, verb, neg, []uint64{x.hi, x.lo}, name)
}
