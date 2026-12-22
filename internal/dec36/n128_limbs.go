//go:build !(amd64 || arm64) || numeric_portable

package dec36

// Wide returns n as an N192: the same digits, with eighteen zeros after
// them, and the same flags.
func (n N128) Wide() (v N192) {
	d0, d1 := n.w0&n128Digits, n.w1&n128Digits
	h0, h1 := d0/radix, d1/radix
	v.s.z[0] = uint32(h0) | uint32(n.w0>>63)<<31
	v.s.z[1] = uint32(d0-h0*radix) | uint32(n.w0>>62&1)<<31
	v.s.z[2] = uint32(h1) | uint32(n.w1>>63)<<31
	v.s.z[3] = uint32(d1-h1*radix) | uint32(n.w1>>62&1)<<31
	v.s.z[4] = uint32(n.w1>>61&1) << 31
	return v
}

// Narrow128 returns v cut short at the eighteenth decimal place. If that
// dropped digits the result is inexact; it is approximate only if v was.
func Narrow128(v N192) N128 {
	z := &v.s.z
	f := getFlags(z[:])
	w0 := uint64(z[0]&valMask)*radix + uint64(z[1]&valMask) | uint64(f&flagNeg)<<63 | uint64(f&flagNaN)>>1<<62
	w1 := uint64(z[2]&valMask)*radix + uint64(z[3]&valMask) | uint64(f&flagOver)>>2<<63 | uint64(f&flagInexact)>>3<<62 | uint64(f&flagApprox)>>4<<61
	if f&(flagNaN|flagOver) == 0 && (z[4]&valMask|z[5]) != 0 {
		w1 |= n128Inexact
	}
	return N128{w0, w1}
}

// Mul uses the N192 reference path and truncates to 18 places.
func (n N128) Mul(m N128) N128 {
	return Narrow128(n.Wide().Mul(m.Wide()))
}
