package dec36

import "math/bits"

// This file holds the magnitude arithmetic shared by every fixed-point type in
// the package.
//
// The routines here and in arith.go work on a value as a big-endian slice of
// base-1e9 limbs: limb 0 is the most
// significant and the last fracLimbs limbs are the fraction, so a 6-limb value
// has 18 whole and 36 decimal digits and an 8-limb value has 36 and 36.
//
// A limb needs 30 bits, leaving the top bit of each uint32 spare. The top bits
// of limbs 0..4 carry the sign, NaN, overflow, inexact and approximate flags,
// which is what lets the zero value of the array be the number zero. Every read of a limb
// therefore masks with valMask, and every magnitude routine writes limbs with
// the flag bit clear, leaving the caller to apply flags with setFlags.
//
// How a value is stored is a separate matter, settled when the package is
// built. On amd64 and arm64 it is 64-bit words of two limbs each, which Go
// passes in registers, and the common operations are done on those words
// directly: store_words.go and words.go. Everywhere else the limbs are the
// storage: store_limbs.go and fast.go. Either way these routines are the
// whole of the arithmetic, the short paths are tested against them bit for
// bit, and the binary encoding is the limbs. Building with the tag
// numeric_portable selects the limbs on any platform.
//
// Nothing here allocates: all working storage is fixed-size and on the stack.

const (
	radix      = 1_000_000_000 // value of one limb position
	limbDigits = 9             // decimal digits per limb
	maxLimb    = radix - 1     // largest value a limb can hold
	fracLimbs  = 4             // limbs after the decimal point, for every type
	fracDigits = fracLimbs * limbDigits
	maxLimbs   = 8 // widest type supported by the fixed work areas below

	flagBit = uint32(1) << 31 // top bit of a limb, used for flags
	valMask = flagBit - 1     // low 31 bits of a limb, the numeric value
)

// Flag bits as returned by getFlags. Bit i is stored in the top bit of limb i.
const (
	flagNeg     uint32 = 1 << iota // value is negative
	flagNaN                        // not a number
	flagOver                       // magnitude exceeded the type's range
	flagInexact                    // digits were lost; the value is not exact
	flagApprox                     // inexact, and not merely the true value cut short
)

// A value that is not exact is one of two kinds, and the difference is what
// lets rounding be trusted.
//
// Truncated: flagInexact alone. The stored digits are the true value cut
// short at the last decimal place. The true value lies strictly between the
// stored one and the next one further from zero, on the side its sign gives.
// This is what one operation on exact operands leaves when the result does not
// fit, and a few operations keep it: negation, adding or subtracting an exact
// value, multiplying by exactly one or minus one, dividing by an exact whole
// number.
//
// Approximate: flagInexact and flagApprox. The stored digits were computed
// from an operand that was itself not exact. They are close to the true value
// but nothing bounds the difference or says which side it is on, since errors
// add up along a chain of operations.
//
// flagApprox is never set without flagInexact, and never on NaN or on an
// overflow.
const flagMarks = flagInexact | flagApprox

// approxOf returns the marks of a result computed from operands whose flags,
// or'd together, are f: none if every operand was exact, and otherwise both,
// since what an inexact operand leaves is approximate unless the operation
// has a reason to know better.
func approxOf(f uint32) uint32 {
	if f&flagInexact == 0 {
		return 0
	}
	return flagMarks
}

// indefinite reports whether a value with flags f claims nothing about the
// true value it stands for: it is approximate, or an overflow reached through
// a value that was not exact. Such a value may truly be anything, zero
// included, whatever its digits say.
func indefinite(f uint32) bool {
	return f&flagApprox != 0 || f&(flagOver|flagInexact) == flagOver|flagInexact
}

// truncated reports whether f is the flags of a truncated value: inexact but
// not approximate.
func truncated(f uint32) bool { return f&flagMarks == flagInexact }

// pow10 holds the powers of ten that fit in a limb, plus the radix itself.
var pow10 = [limbDigits + 1]uint32{
	1, 10, 100, 1_000, 10_000, 100_000, 1_000_000, 10_000_000, 100_000_000, radix,
}

// getFlags returns the flag bits of x.
func getFlags(x []uint32) uint32 {
	_ = x[4]
	return x[0]>>31 | x[1]>>31<<1 | x[2]>>31<<2 | x[3]>>31<<3 | x[4]>>31<<4
}

// setFlags replaces the flag bits of z with f, leaving the magnitude alone.
func setFlags(z []uint32, f uint32) {
	_ = z[4]
	z[0] = z[0]&valMask | f<<31
	z[1] = z[1]&valMask | f>>1<<31
	z[2] = z[2]&valMask | f>>2<<31
	z[3] = z[3]&valMask | f>>3<<31
	z[4] = z[4]&valMask | f>>4<<31
}

// addFlags sets the flag bits f on a magnitude whose flag bits are clear,
// which is how every magnitude routine leaves its result. Most values carry
// no flags at all, and for those this does nothing.
func addFlags(z []uint32, f uint32) {
	if f == 0 {
		return
	}
	_ = z[4]
	z[0] |= f << 31
	z[1] |= f >> 1 << 31
	z[2] |= f >> 2 << 31
	z[3] |= f >> 3 << 31
	z[4] |= f >> 4 << 31
}

// setNaN makes z the canonical NaN: no magnitude, no sign, only the NaN flag.
func setNaN(z []uint32) {
	clear(z)
	z[1] = flagBit
}

// setOverflow makes z the saturated maximum magnitude with the overflow flag
// plus whichever of flagNeg and flagInexact are present in f. An overflow has
// no digits to be truncated or approximate: flagInexact on one says only that
// it was reached through a value that was not exact.
func setOverflow(z []uint32, f uint32) {
	for i := range z {
		z[i] = maxLimb
	}
	setFlags(z, f&(flagNeg|flagInexact)|flagOver)
}

// setZero makes z zero. An exact zero is never negative; an inexact zero keeps
// its sign so that a value too small to represent still shows which side of
// zero it was on.
func setZero(z []uint32, f uint32) {
	clear(z)
	if f&flagInexact == 0 {
		return
	}
	setFlags(z, f&(flagNeg|flagMarks))
}

// isZeroMag reports whether the magnitude of x is zero, ignoring flags.
func isZeroMag(x []uint32) bool {
	var acc uint32
	for _, v := range x {
		acc |= v
	}
	return acc&valMask == 0
}

// limbRange returns the indexes of the first and last non-zero limbs of x.
// For a zero magnitude it returns lo > hi.
func limbRange(x []uint32) (lo, hi int) {
	hi = len(x) - 1
	for hi >= 0 && x[hi]&valMask == 0 {
		hi--
	}
	for lo < hi && x[lo]&valMask == 0 {
		lo++
	}
	if hi < 0 {
		lo = len(x)
	}
	return lo, hi
}

// cmpMag compares the magnitudes of x and y, returning -1, 0 or +1.
func cmpMag(x, y []uint32) int {
	y = y[:len(x)]
	for i, v := range x {
		a, b := v&valMask, y[i]&valMask
		if a != b {
			if a > b {
				return 1
			}
			return -1
		}
	}
	return 0
}

// addMag sets z = |x| + |y| and returns the carry out of the top limb.
// z may alias x or y.
func addMag(z, x, y []uint32) uint32 {
	x = x[:len(z)]
	y = y[:len(z)]
	var carry uint32
	for i := len(z) - 1; i >= 0; i-- {
		s := x[i]&valMask + y[i]&valMask + carry
		carry = 0
		if s >= radix {
			s -= radix
			carry = 1
		}
		z[i] = s
	}
	return carry
}

// subMag sets z = |x| - |y|. The caller guarantees |x| >= |y|.
// z may alias x or y.
func subMag(z, x, y []uint32) {
	x = x[:len(z)]
	y = y[:len(z)]
	var borrow uint32
	for i := len(z) - 1; i >= 0; i-- {
		a, b := x[i]&valMask, y[i]&valMask+borrow
		borrow = 0
		if a < b {
			a += radix
			borrow = 1
		}
		z[i] = a - b
	}
}

// decMag takes one unit from limb index at, borrowing from the limbs above.
// The magnitude must be at least that unit. Flag bits must already be clear.
func decMag(z []uint32, at int) {
	for i := at; i >= 0; i-- {
		if z[i] != 0 {
			z[i]--
			return
		}
		z[i] = maxLimb
	}
}

// incMag adds one unit at limb index at and ripples the carry upward. It
// returns true if the carry ran off the top. Flag bits must already be clear.
func incMag(z []uint32, at int) bool {
	for i := at; i >= 0; i-- {
		if z[i] != maxLimb {
			z[i]++
			return false
		}
		z[i] = 0
	}
	return true
}

// radix2 is the value of a double limb: two adjacent limbs taken together.
const radix2 = radix * radix

// barrett2 is floor(2^123 / radix2), the reciprocal used by divRadix2.
const barrett2 = 10633823966279326983

// divRadix2 divides the 128-bit value hi:lo by radix2, returning the quotient
// and remainder. The value must be below 2^123, which keeps both the
// estimate's operand and the quotient inside a uint64.
//
// It is Barrett reduction. Write n for the value and n1 for floor(n / 2^59).
// The estimate floor(n1 * barrett2 / 2^64) is never above the true quotient,
// since both factors are rounded down. It falls short of n/radix2 by the two
// rounding losses: less than barrett2/2^64 = 0.577 for the 59 bits dropped
// from n, and less than 0.231, the fraction dropped from 2^123/radix2, for
// barrett2. Together that is under one, so the estimate is at most one below
// the true quotient and one correction is enough.
func divRadix2(hi, lo uint64) (q, r uint64) {
	q, r = lazyDivRadix2(hi, lo)
	if r >= radix2 {
		r -= radix2
		q++
	}
	return q, r
}

// lazyDivRadix2 is divRadix2 without the correction: for hi:lo below 2^123 it
// returns q equal to the true quotient or one less, and the matching
// r = hi:lo - q*radix2, which is therefore below 2*radix2.
func lazyDivRadix2(hi, lo uint64) (q, r uint64) {
	q, _ = bits.Mul64(hi<<5|lo>>59, barrett2)
	return q, lo - q*radix2
}

// pair returns two adjacent limbs, flag bits removed, as one base-1e18 digit.
func pair(hi, lo uint32) uint64 {
	return uint64(hi&valMask)*radix + uint64(lo&valMask)
}

// unpair splits a base-1e18 digit into its two limbs.
func unpair(d uint64) (hi, lo uint32) {
	q := d / radix
	return uint32(q), uint32(d - q*radix)
}

// mulAdd returns hi:lo + a*b.
func mulAdd(hi, lo, a, b uint64) (uint64, uint64) {
	ph, pl := bits.Mul64(a, b)
	lo, c := bits.Add64(lo, pl, 0)
	return hi + ph + c, lo
}

// norm8 splits t, which must be below 8*radix2, into t/radix2 and t%radix2.
func norm8(t uint64) (e, d uint64) {
	if t >= 4*radix2 {
		t -= 4 * radix2
		e = 4
	}
	if t >= 2*radix2 {
		t -= 2 * radix2
		e += 2
	}
	if t >= radix2 {
		t -= radix2
		e++
	}
	return e, t
}

// mulMag sets z = |x| * |y| truncated to the fixed scale. It reports whether
// the product exceeded the range of z and whether non-zero digits were dropped
// below the last decimal place. z must not alias x or y. When the product
// exceeded the range what is left in z means nothing, and the callers replace
// it.
//
// The operands are taken two limbs at a time, as base-1e18 digits, so that a
// full product of two 6-limb values is 9 machine multiplications rather than
// 36. The fraction is two double limbs, so the two lowest columns of the
// schoolbook product are the digits dropped, and whatever lies above the
// type's width is the overflow.
//
// The work is arranged so that no column waits for the one below it. Every
// column sum S[k] (at most four products below 1e36, so below 2^123) is
// formed and reduced on its own to q[k]*radix2 + r[k] with r[k] < 2*radix2.
// Column k of the result is then t[k] = r[k] + q[k-1], below 6*radix2, which
// norm8 splits into a digit and a carry of at most 5. Adding that carry to
// the next digit can only spill again when the digit is within 5 of radix2,
// which random operands do about once in 1e17 products; the ripple that case
// needs is kept out of the main path. The two widths are written out
// separately because straight-line code is much faster here than loops.
func mulMag(z, x, y []uint32) (over, inexact bool) {
	if len(z) == 6 {
		return mulMag6((*[6]uint32)(z), (*[6]uint32)(x), (*[6]uint32)(y))
	}
	return mulMag8((*[8]uint32)(z), (*[8]uint32)(x), (*[8]uint32)(y))
}

func mulMag6(z, x, y *[6]uint32) (over, inexact bool) {
	d4, d3, d2, over, inexact := mul3(
		pair(x[0], x[1]), pair(x[2], x[3]), pair(x[4], x[5]),
		pair(y[0], y[1]), pair(y[2], y[3]), pair(y[4], y[5]))
	z[4], z[5] = unpair(d2)
	z[2], z[3] = unpair(d3)
	z[0], z[1] = unpair(d4)
	return over, inexact
}

// mul3 is mulMag for the narrower width, on double limbs: x2 and y2 are the
// whole parts, and d4, d3, d2 the product, most significant first. Each
// operand limb must be below radix2.
func mul3(x2, x1, x0, y2, y1, y0 uint64) (d4, d3, d2 uint64, over, inexact bool) {
	if x0|y0 == 0 {
		// Neither operand has more than 18 decimal places, as is usual for
		// money, so nothing can be dropped and three columns remain.
		h2, l2 := bits.Mul64(x1, y1)
		h3, l3 := bits.Mul64(x1, y2)
		h3, l3 = mulAdd(h3, l3, x2, y1)
		h4, l4 := bits.Mul64(x2, y2)
		var q2 uint64
		q2, d2 = divRadix2(h2, l2)
		q3, r3 := lazyDivRadix2(h3, l3)
		q4, r4 := lazyDivRadix2(h4, l4)
		var e3, e4 uint64
		e3, d3 = norm8(r3 + q2)
		e4, d4 = norm8(r4 + q3)
		d4 += e3
		top := q4 + e4
		if d4 >= radix2 {
			d4 -= radix2
			top++
		}
		return d4, d3, d2, top != 0, false
	}
	h0, l0 := bits.Mul64(x0, y0)
	h1, l1 := bits.Mul64(x0, y1)
	h1, l1 = mulAdd(h1, l1, x1, y0)
	h2, l2 := bits.Mul64(x0, y2)
	h2, l2 = mulAdd(h2, l2, x1, y1)
	h2, l2 = mulAdd(h2, l2, x2, y0)
	h3, l3 := bits.Mul64(x1, y2)
	h3, l3 = mulAdd(h3, l3, x2, y1)
	h4, l4 := bits.Mul64(x2, y2)

	q0, r0 := lazyDivRadix2(h0, l0)
	q1, r1 := lazyDivRadix2(h1, l1)
	q2, r2 := lazyDivRadix2(h2, l2)
	q3, r3 := lazyDivRadix2(h3, l3)
	q4, r4 := lazyDivRadix2(h4, l4)

	e0, d0 := norm8(r0)
	e1, d1 := norm8(r1 + q0)
	var e2, e3, e4 uint64
	e2, d2 = norm8(r2 + q1)
	e3, d3 = norm8(r3 + q2)
	e4, d4 = norm8(r4 + q3)
	d1 += e0
	d2 += e1
	d3 += e2
	d4 += e3
	top := q4 + e4
	if max(d1, d2, d3, d4) >= radix2 {
		if d1 >= radix2 {
			d1 -= radix2
			d2++
		}
		if d2 >= radix2 {
			d2 -= radix2
			d3++
		}
		if d3 >= radix2 {
			d3 -= radix2
			d4++
		}
		if d4 >= radix2 {
			d4 -= radix2
			top++
		}
	}

	// Columns 0 and 1 lie below the last decimal place.
	return d4, d3, d2, top != 0, d0|d1 != 0
}

func mulMag8(z, x, y *[8]uint32) (over, inexact bool) {
	d5, d4, d3, d2, over, inexact := mul4(
		pair(x[0], x[1]), pair(x[2], x[3]), pair(x[4], x[5]), pair(x[6], x[7]),
		pair(y[0], y[1]), pair(y[2], y[3]), pair(y[4], y[5]), pair(y[6], y[7]))
	z[6], z[7] = unpair(d2)
	z[4], z[5] = unpair(d3)
	z[2], z[3] = unpair(d4)
	z[0], z[1] = unpair(d5)
	return over, inexact
}

// mul18 returns the four base-1e18 digits of a product. With B = 1e18,
// the factors are a*B+b and c*B+d. The middle column ad+bc+carry is
// below 2*B*B, so all three reductions meet divRadix2's 2^123 bound.
func mul18(a, b, c, d uint64) (w, x, y, z uint64) {
	h0, l0 := bits.Mul64(b, d)
	h1, l1 := bits.Mul64(a, d)
	h1, l1 = mulAdd(h1, l1, b, c)
	h2, l2 := bits.Mul64(a, c)
	carry, z := divRadix2(h0, l0)
	l1, c1 := bits.Add64(l1, carry, 0)
	carry, y = divRadix2(h1+c1, l1)
	l2, c2 := bits.Add64(l2, carry, 0)
	w, x = divRadix2(h2+c2, l2)
	return w, x, y, z
}

// mul4 is mulMag for the wider width, on double limbs: x3, x2 and y3, y2 are
// the whole parts, and d5 to d2 the product, most significant first. Each
// operand limb must be below radix2.
func mul4(x3, x2, x1, x0, y3, y2, y1, y0 uint64) (d5, d4, d3, d2 uint64, over, inexact bool) {
	if x0|y0 == 0 {
		if packed && x3|y3 == 0 {
			// Both magnitudes fit in 18.18. Their product fits exactly
			// in 36.36. The portable build retains the full path below.
			d5, d4, d3, d2 = mul18(x2, x1, y2, y1)
			return d5, d4, d3, d2, false, false
		}
		// Neither operand has more than 18 decimal places: nothing can be
		// dropped, and five columns remain.
		h2, l2 := bits.Mul64(x1, y1)
		h3, l3 := bits.Mul64(x1, y2)
		h3, l3 = mulAdd(h3, l3, x2, y1)
		h4, l4 := bits.Mul64(x1, y3)
		h4, l4 = mulAdd(h4, l4, x2, y2)
		h4, l4 = mulAdd(h4, l4, x3, y1)
		h5, l5 := bits.Mul64(x2, y3)
		h5, l5 = mulAdd(h5, l5, x3, y2)
		h6, l6 := bits.Mul64(x3, y3)
		var q2 uint64
		q2, d2 = divRadix2(h2, l2)
		q3, r3 := lazyDivRadix2(h3, l3)
		q4, r4 := lazyDivRadix2(h4, l4)
		q5, r5 := lazyDivRadix2(h5, l5)
		var e3, e4, e5 uint64
		e3, d3 = norm8(r3 + q2)
		e4, d4 = norm8(r4 + q3)
		e5, d5 = norm8(r5 + q4)
		d4 += e3
		d5 += e4
		if d4 >= radix2 {
			d4 -= radix2
			d5++
		}
		if d5 >= radix2 {
			d5 -= radix2
			e5++
		}
		// Column 6 and everything carried into it lie above the width.
		return d5, d4, d3, d2, h6|l6|q5|e5 != 0, false
	}
	h0, l0 := bits.Mul64(x0, y0)
	h1, l1 := bits.Mul64(x0, y1)
	h1, l1 = mulAdd(h1, l1, x1, y0)
	h2, l2 := bits.Mul64(x0, y2)
	h2, l2 = mulAdd(h2, l2, x1, y1)
	h2, l2 = mulAdd(h2, l2, x2, y0)
	h3, l3 := bits.Mul64(x0, y3)
	h3, l3 = mulAdd(h3, l3, x1, y2)
	h3, l3 = mulAdd(h3, l3, x2, y1)
	h3, l3 = mulAdd(h3, l3, x3, y0)
	h4, l4 := bits.Mul64(x1, y3)
	h4, l4 = mulAdd(h4, l4, x2, y2)
	h4, l4 = mulAdd(h4, l4, x3, y1)
	h5, l5 := bits.Mul64(x2, y3)
	h5, l5 = mulAdd(h5, l5, x3, y2)
	h6, l6 := bits.Mul64(x3, y3)

	q0, r0 := lazyDivRadix2(h0, l0)
	q1, r1 := lazyDivRadix2(h1, l1)
	q2, r2 := lazyDivRadix2(h2, l2)
	q3, r3 := lazyDivRadix2(h3, l3)
	q4, r4 := lazyDivRadix2(h4, l4)
	q5, r5 := lazyDivRadix2(h5, l5)

	e0, d0 := norm8(r0)
	e1, d1 := norm8(r1 + q0)
	var e2, e3, e4, e5 uint64
	e2, d2 = norm8(r2 + q1)
	e3, d3 = norm8(r3 + q2)
	e4, d4 = norm8(r4 + q3)
	e5, d5 = norm8(r5 + q4)
	d1 += e0
	d2 += e1
	d3 += e2
	d4 += e3
	d5 += e4
	if max(d1, d2, d3, d4, d5) >= radix2 {
		if d1 >= radix2 {
			d1 -= radix2
			d2++
		}
		if d2 >= radix2 {
			d2 -= radix2
			d3++
		}
		if d3 >= radix2 {
			d3 -= radix2
			d4++
		}
		if d4 >= radix2 {
			d4 -= radix2
			d5++
		}
		if d5 >= radix2 {
			d5 -= radix2
			e5++
		}
	}

	// Columns 0 and 1 lie below the last decimal place; column 6 and
	// everything carried into it lie above the type's width.
	return d5, d4, d3, d2, h6|l6|q5|e5 != 0, d0|d1 != 0
}

// divResult describes the outcome of divMag.
type divResult struct {
	over    bool // quotient did not fit in q
	inexact bool // the division left a non-zero remainder
	odd     bool // the last quotient digit is odd
}

// divMag divides |x| * radix^shift by |y|, both taken as integers.
//
// The truncated quotient is written to q with its last digit at limb qEnd. If
// r is non-nil it receives the remainder, which is only meaningful when shift
// is zero (it then has the same scale as x and y). q and r must not alias x
// or y, and y must be non-zero.
//
// This is Knuth's Algorithm D (TAOCP 4.3.1) in base 1e9. Three things keep it
// short: trailing zero limbs of the divisor are cancelled against the dividend
// first, a one-limb divisor takes the schoolbook path, and in the general
// case every intermediate stays below 2^63 so plain 64-bit division is
// enough on every platform. A divisor of two limbs, which is what a price or
// a rate usually is, is treated as one digit in base 1e18 and takes the
// dividend two limbs at a time with the 128-bit division of math/bits.
func divMag(q, r, x, y []uint32, shift, qEnd int) divResult {
	var res divResult
	n := len(x)
	clear(q)
	if r != nil {
		clear(r)
	}

	// Divisor: strip leading zeros, cancel trailing zero limbs.
	vl, vh := limbRange(y)
	m := vh - vl + 1 // significant divisor limbs
	t := n - 1 - vh  // trailing zero limbs cancelled from both operands
	var v [maxLimbs]uint32
	for i := range m {
		v[i] = y[vl+i] & valMask
	}

	// Dividend: x followed by shift zero limbs, less the t cancelled limbs.
	// Cancelled limbs that came from x are part of the remainder.
	ulen := n + shift - t
	var dropped uint32
	for i := ulen; i < n; i++ {
		dropped |= x[i]
	}
	dropped &= valMask

	// u[0] is headroom for normalisation; the digits follow from u[1].
	var u [2*maxLimbs + 2]uint32
	first := -1
	for i := 0; i < ulen && i < n; i++ {
		d := x[i] & valMask
		if first < 0 && d != 0 {
			first = i
		}
		if first >= 0 {
			u[1+i-first] = d
		}
	}
	if first < 0 {
		// The kept part of the dividend is zero: quotient 0, remainder is
		// whatever was cancelled.
		res.inexact = dropped != 0
		if r != nil {
			copyDropped(r, x, ulen)
		}
		return res
	}
	a := ulen - first // significant dividend limbs, in u[1..a]

	// The quotient digits are produced into qd[0..qn).
	var qd [2*maxLimbs + 2]uint32
	var qn int
	var rem [maxLimbs]uint32 // remainder of the kept part, m limbs

	switch {
	case a < m:
		// Dividend shorter than divisor: quotient 0, remainder is the dividend.
		copy(rem[m-a:m], u[1:1+a])
	case m == 1:
		d := uint64(v[0])
		var carry uint64
		for i := 1; i <= a; i++ {
			cur := carry*radix + uint64(u[i])
			qv := cur / d
			carry = cur - qv*d
			qd[i-1] = uint32(qv)
		}
		qn = a
		rem[0] = uint32(carry)
	case m == 2:
		// A divisor below 1e18, which is any with up to 18 significant
		// digits that sit in two adjacent limbs: it fits one machine word, so
		// the dividend can be taken two limbs at a time with a 128-by-64-bit
		// division. The running remainder is below the divisor, which keeps
		// each quotient below 1e18, a pair of limbs.
		d := uint64(v[0])*radix + uint64(v[1])
		var r uint64
		i := 1
		if a&1 != 0 {
			// An odd number of limbs: the first stands alone, and being
			// below 1e9 it is below the divisor.
			r = uint64(u[1])
			i = 2
		}
		for ; i < a; i += 2 {
			hi, lo := bits.Mul64(r, radix2)
			lo, c := bits.Add64(lo, uint64(u[i])*radix+uint64(u[i+1]), 0)
			var qv uint64
			qv, r = bits.Div64(hi+c, lo, d)
			qd[i-1], qd[i] = unpair(qv)
		}
		qn = a
		rem[0], rem[1] = unpair(r)
	default:
		// Normalise so the top divisor limb is at least radix/2, which bounds
		// the error of each quotient estimate to at most two.
		norm := uint64(radix) / (uint64(v[0]) + 1)
		if norm > 1 {
			var carry uint64
			for i := m - 1; i >= 0; i-- {
				p := uint64(v[i])*norm + carry
				carry = p / radix
				v[i] = uint32(p - carry*radix)
			}
			carry = 0
			for i := a; i >= 1; i-- {
				p := uint64(u[i])*norm + carry
				carry = p / radix
				u[i] = uint32(p - carry*radix)
			}
			u[0] = uint32(carry)
		}
		v0, v1 := uint64(v[0]), uint64(v[1])
		qn = a - m + 1
		for j := range qn {
			// Estimate the digit from the top two limbs, then correct it
			// against the third.
			num := uint64(u[j])*radix + uint64(u[j+1])
			if num < v0 {
				continue // this digit is zero; qd is already clear
			}
			qhat := num / v0
			rhat := num - qhat*v0
			for qhat >= radix || qhat*v1 > rhat*radix+uint64(u[j+2]) {
				qhat--
				rhat += v0
				if rhat >= radix {
					break
				}
			}
			// Subtract qhat * v from the window u[j..j+m].
			var carry uint64
			var borrow int64
			for i := m - 1; i >= 0; i-- {
				p := qhat*uint64(v[i]) + carry
				carry = p / radix
				d := int64(u[j+1+i]) - int64(p-carry*radix) - borrow
				borrow = 0
				if d < 0 {
					d += radix
					borrow = 1
				}
				u[j+1+i] = uint32(d)
			}
			if int64(u[j])-int64(carry)-borrow < 0 {
				// The estimate was one too large: add the divisor back.
				qhat--
				var c uint32
				for i := m - 1; i >= 0; i-- {
					s := u[j+1+i] + v[i] + c
					c = 0
					if s >= radix {
						s -= radix
						c = 1
					}
					u[j+1+i] = s
				}
			}
			u[j] = 0
			qd[j] = uint32(qhat)
		}
		// Undo the normalisation on the remainder, which sits in the last m
		// limbs of u.
		var carry uint64
		for i := range m {
			cur := carry*radix + uint64(u[qn+i])
			qv := cur / norm
			carry = cur - qv*norm
			rem[i] = uint32(qv)
		}
	}

	var remBits uint32
	for i := range m {
		remBits |= rem[i]
	}
	res.inexact = remBits|dropped != 0

	// Place the quotient with its last digit at qEnd.
	if qn > 0 {
		res.odd = qd[qn-1]&1 != 0
	}
	for i := range qn {
		d := qd[i]
		if d == 0 {
			continue
		}
		if k := qEnd - (qn - 1 - i); k >= 0 {
			q[k] = d
		} else {
			res.over = true
		}
	}

	if r != nil {
		// remainder = rem * radix^t + cancelled limbs of x.
		copy(r[vl:vh+1], rem[:m])
		copyDropped(r, x, ulen)
	}
	return res
}

// shortLimbs is the length of the dividend divShort works on: the limbs of the
// widest type and the fracLimbs of zeros the scaling adds.
const shortLimbs = maxLimbs + fracLimbs

// divShort does what divMag does for fxDiv, for the divisors met most: those
// whose significant digits sit in one limb or in two adjacent ones, as any
// of up to 18 significant digits may and any of up to nine must. It sets q
// to |x| * radix^fracLimbs / |y|, truncated, and reports whether the
// quotient was too large for q and whether anything was left over. For any
// other divisor it reports ok as false and leaves q alone. y must not be
// zero.
//
// Such a divisor is a word d followed by t zero limbs. Dividing by those
// limbs takes the last t limbs off the dividend, which leaves a number to
// divide by d alone. That number is laid out so that it ends where the work
// area does, whatever t is, and is then taken two limbs at a time, a digit
// in base 1e18. The running remainder is below d, so each step divides a
// number below d * 1e18 and gives a quotient below 1e18: another such
// digit. Where the remainder and the next digit are both zero so is the
// quotient digit, which passes over the zeros a short dividend begins with
// and the ones a division that comes out exactly ends with.
//
// TestDivShortMatchesGeneral holds it to divMag.
func divShort(q, x, y []uint32) (over, inexact, ok bool) {
	n := len(x)
	vl, vh := limbRange(y)
	if vh-vl > 1 {
		return false, false, false
	}
	d := uint64(y[vl] & valMask)
	if vh > vl {
		d = d*radix + uint64(y[vh]&valMask)
	}

	// The dividend is x and fracLimbs of zeros, less its last n-1-vh limbs.
	// Limbs of x among those are part of what is left over.
	kept := fracLimbs + 1 + vh
	var u [shortLimbs]uint32
	var dropped uint32
	for i, limb := range x {
		limb &= valMask
		if i < kept {
			u[shortLimbs-kept+i] = limb
		} else {
			dropped |= limb
		}
	}

	var qd [shortLimbs / 2]uint64
	var rem uint64
	for j := range qd {
		next := uint64(u[2*j])*radix + uint64(u[2*j+1])
		if rem|next == 0 {
			continue
		}
		hi, lo := bits.Mul64(rem, radix2)
		lo, c := bits.Add64(lo, next, 0)
		qd[j], rem = bits.Div64(hi+c, lo, d)
	}

	// q takes the last n limbs of the quotient. Anything above them is too
	// large for it.
	top := (shortLimbs - n) / 2
	var high uint64
	for _, digit := range qd[:top] {
		high |= digit
	}
	for j, digit := range qd[top:] {
		q[2*j], q[2*j+1] = unpair(digit)
	}
	return high != 0, rem != 0 || dropped != 0, true
}

// copyDropped copies the limbs of x from index from onward into r, without
// their flag bits.
func copyDropped(r, x []uint32, from int) {
	for i := max(from, 0); i < len(x); i++ {
		r[i] = x[i] & valMask
	}
}
