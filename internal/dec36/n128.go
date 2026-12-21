package dec36

// N128 is the storage of the 16-byte decimal of package n128: 18 digits
// before the decimal point and 18 after it. It is two 64-bit words on every
// platform. The first holds the whole part and the second the decimals, each
// a number below 1e18, with the flags in the bits above them:
//
//	word 0   bit 63  negative
//	         bit 62  not a number
//	         bits 0-59  the whole part
//	word 1   bit 63  out of range
//	         bit 62  inexact: digits were lost
//	         bit 61  approximate: and not merely cut short
//	         bits 0-59  the first 18 decimals
//
// It has no arithmetic of its own. A value is the N192 with the same
// digits and eighteen zeros after them, and every operation is done on that
// and the result cut short at the eighteenth decimal place, which gives
// exactly the result and the marks that arithmetic at eighteen places would:
// cutting short twice is cutting short once. The methods of package n128 are
// written that way, around Wide and Narrow128.
//
// Two operations cannot be done so, and are here. A truncated value stands
// for its digits and something more, less than a unit in its own last place,
// which for this type is the eighteenth and not the thirty-sixth. Round and
// Quantize are the operations that reason from that, so for a truncated
// value they are run on the digits moved down eighteen places, where a unit
// in the last place is the same thing for both types.
type N128 struct{ w0, w1 uint64 }

// The flags of an N128, and the digits of each word.
const (
	n128Neg     = uint64(1) << 63 // word 0
	n128NaN     = uint64(1) << 62 // word 0
	n128Over    = uint64(1) << 63 // word 1
	n128Inexact = uint64(1) << 62 // word 1
	n128Approx  = uint64(1) << 61 // word 1
	n128Digits  = uint64(1)<<60 - 1

	// n128Frac is the number of decimal places an N128 holds.
	n128Frac = 18
)

// unshift is the reverse of shifted: z * 1e18. A value of one or more is out
// of range, and is an overflow with the flags of z.
func unshift(z *f192) N128 {
	f := getFlags(z[:])
	var l f192
	switch {
	case f&flagNaN != 0:
		setNaN(l[:])
	case f&flagOver != 0 || (z[0]|z[1])&valMask != 0:
		setOverflow(l[:], f)
	default:
		l[0], l[1], l[2], l[3] = z[2]&valMask, z[3]&valMask, z[4]&valMask, z[5]&valMask
		addFlags(l[:], f)
	}
	return Narrow128(l.pack())
}

// Round returns n rounded to the given number of decimal places, as
// N192.Round does, with eighteen places as the most there are.
func (n N128) Round(places int, mode RoundMode) N128 {
	if places >= n128Frac && n.truncated() {
		// Every digit is kept and only what was lost is in question, which
		// is less than a unit in the eighteenth place.
		x := n.shifted()
		var z f192
		fxRound(z[:], x[:], fracDigits, mode)
		return unshift(&z)
	}
	// Below the last place what was lost never decides: the digits dropped
	// are a whole number of units, as is half a step, and less than a unit
	// more cannot take them from one side of it to the other.
	return Narrow128(n.Wide().Round(places, mode))
}

// Quantize returns the multiple of quantum nearest to n under mode, as
// N192.Quantize does.
func (n N128) Quantize(quantum N128, mode RoundMode) N128 {
	if n.truncated() && quantum.finite() {
		// With a step of an odd number of units the half-way point lies
		// among the digits n lost, and which they are depends on the place.
		x, y := n.shifted(), quantum.shifted()
		var z f192
		fxQuantize(z[:], x[:], y[:], mode)
		return unshift(&z)
	}
	return Narrow128(n.Wide().Quantize(quantum.Wide(), mode))
}

// N128Sum returns the sum of vals, or zero if there are none. See N192Sum.
func N128Sum(vals ...N128) N128 {
	var z N192
	for i := range vals {
		z = z.add(vals[i].Wide())
		if z.flags()&(flagNaN|flagOver|flagInexact) != 0 {
			var acc wideSum
			var v f192
			for j := range vals {
				vals[j].Wide().unpack(&v)
				acc.add(v[:])
			}
			var sum f192
			acc.sum(sum[:])
			return Narrow128(sum.pack())
		}
	}
	return Narrow128(z)
}

// N128Avg returns the arithmetic mean of vals, truncated toward zero at the
// last decimal place, or NaN if there are none. See N192Avg.
func N128Avg(vals ...N128) N128 {
	var acc wideSum
	var v f192
	for i := range vals {
		vals[i].Wide().unpack(&v)
		acc.add(v[:])
	}
	var z f192
	acc.avg(z[:], len(vals))
	return Narrow128(z.pack())
}

// Words returns the two words of n, for the binary encoding.
func (n N128) Words() (w0, w1 uint64) { return n.w0, n.w1 }

// N128FromWords returns the value with the given words, and whether they are
// ones a value can have: digits in range, no bit set where none lives, and
// the special values in the one form each has.
func N128FromWords(w0, w1 uint64) (N128, bool) {
	n := N128{w0, w1}
	if w0&^(n128Neg|n128NaN|n128Digits) != 0 || w1&^(n128Over|n128Inexact|n128Approx|n128Digits) != 0 ||
		w0&n128Digits >= 1e18 || w1&n128Digits >= 1e18 {
		return N128{}, false
	}
	// Reading it back from the wider type's own encoding applies that
	// type's checks, and its canonical forms, to everything else.
	var b [24]byte
	b192, _ := n.Wide().AppendBinary(b[:0])
	var v N192
	if v.UnmarshalBinary(b192) != nil {
		return N128{}, false
	}
	return Narrow128(v), true
}

// N128Parse reads a plain number that the type holds exactly. See
// N192Parse: a value with more than eighteen decimal places is an error
// here, as one with more than thirty-six is there.
func N128Parse(s string) (N128, error) {
	var z f192
	err := parseString(z[:], s)
	return strictN128(&z, err, func() error { return strict(z[:], s, nil) })
}

// N128ParseBytes is the strict parser for a byte slice. It does not retain b.
func N128ParseBytes(b []byte) (N128, error) {
	var z f192
	err := parseBytes(z[:], b)
	return strictN128(&z, err, func() error { return strict(z[:], b, nil) })
}

// strictN128 narrows a parsed value and applies check to it as narrowed.
func strictN128(z *f192, err error, check func() error) (N128, error) {
	n := Narrow128(z.pack())
	if err == nil {
		n.Wide().unpack(z)
		if err = check(); err == nil {
			return n, nil
		}
	}
	return Narrow128(N192NaN()), err
}

// N192 returns n as an N192 to be used as one. It is Wide, but for
// an overflow, which it gives in the form that type has for it. Wide leaves
// the eighteen further decimals of an overflow as zeros, so that it prints
// with the digits this type has.
func (n N128) N192() N192 {
	v := n.Wide()
	if n.w0&n128NaN == 0 && n.w1&n128Over != 0 {
		var l f192
		v.unpack(&l)
		setOverflow(l[:], getFlags(l[:]))
		return l.pack()
	}
	return v
}

// truncated reports whether n is finite and cut short, and nothing worse.
func (n N128) truncated() bool {
	return n.w0&n128NaN == 0 && n.w1&(n128Over|n128Inexact|n128Approx) == n128Inexact
}

// finite reports whether n is neither NaN nor an overflow.
func (n N128) finite() bool { return n.w0&n128NaN|n.w1&n128Over == 0 }

// shifted returns the limbs of n moved down eighteen places: the value
// n * 1e-18, with the flags of n. n must be finite.
func (n N128) shifted() (z f192) {
	var l f192
	n.Wide().unpack(&l)
	z[2], z[3], z[4], z[5] = l[0]&valMask, l[1]&valMask, l[2]&valMask, l[3]&valMask
	addFlags(z[:], getFlags(l[:]))
	return z
}
