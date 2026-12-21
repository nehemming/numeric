package dec36

import (
	"encoding/json/jsontext"
	"fmt"
)

// Zero is the value zero. It is the same as the zero value of the type.
var Zero = Numeric{}

// FromString parses s, which may be any text String writes. See the package
// documentation for the accepted syntax. Invalid input gives NaN and an error
// wrapping ErrParseFormatNumeric.
//
// The digits after '<' are not read as a value, with one exception: the
// text the narrower type writes for an overflow, read as the wider type. It
// holds the largest value of the narrower type, and a value beyond that may
// well be inside the wider range. The wider type reads it as NaN, as the
// conversion of such a value is, and not as an overflow of its own.
//
// A nil error does not mean an ordinary number. Empty or blank input and
// "NaN" give NaN; the '~' and '<' marks are accepted; digits beyond the range
// or the decimal places of the type give an overflow or an inexact value.
// Check IsExact, or use Parse, which makes all of those errors, for text
// from outside the program.
func FromString(s string) (Numeric, error) {
	var z f256
	err := parseString(z[:], s)
	return z.pack(), err
}

// FromBytes is FromString for a byte slice. It does not retain b.
func FromBytes(b []byte) (Numeric, error) {
	var z f256
	err := parseBytes(z[:], b)
	return z.pack(), err
}

// Parse reads a plain number, and is the function to use on text that is not
// trusted. It accepts the same syntax as FromString but only a value the type
// holds exactly, so a nil error means an ordinary, exact number.
//
// Everything FromString would report through a mark is an error here, wrapping
// ErrNotExact: empty text and "NaN", text marked with '~' or '<', a value out
// of range, and one with more decimal places than the type has. As for
// FromString, the result is NaN whenever there is an error.
func Parse(s string) (Numeric, error) {
	var z f256
	err := parseStringStrict(z[:], s)
	return z.pack(), err
}

// ParseBytes is the strict parser for a byte slice. It does not retain b.
func ParseBytes(b []byte) (Numeric, error) {
	var z f256
	err := parseBytesStrict(z[:], b)
	return z.pack(), err
}

// MustFromString is FromString for text known to be valid, such as a constant
// in source code. It panics if s cannot be parsed.
func MustFromString(s string) Numeric {
	n, err := FromString(s)
	if err != nil {
		panic(err)
	}
	return n
}

// FromInt returns i as a Numeric. If i is outside the range of the type the
// result is an overflow.
func FromInt(i int64) Numeric {
	return f256FromInt(i)
}

// FromFloat64 returns the shortest decimal that round-trips to f, which is
// the number a person would write for that float: FromFloat64(0.1) is 0.1.
// A NaN float gives NaN, and the infinities and any float beyond the range
// give an overflow. A float with digits past the last decimal place is
// truncated there and marked so.
//
// A float64 carries at most 17 significant digits, so prefer FromString or
// FromInt whenever the exact decimal value is known.
func FromFloat64(f float64) Numeric {
	var z f256
	fromFloat64(z[:], f)
	return z.pack()
}

// One returns 1, or -1 if isNeg is true.
func One(isNeg bool) Numeric {
	if isNeg {
		return FromInt(-1)
	}
	return FromInt(1)
}

// NaN returns a Numeric that is not a number.
func NaN() Numeric {
	var z f256
	setNaN(z[:])
	return z.pack()
}

// Sum returns the sum of vals, or zero if there are none.
//
// The total is accumulated exactly before it is brought back into range, so
// the result does not depend on the order of vals: Sum(max, 1, -1) is max,
// where max.Add(1).Sub(1) is NaN, the overflow in the middle having lost
// track of the value.
func Sum(vals ...Numeric) Numeric {
	// Adding exact values in turn is itself exact, and so already the right
	// answer, until a running total leaves the range or a marked value turns
	// up. Then the whole sum is taken again the long way.
	var z Numeric
	for i := range vals {
		z = z.add(vals[i])
		if z.flags()&(flagNaN|flagOver|flagInexact) != 0 {
			var acc wideSum
			var v f256
			for j := range vals {
				vals[j].unpack(&v)
				acc.add(v[:])
			}
			var sum f256
			acc.sum(sum[:])
			return sum.pack()
		}
	}
	return z
}

// Avg returns the arithmetic mean of vals, truncated toward zero at the last
// decimal place and marked inexact if digits were dropped. With no values it
// returns NaN.
//
// The total is accumulated exactly, so the mean of values near the top of the
// range is correct even though their sum is out of range.
func Avg(vals ...Numeric) Numeric {
	// Exact values whose running total stays exact and in range have that
	// total as their sum, and it is all that need be divided. Anything else
	// is added up again in full. The running total is only worth keeping
	// where it saves unpacking every value.
	var total Numeric
	plain := packed
	for i := 0; plain && i < len(vals); i++ {
		total = total.add(vals[i])
		plain = total.flags()&(flagNaN|flagOver|flagInexact) == 0
	}
	var acc wideSum
	var v f256
	if plain {
		total.unpack(&v)
		acc.add(v[:])
	} else {
		for i := range vals {
			vals[i].unpack(&v)
			acc.add(v[:])
		}
	}
	var z f256
	acc.avg(z[:], len(vals))
	return z.pack()
}

// ValidateIntRange returns an error wrapping ErrIntegerOutOfRange if i cannot
// be held by a Numeric.
func ValidateIntRange(i int64) error {
	if n := FromInt(i); n.HasOverflow() {
		return fmt.Errorf("%w: %d", ErrIntegerOutOfRange, i)
	}
	return nil
}

// ValidateFloatRange returns an error wrapping ErrFloatOutOfRange if f is NaN,
// infinite, or too large to be held by a Numeric.
func ValidateFloatRange(f float64) error {
	if n := FromFloat64(f); n.IsNaN() || n.HasOverflow() {
		return fmt.Errorf("%w: %g", ErrFloatOutOfRange, f)
	}
	return nil
}

// Add returns n + n2. The sum of exact values is exact. The sum of a
// truncated value and an exact one is the true sum, truncated, and any other
// sum of values that are not exact is approximate; see the package
// documentation.
func (n Numeric) Add(n2 Numeric) Numeric {
	return n.add(n2)
}

// Sub returns n - n2, under the same rules as Add. Taking a truncated value
// from a larger exact one gives the true difference cut short, which is one
// unit in the last place less than the difference of the digits: 1 less ~0.3
// is ~0.699999999999999999999999999999999999.
func (n Numeric) Sub(n2 Numeric) Numeric {
	return n.sub(n2)
}

// Mul returns n * n2, truncated toward zero at the last decimal place. If any
// non-zero digit is dropped the result is truncated and reports HasUnderflow.
// A product with a factor that is not exact is approximate, unless the other
// factor is exactly one or minus one, or exactly zero and the factor is
// truncated or a certain overflow, when the product is exactly zero. Zero
// times a value that claims nothing is an approximate zero.
func (n Numeric) Mul(n2 Numeric) Numeric {
	return n.mul(n2)
}

// Div returns n / n2, truncated toward zero at the last decimal place. If the
// division does not come out exactly the result is truncated and reports
// HasUnderflow. Dividing by zero gives NaN.
//
// A truncated value divided by an exact whole number is still truncated: the
// true quotient, cut short. Any other quotient of values that are not exact
// is approximate.
func (n Numeric) Div(n2 Numeric) Numeric {
	return n.div(n2)
}

// DivRem returns the integer quotient of n / n2, truncated toward zero, and
// the remainder, so that n = q*n2 + r. The remainder has the sign of n and a
// smaller magnitude than n2. This matches the / and % operators on Go
// integers.
//
// The remainder of exact operands is always exact. If the quotient is too
// large for the type it is returned as an overflow and the remainder is still
// correct. An operand that is not exact makes both results approximate,
// except where a result is certain whatever was lost: an exact zero gives
// zero and zero, and a finite value divided by an overflow goes zero times
// and is all remainder. Neither holds against a divisor that claims nothing,
// an approximate value or an overflow reached through an inexact one, which
// may truly be zero or any size: the results are then what the digits give,
// marked approximate.
func (n Numeric) DivRem(n2 Numeric) (q, r Numeric) {
	return n.divRem(n2)
}

// Mod returns the remainder of n / n2, as DivRem does. Unlike DivRem it never
// overflows, because the quotient is not needed.
func (n Numeric) Mod(n2 Numeric) Numeric {
	return n.mod(n2)
}

// Pow returns n raised to the integer power exp.
//
// The result is the true power truncated toward zero at the last decimal
// place and marked as truncated if digits were dropped, exactly as for a
// single multiplication: the error of repeated multiplication does not
// accumulate. A negative exp gives the reciprocal, 1 / n^-exp, with the same
// guarantee. That is for an exact n. A power of a value that is not exact is
// approximate, apart from the first power, which is the value itself.
//
// A truncated zero is the exception: it is less than a unit and not nothing,
// and so is any positive power of it.
//
// Pow(0) is exactly 1 for every n that stands for a number: not for NaN,
// and not for an approximate value or an overflow written '~<', which claim
// nothing and give an approximate 1. A zero raised to a negative
// power is NaN, as division by zero is. An overflow raised to a positive
// power is an overflow, and to a negative power NaN.
func (n Numeric) Pow(exp int) Numeric {
	if exp == 2 && (!truncated(n.flags()) || !n.isZero()) {
		// A square is one multiplication. fxPow makes the same exception for
		// a zero that was cut short, and the two conditions must be kept in
		// step: this one may never take a value that fxPow would not.
		return n.mul(n)
	}
	var x f256
	n.unpack(&x)
	var z f256
	fxPow(z[:], x[:], exp)
	return z.pack()
}

// Neg returns -n. The negation of zero is zero.
func (n Numeric) Neg() Numeric {
	return n.neg()
}

// Abs returns the absolute value of n.
func (n Numeric) Abs() Numeric {
	return n.abs()
}

// Round returns n rounded to the given number of decimal places using mode.
// A negative places rounds to the left of the decimal point: Round(-2, mode)
// rounds to the nearest hundred.
//
// The result is exact wherever the answer is certain. It is for an exact n,
// and for a truncated one, which is rounded as its stored digits and a little
// more, away from zero; so ~2.5 rounds to 3 in every half mode. The one case
// that cannot be settled is a half mode at 36 places, where the lost digits
// are all there is to round and cannot be compared with half a unit: the
// digits of n are returned, marked approximate. More than 36 places are taken
// as 36. Round never returns a truncated value.
//
// An approximate n may truly lie on either side of its digits, so no rounding
// of it is certain: its digits are rounded as they stand and the result is
// still approximate. AsExact accepts it.
//
// Rounding that carries past the top of the range gives an overflow; this
// includes rounding to a unit that is itself out of range, which leaves zero
// unless the mode rounds up. An undefined mode gives NaN.
func (n Numeric) Round(places int, mode RoundMode) Numeric {
	return n.round(places, mode)
}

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
	if digits < 1 {
		return NaN()
	}
	if n.isNaN() || n.HasOverflow() {
		return n.Round(0, mode)
	}
	var x f256
	n.unpack(&x)
	top, _, ok := digitSpan(x[:])
	if !ok {
		return n
	}
	// No value has more digits than the type holds, and asking for more
	// must not overflow the subtraction below.
	digits = min(digits, len(x)*limbDigits)
	return n.Round(digits-1-top, mode)
}

// Precision returns the number of significant digits of n: those from its
// leading digit down to the last decimal place it uses. 12.5 has three, 1200
// has four, 0.05 has one, and zero has one. The inexact marks are not
// counted: ~0.333 has the digits it shows. NaN and an overflow have none, and
// give 0.
func (n Numeric) Precision() int {
	if n.isNaN() || n.HasOverflow() {
		return 0
	}
	var x f256
	n.unpack(&x)
	top, scale, ok := digitSpan(x[:])
	if !ok {
		return 1
	}
	return top + scale + 1
}

// Scale returns the number of decimal places n uses: one for 12.5, none for
// 1200, two for 0.05. NaN and an overflow give 0.
func (n Numeric) Scale() int {
	if n.isNaN() || n.HasOverflow() {
		return 0
	}
	var x f256
	n.unpack(&x)
	_, scale, _ := digitSpan(x[:])
	return scale
}

// Floor returns the largest integer not greater than n.
func (n Numeric) Floor() Numeric {
	return n.Round(0, RoundFloor)
}

// Ceil returns the smallest integer not less than n.
func (n Numeric) Ceil() Numeric {
	return n.Round(0, RoundCeiling)
}

// Quantize returns the multiple of quantum nearest to n under mode, for
// example a price rounded to a tick size or an amount to a lot size. The sign
// of quantum is ignored. A zero quantum gives NaN.
//
// The result is exact for an exact or truncated n and an exact quantum, and
// approximate if n is approximate or quantum is not exact. A truncated n is
// treated as Round treats it, as its stored digits and a little more, which
// settles every case but one: under a half mode, when the digits n lost
// decide whether it reaches the half-way point between two multiples. That
// can only happen for a quantum that is an odd number of units in the last
// place. The stored digits of n are then rounded, which gives one of the two
// multiples it could be, and the result is approximate.
func (n Numeric) Quantize(quantum Numeric, mode RoundMode) Numeric {
	return n.quantize(quantum, mode)
}

// Cmp compares n with n2 and returns -1 if n < n2, 0 if they are equal and +1
// if n > n2.
//
// The order is total, so it is safe to sort with: NaN is less than every
// other value and equal to itself, as with the standard library's
// cmp.Compare for floats. A negative overflow is below every other number
// and a positive overflow above. Values otherwise compare by their stored
// value, whether or not they are exact.
func (n Numeric) Cmp(n2 Numeric) int {
	return n.cmp(n2)
}

// IsEqual reports whether n and n2 have the same value. It is false if either
// is NaN.
func (n Numeric) IsEqual(n2 Numeric) bool {
	digits, bits := n.differ(n2)
	switch {
	case digits:
		return false // different digits are different values, whatever the flags
	case !bits:
		return !n.IsNaN() // identical representation
	}
	// Same digits, different flags: 1 and ~1, say, or the largest value and
	// an overflow.
	return !n.IsNaN() && !n2.IsNaN() && n.cmp(n2) == 0
}

// IsLessThan reports whether n < n2. It is false if either is NaN.
func (n Numeric) IsLessThan(n2 Numeric) bool {
	return !n.IsNaN() && !n2.IsNaN() && n.cmp(n2) < 0
}

// IsLessThanEqual reports whether n <= n2. It is false if either is NaN.
func (n Numeric) IsLessThanEqual(n2 Numeric) bool {
	return !n.IsNaN() && !n2.IsNaN() && n.cmp(n2) <= 0
}

// IsGreaterThan reports whether n > n2. It is false if either is NaN.
func (n Numeric) IsGreaterThan(n2 Numeric) bool {
	return !n.IsNaN() && !n2.IsNaN() && n.cmp(n2) > 0
}

// IsGreaterEqual reports whether n >= n2. It is false if either is NaN.
func (n Numeric) IsGreaterEqual(n2 Numeric) bool {
	return !n.IsNaN() && !n2.IsNaN() && n.cmp(n2) >= 0
}

// Min returns the smaller of n and n2, or NaN if either is NaN. Of two values
// that differ only in their marks, a truncated one counts as further from
// zero than an exact one and an approximate one as further again, so the
// result does not depend on the order of the operands.
//
// Which is the smaller is decided on the digits. If either value is
// approximate, or an overflow reached through an inexact value, the other may
// truly lie on either side of it, so the result is the one the digits give,
// marked approximate.
func (n Numeric) Min(n2 Numeric) Numeric {
	var x, y f256
	n.unpack(&x)
	n2.unpack(&y)
	var z f256
	fxMinMax(z[:], x[:], y[:], false)
	return z.pack()
}

// Max returns the larger of n and n2, or NaN if either is NaN. Ties between
// values that differ only in their marks are broken as for Min, and a value
// that is not to be relied on makes the result approximate as it does there.
func (n Numeric) Max(n2 Numeric) Numeric {
	var x, y f256
	n.unpack(&x)
	n2.unpack(&y)
	var z f256
	fxMinMax(z[:], x[:], y[:], true)
	return z.pack()
}

// Sign returns -1 if n is negative, +1 if it is positive, and 0 if it is zero
// or NaN.
func (n Numeric) Sign() int {
	var x f256
	n.unpack(&x)
	return signOf(x[:], n.flags())
}

// IsZero reports whether the value of n is zero. It is false for NaN.
func (n Numeric) IsZero() bool {
	return n.isZero()
}

// IsNegative reports whether n is less than zero.
func (n Numeric) IsNegative() bool {
	return n.Sign() < 0
}

// IsPositive reports whether n is greater than zero.
func (n Numeric) IsPositive() bool {
	return n.Sign() > 0
}

// IsInteger reports whether n is certainly a whole number: a finite, exact
// value with no fractional part. An inexact value has lost digits below the
// last decimal place, so it is not one whatever its stored digits are.
func (n Numeric) IsInteger() bool {
	var x f256
	n.unpack(&x)
	return isInteger(x[:])
}

// IsNaN reports whether n is not a number.
func (n Numeric) IsNaN() bool {
	return n.isNaN()
}

// HasOverflow reports whether n, or a value it was computed from, exceeded
// the range of the type. The magnitude of an overflowed value is unknown; it
// is stored and printed as the largest value the type can hold.
func (n Numeric) HasOverflow() bool {
	return n.flags()&(flagNaN|flagOver) == flagOver
}

// HasUnderflow reports whether n is inexact: at some point in computing it,
// non-zero digits beyond the last decimal place were dropped. An inexact
// value is printed with a leading '~', or '~~' if it is approximate; see
// IsTruncated and IsApproximate for the two kinds. It is also true of an
// overflow reached through an inexact value, printed '~<'. It is the opposite
// of IsExact for a finite value, and false for NaN.
func (n Numeric) HasUnderflow() bool {
	return n.flags()&(flagNaN|flagInexact) == flagInexact
}

// IsTruncated reports whether n is its true value cut short at the last
// decimal place, and nothing worse: the true value lies strictly between n as
// stored and the next value further from zero. That is what one operation on
// exact values leaves when its result does not fit, such as 1 divided by 3.
// It is printed with one leading '~'.
//
// Because the true value is known that closely, Round and Quantize of a
// truncated value give the true value rounded, exactly, in every case but
// the one their documentation describes, where the result is approximate.
func (n Numeric) IsTruncated() bool {
	return n.flags()&(flagNaN|flagOver|flagInexact|flagApprox) == flagInexact
}

// IsApproximate reports whether n was computed from a value that was itself
// inexact, so that errors may have added up: its digits are close to the true
// value, but nothing says how close or on which side. It is printed with a
// leading '~~'.
//
// Round and Quantize of an approximate value round the stored digits, and the
// result is still approximate. Use AsExact to take the digits as they are.
func (n Numeric) IsApproximate() bool {
	return n.flags()&flagApprox != 0
}

// AsExact returns n with its inexact mark removed: the stored digits, taken
// to be the value. It is how a caller accepts a truncated or approximate
// result, for instance to store it, having decided that its digits are good
// enough. NaN and overflow are returned as they are.
func (n Numeric) AsExact() Numeric {
	var x f256
	n.unpack(&x)
	var z f256
	fxAsExact(z[:], x[:])
	return z.pack()
}

// IsUnderOverNaN reports whether n is NaN, has overflowed, or is inexact. It
// is the opposite of IsExact.
func (n Numeric) IsUnderOverNaN() bool {
	return n.flags()&(flagNaN|flagOver|flagInexact) != 0
}

// IsExact reports whether n is an ordinary number that exactly represents the
// result of the calculation that produced it: not NaN, not overflowed and not
// inexact.
func (n Numeric) IsExact() bool {
	return n.flags()&(flagNaN|flagOver|flagInexact) == 0
}

// Int returns the whole part of n, truncated toward zero. NaN gives 0, and a
// value outside the range of int64 gives the nearest int64. Use Int64 to
// detect those cases.
func (n Numeric) Int() int64 {
	v, _ := n.int64()
	return v
}

// Int64 returns the whole part of n, truncated toward zero, and whether that
// is a faithful conversion. ok is false if n is NaN, has overflowed, or is
// outside the range of int64.
func (n Numeric) Int64() (v int64, ok bool) {
	return n.int64()
}

// Float64 returns the float64 nearest to n. NaN gives NaN and an overflow
// gives an infinity. A float64 cannot hold most decimal fractions exactly, so
// the result is for display or for handing to code that needs a float; do not
// carry on calculating with it.
func (n Numeric) Float64() float64 {
	return n.float64()
}

// String returns the canonical text of n, which FromString reads back to the
// identical value. Trailing zeros are not printed. A truncated value has a
// leading '~' and an approximate one '~~', an overflow is written as '<'
// followed by the largest value the type can hold, and NaN is "NaN".
func (n Numeric) String() string {
	switch f := n.flags(); {
	case f == 0 && n.isZero():
		return "0"
	case f&flagNaN != 0:
		return "NaN"
	}
	var buf [maxTextLen]byte
	return string(n.appendText(buf[:0]))
}

// StringFixed returns n rounded half away from zero to places decimal places
// and written with exactly that many, so 1.5 at two places is "1.50". places
// is held between zero and the number of decimal places the type holds. The
// '~' marker of a finite value is not written, and a result that is all
// zeros has no minus sign. A value that rounds up past
// the range is written as the limit of the range, a 1 followed by zeros. NaN
// and an overflow are written as String writes them.
func (n Numeric) StringFixed(places int) string {
	var x f256
	n.unpack(&x)
	var buf [maxTextLen]byte
	return string(appendFixed(buf[:0], x[:], places))
}

// AppendFixed appends the text StringFixed would return to b. It does not
// allocate if b has room.
func (n Numeric) AppendFixed(b []byte, places int) []byte {
	var x f256
	n.unpack(&x)
	return appendFixed(b, x[:], places)
}

// AppendText appends the text String would return to b. It does not allocate
// if b has room, which makes it the way to format without garbage. It
// implements encoding.TextAppender and never returns an error.
func (n Numeric) AppendText(b []byte) ([]byte, error) {
	return n.appendText(b), nil
}

// MarshalText implements encoding.TextMarshaler using the text String
// returns.
func (n Numeric) MarshalText() ([]byte, error) {
	var buf [maxTextLen]byte
	return append([]byte(nil), n.appendText(buf[:0])...), nil
}

// UnmarshalText implements encoding.TextUnmarshaler. It accepts whatever
// FromString accepts and does not retain text. On error n is left unchanged.
func (n *Numeric) UnmarshalText(text []byte) error {
	v, err := FromBytes(text)
	if err != nil {
		return err
	}
	*n = v
	return nil
}

// MarshalJSON implements json.Marshaler. The value is written as a JSON
// string, because a JSON number would be read as a float by most decoders
// and lose digits.
//
// encoding/json escapes the '<' of an overflow as \u003c in its output;
// UnmarshalJSON reads either spelling.
func (n Numeric) MarshalJSON() ([]byte, error) {
	var buf [maxTextLen + 2]byte
	b := append(buf[:0], '"')
	b = n.appendText(b)
	b = append(b, '"')
	return append([]byte(nil), b...), nil
}

// UnmarshalJSON implements json.Unmarshaler. It accepts a JSON string or a
// bare JSON number, and reads the text of either as FromString would: a
// string may hold NaN or a marked value, and digits that do not fit set a
// mark rather than failing. JSON null leaves n unchanged, as it does for the
// built-in types. On error n is left unchanged.
func (n *Numeric) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		return nil
	}
	var buf [maxTextLen]byte
	text, err := unquoteJSON(buf[:0], data)
	if err != nil {
		return err
	}
	return n.UnmarshalText(text)
}

// MarshalJSONTo implements json.MarshalerTo of encoding/json/v2. Both that
// package and encoding/json call it in preference to MarshalJSON. It writes
// the same JSON string, straight into the encoder's buffer, and does not
// allocate.
//
// There is no UnmarshalJSONFrom to match. UnmarshalJSON already reads
// without allocating, and both packages call it a little faster than they
// would the streaming method.
func (n Numeric) MarshalJSONTo(enc *jsontext.Encoder) error {
	b := append(enc.AvailableBuffer(), '"')
	b = n.appendText(b)
	return enc.WriteValue(append(b, '"'))
}

// AppendBinary appends a fixed-width binary encoding of n to b. It implements
// encoding.BinaryAppender and never returns an error.
//
// The encoding is the in-memory layout written big-endian. It is compact and
// fast, and sorts nothing: use it for caches, hashing and wire formats, not
// for keys that must order numerically.
func (n Numeric) AppendBinary(b []byte) ([]byte, error) {
	var x f256
	n.unpack(&x)
	return appendBinary(b, x[:]), nil
}

// MarshalBinary implements encoding.BinaryMarshaler. See AppendBinary.
func (n Numeric) MarshalBinary() ([]byte, error) {
	var x f256
	n.unpack(&x)
	return appendBinary(make([]byte, 0, 4*len(x)), x[:]), nil
}

// UnmarshalBinary implements encoding.BinaryUnmarshaler. It rejects data of
// the wrong length, or with a field out of range, with an error wrapping
// ErrInvalidBinary, leaving n unchanged. Data that is in range but not what
// AppendBinary writes, such as a negative exact zero, is accepted as the
// value it stands for in that value's one representation.
func (n *Numeric) UnmarshalBinary(data []byte) error {
	var z f256
	if err := fromBinary(z[:], data); err != nil {
		return err
	}
	*n = z.pack()
	return nil
}

// Format implements fmt.Formatter.
//
//	%v %s   the text String returns
//	%#v     Numeric(text)
//	%q      the text in double quotes
//	%d      the whole part, truncated toward zero
//	%f %F   exact decimal with the given precision (default 6), rounded half
//	        away from zero
//	%e %E %g %G  the nearest float64, formatted as fmt would
//
// %d and %f are exact: they never pass through a float, so %.2f on a large
// value prints the right digits. %d takes no precision: one that is given is
// ignored. Under the numeric verbs width and the '-',
// '+', ' ' and '0' flags work as they do for the built-in numeric types, the
// '~' marker is not shown, a zero has no minus sign under %d and %f, an
// overflow prints as +Inf or -Inf, and a value that rounds up past the range
// prints as the limit of the range. %v, %s and %q honour width and '-', and
// %s a precision, which cuts the text short as it does a string. Any other verb prints the usual
// %!verb(Numeric=text) notice.
func (n Numeric) Format(f fmt.State, verb rune) {
	var x f256
	n.unpack(&x)
	format(f, verb, x[:], "Numeric")
}

// FormatAs is Format for a type that goes by another name, which is the name
// %#v and the notice for an unknown verb print.
func (n Numeric) FormatAs(f fmt.State, verb rune, name string) {
	var x f256
	n.unpack(&x)
	format(f, verb, x[:], name)
}
