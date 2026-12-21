package i256 //nolint:revive // the package comment is in int.go, which is generated

import (
	"github.com/nehemming/numeric/i128"
	"github.com/nehemming/numeric/u256"
)

// FromI128 returns v, of the narrower type, as an Int. Every value fits.
func FromI128(v i128.Int) Int {
	low, _ := v.U128() // the bits, whatever the sign
	wide := u256.FromU128(low)
	if v.IsNegative() {
		wide = wide.Or(u256.MaxValue().Lsh(i128.Bits)) // carry the sign up
	}
	return Int{wide}
}

// I128 returns x as the narrower type of package i128, and whether it fits.
// If it does not, the result is the low 128 bits of x.
func (x Int) I128() (v i128.Int, ok bool) {
	low, _ := x.u.U128()
	v, _ = i128.FromU128(low)
	return v, FromI128(v) == x
}
