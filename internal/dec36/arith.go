package dec36

// This file layers the special values (NaN, overflow, inexact, sign) on top of
// the magnitude routines in limbs.go. Every function works on limb slices so
// that one implementation serves each fixed-point type.
//
// Rules shared by all operations:
//
//   - NaN in, NaN out.
//   - Arithmetic is performed on the stored values and truncated toward zero
//     at the last decimal place. If truncation dropped non-zero digits the
//     result is truncated: it carries flagInexact, and its digits are the
//     true result cut short.
//   - A result computed from an operand that was not exact is approximate: it
//     carries flagApprox as well, and nothing is claimed for its digits but
//     that they follow from the operands as stored. The exceptions are the
//     operations that keep a truncated value truncated, which each say so.
//   - An overflow or NaN reached through an inexact operand is a judgement on
//     that operand's digits, and such an overflow carries flagInexact to say
//     so.
//   - A result that is known exactly whatever the operands hide is exact:
//     an exact zero times anything but NaN, an exact zero divided by
//     anything that is not NaN and cannot be zero, and anything to the power
//     zero. An approximate divisor can be zero, whatever its digits say.
//   - An overflowed operand is a value whose magnitude is unknown but too
//     large to hold. Where the result is still determined (its sign is known
//     and it is still too large) the result is an overflow; where it is not
//     (overflow minus overflow, anything divided by an overflow) it is NaN.
//   - An exact zero is never negative.
//
// Unless stated otherwise the destination must not alias an operand.

// fxAdd sets z = x + y, or x - y when sub is true. z may alias x or y.
func fxAdd(z, x, y []uint32, sub bool) {
	fx, fy := getFlags(x), getFlags(y)
	if sub {
		fy ^= flagNeg
	}
	if fx|fy == 0 {
		// Two exact, non-negative values: by far the most common case.
		if addMag(z, x, y) != 0 {
			setOverflow(z, 0)
		}
		return
	}
	if (fx|fy)&flagNaN != 0 {
		setNaN(z)
		return
	}
	inexact := approxOf(fx | fy)
	if (fx|fy)&flagOver != 0 {
		// An overflow moved further out, or not moved at all, is still an
		// overflow. Moved back toward zero by any amount it may be in range
		// again, and nothing is known.
		switch {
		case fx&fy&flagOver != 0:
			if (fx^fy)&flagNeg != 0 {
				setNaN(z)
				return
			}
			setOverflow(z, fx&flagNeg|inexact)
		case fx&flagOver != 0 && pushesOut(y, fy, fx):
			setOverflow(z, fx&flagNeg|inexact)
		case fy&flagOver != 0 && pushesOut(x, fx, fy):
			setOverflow(z, fy&flagNeg|inexact)
		default:
			setNaN(z)
		}
		return
	}
	// A truncated value and an exact one. The true sum is the stored one and
	// what the truncated operand dropped, which is less than a unit in the
	// last place on that operand's side of zero. Where that is the side the
	// sum is on, the stored sum is the true one cut short. Where it is the
	// other side, the true sum is short of the stored one, and cut short it
	// is one unit less. Either way the result is truncated, not approximate.
	lean := -1 // which operand, if exactly one, is truncated and the other exact
	switch {
	case truncated(fx) && fy&flagInexact == 0:
		lean, inexact = 0, flagInexact
	case truncated(fy) && fx&flagInexact == 0:
		lean, inexact = 1, flagInexact
	}
	if (fx^fy)&flagNeg == 0 {
		if addMag(z, x, y) != 0 {
			setOverflow(z, fx&flagNeg|inexact)
			return
		}
		finish(z, fx&flagNeg|inexact)
		return
	}
	switch c := cmpMag(x, y); {
	case c > 0:
		subMag(z, x, y)
		if lean == 1 {
			decMag(z, len(z)-1)
		}
		addFlags(z, fx&flagNeg|inexact)
	case c < 0:
		subMag(z, y, x)
		if lean == 0 {
			decMag(z, len(z)-1)
		}
		addFlags(z, fy&flagNeg|inexact)
	default:
		// The stored values cancel, so what is left is whatever the inexact
		// operand dropped. With one inexact operand that has its sign; with
		// two of opposite signs nothing is known and the zero is unsigned.
		var sign uint32
		switch {
		case fy&flagInexact == 0:
			sign = fx & flagNeg
		case fx&flagInexact == 0:
			sign = fy & flagNeg
		}
		setZero(z, inexact|sign)
	}
}

// keepsDigits reports whether multiplying a value whose flags are fx by y,
// whose flags are fy, leaves its digits as they are: whether it is truncated
// and y exactly one or minus one. The product of a truncated value and such
// a one is that value, still truncated.
func keepsDigits(y []uint32, fx, fy uint32) bool {
	return fy&flagMarks == 0 && truncated(fx) && cmpOne(y) == 0
}

// pushesOut reports whether adding the finite v, whose flags are fv, to an
// overflow whose flags are fo certainly leaves it out of range: whether v is
// exactly zero or has the overflow's sign.
func pushesOut(v []uint32, fv, fo uint32) bool {
	if fv&flagInexact == 0 && isZeroMag(v) {
		return true // whatever sign flag a subtraction has given it
	}
	return (fv^fo)&flagNeg == 0
}

// finish applies f to a freshly computed magnitude in z, whose flag bits are
// therefore clear, dropping the sign of an exact zero.
func finish(z []uint32, f uint32) {
	if f == 0 {
		return
	}
	if f&flagNeg != 0 && f&flagInexact == 0 && isZeroMag(z) {
		f &^= flagNeg
	}
	addFlags(z, f)
}

// fxMul sets z = x * y.
func fxMul(z, x, y []uint32) {
	fx, fy := getFlags(x), getFlags(y)
	if (fx|fy)&flagNaN != 0 {
		setNaN(z)
		return
	}
	f := (fx^fy)&flagNeg | approxOf(fx|fy)
	if (fx|fy)&(flagOver|flagInexact) != 0 && (exactZero(x, fx) || exactZero(y, fy)) {
		// Exactly zero times any number is exactly zero. A value that claims
		// nothing may stand for no number at all, such as the quotient of a
		// division that was truly by zero, and then nothing is claimed here.
		if indefinite(fx) || indefinite(fy) {
			setZero(z, flagMarks)
			return
		}
		setZero(z, 0)
		return
	}
	if (fx|fy)&flagOver != 0 {
		// The product is certainly out of range only if the other operand
		// is certainly at least one in magnitude.
		other, fo := y, fy
		if fy&flagOver != 0 {
			other, fo = x, fx
		}
		if fx&fy&flagOver != 0 || atLeastOne(other, fo) {
			setOverflow(z, f)
		} else {
			setNaN(z) // an unknown huge value scaled down by an unknown amount
		}
		return
	}
	if f&flagInexact != 0 {
		// One or minus one times a truncated value is that value.
		switch {
		case keepsDigits(y, fx, fy):
			copyMag(z, x, f&^flagApprox)
			return
		case keepsDigits(x, fy, fx):
			copyMag(z, y, f&^flagApprox)
			return
		}
	}
	over, inexact := mulMag(z, x, y)
	if over {
		setOverflow(z, f)
		return
	}
	if inexact {
		f |= flagInexact // of exact operands, so truncated; else already marked
	}
	finish(z, f)
}

// copyMag sets z to the magnitude of x with the flags f.
func copyMag(z, x []uint32, f uint32) {
	for i, v := range x {
		z[i] = v & valMask
	}
	addFlags(z, f)
}

// cmpOne compares the magnitude of x with one.
func cmpOne(x []uint32) int {
	units := len(x) - fracLimbs - 1
	for i := range units {
		if x[i]&valMask != 0 {
			return 1
		}
	}
	switch u := x[units] & valMask; {
	case u == 0:
		return -1
	case u > 1:
		return 1
	}
	for _, d := range x[units+1:] {
		if d&valMask != 0 {
			return 1
		}
	}
	return 0
}

// exactZero reports whether x, whose flags are f, is exactly zero.
func exactZero(x []uint32, f uint32) bool {
	return f&(flagNaN|flagOver|flagInexact) == 0 && isZeroMag(x)
}

// atMostOne and atLeastOne report whether the true magnitude of y, whose
// flags are fy, is certainly no more than one, or no less. An overflow
// divided by the first or multiplied by the second is certainly still an
// overflow.
//
// An exact y is compared as it stands. An inexact y has an error of unknown
// size, since errors add up along a chain of operations, so it has to be
// clear of one by a margin no such chain could plausibly cover: below a
// half, or at least two.
func atMostOne(y []uint32, fy uint32) bool {
	if fy&flagInexact == 0 {
		return cmpOne(y) <= 0
	}
	units := len(y) - fracLimbs - 1
	for i := 0; i <= units; i++ {
		if y[i]&valMask != 0 {
			return false
		}
	}
	return y[units+1]&valMask < radix/2
}

func atLeastOne(y []uint32, fy uint32) bool {
	if fy&flagInexact == 0 {
		return cmpOne(y) >= 0
	}
	units := len(y) - fracLimbs - 1
	for i := range units {
		if y[i]&valMask != 0 {
			return true
		}
	}
	return y[units]&valMask >= 2
}

// fxDiv sets z = x / y.
func fxDiv(z, x, y []uint32) {
	fx, fy := getFlags(x), getFlags(y)
	if (fx|fy)&flagNaN != 0 || isZeroMag(y) {
		setNaN(z)
		return
	}
	f := (fx^fy)&flagNeg | approxOf(fx|fy)
	if (fx|fy)&(flagOver|flagInexact) != 0 && exactZero(x, fx) {
		if indefinite(fy) {
			// Such a divisor may truly be zero, whatever its digits.
			setZero(z, flagMarks)
			return
		}
		setZero(z, 0) // exactly zero divided by anything else is exactly zero
		return
	}
	if (fx|fy)&flagOver != 0 {
		if fy&flagOver != 0 || !atMostOne(y, fy) {
			setNaN(z) // the size of the quotient is unknown
			return
		}
		setOverflow(z, f)
		return
	}
	// A truncated value divided by an exact whole number is truncated still.
	// Say x is q whole lots of y and r over, in units of the last place, so
	// that r is at most y less one unit. The true dividend is x and less than
	// a unit more, so what is over is still less than y, and the true
	// quotient is q and a fraction of a unit: q, cut short.
	whole := truncated(fx) && fy&flagMarks == 0 && isInteger(y)
	over, inexact, ok := divShort(z, x, y)
	if !ok {
		res := divMag(z, nil, x, y, fracLimbs, len(z)-1)
		over, inexact = res.over, res.inexact
	}
	if over {
		setOverflow(z, f)
		return
	}
	switch {
	case whole:
		f &^= flagApprox
	case inexact:
		f |= flagInexact // of exact operands, so truncated; else already marked
	}
	finish(z, f)
}

// fxDivRem sets q to the integer quotient of x / y truncated toward zero and
// r to the remainder, so that x = q*y + r with r taking the sign of x. Either
// destination may be nil when the caller does not need it.
//
// The remainder is always representable. The quotient overflows when x / y is
// too large for the type, in which case q is an overflow and r is still exact.
func fxDivRem(q, r, x, y []uint32) {
	fx, fy := getFlags(x), getFlags(y)
	switch {
	case (fx|fy)&flagNaN != 0 || isZeroMag(y) || fx&fy&flagOver != 0:
		setBoth(q, r, nil, nil)
		return
	case (fx|fy)&(flagOver|flagInexact) == 0:
		// The ordinary case, handled below.
	case exactZero(x, fx) && !indefinite(fy):
		setBoth(q, r, zeroLimbs[:len(x)], zeroLimbs[:len(x)])
		return
	case fy&(flagOver|flagInexact) == flagOver && fx&flagApprox == 0:
		// A finite value is smaller than any overflow: it goes zero times
		// and is all remainder. That takes an overflow that is certain, and
		// a dividend that is certainly finite; the rest are handled below.
		setBoth(q, r, zeroLimbs[:len(x)], x)
		return
	case fy&flagOver != 0:
		// The same answer on the digits, and no more than that: either the
		// dividend is only judged to be finite, or the divisor only judged
		// to be out of range.
		if q != nil {
			setZero(q, flagMarks)
		}
		if r != nil {
			copy(r, x)
			addFlags(r, flagMarks&^fx)
		}
		return
	case fx&flagOver != 0:
		if q != nil {
			if atMostOne(y, fy) {
				setOverflow(q, (fx^fy)&flagNeg|approxOf(fx|fy))
			} else {
				setNaN(q)
			}
		}
		if r != nil {
			setNaN(r) // the remainder of an unknown dividend is unknown
		}
		return
	}
	inexact := approxOf(fx | fy)
	var qb, rb [maxLimbs]uint32
	n := len(x)
	res := divMag(qb[:n], rb[:n], x, y, 0, n-1-fracLimbs)
	if q != nil {
		if res.over {
			setOverflow(q, (fx^fy)&flagNeg|inexact)
		} else {
			copy(q, qb[:n])
			finish(q, (fx^fy)&flagNeg|inexact)
		}
	}
	if r != nil {
		copy(r, rb[:n])
		finish(r, fx&flagNeg|inexact)
	}
}

// zeroLimbs is an exact zero of the widest type.
var zeroLimbs [maxLimbs]uint32

// setBoth copies qv into q and rv into r, skipping a nil destination. A nil
// source stands for NaN.
func setBoth(q, r, qv, rv []uint32) {
	for _, p := range [2][2][]uint32{{q, qv}, {r, rv}} {
		switch {
		case p[0] == nil:
		case p[1] == nil:
			setNaN(p[0])
		default:
			copy(p[0], p[1])
		}
	}
}

// stickyTail folds the digits an inexact value has lost into a rounding
// decision. They are a non-zero amount below the last stored place, on the
// side away from zero, because that is what truncation leaves behind: so
// something was discarded, and a discarded part that looks like exactly half
// is really just above it.
func stickyTail(half int) (int, bool) {
	if half == 0 {
		half = 1
	}
	return half, true
}

// outward reports whether mode rounds a value with flags f away from zero
// whenever it has anything to round, so that it can only move an overflow
// further out.
func outward(mode RoundMode, f uint32) bool {
	up, _ := roundUp(mode, -1, true, false, f&flagNeg != 0)
	return up
}

// halfMode reports whether mode rounds to the nearest, and so has to know
// which side of a half-way point a value is on.
func halfMode(mode RoundMode) bool {
	return mode == RoundHalfDown || mode == RoundHalfUp || mode == RoundHalfEven
}

// validMode reports whether mode is one of the defined rounding modes.
func validMode(mode RoundMode) bool {
	_, ok := roundUp(mode, 0, false, false, false)
	return ok
}

// roundUp decides whether a magnitude should be rounded away from zero.
// half is the comparison of the discarded part against one half of a unit in
// the last kept place (-1 below, 0 exactly half, +1 above), sticky reports
// whether anything non-zero was discarded, odd whether the last kept digit is
// odd, and neg whether the value is negative.
func roundUp(mode RoundMode, half int, sticky, odd, neg bool) (up, ok bool) {
	switch mode {
	case RoundTowards:
		return false, true
	case RoundAway:
		return sticky, true
	case RoundHalfDown:
		return half > 0, true
	case RoundHalfUp:
		return half >= 0, true
	case RoundHalfEven:
		return half > 0 || (half == 0 && odd), true
	case RoundCeiling:
		return sticky && !neg, true
	case RoundFloor:
		return sticky && neg, true
	}
	return false, false
}

// fxRound sets z to x rounded to places decimal places. A negative places
// rounds to the left of the decimal point.
//
// The result is exact wherever that is certain. An exact x always rounds to
// an exact result. A truncated x is its stored digits and a little more, less
// than one unit in the last place; see stickyTail. That settles every case
// but one, and the result is exact. At the last stored place the lost digits
// are all there is to round, and while a directed mode can still tell which
// way they fall, a half mode cannot tell whether they reach half a unit: the
// stored digits are then returned as they stand, marked approximate, so that
// rounding never returns a truncated value. A places beyond the last stored
// one is taken as the last stored one, the finest the type can round to.
//
// An approximate x has no such bound on what it lost, so no rounding of it is
// certain. Its stored digits are rounded as they stand and the result is
// still approximate.
//
// NaN passes through and an unknown mode gives NaN. An overflow stays an
// overflow while the rounding unit divides the limit of the range, which it
// does unless the unit is larger than the range. Then only a mode that rounds
// it further out keeps it an overflow, and otherwise nothing is known. For a
// finite x and such a unit the result is zero or, if the mode rounds up to
// the unit, an overflow.
func fxRound(z, x []uint32, places int, mode RoundMode) {
	fx := getFlags(x)
	n := len(x)
	whole := (n - fracLimbs) * limbDigits
	switch {
	case fx&flagNaN != 0 || !validMode(mode):
		setNaN(z)
		return
	case fx&flagOver != 0:
		if places < -whole && !outward(mode, fx) {
			setNaN(z)
			return
		}
		setOverflow(z, fx)
		return
	}
	neg := fx & flagNeg
	tail := truncated(fx)
	out := neg // the flags of the result
	if fx&flagApprox != 0 {
		out |= flagMarks
	}
	for i := range z {
		z[i] = x[i] & valMask
	}
	if places <= -whole {
		// No digit survives. Only at exactly one unit above the top digit can
		// the value reach half a unit: half of radix in the leading limb.
		half := -1
		if places == -whole {
			var rest uint32
			for i := 1; i < n; i++ {
				rest |= z[i]
			}
			half = cmpHalf(z[0], radix/2, rest != 0)
		}
		sticky := !isZeroMag(z)
		if tail {
			half, sticky = stickyTail(half)
		}
		if up, _ := roundUp(mode, half, sticky, false, neg != 0); up {
			setOverflow(z, out)
		} else {
			setZero(z, out)
		}
		return
	}
	if places >= fracDigits {
		// Every stored digit is kept, and places beyond the last one the
		// type holds are taken as that one. Only the lost digits are in
		// question, and only for a truncated value is anything known of
		// them: enough for a directed mode, and not for a half mode.
		if !tail {
			finish(z, fx)
			return
		}
		if halfMode(mode) {
			// What was lost decides, and is not known: the digits as they
			// stand, which is one of the two answers, and marked as no
			// more than that.
			finish(z, fx|flagApprox)
			return
		}
		if up, _ := roundUp(mode, 1, tail, false, neg != 0); up && incMag(z, n-1) {
			setOverflow(z, neg)
			return
		}
		finish(z, neg)
		return
	}

	drop := fracDigits - places // decimal digits to discard, at least 1
	li := n - 1 - drop/limbDigits
	rd := drop % limbDigits

	// Everything below limb li is discarded outright.
	var lower uint32
	for i := li + 1; i < n; i++ {
		lower |= z[i]
	}

	var half int
	var sticky, odd bool
	if rd == 0 {
		// The cut falls on a limb boundary: the first discarded limb decides.
		first := z[li+1]
		var rest uint32
		for i := li + 2; i < n; i++ {
			rest |= z[i]
		}
		half = cmpHalf(first, radix/2, rest != 0)
		sticky = lower != 0
		odd = z[li]&1 != 0
	} else {
		p := pow10[rd]
		d := z[li] % p
		z[li] -= d
		half = cmpHalf(d, p/2, lower != 0)
		sticky = d|lower != 0
		odd = z[li]/p&1 != 0
	}
	for i := li + 1; i < n; i++ {
		z[i] = 0
	}
	if tail {
		half, sticky = stickyTail(half)
	}

	if up, _ := roundUp(mode, half, sticky, odd, neg != 0); up {
		carry := false
		if rd == 0 {
			carry = incMag(z, li)
		} else if z[li] += pow10[rd]; z[li] >= radix {
			z[li] -= radix
			carry = li == 0 || incMag(z, li-1)
		}
		if carry {
			setOverflow(z, out)
			return
		}
	}
	finish(z, out)
}

// cmpHalf compares a discarded leading part d against half, using below to
// break the tie when lower-order digits are also non-zero.
func cmpHalf(d, half uint32, below bool) int {
	switch {
	case d > half:
		return 1
	case d < half:
		return -1
	case below:
		return 1
	}
	return 0
}

// fxQuantize sets z to the multiple of y nearest to x under mode. The sign of
// y is irrelevant.
//
// The result is exact under the same rule as fxRound, of which this is the
// general form: certain for an exact or a truncated x, and for an approximate
// x the stored digits rounded and still approximate. There is one addition:
// a multiple of an inexact y is approximate. As there, one case cannot be
// settled: a truncated x under a half mode, when what it lost decides whether
// it reaches the half-way point between two multiples. The stored digits are
// then rounded, and the result is approximate.
//
// An overflow stays an overflow if no value it may stand for rounds back into
// range; see limitStaysOut. Otherwise nothing is known.
//
// It is computed as x - (x mod y), plus one more y when rounding away from
// zero, so no digit is ever lost and the quotient x / y never has to fit.
func fxQuantize(z, x, y []uint32, mode RoundMode) {
	fx, fy := getFlags(x), getFlags(y)
	switch {
	case (fx|fy)&flagNaN != 0 || fy&flagOver != 0 || isZeroMag(y) || !validMode(mode):
		setNaN(z)
		return
	case fx&flagOver != 0:
		// The true size of an inexact step is unknown, and with it where
		// the limit falls between its multiples.
		if !outward(mode, fx) && (fy&flagInexact != 0 || !limitStaysOut(y, mode, fx&flagNeg != 0)) {
			setNaN(z)
			return
		}
		setOverflow(z, fx|approxOf(fy))
		return
	}
	// The marks of the result: none, unless x or the step is not to be relied on.
	f := fx&flagNeg | approxOf(fy)
	if fx&flagApprox != 0 {
		f |= flagMarks
	}
	n := len(x)
	var qb, rb, twice [maxLimbs]uint32
	res := divMag(qb[:n], rb[:n], x, y, 0, n-1-fracLimbs)

	half := 1
	if addMag(twice[:n], rb[:n], rb[:n]) == 0 {
		half = cmpMag(twice[:n], y)
	}
	sticky := res.inexact
	if truncated(fx) && f&flagInexact == 0 {
		// x stands for its stored digits and a little more, less than one
		// unit in the last place. When the remainder is that one unit short
		// of twice reaching y, the half-way point between two multiples lies
		// among the digits that were lost, and a half mode cannot tell which
		// side of it x is on. That takes a step of an odd number of units.
		// The stored digits are then rounded as they stand, which gives one
		// of the two answers, and the result is marked as no more than that.
		//
		// With a step that is not exact the result is approximate whichever
		// way it goes, and is likewise worked out on the stored digits.
		undecided := false
		if half < 0 && halfMode(mode) {
			incMag(twice[:n], n-1)
			undecided = cmpMag(twice[:n], y) == 0
		}
		if undecided {
			f |= flagMarks
		} else {
			half, sticky = stickyTail(half)
		}
	}
	up, _ := roundUp(mode, half, sticky, res.odd, fx&flagNeg != 0)
	subMag(z, x, rb[:n])
	if up && addMag(z, z, y) != 0 {
		setOverflow(z, f)
		return
	}
	finish(z, f)
}

// limitStaysOut reports whether the limit of the range, one unit in the last
// place above the largest value, is still at or beyond itself once rounded to
// a multiple of the magnitude of y under mode. neg gives the sign of the
// limit in question.
//
// Rounding is monotonic, and an overflow stands for some value at or beyond
// the limit, so this decides whether a rounded overflow is certainly still
// out of range: it is if even the limit is.
func limitStaysOut(y []uint32, mode RoundMode, neg bool) bool {
	n := len(y)
	var top, qb, rb, twice [maxLimbs]uint32
	for i := range n {
		top[i] = maxLimb
	}
	res := divMag(qb[:n], rb[:n], top[:n], y, 0, n-1-fracLimbs)
	// The remainder of the limit is one unit more than that of the largest
	// value, and the limit is a multiple exactly when that reaches y.
	incMag(rb[:n], n-1)
	if cmpMag(rb[:n], y) == 0 {
		return true
	}
	// Otherwise it stays out only by rounding up to the next multiple.
	half := 1
	if addMag(twice[:n], rb[:n], rb[:n]) == 0 {
		half = cmpMag(twice[:n], y)
	}
	up, _ := roundUp(mode, half, true, res.odd, neg)
	return up
}

// fxNeg sets z = -x. z may alias x.
func fxNeg(z, x []uint32) {
	copy(z, x)
	f := getFlags(z)
	if f&flagNaN != 0 {
		return
	}
	if f&flagInexact == 0 && isZeroMag(z) {
		return
	}
	z[0] ^= flagBit
}

// fxAsExact sets z to x without its inexact marks. NaN and overflow are
// copied as they are.
func fxAsExact(z, x []uint32) {
	f := getFlags(x)
	if f&(flagNaN|flagOver) != 0 {
		copy(z, x)
		return
	}
	copyMag(z, x, 0)
	finish(z, f&flagNeg) // an exact zero has no sign
}

// fxAbs sets z = |x|. z may alias x.
func fxAbs(z, x []uint32) {
	copy(z, x)
	z[0] &^= flagBit
}

// fxCmp orders x and y, returning -1, 0 or +1.
//
// The order is total so that values can be sorted: NaN sorts before every
// other value and equal to itself, a negative overflow sorts below every
// finite value and a positive overflow above. Finite values compare by their
// stored value; the inexact flag does not take part.
func fxCmp(x, y []uint32) int {
	fx, fy := getFlags(x), getFlags(y)
	if (fx|fy)&flagNaN != 0 {
		switch {
		case fx&fy&flagNaN != 0:
			return 0
		case fx&flagNaN != 0:
			return -1
		}
		return 1
	}
	if (fx|fy)&flagOver == 0 {
		// Finite values. With the same sign flag the magnitudes decide, and
		// a zero needs no special care. With different sign flags the
		// negative one is smaller, unless both are zero.
		switch {
		case (fx|fy)&flagNeg == 0:
			return cmpMag(x, y)
		case fx&fy&flagNeg != 0:
			return cmpMag(y, x)
		case isZeroMag(x) && isZeroMag(y):
			return 0
		case fx&flagNeg != 0:
			return -1
		}
		return 1
	}
	// At least one overflow, which is never zero, so the sign flags decide
	// and equal signs leave only the overflow flags to compare.
	if (fx^fy)&flagNeg != 0 {
		if fx&flagNeg != 0 {
			return -1
		}
		return 1
	}
	c := 0
	switch {
	case fx&fy&flagOver != 0:
	case fx&flagOver != 0:
		c = 1
	default:
		c = -1
	}
	if fx&flagNeg != 0 {
		return -c
	}
	return c
}

// signOf returns -1, 0 or +1 for the stored value of x, whose flags are f.
// An inexact zero has sign 0 like any other zero.
func signOf(x []uint32, f uint32) int {
	switch {
	case f&flagNaN != 0 || isZeroMag(x):
		return 0
	case f&flagNeg != 0:
		return -1
	}
	return 1
}

// fxMinMax sets z to the smaller of x and y, or to the larger if larger is
// set. Which of two values is the smaller is decided on their digits, and is
// certain only if both stand for known values. Against a value that claims
// nothing the answer is the one the digits give, and claims nothing either.
func fxMinMax(z, x, y []uint32, larger bool) {
	fx, fy := getFlags(x), getFlags(y)
	if (fx|fy)&flagNaN != 0 {
		setNaN(z)
		return
	}
	pick, other := x, fy
	if c := cmpMarked(y, x); c != 0 && (c > 0) == larger {
		pick, other = y, fx
	}
	copy(z, pick)
	if !indefinite(other) {
		return
	}
	if f := getFlags(z); f&flagOver != 0 {
		addFlags(z, flagInexact&^f)
	} else {
		addFlags(z, flagMarks&^f)
	}
}

// cmpMarked is fxCmp with ties between values that differ only in the inexact
// mark broken, so that Min and Max do not depend on the order of their
// operands. A truncated value has lost digits on the side away from zero, so
// it counts as further from zero than the exact value with the same digits.
// An approximate one is placed with it, only to have a place: it claims
// nothing, and whichever of the two is chosen the result is marked so.
func cmpMarked(x, y []uint32) int {
	if c := fxCmp(x, y); c != 0 {
		return c
	}
	return markRank(getFlags(x)) - markRank(getFlags(y))
}

func markRank(f uint32) int {
	switch {
	case f&flagNaN != 0 || f&flagInexact == 0:
		return 0
	case f&flagNeg != 0:
		return -1
	}
	return 1
}

// digitSpan says where the digits of the magnitude of x lie: top is the power
// of ten of its leading digit, so 2 for 123.4 and -2 for 0.05, and scale is
// the number of decimal places it uses, 1 and 2 for those two. ok is false
// for zero, which has no leading digit. The flags of x are ignored.
func digitSpan(x []uint32) (top, scale int, ok bool) {
	whole := len(x) - fracLimbs
	first := 0
	for first < len(x) && x[first]&valMask == 0 {
		first++
	}
	if first == len(x) {
		return 0, 0, false
	}
	top = (whole-1-first)*limbDigits - 1
	for v := x[first] & valMask; v != 0; v /= 10 {
		top++
	}

	last := len(x) - 1
	for x[last]&valMask == 0 {
		last--
	}
	if last >= whole {
		scale = (last - whole + 1) * limbDigits
		for v := x[last] & valMask; v%10 == 0; v /= 10 {
			scale--
		}
	}
	return top, scale, true
}
