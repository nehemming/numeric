package numeric

// numeric.go is the single source for the methods of both types.
// numeric24.go is generated from it: run "go generate" after changing
// numeric.go, and never edit numeric24.go by hand. A test fails if the two
// drift apart.
//
// The storage of the two types, store and store24, is generated too, in two
// forms of which the build picks one: see limbs.go.

//go:generate go run ./internal/gen

// Numeric is a signed decimal fixed-point number with 36 digits before the
// decimal point and 36 after it, held in 32 bytes.
//
// It can represent every multiple of 1e-36 with a magnitude below 1e36. The
// zero value is the number zero and is ready to use. Numeric is a plain value:
// copy it, compare it with ==, and use it as a map key freely, bearing in
// mind that == is identity of representation, so an exact 1 and an inexact
// ~1 differ under == although IsEqual reports them equal. The same goes for
// 0, ~0 and ~-0.
//
// No operation on a Numeric allocates except those that must return a new
// string or byte slice.
type Numeric struct {
	s store
}

// Numeric24 is the compact form of Numeric: 18 digits before the decimal
// point and 36 after it, held in 24 bytes.
//
// It can represent every multiple of 1e-36 with a magnitude below 1e18. It
// has the same decimal places as Numeric and half the whole digits, so every
// finite Numeric24 converts to a Numeric without loss. It behaves exactly as
// Numeric does in every other respect, and has the same methods. Its
// package-level functions carry the type name: Numeric24FromString,
// Numeric24Sum and so on.
type Numeric24 struct {
	s store24
}

// The limb arrays the general routines work on. See limbs.go for the layout.
type (
	f24 [6]uint32
	f32 [8]uint32
)

// Numeric returns n as a Numeric. The conversion of a finite value is always
// exact and keeps its inexact marks. An overflow becomes NaN: its magnitude is
// unknown, and may well be within the wider range.
func (n Numeric24) Numeric() Numeric {
	return n.wide()
}

// Numeric24 returns n as a Numeric24. If the whole part of n needs more than
// 18 digits the result is an overflow; otherwise the conversion is exact.
func (n Numeric) Numeric24() Numeric24 {
	return n.narrow()
}

// convert copies x into z, which may have a different number of whole limbs.
// The fraction always fits because every type has the same number of
// fraction limbs; whole limbs that do not fit make the result an overflow.
func convert(z, x []uint32) {
	f := getFlags(x)
	switch {
	case f&flagNaN != 0:
		setNaN(z)
		return
	case f&flagOver != 0:
		if len(z) > len(x) {
			setNaN(z) // beyond the narrow range is not known to be beyond the wide one
			return
		}
		setOverflow(z, f)
		return
	}
	clear(z)
	shift := len(z) - len(x)
	for i, v := range x {
		v &= valMask
		switch k := i + shift; {
		case k >= 0:
			z[k] = v
		case v != 0:
			setOverflow(z, f)
			return
		}
	}
	addFlags(z, f)
}
