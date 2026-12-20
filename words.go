//go:build (amd64 || arm64) && !numeric_portable

package numeric

import "math/bits"

// The routines here do, on the 64-bit words of store_words.go, what the
// routines of limbs.go and arith.go do on limbs, for the cases met most.
// Each works on four words of digits, most significant first, with the flags
// removed; the narrower type is given a zero word in front. Each declines
// what it does not handle, and the caller then takes the general routine,
// which handles everything. They are tested against the general routines
// bit for bit.

// pow18 holds the powers of ten a word can be cut at.
var pow18 = [2 * limbDigits]uint64{
	1, 10, 100, 1_000, 10_000, 100_000, 1_000_000, 10_000_000, 100_000_000,
	radix, 10 * radix, 100 * radix, 1_000 * radix, 10_000 * radix, 100_000 * radix,
	1_000_000 * radix, 10_000_000 * radix, 100_000_000 * radix,
}

// split returns the two limbs of a word of digits.
func split(w uint64) (hi, lo uint64) {
	hi = w / radix
	return hi, w - hi*radix
}

// shortDivisor takes y, which must not be zero, as a number d below 1e18
// followed by some zero limbs. ok is false when the digits of y span more
// than two limbs.
func shortDivisor(y *[4]uint64) (d uint64, zeros int, ok bool) {
	var yl [8]uint64
	for i, w := range y {
		yl[2*i], yl[2*i+1] = split(w)
	}
	vh := len(yl) - 1
	for yl[vh] == 0 {
		vh--
	}
	zeros = len(yl) - 1 - vh
	d = yl[vh]
	if vh > 0 && yl[vh-1] != 0 {
		vh--
		d += yl[vh] * radix
	}
	for _, limb := range yl[:vh] {
		if limb != 0 {
			return 0, 0, false
		}
	}
	return d, zeros, true
}

// divRemWords sets q to the whole number of times y goes into x and r to
// what is left over, both as magnitudes. y must not be zero. ok is false,
// and q and r are not to be used, when the divisor is not one divShort
// takes or the quotient is out of range.
//
// With y a number d followed by t zero limbs, the last t limbs of x are
// left over whatever the quotient, and the rest of x is divided by d. The
// remainder of that, followed by those t limbs, is the remainder.
func divRemWords(q *[2]uint64, r, x, y *[4]uint64) (ok bool) {
	d, zeros, ok := shortDivisor(y)
	if !ok {
		return false
	}
	var xl [8]uint64
	for i, w := range x {
		xl[2*i], xl[2*i+1] = split(w)
	}
	// The limbs of x that are divided, moved down so that they end where u
	// does, two to a digit.
	var u [4]uint64
	kept := len(xl) - zeros
	for j, limb := range xl[:kept] {
		if p := j + zeros; p&1 == 0 {
			u[p/2] += limb * radix
		} else {
			u[p/2] += limb
		}
	}
	var qd [4]uint64
	var rem uint64
	for j, next := range u {
		if rem|next == 0 {
			continue
		}
		hi, lo := bits.Mul64(rem, radix2)
		lo, c := bits.Add64(lo, next, 0)
		qd[j], rem = bits.Div64(hi+c, lo, d)
	}
	if qd[0]|qd[1] != 0 {
		return false // more whole digits than there is room for
	}
	q[0], q[1] = qd[2], qd[3]

	// What is left of the division takes the place of the limbs divided.
	for i := range xl[:kept] {
		xl[i] = 0
	}
	rh, rl := split(rem)
	xl[kept-1] = rl
	if kept > 1 {
		xl[kept-2] = rh // with one limb kept the divisor is one limb, and rh is zero
	}
	for i := range r {
		r[i] = xl[2*i]*radix + xl[2*i+1]
	}
	return true
}

// quantizeWords sets z to the multiple of y nearest to x under mode, a valid
// rounding mode. x, y and z are magnitudes of exact values, neg is the sign
// of x, and y must not be zero. ok is false, and z is not to be used, when
// the divisor is not one divRemWords takes or the result is out of range.
//
// As in fxQuantize it is x less its remainder by y, and one more y when the
// rounding is away from zero.
func quantizeWords(z, x, y *[4]uint64, mode RoundMode, neg bool) (ok bool) {
	var q [2]uint64
	var r [4]uint64
	if !divRemWords(&q, &r, x, y) {
		return false
	}
	// Twice the remainder against the step says which side of half way
	// between two multiples x lies.
	half, carry := 0, uint64(0)
	for i := len(r) - 1; i >= 0; i-- {
		t := 2*r[i] + carry
		carry = 0
		if t >= radix2 {
			t, carry = t-radix2, 1
		}
		// The words are compared from the last to the first, so the first
		// one that differs is the one that decides.
		switch {
		case t > y[i]:
			half = 1
		case t < y[i]:
			half = -1
		}
	}
	if carry != 0 {
		half = 1
	}
	sticky := r[0]|r[1]|r[2]|r[3] != 0
	up, _ := roundUp(mode, half, sticky, q[1]&1 != 0, neg)

	var borrow uint64
	for i := len(z) - 1; i >= 0; i-- {
		d := x[i] - r[i] - borrow
		borrow = 0
		if int64(d) < 0 {
			d, borrow = d+radix2, 1
		}
		z[i] = d
	}
	if !up {
		return true
	}
	carry = 0
	for i := len(z) - 1; i >= 0; i-- {
		t := z[i] + y[i] + carry
		carry = 0
		if t >= radix2 {
			t, carry = t-radix2, 1
		}
		z[i] = t
	}
	return carry == 0
}

// divShortWords is divShort on words: it sets q to x / y, cut short at the
// last decimal place, and reports whether anything was left over. y must
// not be zero. ok is false, and q is not to be used, when the divisor is not
// one divShort takes, when it ends above the units, or when the quotient is
// out of range.
//
// A divisor divShort takes is a number d below 1e18 followed by t zero limbs.
// With the fraction's four limbs of zeros added, the dividend loses t limbs
// from its end, and with t at most four that leaves x followed by 4-t zero
// limbs to divide by d. Those limbs are taken two at a time, as digits in
// base 1e18, so that the last pair ends the number. When 4-t is even the
// digits are the words of x themselves. When it is odd every digit straddles
// two words: the second limb of one and the first of the next.
func divShortWords(q, x, y *[4]uint64) (inexact, ok bool) {
	d, zeros, ok := shortDivisor(y)
	if !ok || zeros > fracLimbs {
		return false, false // a longer divisor, or one that ends above the units
	}

	// The digits of the dividend, placed so that the number ends where u
	// does. The division passes over the zeros in front.
	var u [6]uint64
	added := fracLimbs - zeros // zero limbs after x, 0 to 4
	if end := u[:len(u)-added/2]; added&1 == 0 {
		copy(end[len(end)-4:], x[:])
	} else {
		h0, l0 := split(x[0])
		h1, l1 := split(x[1])
		h2, l2 := split(x[2])
		h3, l3 := split(x[3])
		m := end[len(end)-5:]
		m[0], m[1], m[2], m[3], m[4] = h0, l0*radix+h1, l1*radix+h2, l2*radix+h3, l3*radix
	}

	var qd [6]uint64
	var rem uint64
	for j, next := range u {
		if rem|next == 0 {
			continue
		}
		hi, lo := bits.Mul64(rem, radix2)
		lo, c := bits.Add64(lo, next, 0)
		qd[j], rem = bits.Div64(hi+c, lo, d)
	}
	if qd[0]|qd[1] != 0 {
		return false, false // out of range
	}
	q[0], q[1], q[2], q[3] = qd[2], qd[3], qd[4], qd[5]
	return rem != 0, true
}

// cmpHalf64 is cmpHalf for a word.
func cmpHalf64(d, half uint64, below bool) int {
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

// roundWords rounds w, a magnitude, to the place that discards its last
// drop decimal digits, of which there are from 1 to fracDigits. neg is the
// sign of the value and mode a valid rounding mode. tail says that the value
// is truncated: its digits and a little more, less than a unit in the last
// place. It reports whether the rounding carried out of the first word.
func roundWords(w *[4]uint64, drop int, mode RoundMode, neg, tail bool) (over bool) {
	const wordDigits = 2 * limbDigits
	li := len(w) - 1 - drop/wordDigits
	rd := drop % wordDigits

	// Everything below word li is discarded outright.
	var lower uint64
	for _, v := range w[li+1:] {
		lower |= v
	}
	var half int
	var sticky, odd bool
	var unit uint64
	if rd == 0 {
		// The cut falls between words: the first discarded word decides.
		var rest uint64
		for _, v := range w[li+2:] {
			rest |= v
		}
		half = cmpHalf64(w[li+1], radix2/2, rest != 0)
		sticky = lower != 0
		odd = w[li]&1 != 0
		unit = 1
	} else {
		unit = pow18[rd]
		q := w[li] / unit
		d := w[li] - q*unit
		w[li] -= d
		half = cmpHalf64(d, unit/2, lower != 0)
		sticky = d|lower != 0
		odd = q&1 != 0
	}
	for i := li + 1; i < len(w); i++ {
		w[i] = 0
	}
	if tail {
		half, sticky = stickyTail(half)
	}
	if up, _ := roundUp(mode, half, sticky, odd, neg); !up {
		return false
	}
	w[li] += unit
	for i := li; w[i] >= radix2; i-- {
		w[i] -= radix2
		if i == 0 {
			return true
		}
		w[i-1]++
	}
	return false
}

// floatWords is the short path of toFloat64: the float64 nearest a value of
// whole part v, first fraction word fa and whatever follows it, rest. ok is
// false when the value is not one the short path takes.
func floatWords(v, fa, rest uint64, neg bool) (f float64, ok bool) {
	frac := fa / radix
	if rest != 0 || fa != frac*radix {
		return 0, false
	}
	// At most nine decimals: see toFloat64.
	k := limbDigits
	switch {
	case frac == 0:
		k = 0 // a whole number
	case v > (1<<53-radix)/radix:
		// Too large to carry nine decimals; drop trailing zeros.
		for frac%10 == 0 {
			frac /= 10
			k--
		}
	}
	scale := uint64(pow10[k])
	if v > (1<<53-1-frac)/scale {
		return 0, false // v*scale + frac would not be exact as a float64
	}
	f = float64(v*scale + frac)
	if k > 0 {
		f /= float64(scale)
	}
	if neg {
		f = -f
	}
	return f, true
}

// appendTextWords is appendText for a value given as its flags and its four
// words of digits.
func appendTextWords(b []byte, f uint32, w0, w1, w2, w3 uint64) []byte {
	if cap(b)-len(b) < maxTextLen {
		// b may have to grow. Format on the stack and append once, so that it
		// grows once and by no more than is needed.
		var buf [maxTextLen]byte
		return append(b, textWords(buf[:0], f, w0, w1, w2, w3)...)
	}
	return textWords(b, f, w0, w1, w2, w3)
}

// textWords is appendTextTo and the shortest form of appendMag in one: the
// marks, then the whole part without its leading zeros, then the fraction
// without its trailing ones. Only the words that hold digits are split into
// limbs. b must have room for maxTextLen more bytes. Nothing is written
// beyond the text returned.
func textWords(b []byte, f uint32, w0, w1, w2, w3 uint64) []byte {
	if f&flagNaN != 0 {
		return append(b, "NaN"...)
	}
	if f&flagInexact != 0 {
		b = append(b, '~')
	}
	if f&flagApprox != 0 {
		b = append(b, '~')
	}
	if f&flagNeg != 0 {
		b = append(b, '-')
	}
	if f&flagOver != 0 {
		b = append(b, '<')
	}
	// The caller left room for the longest text, marks and all.
	pos := len(b)
	d := b[:pos+maxMagLen]
	var t [limbDigits]byte

	// Whole part: the first non-zero limb without its leading zeros, then
	// every later limb in full. A zero whole part is a single "0".
	var limbs [4]uint32
	i := 2
	hi, lo := split(w1)
	limbs[2], limbs[3] = uint32(hi), uint32(lo)
	if w0 != 0 {
		hi, lo = split(w0)
		limbs[0], limbs[1] = uint32(hi), uint32(lo)
		i = 0
	}
	for i < len(limbs)-1 && limbs[i] == 0 {
		i++
	}
	put9(t[:], limbs[i])
	lead := 0
	for lead < limbDigits-1 && t[lead] == '0' {
		lead++
	}
	pos += copy(d[pos:], t[lead:])
	for i++; i < len(limbs); i++ {
		put9(d[pos:pos+limbDigits], limbs[i])
		pos += limbDigits
	}
	if w2|w3 == 0 {
		return d[:pos]
	}

	// Fraction: every limb up to the last non-zero one, less its trailing
	// zeros.
	last := 1
	hi, lo = split(w2)
	limbs[0], limbs[1] = uint32(hi), uint32(lo)
	if w3 != 0 {
		hi, lo = split(w3)
		limbs[2], limbs[3] = uint32(hi), uint32(lo)
		last = 3
	}
	for limbs[last] == 0 { // one of them is not zero, so this stops
		last--
	}
	d[pos] = '.'
	pos++
	for i = range last {
		put9(d[pos:pos+limbDigits], limbs[i])
		pos += limbDigits
	}
	put9(t[:], limbs[last])
	keep := limbDigits
	for t[keep-1] == '0' { // the limb is not zero, so this stops
		keep--
	}
	pos += copy(d[pos:], t[:keep])
	return d[:pos]
}
