package convert

import (
	"github.com/nehemming/numeric/i128"
	"github.com/nehemming/numeric/i256"
	"github.com/nehemming/numeric/u128"
	"github.com/nehemming/numeric/u256"
)

// FromU256Wide splits a magnitude at 1e36. The existing two-digit
// conversion handles each half, including its range check.
func FromU256Wide(v u256.UInt) (neg bool, hi, lo [2]uint64, fits bool) {
	q, r, _ := v.DivRem(u256.FromUint64(part).WrappingMul(u256.FromUint64(part)))
	_, hi[0], hi[1], fits = FromU256(q)
	_, lo[0], lo[1], _ = FromU256(r)
	return false, hi, lo, fits
}

// FromI256Wide separates the sign and splits the magnitude as in FromU256Wide.
func FromI256Wide(v i256.Int) (neg bool, hi, lo [2]uint64, fits bool) {
	m, _ := v.U256()
	if v.IsNegative() {
		m, _ = v.WrappingNeg().U256()
	}
	_, hi, lo, fits = FromU256Wide(m)
	return v.IsNegative(), hi, lo, fits
}

// FromU128Wide splits an unsigned 128-bit value into four parts.
func FromU128Wide(v u128.UInt) (neg bool, hi, lo [2]uint64, fits bool) {
	return FromU256Wide(u256.FromU128(v))
}

// FromI128Wide splits a signed 128-bit value into a sign and four parts.
func FromI128Wide(v i128.Int) (neg bool, hi, lo [2]uint64, fits bool) {
	return FromI256Wide(i256.FromI128(v))
}

// ToU256Wide converts a whole part, rejecting negative nonzero values.
// Every N512 magnitude is below 1e72, so even a signed 256-bit integer
// holds its whole part. Only the sign and the 128-bit conversions can fail.
func ToU256Wide(neg bool, hi, lo [2]uint64) (u256.UInt, bool) {
	h := u256.FromU128(magnitude(hi[0], hi[1]))
	l := u256.FromU128(magnitude(lo[0], lo[1]))
	m := h.WrappingMul(u256.FromUint64(part)).WrappingMul(u256.FromUint64(part)).WrappingAdd(l)
	if neg && !m.IsZero() {
		return u256.UInt{}, false
	}
	return m, true
}

// ToI256Wide converts the whole part, which always fits.
func ToI256Wide(neg bool, hi, lo [2]uint64) (i256.Int, bool) {
	m, _ := ToU256Wide(false, hi, lo)
	v, _ := i256.FromU256(m)
	if neg {
		v = v.WrappingNeg()
	}
	return v, true
}

// ToU128Wide returns the unsigned whole part, or zero and false on overflow.
func ToU128Wide(neg bool, hi, lo [2]uint64) (u128.UInt, bool) {
	m, ok := ToU256Wide(neg, hi, lo)
	v, fits := m.U128()
	if !ok || !fits {
		return u128.UInt{}, false
	}
	return v, true
}

// ToI128Wide returns the signed whole part, or zero and false on overflow.
func ToI128Wide(neg bool, hi, lo [2]uint64) (i128.Int, bool) {
	m, _ := ToI256Wide(neg, hi, lo)
	v, ok := m.I128()
	if !ok {
		return i128.Int{}, false
	}
	return v, true
}
