package numeric

import (
	"math/bits"
	"slices"
)

// This file holds the operations whose exact result needs more room than the
// operands have: integer powers, and sums and averages of many values.
//
// They work in a wider format than either public type, with wideWhole whole
// limbs and a number of fraction limbs chosen per call. Wide values are plain
// magnitudes: big-endian base-1e9 limbs with no flag bits.

const (
	// wideWhole is the number of whole limbs in the wide format. Five limbs
	// hold magnitudes up to 1e45, which is one limb more than the widest type
	// and so leaves room to see that a value has left its range.
	wideWhole = 5

	// wideMaxFrac is the largest number of fraction limbs the wide format is
	// ever given: 324 decimal places.
	wideMaxFrac = 36

	wideMax = wideWhole + wideMaxFrac
)

// powFracSteps is the sequence of working precisions, in fraction limbs, that
// fxPow tries in turn. The first is almost always enough; see fxPow. It is a
// variable so that tests can force the later steps and the give-up path.
var powFracSteps = []int{8, 12, 20, wideMaxFrac}

// wideDouble is the most double limbs a wide operand can occupy: wideMax
// limbs, plus one for the shift loadDouble applies when frac is odd, paired.
const wideDouble = (wideMax + 2) / 2

// loadDouble packs the limbs of x into base-1e18 digits, least significant
// first, after appending pad zero limbs below it. It returns the range
// lo..hi of non-zero digits, with lo > hi when x is zero.
func loadDouble(d *[wideDouble]uint64, x []uint32, pad int) (lo, hi int) {
	i, k := len(x)-1, 0
	if pad != 0 && i >= 0 {
		d[0] = uint64(x[i]) * radix
		i, k = i-1, 1
	}
	for ; i >= 1 && k < len(d); i, k = i-2, k+1 {
		d[k] = uint64(x[i-1])*radix + uint64(x[i])
	}
	if i == 0 && k < len(d) {
		d[k] = uint64(x[0])
		k++
	}
	hi = k - 1
	for hi >= 0 && d[hi] == 0 {
		hi--
	}
	for lo < hi && d[lo] == 0 {
		lo++
	}
	return lo, hi
}

// mulWide sets z = x * y in a wide format with frac fraction limbs, truncated
// to that format. It reports whether the product exceeded the capacity of z
// and whether non-zero digits were dropped below its last limb. z must not
// alias x or y; x and y may be the same slice, which is recognised and costs
// less.
//
// It is mulMag with the scale as a parameter: the operands are multiplied as
// base-1e18 digits, which quarters the number of machine multiplications.
// Two things differ. When frac is odd the cut does not fall between double
// limbs, so y is first shifted up by one limb and one more limb is dropped.
// And a column can hold more products of nearly 1e36 than divRadix2 accepts
// at once, so the running sum is reduced every eight products and the carry
// between columns, which can pass 2^64, is kept in two words.
func mulWide(z, x, y []uint32, frac int) (over, inexact bool) {
	clear(z)
	var xd, yd [wideDouble]uint64
	odd := frac & 1
	xl, xh := loadDouble(&xd, x, 0)
	if xh < 0 {
		return false, false
	}
	// A value multiplied by itself, as half the steps of a power are, needs
	// each product of two different digits only once.
	square := odd == 0 && len(x) == len(y) && &x[0] == &y[0]
	yl, yh := xl, xh
	if !square {
		if yl, yh = loadDouble(&yd, y, odd); yh < 0 {
			return false, false
		}
	}
	w := len(z)
	drop := (frac + odd) / 2 // double limbs below the last limb of z
	top := xh + yh
	var carryLo, carryHi uint64
	for k := xl + yl; k <= top || carryLo|carryHi != 0; k++ {
		accLo, accHi := carryLo, carryHi
		carryLo, carryHi = 0, 0
		var c uint64
		switch {
		case k > top:
		case square:
			// The pairs i < k-i, doubled, then the middle digit squared. Four
			// doubled products, the remainders of earlier pieces and the
			// carry stay below 2^123.
			var sHi, sLo uint64
			pending := 0
			for i, end := max(xl, k-xh), min(xh, (k-1)>>1); i <= end; i++ {
				sHi, sLo = mulAdd(sHi, sLo, xd[i], xd[k-i])
				if pending++; pending == 4 && i < end {
					q, rem := divRadix2(sHi<<1|sLo>>63, sLo<<1)
					sHi, sLo = 0, 0
					accLo, c = bits.Add64(accLo, rem, 0)
					accHi += c
					carryLo, c = bits.Add64(carryLo, q, 0)
					carryHi += c
					pending = 0
				}
			}
			accLo, c = bits.Add64(accLo, sLo<<1, 0)
			accHi += sHi<<1 | sLo>>63 + c
			if m := k >> 1; k&1 == 0 && m >= xl && m <= xh {
				accHi, accLo = mulAdd(accHi, accLo, xd[m], xd[m])
			}
		default:
			pending := 0
			for i, end := max(xl, k-yh), min(xh, k-yl); i <= end; i++ {
				accHi, accLo = mulAdd(accHi, accLo, xd[i], yd[k-i])
				if pending++; pending == 8 {
					var q uint64
					q, accLo = divRadix2(accHi, accLo)
					accHi = 0
					carryLo, c = bits.Add64(carryLo, q, 0)
					carryHi += c
					pending = 0
				}
			}
		}
		q, r := divRadix2(accHi, accLo)
		carryLo, c = bits.Add64(carryLo, q, 0)
		carryHi += c
		if r == 0 {
			continue
		}
		if k < drop {
			inexact = true
			continue
		}
		// The digit belongs in limbs j-1 and j of z, if z reaches that far.
		j := w - 1 - 2*(k-drop)
		rh, rl := unpair(r)
		switch {
		case j >= 1:
			z[j-1], z[j] = rh, rl
		case j == 0:
			z[0] = rl
			over = over || rh != 0
		default:
			over = true
		}
	}
	return over, inexact
}

// divWide sets q = floor(u / v) for big-endian base-1e9 integers and reports
// whether the division left a remainder. q must be as long as u and must not
// alias it; v must be non-zero; neither operand may exceed wideMax limbs.
//
// It is the same Algorithm D as divMag, without the scaling and remainder
// handling that fixed-point division needs.
func divWide(q, u, v []uint32) (rem bool) {
	clear(q)
	vl, _ := limbRange(v)
	ul, uh := limbRange(u)
	if ul > uh {
		return false
	}
	m := len(v) - vl // divisor limbs, leading zeros removed
	a := len(u) - ul // dividend limbs, leading zeros removed
	if a < m {
		return true // 0 < u < v
	}
	if m == 1 {
		d := uint64(v[vl])
		var carry uint64
		for i := ul; i < len(u); i++ {
			cur := carry*radix + uint64(u[i])
			qv := cur / d
			carry = cur - qv*d
			q[i] = uint32(qv)
		}
		return carry != 0
	}

	// Normalised copies: vn[0] >= radix/2, and un[0] is headroom.
	var vn [wideMax]uint32
	var un [wideMax + 1]uint32
	norm := uint64(radix) / (uint64(v[vl]) + 1)
	var carry uint64
	for i := m - 1; i >= 0; i-- {
		p := uint64(v[vl+i])*norm + carry
		carry = p / radix
		vn[i] = uint32(p - carry*radix)
	}
	carry = 0
	for i := a; i >= 1; i-- {
		p := uint64(u[ul+i-1])*norm + carry
		carry = p / radix
		un[i] = uint32(p - carry*radix)
	}
	un[0] = uint32(carry)

	v0, v1 := uint64(vn[0]), uint64(vn[1])
	qn := a - m + 1
	base := len(q) - qn // q index of the first quotient digit
	for j := range qn {
		num := uint64(un[j])*radix + uint64(un[j+1])
		if num < v0 {
			continue
		}
		qhat := num / v0
		rhat := num - qhat*v0
		for qhat >= radix || qhat*v1 > rhat*radix+uint64(un[j+2]) {
			qhat--
			rhat += v0
			if rhat >= radix {
				break
			}
		}
		var mc uint64
		var borrow int64
		for i := m - 1; i >= 0; i-- {
			p := qhat*uint64(vn[i]) + mc
			mc = p / radix
			d := int64(un[j+1+i]) - int64(p-mc*radix) - borrow
			borrow = 0
			if d < 0 {
				d += radix
				borrow = 1
			}
			un[j+1+i] = uint32(d)
		}
		if int64(un[j])-int64(mc)-borrow < 0 {
			qhat--
			var c uint32
			for i := m - 1; i >= 0; i-- {
				s := un[j+1+i] + vn[i] + c
				c = 0
				if s >= radix {
					s -= radix
					c = 1
				}
				un[j+1+i] = s
			}
		}
		un[j] = 0
		q[base+j] = uint32(qhat)
	}
	// The remainder, still scaled by norm, is what is left of un.
	var left uint32
	for i := qn; i <= a; i++ {
		left |= un[i]
	}
	return left != 0
}

// powStatus is the outcome of one attempt at a power.
type powStatus int

const (
	powNext    powStatus = iota // not finished: carry on with the next step
	powUnsure                   // the working precision could not decide
	powExact                    // z holds the result, which is exact
	powInexact                  // z holds the result, truncated toward zero
	powOver                     // the result is out of range
)

// fxPow sets z = x raised to the integer power exp.
//
// The result is the true power truncated toward zero at the last decimal
// place, exactly as a single multiplication is: it is not the result of
// repeated truncating multiplications, whose errors would accumulate. A
// negative exponent gives the reciprocal of the positive power, again
// truncated once.
//
// Special values: x^0 is exactly 1 for every x that is not NaN, zero, overflow
// and inexact values included, since that holds whatever x truly is. An overflow raised to a positive power is an overflow, and to a
// negative power NaN, as 1/overflow is. Zero to a negative power is NaN, as
// division by zero is.
//
// Method. The power is computed by binary exponentiation in a wide format,
// keeping a lower and an upper bound on the true value. While every product
// is exact the two coincide and the answer is simply known. Once a product
// has to be truncated the bounds separate: the lower is truncated at each
// step and the upper rounded up, so the truth lies strictly between them.
// If both bounds truncate to the same result, that is the answer. If they
// straddle a representable value the precision was not enough, and the whole
// computation is repeated with more, up to 324 decimal places.
//
// A true power that is not representable can lie arbitrarily close to a value
// that is, so no fixed precision is enough in principle. If the last step
// still cannot decide, the result is NaN rather than a guess. No input is
// known to reach that; the tests force it by lowering the precision.
func fxPow(z, x []uint32, exp int) {
	fx := getFlags(x)
	if exp == 2 && (!truncated(fx) || !isZeroMag(x)) {
		// A square is one multiplication, which already truncates once and
		// treats every special value as a power must. All but one: it does
		// not know its operands are the same value, which for a zero cut
		// short settles the sign of the square. That is left to the code below.
		fxMul(z, x, x)
		return
	}
	if fx&flagNaN != 0 {
		setNaN(z)
		return
	}
	// A power of a value that is not exact is approximate. The first power
	// is the value itself and keeps its marks. Of an exact base, an inexact
	// power is the true one cut short: truncated.
	f := fx & flagMarks
	if exp != 1 {
		f = approxOf(fx)
	}
	if exp&1 != 0 {
		f |= fx & flagNeg
	}
	if exp == 0 {
		// Any number to the power zero is one. A value that claims nothing
		// may stand for no number at all, and then nor does its power.
		clear(z)
		z[len(z)-fracLimbs-1] = 1
		if indefinite(fx) {
			addFlags(z, flagMarks)
		}
		return
	}
	if fx&flagOver != 0 || isZeroMag(x) {
		switch {
		case exp < 0:
			setNaN(z)
		case fx&flagOver != 0:
			setOverflow(z, f)
		case truncated(fx):
			// Less than a unit, to a positive power, is less than a unit
			// still, and not nothing: a zero cut short, as the base was.
			setZero(z, f&^flagApprox)
		default:
			setZero(z, f)
		}
		return
	}

	// The magnitude of exp. Negating as unsigned is right for the most
	// negative int too.
	e := uint64(exp)
	if exp < 0 {
		e = -e
	}
	switch powNative(z, x, e, exp < 0) {
	case powExact:
		finish(z, f)
		return
	case powInexact:
		finish(z, f|flagInexact)
		return
	case powOver:
		setOverflow(z, f)
		return
	case powUnsure, powNext:
		// Not settled at the type's own precision: work wider.
	}
	for _, frac := range powFracSteps {
		var st powStatus
		if frac <= powSmallFrac {
			// The first step nearly always settles it, and clearing a small
			// work area costs far less than clearing the largest.
			var work [5 * (wideWhole + powSmallFrac)]uint32
			st = powTry(z, x, e, exp < 0, frac, work[:])
		} else {
			st = powTryLarge(z, x, e, exp < 0, frac)
		}
		switch st {
		case powExact:
			finish(z, f)
			return
		case powInexact:
			finish(z, f|flagInexact)
			return
		case powOver:
			setOverflow(z, f)
			return
		case powUnsure, powNext:
			// Not settled at this precision: try the next.
		}
	}
	setNaN(z)
}

// powNative is the fast path for the powers met most often: those whose
// every intermediate product is exact at the type's own precision, such as a
// small whole number or a price to a small exponent. It multiplies at the
// native width and gives up, returning powUnsure, the moment a product is not
// exact, leaving the wide path to start again; unless that product is the
// last one, when its truncation is the answer.
func powNative(z, x []uint32, e uint64, recip bool) powStatus {
	n := len(x)
	var bufs [3][maxLimbs]uint32
	base, r, t := bufs[0][:n], bufs[1][:n], bufs[2][:n]
	for i := range base {
		base[i] = x[i] & valMask
	}
	copy(r, base)
	for bit := bits.Len64(e) - 2; bit >= 0; bit-- {
		for pass := range 2 {
			by := r
			if pass == 1 {
				if e>>uint(bit)&1 == 0 {
					break
				}
				by = base
			}
			over, inexact := mulMag(t, r, by)
			switch {
			case over && !recip:
				// Both factors were exact and their product is already
				// beyond the range. The base is therefore larger than one,
				// so the power is beyond the range too.
				return powOver
			case over:
				return powUnsure // the reciprocal may still be representable
			case inexact && !recip && bit == 0 && (pass == 1 || e&1 == 0):
				// The last multiplication of all, of two exact factors: its
				// truncated product is the truncated power.
				copy(z, t)
				return powInexact
			case inexact:
				return powUnsure
			}
			r, t = t, r
		}
	}
	if !recip {
		copy(z, r)
		return powExact
	}
	// 1 / r with r exact: one ordinary division.
	clear(base)
	base[n-fracLimbs-1] = 1
	res := divMag(z, nil, base, r, fracLimbs, n-1)
	switch {
	case res.over:
		return powOver
	case res.inexact:
		return powInexact
	}
	return powExact
}

// powSmallFrac is the largest working precision served from the small work
// area in fxPow.
const powSmallFrac = 8

// powTryLarge is powTry with a work area big enough for any precision. It is
// kept out of line so that fxPow does not pay to clear that area on the
// common path.
//
//go:noinline
func powTryLarge(z, x []uint32, e uint64, recip bool, frac int) powStatus {
	var work [5 * wideMax]uint32
	return powTry(z, x, e, recip, frac, work[:])
}

// powTry makes one attempt at |x|^e, or its reciprocal, with frac fraction
// limbs of working precision. work is zeroed scratch space for five wide
// values. On powExact and powInexact the magnitude of the result is in z.
func powTry(z, x []uint32, e uint64, recip bool, frac int, work []uint32) powStatus {
	n := len(x)
	w := wideWhole + frac
	off := wideWhole - (n - fracLimbs) // wide index of the type's first limb

	base, lo, hi, t1, t2 := work[:w], work[w:2*w], work[2*w:3*w], work[3*w:4*w], work[4*w:5*w]
	for i := range n {
		base[off+i] = x[i] & valMask
	}
	copy(lo, base)

	// exact means every product so far was exact: lo is the true value and
	// hi is unused. Otherwise lo < truth < hi.
	exact := true

	// done reports what is settled once the lower bound, in t1, has grown
	// past what the result can use: the power only grows from here, since a
	// magnitude that large means the base is above one.
	done := func() powStatus {
		if recip {
			clear(z)
			return powInexact // 0 < result < one unit in the last place
		}
		return powOver
	}

	// step multiplies the running value by itself or by the base. It returns
	// powNext to carry on.
	step := func(square bool) powStatus {
		byLo, byHi := base, base
		if square {
			byLo, byHi = lo, hi
		}
		over, inexact := mulWide(t1, lo, byLo, frac)
		if over {
			return done() // even the lower bound is beyond 1e45
		}
		if !recip {
			// A lower bound at or past the top of the type settles it.
			for i := range off {
				if t1[i] != 0 {
					return powOver
				}
			}
		}
		switch {
		case exact && !inexact:
			copy(lo, t1)
			return powNext
		case exact:
			// The first product to lose digits: the bounds part here.
			copy(t2, t1)
			over = incMag(t2, w-1)
			exact = false
		default:
			over, inexact = mulWide(t2, hi, byHi, frac)
			over = over || (inexact && incMag(t2, w-1))
		}
		if over {
			// Only the upper bound has left the wide format. The lower one is
			// then within a hair of 1e45, far past 1e36, so the reciprocal is
			// below one unit. Anything else cannot be decided here.
			if t1[0] != 0 {
				return done()
			}
			return powUnsure
		}
		copy(lo, t1)
		copy(hi, t2)
		return powNext
	}

	for bit := bits.Len64(e) - 2; bit >= 0; bit-- {
		if st := step(true); st != powNext {
			return st
		}
		if e>>uint(bit)&1 != 0 {
			if st := step(false); st != powNext {
				return st
			}
		}
	}

	if recip {
		return powRecip(z, lo, hi, t1, t2, exact)
	}

	// Positive power: the type's limbs are lo[off:off+n]; the rest is dropped.
	for i := range off {
		if lo[i] != 0 {
			return powOver
		}
	}
	var dropped uint32
	for _, d := range lo[off+n:] {
		dropped |= d
	}
	if exact {
		copy(z, lo[off:off+n])
		if dropped != 0 {
			return powInexact
		}
		return powExact
	}
	// lo < truth < hi. With a the truncation of lo, the truth truncates to a
	// as long as hi <= a + one unit, since truth > lo >= a.
	copy(t1, lo)
	clear(t1[off+n:])
	incMag(t1, off+n-1)
	if cmpMag(hi, t1) > 0 {
		return powUnsure
	}
	copy(z, lo[off:off+n])
	return powInexact
}

// powRecip finishes a negative power: given bounds on p = |x|^e it sets z to
// 1/p truncated to the type's scale. q1 and q2 are scratch space.
func powRecip(z, lo, hi, q1, q2 []uint32, exact bool) powStatus {
	n := len(z)
	w := len(lo)
	// 1/p in units of the last decimal place is radix^(fracLimbs+frac) / P,
	// where P is p as an integer in the wide format. That numerator is a one
	// followed by fracLimbs+frac zero limbs, which is exactly w limbs.
	var one [wideMax]uint32
	one[0] = 1
	num := one[:w]

	fits := func(q []uint32) bool {
		for _, d := range q[:w-n] {
			if d != 0 {
				return false
			}
		}
		return true
	}

	if exact {
		rem := divWide(q1, num, lo)
		if !fits(q1) {
			return powOver
		}
		copy(z, q1[w-n:])
		if rem {
			return powInexact
		}
		return powExact
	}

	// lo < p < hi, so num/hi < 1/p < num/lo.
	divWide(q1, num, hi)
	if !fits(q1) {
		return powOver // even the lower bound of the result is out of range
	}
	if isZeroMag(lo) {
		return powUnsure
	}
	rem := divWide(q2, num, lo)
	copy(z, q1[w-n:])
	// The truth is strictly below num/lo, so it truncates to q1 if num/lo is
	// below q1 + 1, or is exactly q1 + 1.
	if cmpMag(q1, q2) != 0 {
		if rem || incMag(q1, w-1) || cmpMag(q1, q2) != 0 {
			return powUnsure
		}
	}
	return powInexact
}

// wideSum accumulates values exactly, however many there are and whatever
// their signs, so that neither a sum nor an average is spoiled by an
// intermediate result leaving the range. Positive and negative magnitudes are
// kept apart; three extra limbs are room for 1e27 values, more than an int
// can count.
type wideSum struct {
	pos, neg         [maxLimbs + 3]uint32
	flags            uint32 // NaN, inexact and approximate flags seen
	overPos, overNeg int    // overflows of each sign added
	inexPos, inexNeg int    // finite inexact values of each sign added
}

// add includes x in the sum.
func (s *wideSum) add(x []uint32) {
	f := getFlags(x)
	s.flags |= f & (flagNaN | flagMarks)
	switch {
	case f&flagNaN != 0:
		return
	case f&flagOver != 0:
		if f&flagNeg != 0 {
			s.overNeg++
		} else {
			s.overPos++
		}
		return
	}
	acc := s.pos[:]
	if f&flagNeg != 0 {
		acc = s.neg[:]
		if f&flagInexact != 0 {
			s.inexNeg++
		}
	} else if f&flagInexact != 0 {
		s.inexPos++
	}
	j := len(acc) - 1
	var carry uint32
	for _, v := range slices.Backward(x) {
		d := acc[j] + v&valMask + carry
		carry = 0
		if d >= radix {
			d -= radix
			carry = 1
		}
		acc[j] = d
		j--
	}
	for ; carry != 0 && j >= 0; j-- {
		if acc[j]++; acc[j] < radix {
			break
		}
		acc[j] = 0
	}
}

// special deals with a NaN or an overflow among the values, which settle the
// result on their own. If there was one it sets z and returns true.
//
// An overflow is some unknown magnitude at or beyond the limit of the range.
// A sum that contains k of them, all of one sign, is therefore at least k
// limits out before the finite values are counted, and is certainly out of
// range if they pull it back by no more than k-1 limits. The mean of nothing
// but such overflows is out of range too. Otherwise nothing is known about
// the result.
//
// An inexact value among those pulling it back pulls a little further than
// its digits say, by less than one unit in the last place. So each of them
// counts as one unit more than it holds.
func (s *wideSum) special(z []uint32, count int, mean bool) (done bool) {
	f := approxOf(s.flags)
	over := s.overPos + s.overNeg
	switch {
	case s.flags&flagNaN != 0 || (s.overPos != 0 && s.overNeg != 0):
		setNaN(z)
		return true
	case over == 0:
		return false
	case mean && over != count:
		setNaN(z)
		return true
	}
	// The finite values on the overflows' side, and those against them. What
	// an inexact value dropped counts on its own side.
	with, against, dropped := s.pos[:], s.neg[:], s.inexNeg
	if s.overNeg != 0 {
		with, against, dropped = s.neg[:], s.pos[:], s.inexPos
		f |= flagNeg
	}
	// Add the k-1 limits to spare to one side, and to the other a unit for
	// each inexact value. One limit is a 1 in the limb above the type's
	// first.
	var lift, pull [maxLimbs + 3]uint32
	copy(lift[:], with)
	addCount(lift[:], len(lift)-len(z)-1, uint64(over-1))
	copy(pull[:], against)
	addCount(pull[:], len(pull)-1, uint64(dropped))
	if cmpMag(lift[:], pull[:]) >= 0 {
		setOverflow(z, f)
	} else {
		setNaN(z)
	}
	return true
}

// addCount adds v to z at limb li, as v units of that limb, carrying into the
// limbs above. The caller leaves room at the top for the carry.
func addCount(z []uint32, li int, v uint64) {
	var carry uint64
	for j := li; j >= 0 && v|carry != 0; j-- {
		d := uint64(z[j]) + v%radix + carry
		v /= radix
		carry = d / radix
		z[j] = uint32(d % radix)
	}
}

// sum sets z to the total.
func (s *wideSum) sum(z []uint32) {
	if s.special(z, 0, false) {
		return
	}
	s.finish(z, 1)
}

// avg sets z to the total divided by count, truncated toward zero. With no
// values there is nothing to average and the result is NaN.
func (s *wideSum) avg(z []uint32, count int) {
	if count == 0 {
		setNaN(z)
		return
	}
	if s.special(z, count, true) {
		return
	}
	s.finish(z, count)
}

// finish divides the accumulated total by count into z.
//
// A total of values that were not all exact is approximate, with one
// exception. When a single value was truncated and the rest exact, the true
// total is the stored one and what that value dropped, which is less than a
// unit on its side of zero: so the stored total is the true one cut short if
// it is on that side, and one unit more than that if it is on the other. A
// unit is taken off in the second case, and the result is truncated. Dividing
// it by count cuts it short again, and the true mean cut short is the same.
func (s *wideSum) finish(z []uint32, count int) {
	f := approxOf(s.flags)
	lean := s.inexPos+s.inexNeg == 1 && s.flags&flagApprox == 0
	if lean {
		f = flagInexact
	}
	var net, q [maxLimbs + 3]uint32
	switch c := cmpMag(s.pos[:], s.neg[:]); {
	case c > 0:
		subMag(net[:], s.pos[:], s.neg[:])
		if lean && s.inexNeg != 0 {
			decMag(net[:], len(net)-1)
		}
	case c < 0:
		subMag(net[:], s.neg[:], s.pos[:])
		if lean && s.inexPos != 0 {
			decMag(net[:], len(net)-1)
		}
		f |= flagNeg
	default:
		// The stored values cancel. What is left is what the inexact values
		// dropped, whose sign is known only if they were all on one side.
		if s.inexNeg != 0 && s.inexPos == 0 {
			f |= flagNeg
		}
		setZero(z, f)
		return
	}
	n := len(z)
	top := len(net) - n
	res := net[:]
	if count > 1 {
		c := uint64(count)
		var cv [3]uint32
		cv[2] = uint32(c % radix)
		c /= radix
		cv[1] = uint32(c % radix)
		cv[0] = uint32(c / radix)
		if divWide(q[:], net[:], cv[:]) {
			f |= flagInexact // of exact values, so truncated; else already marked
		}
		res = q[:]
	}
	for _, d := range res[:top] {
		if d != 0 {
			setOverflow(z, f)
			return
		}
	}
	copy(z, res[top:])
	finish(z, f)
}
