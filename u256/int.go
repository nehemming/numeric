// Package u256 is an unsigned integer of 256 bits, held in 32 bytes with no
// pointers.
//
// Each 64-bit word holds one base-2^64 digit. The application chooses
// the unit, such as cents or a token's smallest denomination.
//
// Add, Sub and Mul return the result and a flag indicating whether it
// fits. On overflow they return the low 256 bits and false. The Wrapping
// methods return those bits directly. Division by zero returns zero and false.
//
// Nothing allocates except the methods that must return a new string, byte
// slice or big.Int, and each of the first two has an Append form that does
// not.
//
// Every integer type of this module has a package of its own, named for its
// sign and size, with the same names in each: a type called UInt, FromString,
// Sum and the rest. A program that imports this package under a name of its
// own choosing,
//
//	import wide "github.com/nehemming/numeric/u256"
//
// can move to another, such as u128, by changing that one line.
package u256

import (
	"encoding/binary"
	"encoding/json/jsontext"
	"fmt"
	"math"
	"math/big"
	"math/bits"

	"github.com/nehemming/numeric/internal/base"
	"github.com/nehemming/numeric/internal/wordint"
)

// UInt is an unsigned 256-bit integer, from 0 to 2^256 - 1. It is four 64-bit
// words, the most significant first. The zero value is the number zero. UInt
// is a plain value: copy it, compare it with ==, and use it as a map key.
type UInt struct {
	w0, w1, w2, w3 uint64
}

const (
	// Bits is the size of a UInt in bits.
	Bits = 256
	// Size is the size of a UInt, and of its binary encoding, in bytes.
	Size = Bits / 8

	typeName = "u256.UInt"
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

// Zero returns the number zero, which is also the zero value of UInt.
func Zero() UInt { return UInt{} }

// One returns the number one.
func One() UInt { return UInt{w3: 1} }

// MaxValue returns the largest UInt, 2^256 - 1.
func MaxValue() UInt {
	return UInt{math.MaxUint64, math.MaxUint64, math.MaxUint64, math.MaxUint64}
}

// MinValue returns the smallest UInt, which is zero.
func MinValue() UInt { return UInt{} }

// FromUint64 returns v as a UInt.
func FromUint64(v uint64) UInt { return UInt{w3: v} }

// FromInt64 returns v as a UInt. ok is false, and the result zero, if v is
// negative.
func FromInt64(v int64) (x UInt, ok bool) {
	if v < 0 {
		return UInt{}, false
	}
	return UInt{w3: uint64(v)}, true
}

// FromWords returns the UInt with the given words, the most significant
// first.
func FromWords(w [4]uint64) UInt { return UInt{w[0], w[1], w[2], w[3]} }

// fromLittle is the reverse of little.
func fromLittle(w *[4]uint64) UInt { return UInt{w[3], w[2], w[1], w[0]} }

// FromBig returns v as a UInt. ok is false, and the result zero, if v is
// negative or too large.
func FromBig(v *big.Int) (x UInt, ok bool) {
	if v.Sign() < 0 || v.BitLen() > Bits {
		return UInt{}, false
	}
	var b [Size]byte
	v.FillBytes(b[:])
	_ = x.UnmarshalBinary(b[:])
	return x, true
}

// FromFloat64 returns f with its fraction discarded. ok is false, and the
// result zero, if f is NaN, negative by one or more, or too large.
func FromFloat64(f float64) (x UInt, ok bool) {
	if !(f > -1 && f < 0x1p256) {
		return UInt{}, false
	}
	if f < 1 {
		return UInt{}, true
	}
	// A float64 of one or more is 53 bits and a shift.
	b := math.Float64bits(f)
	mant := b&(1<<52-1) | 1<<52
	shift := int(b>>52&0x7ff) - 1075
	if shift < 0 {
		return UInt{w3: mant >> uint(-shift)}, true
	}
	return UInt{w3: mant}.Lsh(uint(shift)), true
}

// FromString reads a decimal integer: digits, after an optional '+'. A '-'
// is accepted only before zero. Anything else is an error, and the result is
// then zero.
func FromString(s string) (UInt, error) {
	var z [4]uint64
	neg, result := wordint.ParseSignedString(z[:], s)
	if result == wordint.ParseOK && neg && !wordint.IsZero(z[:]) {
		result = wordint.ParseOutOfRange
	}
	if result != wordint.ParseOK {
		return UInt{}, wordint.ParseError(result, s)
	}
	return FromWords(z), nil
}

// FromBytes is FromString for a byte slice. It does not retain b.
func FromBytes(b []byte) (UInt, error) {
	var z [4]uint64
	neg, result := wordint.ParseSignedBytes(z[:], b)
	if result == wordint.ParseOK && neg && !wordint.IsZero(z[:]) {
		result = wordint.ParseOutOfRange
	}
	if result != wordint.ParseOK {
		return UInt{}, wordint.ParseError(result, string(b))
	}
	return FromWords(z), nil
}

// Parse is FromString. An integer has no inexact form to refuse, so the two
// are the same; both names are here because the decimal packages have both.
func Parse(s string) (UInt, error) { return FromString(s) }

// ParseBytes is FromBytes.
func ParseBytes(b []byte) (UInt, error) { return FromBytes(b) }

// MustFromString is FromString for text known to be good, such as a
// constant: it panics on an error.
func MustFromString(s string) UInt {
	x, err := FromString(s)
	if err != nil {
		panic(err)
	}
	return x
}

// Sum returns the sum of vals, or zero if there are none. ok is false if the
// running total went out of range at any point; the result is then the true
// total wrapped to 256 bits.
func Sum(vals ...UInt) (sum UInt, ok bool) {
	ok = true
	for i := range vals {
		var fits bool
		sum, fits = sum.Add(vals[i])
		ok = ok && fits
	}
	return sum, ok
}

// Words returns the four words of x, the most significant first.
func (x UInt) Words() [4]uint64 { return [4]uint64{x.w0, x.w1, x.w2, x.w3} }

// Big returns x as a new big.Int.
func (x UInt) Big() *big.Int {
	var b [Size]byte
	bin, _ := x.AppendBinary(b[:0])
	return new(big.Int).SetBytes(bin)
}

// Add returns x + y, and whether that is in range.
func (x UInt) Add(y UInt) (sum UInt, ok bool) {
	w3, c := bits.Add64(x.w3, y.w3, 0)
	w2, c := bits.Add64(x.w2, y.w2, c)
	w1, c := bits.Add64(x.w1, y.w1, c)
	w0, c := bits.Add64(x.w0, y.w0, c)
	return UInt{w0, w1, w2, w3}, c == 0
}

// WrappingAdd returns x + y wrapped to 256 bits.
func (x UInt) WrappingAdd(y UInt) UInt {
	sum, _ := x.Add(y)
	return sum
}

// Sub returns x - y, and whether that is in range: whether y is no larger
// than x.
func (x UInt) Sub(y UInt) (diff UInt, ok bool) {
	w3, b := bits.Sub64(x.w3, y.w3, 0)
	w2, b := bits.Sub64(x.w2, y.w2, b)
	w1, b := bits.Sub64(x.w1, y.w1, b)
	w0, b := bits.Sub64(x.w0, y.w0, b)
	return UInt{w0, w1, w2, w3}, b == 0
}

// WrappingSub returns x - y wrapped to 256 bits.
func (x UInt) WrappingSub(y UInt) UInt {
	diff, _ := x.Sub(y)
	return diff
}

// Mul returns x * y, and whether that is in range.
func (x UInt) Mul(y UInt) (product UInt, ok bool) {
	if x.w0|x.w1|x.w2|y.w0|y.w1|y.w2 == 0 {
		hi, lo := bits.Mul64(x.w3, y.w3) // two single words, the usual case
		return UInt{w2: hi, w3: lo}, true
	}
	// Each word of one by each word of the other, the least significant
	// first, into eight words. It fits if the top four are zero.
	a, b := x.little(), y.little()
	var p [8]uint64
	for i := range a {
		var carry uint64
		for j := range b {
			hi, lo := bits.Mul64(a[i], b[j])
			var c uint64
			lo, c = bits.Add64(lo, p[i+j], 0)
			hi += c
			lo, c = bits.Add64(lo, carry, 0)
			hi += c
			p[i+j], carry = lo, hi
		}
		p[i+4] = carry
	}
	return UInt{p[3], p[2], p[1], p[0]}, p[4]|p[5]|p[6]|p[7] == 0
}

// WrappingMul returns x * y wrapped to 256 bits.
func (x UInt) WrappingMul(y UInt) UInt {
	product, _ := x.Mul(y)
	return product
}

// DivRem returns the quotient x / y and the remainder x % y. ok is false,
// and both results zero, if y is zero.
func (x UInt) DivRem(y UInt) (q, r UInt, ok bool) {
	switch {
	case y.IsZero():
		return UInt{}, UInt{}, false
	case x.w0|x.w1|x.w2|y.w0|y.w1|y.w2 == 0:
		return UInt{w3: x.w3 / y.w3}, UInt{w3: x.w3 % y.w3}, true
	}
	xs, ys := x.Words(), y.Words()
	var qs, rs [4]uint64
	wordint.DivRem(qs[:], rs[:], xs[:], ys[:])
	return FromWords(qs), FromWords(rs), true
}

// Div returns x / y, discarding the remainder. ok is false, and the result
// zero, if y is zero.
func (x UInt) Div(y UInt) (q UInt, ok bool) {
	q, _, ok = x.DivRem(y)
	return q, ok
}

// Mod returns x % y. ok is false, and the result zero, if y is zero.
func (x UInt) Mod(y UInt) (r UInt, ok bool) {
	_, r, ok = x.DivRem(y)
	return r, ok
}

// Neg returns -x, and whether that is in range: whether x is zero.
func (x UInt) Neg() (UInt, bool) {
	return x.WrappingNeg(), x.IsZero()
}

// WrappingNeg returns -x wrapped to 256 bits: 2^256 - x, or zero for zero.
func (x UInt) WrappingNeg() UInt {
	return UInt{}.WrappingSub(x)
}

// Abs returns x, which is never negative, and true. It is here because the
// signed types have it.
func (x UInt) Abs() (UInt, bool) { return x, true }

// Pow returns x to the power exp, and whether that is in range. Anything to
// the power zero is one.
func (x UInt) Pow(exp uint) (power UInt, ok bool) {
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
func (x UInt) And(y UInt) UInt {
	return UInt{x.w0 & y.w0, x.w1 & y.w1, x.w2 & y.w2, x.w3 & y.w3}
}

// Or returns the bitwise OR of x and y.
func (x UInt) Or(y UInt) UInt {
	return UInt{x.w0 | y.w0, x.w1 | y.w1, x.w2 | y.w2, x.w3 | y.w3}
}

// Xor returns the bitwise exclusive OR of x and y.
func (x UInt) Xor(y UInt) UInt {
	return UInt{x.w0 ^ y.w0, x.w1 ^ y.w1, x.w2 ^ y.w2, x.w3 ^ y.w3}
}

// Not returns x with every bit inverted.
func (x UInt) Not() UInt { return UInt{^x.w0, ^x.w1, ^x.w2, ^x.w3} }

// Lsh returns x shifted left by n bits. Bits shifted out at the top are
// lost, and a shift of 256 or more gives zero.
func (x UInt) Lsh(n uint) UInt {
	if n >= Bits {
		return UInt{}
	}
	// Whole words first, then the bits within a word.
	a := x.little()
	var z [4]uint64
	words, shift := int(n/64), n%64
	for i := 3; i >= words; i-- {
		z[i] = a[i-words] << shift
		if i > words {
			z[i] |= a[i-words-1] >> (64 - shift)
		}
	}
	return fromLittle(&z)
}

// Rsh returns x shifted right by n bits. A shift of 256 or more gives zero.
func (x UInt) Rsh(n uint) UInt {
	if n >= Bits {
		return UInt{}
	}
	a := x.little()
	var z [4]uint64
	words, shift := int(n/64), n%64
	for i := 0; i+words < 4; i++ {
		z[i] = a[i+words] >> shift
		if i+words+1 < 4 {
			z[i] |= a[i+words+1] << (64 - shift)
		}
	}
	return fromLittle(&z)
}

// Bit returns bit i of x, 0 or 1, counting the least significant as bit 0.
// A bit above the top is 0.
func (x UInt) Bit(i uint) uint {
	if i >= Bits {
		return 0
	}
	a := x.little()
	return uint(a[i/64] >> (i % 64) & 1)
}

// BitLen returns the number of bits needed to write x, which is 0 for zero.
func (x UInt) BitLen() int {
	w := x.Words()
	return wordint.BitLen(w[:])
}

// TrailingZeros returns the number of zero bits below the lowest set bit of
// x, which is 256 for zero.
func (x UInt) TrailingZeros() int {
	for i, w := range x.little() {
		if w != 0 {
			return 64*i + bits.TrailingZeros64(w)
		}
	}
	return Bits
}

// Cmp compares x and y: -1 if x is less, 0 if they are equal, 1 if x is
// greater.
func (x UInt) Cmp(y UInt) int {
	switch {
	case x == y:
		return 0
	case x.IsLessThan(y):
		return -1
	}
	return 1
}

// IsEqual reports whether x equals y. It is the same as ==.
func (x UInt) IsEqual(y UInt) bool { return x == y }

// IsLessThan reports whether x is less than y.
func (x UInt) IsLessThan(y UInt) bool {
	_, fits := x.Sub(y) // x is less exactly when taking y from it borrows
	return !fits
}

// IsLessThanEqual reports whether x is less than or equal to y.
func (x UInt) IsLessThanEqual(y UInt) bool { return !y.IsLessThan(x) }

// IsGreaterThan reports whether x is greater than y.
func (x UInt) IsGreaterThan(y UInt) bool { return y.IsLessThan(x) }

// IsGreaterEqual reports whether x is greater than or equal to y.
func (x UInt) IsGreaterEqual(y UInt) bool { return !x.IsLessThan(y) }

// Min returns the smaller of x and y.
func (x UInt) Min(y UInt) UInt {
	if y.IsLessThan(x) {
		return y
	}
	return x
}

// Max returns the larger of x and y.
func (x UInt) Max(y UInt) UInt {
	if x.IsLessThan(y) {
		return y
	}
	return x
}

// IsZero reports whether x is zero.
func (x UInt) IsZero() bool { return x.w0|x.w1|x.w2|x.w3 == 0 }

// Sign returns 0 if x is zero and 1 otherwise.
func (x UInt) Sign() int {
	if x.IsZero() {
		return 0
	}
	return 1
}

// IsNegative reports whether x is below zero, which it never is.
func (x UInt) IsNegative() bool { return false }

// IsPositive reports whether x is above zero.
func (x UInt) IsPositive() bool { return !x.IsZero() }

// Int64 returns x as an int64, and whether it fits. If it does not, v is the
// low 64 bits of x.
func (x UInt) Int64() (v int64, ok bool) {
	return int64(x.w3), x.w0|x.w1|x.w2 == 0 && x.w3 <= math.MaxInt64
}

// Uint64 returns x as a uint64, and whether it fits. If it does not, v is
// the low 64 bits of x.
func (x UInt) Uint64() (v uint64, ok bool) { return x.w3, x.w0|x.w1|x.w2 == 0 }

// Float64 returns the float64 nearest to x.
func (x UInt) Float64() float64 {
	return wordint.Float64([]uint64{x.w0, x.w1, x.w2, x.w3})
}

// String returns x in decimal.
func (x UInt) String() string {
	var buf [wordint.MaxDecimalLen]byte
	return string(wordint.AppendDecimal(buf[:0], []uint64{x.w0, x.w1, x.w2, x.w3}))
}

// AppendText implements encoding.TextAppender: it appends x in decimal to b,
// and does not allocate if b has room.
func (x UInt) AppendText(b []byte) ([]byte, error) {
	return wordint.AppendDecimal(b, []uint64{x.w0, x.w1, x.w2, x.w3}), nil
}

// MarshalText implements encoding.TextMarshaler.
func (x UInt) MarshalText() ([]byte, error) {
	return wordint.AppendDecimal(nil, []uint64{x.w0, x.w1, x.w2, x.w3}), nil
}

// UnmarshalText implements encoding.TextUnmarshaler. On an error x is left
// as it was.
func (x *UInt) UnmarshalText(text []byte) error {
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
func (x UInt) MarshalJSON() ([]byte, error) {
	b := make([]byte, 1, wordint.MaxDecimalLen+2)
	b[0] = '"'
	return append(wordint.AppendDecimal(b, []uint64{x.w0, x.w1, x.w2, x.w3}), '"'), nil
}

// MarshalJSONTo implements json.MarshalerTo of encoding/json/v2. Both that
// package and encoding/json call it in preference to MarshalJSON. It writes
// the same JSON string, straight into the encoder's buffer.
func (x UInt) MarshalJSONTo(enc *jsontext.Encoder) error {
	b := append(enc.AvailableBuffer(), '"')
	b, _ = x.AppendText(b)
	return enc.WriteValue(append(b, '"'))
}

// UnmarshalJSON implements json.Unmarshaler. It reads a JSON string or a
// JSON number, and leaves x as it was for null or on an error.
func (x *UInt) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		return nil
	}
	text, ok := wordint.UnquoteJSON(data)
	if !ok {
		return wordint.ParseError(wordint.ParseBadChar, string(data))
	}
	return x.UnmarshalText(text)
}

// AppendBinary implements encoding.BinaryAppender. The encoding is the 32
// bytes of the value, most significant first. It is the same on every
// platform.
func (x UInt) AppendBinary(b []byte) ([]byte, error) {
	for _, w := range x.Words() {
		b = binary.BigEndian.AppendUint64(b, w)
	}
	return b, nil
}

// MarshalBinary implements encoding.BinaryMarshaler. See AppendBinary.
func (x UInt) MarshalBinary() ([]byte, error) {
	return x.AppendBinary(make([]byte, 0, Size))
}

// UnmarshalBinary implements encoding.BinaryUnmarshaler. Data of the wrong
// length is an error wrapping ErrInvalidBinary, and leaves x as it was.
func (x *UInt) UnmarshalBinary(data []byte) error {
	if len(data) != Size {
		return fmt.Errorf("%w: got %d bytes, want %d", ErrInvalidBinary, len(data), Size)
	}
	*x = UInt{binary.BigEndian.Uint64(data), binary.BigEndian.Uint64(data[8:]), binary.BigEndian.Uint64(data[16:]), binary.BigEndian.Uint64(data[24:])}
	return nil
}

// Format implements fmt.Formatter.
//
//	%v %s %d   decimal
//	%x %X      hexadecimal; with '#', after 0x
//	%q         decimal in double quotes
//	%#v        u256.UInt(decimal)
//
// '+' and ' ' put a sign or a space in front, and a width pads with spaces
// on the left, on the right with '-', or with zeros with '0'. Any other verb
// prints the usual %!verb(u256.UInt=decimal) notice.
func (x UInt) Format(f fmt.State, verb rune) {
	wordint.Format(f, verb, false, []uint64{x.w0, x.w1, x.w2, x.w3}, typeName)
}

// FormatSigned is Format for the signed type of the same size: it writes
// the number whose magnitude is x, negative if neg, under the given type
// name.
func (x UInt) FormatSigned(f fmt.State, verb rune, neg bool, name string) {
	wordint.Format(f, verb, neg, []uint64{x.w0, x.w1, x.w2, x.w3}, name)
}

// little returns the words of x, the least significant first.
func (x UInt) little() [4]uint64 { return [4]uint64{x.w3, x.w2, x.w1, x.w0} }
