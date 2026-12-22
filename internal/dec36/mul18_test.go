package dec36

import "testing"

// Check the complete result, including the sign of a truncated zero and
// the flags on an overflow. The N128 reference goes through N192. For
// N256, multiply unflagged limbs with the independent power routine.
func TestMul18MatchesReference(t *testing.T) {
	check := func(a, b N128) {
		t.Helper()
		x, y := a.Wide(), b.Wide()
		if got, want := a.Mul(b), Narrow128(x.Mul(y)); got != want {
			t.Fatalf("N128 %s * %s: bits %x, want %x", x, y, got, want)
		}
		u, v := x.Numeric(), y.Numeric()
		if !u.IsExact() || !v.IsExact() {
			return
		}
		ul, vl := u.Abs().limbs(), v.Abs().limbs()
		var z f256
		if over, lost := mulWide(z[:], ul[:], vl[:], fracLimbs); over || lost {
			t.Fatalf("18.18 product out of range: %s * %s", u, v)
		}
		finish(z[:], (u.flags()^v.flags())&flagNeg)
		if got := u.Mul(v); got != z.pack() {
			t.Fatalf("N256 %s * %s: bits %x, want %x", u, v, got.limbs(), z)
		}
	}
	for _, s := range []string{"0", "1", "-1", "1e-18", "-1e-18", "999999999999999999.999999999999999999", "-999999999999999999.999999999999999999", "~0", "~-1", "~~1", "NaN", "<1"} {
		for _, v := range []string{"0", "-1", "1e-18", "0.5", "999999999999999999.999999999999999999", "~0", "~~-0", "-<1", "NaN"} {
			check(Narrow128(N192MustFromString(s)), Narrow128(N192MustFromString(v)))
		}
	}
	r := seeded(1818)
	operand := func() N128 {
		w := uint64(r.Int63n(radix2))
		if r.Intn(2) == 0 {
			w %= 1_000_000_000
		}
		return N128{w | uint64(r.Intn(2))<<63, uint64(r.Int63n(radix2))}
	}
	for range soak(100_000) {
		check(operand(), operand())
	}
}
