//go:build !(amd64 || arm64) || numeric_portable

package dec36

// Wide returns n as a Numeric24: the same digits, with eighteen zeros after
// them, and the same flags.
func (n N16) Wide() (v Numeric24) {
	d0, d1 := n.w0&n16Digits, n.w1&n16Digits
	h0, h1 := d0/radix, d1/radix
	v.s.z[0] = uint32(h0) | uint32(n.w0>>63)<<31
	v.s.z[1] = uint32(d0-h0*radix) | uint32(n.w0>>62&1)<<31
	v.s.z[2] = uint32(h1) | uint32(n.w1>>63)<<31
	v.s.z[3] = uint32(d1-h1*radix) | uint32(n.w1>>62&1)<<31
	v.s.z[4] = uint32(n.w1>>61&1) << 31
	return v
}

// Narrow16 returns v cut short at the eighteenth decimal place. If that
// dropped digits the result is inexact; it is approximate only if v was.
func Narrow16(v Numeric24) N16 {
	z := &v.s.z
	f := getFlags(z[:])
	w0 := uint64(z[0]&valMask)*radix + uint64(z[1]&valMask) | uint64(f&flagNeg)<<63 | uint64(f&flagNaN)>>1<<62
	w1 := uint64(z[2]&valMask)*radix + uint64(z[3]&valMask) | uint64(f&flagOver)>>2<<63 | uint64(f&flagInexact)>>3<<62 | uint64(f&flagApprox)>>4<<61
	if f&(flagNaN|flagOver) == 0 && (z[4]&valMask|z[5]) != 0 {
		w1 |= n16Inexact
	}
	return N16{w0, w1}
}
