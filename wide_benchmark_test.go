package numeric_test

import (
	"testing"

	"github.com/nehemming/numeric/n192"
	"github.com/nehemming/numeric/n256"
	"github.com/nehemming/numeric/n384"
	"github.com/nehemming/numeric/n512"
)

// Starting at storage precision, widen both factors before multiplication.
// The product fits in the intermediate type even at the input limits.
var (
	product384 n384.Numeric
	product512 n512.Numeric
)

func BenchmarkWide(b *testing.B) {
	x := n192.MustFromString("12345.6789")
	y := n192.MustFromString("987.654")
	u, v := n256.FromN192(x), n256.FromN192(y)
	b.Run("N384", func(b *testing.B) {
		for b.Loop() {
			product384 = n384.FromN192(x).Mul(n384.FromN192(y))
		}
	})
	b.Run("N512", func(b *testing.B) {
		for b.Loop() {
			product512 = n512.FromN256(u).Mul(n512.FromN256(v))
		}
	})
}

func TestWideAllocations(t *testing.T) {
	x, y := n192.MustFromString("1e-36"), n192.MustFromString("987.654")
	u, v := n256.FromN192(x), n256.FromN192(y)
	if got := testing.AllocsPerRun(1000, func() {
		a, b := n384.FromN192(x), n384.FromN192(y)
		c, d := n512.FromN256(u), n512.FromN256(v)
		product384 = a.Mul(b).Div(b).Add(a).Round(36, n384.RoundHalfEven)
		product512 = c.Mul(d).Div(d).Add(c).Round(36, n512.RoundHalfEven)
	}); got != 0 {
		t.Fatalf("wide arithmetic allocated: %v", got)
	}
}
