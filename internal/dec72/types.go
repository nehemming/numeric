// Package dec72 implements the optional 72-place decimals. The shared
// arithmetic is generated from dec36 at a separate, fixed scale. Every
// platform uses base-1e9 limbs with the same flags as the portable kernel.
package dec72

import "github.com/nehemming/numeric/internal/dec36"

const packed = false

type (
	f384 [12]uint32
	f512 [16]uint32

	// N384 holds 36 whole digits and 72 fractional digits.
	N384 struct{ s store384 }
	// N512 holds 72 whole digits and 72 fractional digits.
	N512 struct{ s store512 }
)

// mulMag uses the full product routine from Pow. Strip the embedded flags
// before pairing limbs and defer any loss of precision to the final cut.
func mulMag(z, x, y []uint32) (over, inexact bool) {
	var a, b f512
	n := len(z)
	copyMag(a[:n], x, 0)
	copyMag(b[:n], y, 0)
	return mulWide(z, a[:n], b[:n], fracLimbs)
}

// convert aligns decimal points. A lost whole digit overflows. A lost
// fractional digit truncates. A truncated value only keeps its one-step
// bound if the destination scale is equal or coarser.
func convert(z []uint32, dst int, x []uint32, src int) {
	f := getFlags(x)
	shift := (len(z) - dst) - (len(x) - src)
	switch {
	case f&flagNaN != 0 || f&flagOver != 0 && shift > 0:
		setNaN(z)
		return
	case f&flagOver != 0:
		setOverflow(z, f)
		return
	case dst > src && truncated(f):
		f |= flagApprox
	}
	clear(z)
	for i, v := range x {
		v &= valMask
		switch k := i + shift; {
		case k < 0:
			if v != 0 {
				setOverflow(z, f)
				return
			}
		case k >= len(z):
			if v != 0 {
				f |= flagInexact
			}
		default:
			z[k] = v
		}
	}
	finish(z, f)
}

// N512FromN384 preserves finite values and turns an overflow into NaN.
func N512FromN384(n N384) (z N512) {
	convert(z.s.z[:], fracLimbs, n.s.z[:], fracLimbs)
	return z
}

// N384 retains all decimal places and overflows at magnitude 1e36.
func (n N512) N384() (z N384) {
	convert(z.s.z[:], fracLimbs, n.s.z[:], fracLimbs)
	return z
}

// Narrow128 completes a conversion to N128 after the first cut to N192.
func Narrow128(n dec36.N192) dec36.N128 { return dec36.Narrow128(n) }

// narrowerLimit recognises the saturated digits of an overflow from a type
// with less whole range. Each pair gives its whole and fractional limbs.
func narrowerLimit(z []uint32) bool {
	whole := len(z) - fracLimbs
	for _, width := range [...][2]int{{2, 2}, {2, 4}, {4, 4}, {4, 8}} {
		if width[0] >= whole {
			continue
		}
		start, end := whole-width[0], whole+width[1]
		if !isZeroMag(z[:start]) || !isZeroMag(z[end:]) {
			continue
		}
		i := start
		for i < end && z[i] == maxLimb {
			i++
		}
		if i == end {
			return true
		}
	}
	return false
}
