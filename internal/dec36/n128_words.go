//go:build (amd64 || arm64) && !numeric_portable

package dec36

// Wide returns n as an N192: the same digits, with eighteen zeros after
// them, and the same flags.
func (n N128) Wide() N192 {
	return N192{store192{n.w0, n.w1 &^ n128Approx, n.w1 & n128Approx << 2}}
}

// Narrow128 returns v cut short at the eighteenth decimal place. If that
// dropped digits the result is inexact; it is approximate only if v was.
func Narrow128(v N192) N128 {
	x := v.s
	w1 := x.w1 | x.w2&approxWord>>2
	if x.w0&nanWord|x.w1&overWord == 0 && x.w2&digitMask != 0 {
		w1 |= n128Inexact
	}
	return N128{x.w0, w1}
}

// Mul multiplies exact amounts directly. Marked and special values use
// the same rules as on the portable path.
func (n N128) Mul(m N128) N128 {
	if (n.w0|m.w0)&n128NaN|(n.w1|m.w1)&(n128Inexact|n128Over) != 0 {
		return Narrow128(n.Wide().Mul(m.Wide()))
	}
	over, whole, frac, tail := mul18(n.w0&n128Digits, n.w1, m.w0&n128Digits, m.w1)
	sign := (n.w0 ^ m.w0) & n128Neg
	if over != 0 {
		return N128{sign | (radix2 - 1), n128Over | (radix2 - 1)}
	}
	if tail != 0 {
		frac |= n128Inexact
	}
	if whole|frac == 0 {
		sign = 0
	}
	return N128{whole | sign, frac}
}
