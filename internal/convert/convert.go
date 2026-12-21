// Package convert takes whole numbers between the decimal types and the
// integer types. The decimal types give and take a whole number as a sign
// and two parts below 1e18, the number being hi * 1e18 + lo; this package
// turns that into each integer type and back.
package convert

import (
	"github.com/nehemming/numeric/i128"
	"github.com/nehemming/numeric/i256"
	"github.com/nehemming/numeric/u128"
	"github.com/nehemming/numeric/u256"
)

// part is what a unit of hi is worth.
const part = 1e18

// magnitude returns hi * 1e18 + lo, which is below 1e36 and always fits.
func magnitude(hi, lo uint64) u128.UInt {
	m, _ := u128.FromUint64(hi).Mul(u128.FromUint64(part))
	m, _ = m.Add(u128.FromUint64(lo))
	return m
}

// parts is the reverse of magnitude. fits is false if m is 1e36 or more.
func parts(m u128.UInt) (hi, lo uint64, fits bool) {
	q, r, _ := m.DivRem(u128.FromUint64(part))
	hi, fits = q.Uint64()
	lo, _ = r.Uint64()
	return hi, lo, fits && hi < part
}

// ToU128 returns the whole number as a u128.UInt. ok is false, and the
// result zero, if it is below zero.
func ToU128(neg bool, hi, lo uint64) (v u128.UInt, ok bool) {
	m := magnitude(hi, lo)
	if neg && !m.IsZero() {
		return u128.UInt{}, false
	}
	return m, true
}

// ToI128 returns the whole number as an i128.Int. Every one fits.
func ToI128(neg bool, hi, lo uint64) (v i128.Int, ok bool) {
	v, _ = i128.FromU128(magnitude(hi, lo))
	if neg {
		v, _ = v.Neg()
	}
	return v, true
}

// ToU256 returns the whole number as a u256.UInt. ok is false, and the
// result zero, if it is below zero.
func ToU256(neg bool, hi, lo uint64) (v u256.UInt, ok bool) {
	m, ok := ToU128(neg, hi, lo)
	return u256.FromU128(m), ok
}

// ToI256 returns the whole number as an i256.Int. Every one fits.
func ToI256(neg bool, hi, lo uint64) (v i256.Int, ok bool) {
	narrow, _ := ToI128(neg, hi, lo)
	return i256.FromI128(narrow), true
}

// FromU128 returns v as a sign and two parts. fits is false if v is 1e36 or
// more, which no decimal type holds.
func FromU128(v u128.UInt) (neg bool, hi, lo uint64, fits bool) {
	hi, lo, fits = parts(v)
	return false, hi, lo, fits
}

// FromI128 returns v as a sign and two parts. See FromU128.
func FromI128(v i128.Int) (neg bool, hi, lo uint64, fits bool) {
	m, _ := v.WrappingNeg().U128() // the magnitude of a negative value
	if !v.IsNegative() {
		m, _ = v.U128()
	}
	hi, lo, fits = parts(m)
	return v.IsNegative(), hi, lo, fits
}

// FromU256 returns v as a sign and two parts. See FromU128.
func FromU256(v u256.UInt) (neg bool, hi, lo uint64, fits bool) {
	narrow, ok := v.U128()
	hi, lo, fits = parts(narrow)
	return false, hi, lo, fits && ok
}

// FromI256 returns v as a sign and two parts. See FromU128.
func FromI256(v i256.Int) (neg bool, hi, lo uint64, fits bool) {
	m, _ := v.WrappingNeg().U256()
	if !v.IsNegative() {
		m, _ = v.U256()
	}
	_, hi, lo, fits = FromU256(m)
	return v.IsNegative(), hi, lo, fits
}
