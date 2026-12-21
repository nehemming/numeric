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
