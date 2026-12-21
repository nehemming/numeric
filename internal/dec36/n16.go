package dec36

// N16 is the storage of the 16-byte decimal of package n128: 18 digits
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
// It has no arithmetic of its own. A value is the Numeric24 with the same
// digits and eighteen zeros after them, and every operation is done on that
// and the result cut short at the eighteenth decimal place, which gives
// exactly the result and the marks that arithmetic at eighteen places would:
// cutting short twice is cutting short once. The methods of package n128 are
// written that way, around Wide and Narrow16.
//
// Two operations cannot be done so, and are here. A truncated value stands
// for its digits and something more, less than a unit in its own last place,
// which for this type is the eighteenth and not the thirty-sixth. Round and
// Quantize are the operations that reason from that, so for a truncated
// value they are run on the digits moved down eighteen places, where a unit
// in the last place is the same thing for both types.
type N16 struct{ w0, w1 uint64 }

// The flags of an N16, and the digits of each word.
const (
	n16Neg     = uint64(1) << 63 // word 0
	n16NaN     = uint64(1) << 62 // word 0
	n16Over    = uint64(1) << 63 // word 1
	n16Inexact = uint64(1) << 62 // word 1
	n16Approx  = uint64(1) << 61 // word 1
	n16Digits  = uint64(1)<<60 - 1

	// n16Frac is the number of decimal places an N16 holds.
	n16Frac = 18
)

// unshift is the reverse of shifted: z * 1e18. A value of one or more is out
// of range, and is an overflow with the flags of z.
func unshift(z *f24) N16 {
	f := getFlags(z[:])
	var l f24
	switch {
	case f&flagNaN != 0:
		setNaN(l[:])
	case f&flagOver != 0 || (z[0]|z[1])&valMask != 0:
		setOverflow(l[:], f)
	default:
		l[0], l[1], l[2], l[3] = z[2]&valMask, z[3]&valMask, z[4]&valMask, z[5]&valMask
		addFlags(l[:], f)
	}
	return Narrow16(l.pack())
}

// Round returns n rounded to the given number of decimal places, as
// Numeric24.Round does, with eighteen places as the most there are.
func (n N16) Round(places int, mode RoundMode) N16 {
	if places >= n16Frac && n.truncated() {
		// Every digit is kept and only what was lost is in question, which
		// is less than a unit in the eighteenth place.
		x := n.shifted()
		var z f24
		fxRound(z[:], x[:], fracDigits, mode)
		return unshift(&z)
	}
	// Below the last place what was lost never decides: the digits dropped
	// are a whole number of units, as is half a step, and less than a unit
	// more cannot take them from one side of it to the other.
	return Narrow16(n.Wide().Round(places, mode))
}

// Quantize returns the multiple of quantum nearest to n under mode, as
// Numeric24.Quantize does.
func (n N16) Quantize(quantum N16, mode RoundMode) N16 {
	if n.truncated() && quantum.finite() {
		// With a step of an odd number of units the half-way point lies
		// among the digits n lost, and which they are depends on the place.
		x, y := n.shifted(), quantum.shifted()
		var z f24
		fxQuantize(z[:], x[:], y[:], mode)
		return unshift(&z)
	}
	return Narrow16(n.Wide().Quantize(quantum.Wide(), mode))
}

// N16Sum returns the sum of vals, or zero if there are none. See Numeric24Sum.
func N16Sum(vals ...N16) N16 {
	var z Numeric24
	for i := range vals {
		z = z.add(vals[i].Wide())
		if z.flags()&(flagNaN|flagOver|flagInexact) != 0 {
			var acc wideSum
			var v f24
			for j := range vals {
				vals[j].Wide().unpack(&v)
				acc.add(v[:])
			}
			var sum f24
			acc.sum(sum[:])
			return Narrow16(sum.pack())
		}
	}
	return Narrow16(z)
}

// N16Avg returns the arithmetic mean of vals, truncated toward zero at the
// last decimal place, or NaN if there are none. See Numeric24Avg.
func N16Avg(vals ...N16) N16 {
	var acc wideSum
	var v f24
	for i := range vals {
		vals[i].Wide().unpack(&v)
		acc.add(v[:])
	}
	var z f24
	acc.avg(z[:], len(vals))
	return Narrow16(z.pack())
}

// Words returns the two words of n, for the binary encoding.
func (n N16) Words() (w0, w1 uint64) { return n.w0, n.w1 }

// N16FromWords returns the value with the given words, and whether they are
// ones a value can have: digits in range, no bit set where none lives, and
// the special values in the one form each has.
func N16FromWords(w0, w1 uint64) (N16, bool) {
	n := N16{w0, w1}
	if w0&^(n16Neg|n16NaN|n16Digits) != 0 || w1&^(n16Over|n16Inexact|n16Approx|n16Digits) != 0 ||
		w0&n16Digits >= 1e18 || w1&n16Digits >= 1e18 {
		return N16{}, false
	}
	// Reading it back from the wider type's own encoding applies that
	// type's checks, and its canonical forms, to everything else.
	var b [24]byte
	b24, _ := n.Wide().AppendBinary(b[:0])
	var v Numeric24
	if v.UnmarshalBinary(b24) != nil {
		return N16{}, false
	}
	return Narrow16(v), true
}

// N16Parse reads a plain number that the type holds exactly. See
// Numeric24Parse: a value with more than eighteen decimal places is an error
// here, as one with more than thirty-six is there.
func N16Parse(s string) (N16, error) {
	var z f24
	err := parseString(z[:], s)
	return strictN16(&z, err, func() error { return strict(z[:], s, nil) })
}

// N16ParseBytes is the strict parser for a byte slice. It does not retain b.
func N16ParseBytes(b []byte) (N16, error) {
	var z f24
	err := parseBytes(z[:], b)
	return strictN16(&z, err, func() error { return strict(z[:], b, nil) })
}

// strictN16 narrows a parsed value and applies check to it as narrowed.
func strictN16(z *f24, err error, check func() error) (N16, error) {
	n := Narrow16(z.pack())
	if err == nil {
		n.Wide().unpack(z)
		if err = check(); err == nil {
			return n, nil
		}
	}
	return Narrow16(Numeric24NaN()), err
}

// Numeric24 returns n as a Numeric24 to be used as one. It is Wide, but for
// an overflow, which it gives in the form that type has for it. Wide leaves
// the eighteen further decimals of an overflow as zeros, so that it prints
// with the digits this type has.
func (n N16) Numeric24() Numeric24 {
	v := n.Wide()
	if n.w0&n16NaN == 0 && n.w1&n16Over != 0 {
		var l f24
		v.unpack(&l)
		setOverflow(l[:], getFlags(l[:]))
		return l.pack()
	}
	return v
}

// truncated reports whether n is finite and cut short, and nothing worse.
func (n N16) truncated() bool {
	return n.w0&n16NaN == 0 && n.w1&(n16Over|n16Inexact|n16Approx) == n16Inexact
}

// finite reports whether n is neither NaN nor an overflow.
func (n N16) finite() bool { return n.w0&n16NaN|n.w1&n16Over == 0 }

// shifted returns the limbs of n moved down eighteen places: the value
// n * 1e-18, with the flags of n. n must be finite.
func (n N16) shifted() (z f24) {
	var l f24
	n.Wide().unpack(&l)
	z[2], z[3], z[4], z[5] = l[0]&valMask, l[1]&valMask, l[2]&valMask, l[3]&valMask
	addFlags(z[:], getFlags(l[:]))
	return z
}
