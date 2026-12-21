package dec36

// The whole part of a value, for the conversions to and from the integer
// types. It is given as two numbers below 1e18, the whole part being
// hi * 1e18 + lo, which is how the digits are already held.

// wholeLimit is the first value a part cannot have.
const wholeLimit = radix * radix

// Whole returns the whole part of n, cut short toward zero, and its sign.
// ok is false if n is NaN or an overflow.
func (n Numeric) Whole() (neg bool, hi, lo uint64, ok bool) {
	var x f32
	n.unpack(&x)
	f := getFlags(x[:])
	return f&flagNeg != 0,
		uint64(x[0]&valMask)*radix + uint64(x[1]&valMask),
		uint64(x[2]&valMask)*radix + uint64(x[3]&valMask),
		f&(flagNaN|flagOver) == 0
}

// Whole returns the whole part of n, cut short toward zero, and its sign.
// ok is false if n is NaN or an overflow. hi is always zero.
func (n Numeric24) Whole() (neg bool, hi, lo uint64, ok bool) {
	var x f24
	n.unpack(&x)
	f := getFlags(x[:])
	return f&flagNeg != 0, 0, uint64(x[0]&valMask)*radix + uint64(x[1]&valMask), f&(flagNaN|flagOver) == 0
}

// Whole returns the whole part of n, cut short toward zero, and its sign.
// ok is false if n is NaN or an overflow. hi is always zero.
func (n N16) Whole() (neg bool, hi, lo uint64, ok bool) { return n.Wide().Whole() }

// NumericFromWhole returns the whole number hi * 1e18 + lo, negative if neg.
// If fits is false, or a part is 1e18 or more, the result is an overflow.
func NumericFromWhole(neg bool, hi, lo uint64, fits bool) Numeric {
	var z f32
	var f uint32
	if neg {
		f = flagNeg
	}
	if !fits || hi >= wholeLimit || lo >= wholeLimit {
		setOverflow(z[:], f)
		return z.pack()
	}
	z[0], z[1], z[2], z[3] = uint32(hi/radix), uint32(hi%radix), uint32(lo/radix), uint32(lo%radix)
	finish(z[:], f)
	return z.pack()
}

// Numeric24FromWhole returns the whole number lo, negative if neg. If fits is
// false, hi is not zero or lo is 1e18 or more, the result is an overflow.
func Numeric24FromWhole(neg bool, hi, lo uint64, fits bool) Numeric24 {
	var z f24
	var f uint32
	if neg {
		f = flagNeg
	}
	if !fits || hi != 0 || lo >= wholeLimit {
		setOverflow(z[:], f)
		return z.pack()
	}
	z[0], z[1] = uint32(lo/radix), uint32(lo%radix)
	finish(z[:], f)
	return z.pack()
}

// N16FromWhole is Numeric24FromWhole for an N16.
func N16FromWhole(neg bool, hi, lo uint64, fits bool) N16 {
	return Narrow16(Numeric24FromWhole(neg, hi, lo, fits))
}
