package dec72

import "github.com/nehemming/numeric/internal/dec36"

// N384FromWhole uses the same whole range as N256.
func N384FromWhole(neg bool, hi, lo uint64, fits bool) N384 {
	return N384FromNumeric(dec36.NumericFromWhole(neg, hi, lo, fits))
}

// Whole returns the sign and two base-1e18 digits for integer conversion.
func (n N384) Whole() (neg bool, hi, lo uint64, ok bool) {
	x := n.s.z
	f := n.flags()
	return f&flagNeg != 0, pair(x[0], x[1]), pair(x[2], x[3]), f&(flagNaN|flagOver) == 0
}

// N512FromWhole combines four base-1e18 digits in descending order.
func N512FromWhole(neg bool, hi, lo [2]uint64, fits bool) (v N512) {
	var f uint32
	if neg {
		f = flagNeg
	}
	z := &v.s.z
	for i, d := range [4]uint64{hi[0], hi[1], lo[0], lo[1]} {
		if !fits || d >= radix2 {
			setOverflow(z[:], f)
			return v
		}
		z[2*i], z[2*i+1] = unpair(d)
	}
	finish(z[:], f)
	return v
}

// Whole returns the sign and four base-1e18 digits for integer conversion.
func (n N512) Whole() (neg bool, hi, lo [2]uint64, ok bool) {
	x := n.s.z
	f := n.flags()
	hi = [2]uint64{pair(x[0], x[1]), pair(x[2], x[3])}
	lo = [2]uint64{pair(x[4], x[5]), pair(x[6], x[7])}
	return f&flagNeg != 0, hi, lo, f&(flagNaN|flagOver) == 0
}
