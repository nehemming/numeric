package dec72

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// The public square shortcut and the general power kernel must agree on
// both digits and flags. A signed truncated zero needs special handling.
func TestSquareMatchesPowerKernel(t *testing.T) {
	for _, s := range []string{"-1.25", "1e-72", "~-0", "~~1", "-1e36", "NaN"} {
		a, b := N384MustFromString(s), N512MustFromString(s)
		x, y := a.limbs(), b.limbs()
		var small f384
		var large f512
		fxPow(small[:], x[:], 2)
		fxPow(large[:], y[:], 2)
		if got, want := a.Pow(2), small.pack(); got != want {
			t.Errorf("N384 square of %s = %s, kernel returned %s", s, got, want)
		}
		if got, want := b.Pow(2), large.pack(); got != want {
			t.Errorf("N512 square of %s = %s, kernel returned %s", s, got, want)
		}
	}
}

func TestPowerPrecision(t *testing.T) {
	// These reciprocals fit despite an intermediate exceeding N384's
	// whole range. A negative power can also overflow on a tiny base.
	if got := N384MustFromString("1e20").Pow(-3); got != N384MustFromString("1e-60") {
		t.Errorf("10^(-60) = %s", got)
	}
	if got := N512MustFromString("1e-37").Pow(-2); !got.HasOverflow() {
		t.Errorf("10^74 = %s, want overflow", got)
	}

	// Exercise the precision retries independently of the native shortcut.
	// Nine fractional limbs retain 81 places, so a 74-place square is exact
	// in the work area but its tail is lost at the output.
	for _, tc := range []struct {
		base   string
		frac   int
		status powStatus
		digits string
	}{
		{"1.25", 9, powExact, "1.5625"},
		{"1e-37", 9, powInexact, "0"},
		{"1.0000000000000000000000000000000000001", 9, powInexact, "1." + strings.Repeat("0", 36) + "2"},
		{"1e36", 12, powOver, ""},
	} {
		x := N512MustFromString(tc.base).limbs()
		var z f512
		st := powTryLarge(z[:], x[:], 2, false, tc.frac)
		if st != tc.status || (tc.digits != "" && z.pack().String() != tc.digits) {
			t.Errorf("square of %s: digits %s, status %d, want %s, %d", tc.base, z.pack(), st, tc.digits, tc.status)
		}
	}
	// The bounds 0 < p < 1 imply 1/p > 1 but have no finite upper
	// bound. Inverting them cannot settle a last digit.
	var lo, hi, q, r [wideWhole + fracLimbs]uint32
	hi[wideWhole-1] = 1
	var z f384
	if st := powRecip(z[:], lo[:], hi[:], q[:], r[:], false); st != powUnsure {
		t.Errorf("open reciprocal bound: status %d", st)
	}
}

func TestPowerRetry(t *testing.T) {
	saved := powFracSteps
	t.Cleanup(func() { powFracSteps = saved })
	powFracSteps = []int{fracLimbs}
	// The 74th power is close enough to 10^81 that only its upper
	// bound overflows the work area. Its reciprocal is below 10^-72.
	x := N512MustFromString("12.433534237775989279209881928181282059691645518393912295575820694681323397")
	if got := x.Pow(-74).String(); got != "~0" {
		t.Errorf("inverse power near the limit = %s", got)
	}

	// (1 + h)^3 = 1 + 3h + 3h² + h³. Without guard digits the two
	// bounds span more than one step. With them the answer is unambiguous.
	a := N384MustFromString("1." + strings.Repeat("0", 71) + "1")
	if got := a.Pow(3); !got.IsNaN() {
		t.Errorf("indeterminate power returned %s", got)
	}
	powFracSteps = []int{fracLimbs, wideMaxFrac}
	if got, want := a.Pow(3).String(), "~1."+strings.Repeat("0", 71)+"3"; got != want {
		t.Errorf("power after retry = %s, want %s", got, want)
	}
}

func TestWideDivision(t *testing.T) {
	// In the final case the first two limbs give a trial quotient of one.
	// The last limb makes the dividend smaller and forces an add-back.
	v := []uint32{radix / 2, 0, 1}
	for _, tc := range []struct {
		u    []uint32
		rem  bool
		last uint32
	}{
		{[]uint32{0, 0, 0}, false, 0},
		{[]uint32{0, 0, 1}, true, 0},
		{[]uint32{radix / 2, 0, 1}, false, 1},
		{[]uint32{radix / 2, 0, 0}, true, 0},
	} {
		q := []uint32{1, 1, 1}
		if rem := divWide(q, tc.u, v); rem != tc.rem || !slices.Equal(q, []uint32{0, 0, tc.last}) {
			t.Errorf("%v / %v: quotient %v, remainder present %v", tc.u, v, q, rem)
		}
	}
}

func TestAccumulatorCarry(t *testing.T) {
	// Seed a subtotal of 10^9 limits minus one unit. This simulates
	// a very long sum without allocating a billion input values.
	var acc wideSum
	for i := len(acc.pos) - len(f512{}) - 1; i < len(acc.pos); i++ {
		acc.pos[i] = maxLimb
	}
	unit := N512MustFromString("1e-72").limbs()
	acc.add(unit[:])
	if acc.pos[1] != 1 || acc.pos[0] != 0 || !isZeroMag(acc.pos[2:]) {
		t.Errorf("carry through the extra limb = %v", acc.pos)
	}
}

func TestWideRepresentation(t *testing.T) {
	a, b := N384MustFromString("~-1e-72"), N512MustFromString("~-1e-72")
	tail := "~-0." + strings.Repeat("0", 71) + "1"
	if got := fmt.Sprintf("%#v %#v", a, b); got != "N384("+tail+") N512("+tail+")" {
		t.Errorf("marked format: %s", got)
	}
	x := a.limbs()
	if got := string(appendMag([]byte("value="), x[:], -1)); got != "value="+tail[2:] {
		t.Errorf("appending magnitude to short buffer: %s", got)
	}
}
