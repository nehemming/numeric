package u256

import "github.com/nehemming/numeric/u128"

// FromU128 returns v, of the narrower type, as a UInt. Every value fits.
func FromU128(v u128.UInt) UInt {
	hi, lo := v.Words()
	return UInt{w2: hi, w3: lo}
}

// U128 returns x as the narrower type of package u128, and whether it fits.
// If it does not, the result is the low 128 bits of x.
func (x UInt) U128() (v u128.UInt, ok bool) {
	return u128.FromWords(x.w2, x.w3), x.w0|x.w1 == 0
}
