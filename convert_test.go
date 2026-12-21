package numeric_test

import (
	"math/big"
	"math/rand"
	"strings"
	"testing"

	"github.com/nehemming/numeric/i128"
	"github.com/nehemming/numeric/i256"
	"github.com/nehemming/numeric/n128"
	"github.com/nehemming/numeric/n192"
	"github.com/nehemming/numeric/n256"
	"github.com/nehemming/numeric/u128"
	"github.com/nehemming/numeric/u256"
)

// The conversions between the decimal types and the integer types, checked
// against math/big on the text of each value.

// intResult is one conversion to an integer type, by its value in big.Int.
type intResult struct {
	name     string
	v        *big.Int
	ok       bool
	min, max *big.Int
}

// decimalText returns random text for a decimal with up to whole digits
// before the point.
func decimalText(r *rand.Rand, whole int) string {
	var b strings.Builder
	if r.Intn(2) == 0 {
		b.WriteByte('-')
	}
	b.WriteByte('0')
	for range r.Intn(whole + 1) {
		b.WriteByte(byte('0' + r.Intn(10)))
	}
	if r.Intn(2) == 0 {
		b.WriteByte('.')
		for range 1 + r.Intn(18) {
			b.WriteByte(byte('0' + r.Intn(10)))
		}
	}
	return b.String()
}

func checkToIntegers(t *testing.T, text string, finite bool, results []intResult) {
	t.Helper()
	wholeText, _, _ := strings.Cut(strings.TrimLeft(text, "~"), ".")
	want, parsed := new(big.Int).SetString(wholeText, 10)
	for _, res := range results {
		fits := finite && parsed && want.Cmp(res.min) >= 0 && want.Cmp(res.max) <= 0
		if res.ok != fits || fits && res.v.Cmp(want) != 0 || !fits && res.v.Sign() != 0 {
			t.Fatalf("%s as %s = %s, %v; want %s, %v", text, res.name, res.v, res.ok, wholeText, fits)
		}
	}
}

func TestDecimalsToIntegers(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	specials := []string{"NaN", "<1", "-<1", "~0.5", "~~7.9", "-0.5", "0", "~-0",
		"999999999999999999.999999999999999999", "-999999999999999999.9",
		"999999999999999999999999999999999999.5", "-999999999999999999999999999999999999",
		"170141183460469231731687303715884105727", "340282366920938463463374607431768211455"}
	for i := range 60_000 {
		text := decimalText(r, 36)
		if i < len(specials) {
			text = specials[i]
		}
		a, b, c := n256.MustFromString(text), n192.MustFromString(text), n128.MustFromString(text)
		for _, d := range []struct {
			text   string
			finite bool
			i1     func() (i128.Int, bool)
			u1     func() (u128.UInt, bool)
			i2     func() (i256.Int, bool)
			u2     func() (u256.UInt, bool)
		}{
			{a.String(), !a.IsNaN() && !a.HasOverflow(), a.I128, a.U128, a.I256, a.U256},
			{b.String(), !b.IsNaN() && !b.HasOverflow(), b.I128, b.U128, b.I256, b.U256},
			{c.String(), !c.IsNaN() && !c.HasOverflow(), c.I128, c.U128, c.I256, c.U256},
		} {
			i1, ok1 := d.i1()
			u1, ok2 := d.u1()
			i2, ok3 := d.i2()
			u2, ok4 := d.u2()
			checkToIntegers(t, d.text, d.finite, []intResult{
				{"i128", i1.Big(), ok1, i128.MinValue().Big(), i128.MaxValue().Big()},
				{"u128", u1.Big(), ok2, u128.MinValue().Big(), u128.MaxValue().Big()},
				{"i256", i2.Big(), ok3, i256.MinValue().Big(), i256.MaxValue().Big()},
				{"u256", u2.Big(), ok4, u256.MinValue().Big(), u256.MaxValue().Big()},
			})
		}
	}
}

// wantDecimal returns what a decimal type with the given number of whole
// digits prints for the integer v.
func wantDecimal(v *big.Int, whole int) string {
	if len(new(big.Int).Abs(v).String()) > whole {
		over := "<" + strings.Repeat("9", whole) + "."
		if v.Sign() < 0 {
			over = "-" + over
		}
		return over
	}
	return v.String()
}

func TestIntegersToDecimals(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	for i := range 60_000 {
		// A magnitude of a random length, up to 256 bits.
		v := new(big.Int).Rand(r, new(big.Int).Lsh(big.NewInt(1), uint(r.Intn(257))))
		switch i {
		case 0:
			v.SetInt64(0)
		case 1:
			v.Exp(big.NewInt(10), big.NewInt(18), nil)
		case 2:
			v.Exp(big.NewInt(10), big.NewInt(18), nil).Sub(v, big.NewInt(1))
		case 3:
			v.Exp(big.NewInt(10), big.NewInt(36), nil)
		case 4:
			v.Exp(big.NewInt(10), big.NewInt(36), nil).Sub(v, big.NewInt(1))
		}
		neg := new(big.Int).Neg(v)
		check := func(from string, got256, got192, got128 string, v *big.Int) {
			t.Helper()
			for _, c := range []struct {
				whole int
				got   string
			}{{36, got256}, {18, got192}, {18, got128}} {
				// A number is printed as it is; an overflow as '<' and the
				// largest value, of which only the whole part is given here.
				want := wantDecimal(v, c.whole)
				if over := strings.Contains(want, "<"); over && !strings.HasPrefix(c.got, want) || !over && c.got != want {
					t.Fatalf("%s %s as a decimal of %d digits = %s, want %s", from, v, c.whole, c.got, want)
				}
			}
		}
		if x, ok := u256.FromBig(v); ok {
			check("u256", n256.FromU256(x).String(), n192.FromU256(x).String(), n128.FromU256(x).String(), v)
		}
		if x, ok := u128.FromBig(v); ok {
			check("u128", n256.FromU128(x).String(), n192.FromU128(x).String(), n128.FromU128(x).String(), v)
		}
		for _, sv := range []*big.Int{v, neg} {
			if x, ok := i256.FromBig(sv); ok {
				check("i256", n256.FromI256(x).String(), n192.FromI256(x).String(), n128.FromI256(x).String(), sv)
			}
			if x, ok := i128.FromBig(sv); ok {
				check("i128", n256.FromI128(x).String(), n192.FromI128(x).String(), n128.FromI128(x).String(), sv)
				// And back again, where it fits.
				if d := n256.FromI128(x); !d.HasOverflow() {
					if back, ok := d.I128(); !ok || back != x || !d.IsExact() {
						t.Fatalf("i128 %s as n256 is %s, and back %s, %v", sv, d, back, ok)
					}
				}
			}
		}
	}
}

func TestIntegerWidths(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	for range 60_000 {
		v := new(big.Int).Rand(r, new(big.Int).Lsh(big.NewInt(1), uint(r.Intn(257))))
		if r.Intn(2) == 0 {
			v.Neg(v)
		}
		in := func(lo, hi *big.Int) bool { return v.Cmp(lo) >= 0 && v.Cmp(hi) <= 0 }
		if x, ok := u256.FromBig(v); ok {
			n, fits := x.U128()
			if fits != in(u128.MinValue().Big(), u128.MaxValue().Big()) || fits && (n.Big().Cmp(v) != 0 || u256.FromU128(n) != x) {
				t.Fatalf("u256 %s as u128 = %s, %v", v, n, fits)
			}
			s, fits := i256.FromU256(x)
			if fits != in(i256.MinValue().Big(), i256.MaxValue().Big()) || fits && s.Big().Cmp(v) != 0 {
				t.Fatalf("u256 %s as i256 = %s, %v", v, s, fits)
			}
		}
		if x, ok := i256.FromBig(v); ok {
			n, fits := x.I128()
			if fits != in(i128.MinValue().Big(), i128.MaxValue().Big()) || fits && (n.Big().Cmp(v) != 0 || i256.FromI128(n) != x) {
				t.Fatalf("i256 %s as i128 = %s, %v", v, n, fits)
			}
			u, fits := x.U256()
			if fits != (v.Sign() >= 0) || fits && u.Big().Cmp(v) != 0 {
				t.Fatalf("i256 %s as u256 = %s, %v", v, u, fits)
			}
		}
		if x, ok := i128.FromBig(v); ok {
			u, fits := x.U128()
			back, fitsBack := i128.FromU128(u)
			if fits != (v.Sign() >= 0) || fits && (u.Big().Cmp(v) != 0 || !fitsBack) || back != x {
				t.Fatalf("i128 %s as u128 = %s, %v", v, u, fits)
			}
		}
	}
}

// The text of an n128 overflow says only that a value went beyond 18 whole
// digits. The 36.36 type cannot place such a value, so it reads the text as
// NaN, as it does when the value itself is converted; n192, whose whole part
// is the same size, reads it as an overflow of its own.
func TestN128OverflowTextAcrossWidths(t *testing.T) {
	big := n128.FromInt(600_000_000_000_000_000)
	for _, narrow := range []n128.Numeric{big.Add(big), big.Add(big).Neg(), n128.MustFromString("~<1")} {
		if !narrow.HasOverflow() {
			t.Fatalf("%s is not an overflow", narrow)
		}
		text := narrow.String()
		if got, err := n256.FromString(text); err != nil || !got.IsNaN() || !n256.FromN128(narrow).IsNaN() {
			t.Errorf("n256 read %q as %s (%v) and converts it to %s; want NaN both ways", text, got, err, n256.FromN128(narrow))
		}
		var viaText, viaJSON n256.Numeric
		raw, _ := narrow.MarshalText()
		if err := viaText.UnmarshalText(raw); err != nil || !viaText.IsNaN() {
			t.Errorf("n256 UnmarshalText(%q) = %s, %v; want NaN", raw, viaText, err)
		}
		raw, _ = narrow.MarshalJSON()
		if err := viaJSON.UnmarshalJSON(raw); err != nil || !viaJSON.IsNaN() {
			t.Errorf("n256 UnmarshalJSON(%s) = %s, %v; want NaN", raw, viaJSON, err)
		}
		if got, err := n192.FromString(text); err != nil || !got.HasOverflow() || got.Sign() != narrow.Sign() {
			t.Errorf("n192 read %q as %s (%v); want its own overflow", text, got, err)
		}
		if back, err := n128.FromString(text); err != nil || back != narrow {
			t.Errorf("n128 read %q back as %s (%v)", text, back, err)
		}
	}
	// Digits that are not exactly an overflow's are an overflow of n256.
	for _, text := range []string{"<999999999999999999.999999999999999998", "<999999999999999999.9999999999999999990000000000000000001", "<99999999999999999.999999999999999999"} {
		if got, err := n256.FromString(text); err != nil || !got.HasOverflow() {
			t.Errorf("n256 read %q as %s (%v); want an overflow", text, got, err)
		}
	}
}
