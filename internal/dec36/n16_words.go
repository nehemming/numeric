//go:build (amd64 || arm64) && !numeric_portable

package dec36

// Wide returns n as a Numeric24: the same digits, with eighteen zeros after
// them, and the same flags.
func (n N16) Wide() Numeric24 {
	return Numeric24{store24{n.w0, n.w1 &^ n16Approx, n.w1 & n16Approx << 2}}
}

// Narrow16 returns v cut short at the eighteenth decimal place. If that
// dropped digits the result is inexact; it is approximate only if v was.
func Narrow16(v Numeric24) N16 {
	x := v.s
	w1 := x.w1 | x.w2&approxWord>>2
	if x.w0&nanWord|x.w1&overWord == 0 && x.w2&digitMask != 0 {
		w1 |= n16Inexact
	}
	return N16{x.w0, w1}
}
