package numeric_test

import (
	"encoding/json"
	"fmt"
	"math/big"
	"math/rand"
	"strconv"
	"strings"
	"testing"
	"unsafe"

	"github.com/nehemming/numeric"
	"github.com/nehemming/numeric/n384"
	"github.com/nehemming/numeric/n512"
)

type wideDecimal[T any] interface {
	comparable
	String() string
	Add(T) T
	Sub(T) T
	Mul(T) T
	Div(T) T
	DivRem(T) (T, T)
	Pow(int) T
	Round(int, numeric.RoundMode) T
	Quantize(T, numeric.RoundMode) T
	Float64() float64
	IsExact() bool
	IsNaN() bool
	IsNegative() bool
	HasOverflow() bool
	MarshalBinary() ([]byte, error)
}

func TestWideDecimals(t *testing.T) {
	t.Run("N384", func(t *testing.T) { checkWide(t, 36, n384.MustFromString, n384.Sum, n384.Avg) })
	t.Run("N512", func(t *testing.T) { checkWide(t, 72, n512.MustFromString, n512.Sum, n512.Avg) })
}

// Use independent rational arithmetic, scaling only once at the output.
func checkWide[T wideDecimal[T]](t *testing.T, whole int, parse func(string) T, sum, avg func(...T) T) {
	t.Helper()
	size := uintptr((whole + 72) / 9 * 4)
	maxText := strings.Repeat("9", whole) + "." + strings.Repeat("9", 72)
	maxVal, unit, zero := parse(maxText), parse("1e-72"), parse("0")
	if unsafe.Sizeof(zero) != size || maxVal.String() != maxText || !maxVal.Add(unit).HasOverflow() ||
		!parse("1e"+strconv.Itoa(whole)).HasOverflow() || parse("-1e-73").String() != "~-0" {
		t.Fatalf("bad limits for %d whole digits", whole)
	}
	for _, s := range []string{maxText, "-" + maxText, "1e-72", "1e-45", "-1e-73", "~~0", "~-0", "-<1", "NaN"} {
		x := parse(s)
		raw, err := x.MarshalBinary()
		if err != nil || len(raw) != int(size) {
			t.Fatalf("binary %s: %x %v", s, raw, err)
		}
		var back T
		dec, ok := any(&back).(interface{ UnmarshalBinary([]byte) error })
		if !ok || dec.UnmarshalBinary(raw) != nil || back != x {
			t.Fatalf("binary round trip of %s: %v", s, back)
		}
		data, err := json.Marshal(x)
		if err != nil || json.Unmarshal(data, &back) != nil || x != back || parse(x.String()) != x {
			t.Fatalf("text/JSON round trip of %s: %s, %v", s, data, err)
		}
	}
	if avg(maxVal, maxVal) != maxVal || sum(maxVal, unit, parse("-1e-72")) != maxVal {
		t.Fatal("intermediate overflow in aggregate")
	}
	if parse("1e-45").Float64() != 1e-45 {
		t.Fatal("lost low digits of Float64")
	}
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(72), nil)
	limit := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(whole+72)), nil)
	r := rand.New(rand.NewSource(72))
	operand := func() (T, *big.Rat) {
		width := 1 + r.Intn(whole+72)
		coef := new(big.Int).Rand(r, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(width)), nil))
		if coef.Sign() == 0 {
			coef.SetInt64(1)
		}
		if r.Intn(2) == 0 {
			coef.Neg(coef)
		}
		v := new(big.Rat).SetFrac(coef, scale)
		return parse(v.FloatString(72)), v
	}
	count := 4000
	if testing.Short() {
		count = 200
	}
	for i := range count {
		a, x := operand()
		b, y := operand()
		check := func(op string, got T, want *big.Rat) {
			t.Helper()
			mag := new(big.Int).Abs(want.Num())
			mag.Mul(mag, scale)
			q, rem := new(big.Int).QuoRem(mag, want.Denom(), new(big.Int))
			if q.Cmp(limit) >= 0 {
				if !got.HasOverflow() || got.IsNegative() != (want.Sign() < 0) {
					t.Fatalf("%s(%s,%s) = %s, want overflow", op, a, b, got)
				}
				return
			}
			digits := new(big.Rat).SetFrac(q, scale).FloatString(72)
			digits = strings.TrimSuffix(strings.TrimRight(digits, "0"), ".")
			if want.Sign() < 0 {
				digits = "-" + digits
			}
			if rem.Sign() != 0 {
				digits = "~" + digits
			}
			if got.String() != digits {
				t.Fatalf("%s(%s,%s) = %s, want %s", op, a, b, got, digits)
			}
		}
		check("add", a.Add(b), new(big.Rat).Add(x, y))
		check("sub", a.Sub(b), new(big.Rat).Sub(x, y))
		check("mul", a.Mul(b), new(big.Rat).Mul(x, y))
		ratio := new(big.Rat).Quo(x, y)
		check("div", a.Div(b), ratio)
		q, m := a.DivRem(b)
		integer := new(big.Int).Quo(ratio.Num(), ratio.Denom())
		quotient := new(big.Rat).SetInt(integer)
		check("quo", q, quotient)
		check("rem", m, new(big.Rat).Sub(x, new(big.Rat).Mul(quotient, y)))
		check("avg", avg(a, b), new(big.Rat).Quo(new(big.Rat).Add(x, y), big.NewRat(2, 1)))
		check("quantize", a.Quantize(b, numeric.RoundTowards), new(big.Rat).Mul(quotient, y))
		places := r.Intn(73)
		rounded, _ := new(big.Rat).SetString(x.FloatString(places))
		check("round", a.Round(places, numeric.RoundHalfUp), rounded)
		p := i%7 + 1
		power := new(big.Rat).SetFrac(new(big.Int).Exp(x.Num(), big.NewInt(int64(p)), nil), new(big.Int).Exp(x.Denom(), big.NewInt(int64(p)), nil))
		check("pow", a.Pow(p), power)
		check("negative pow", a.Pow(-p), new(big.Rat).Inv(power))
	}
}

func TestExactProducts(t *testing.T) {
	for _, w := range []int{18, 36} {
		maxText := strings.Repeat("9", w) + "." + strings.Repeat("9", 36)
		for _, x := range []string{maxText, "-" + maxText, "1e-36", "-1e-36"} {
			for _, y := range []string{maxText, "1e-36", "-1e-36"} {
				a, b := numeric.MustFromString(x), numeric.MustFromString(y)
				product := numeric.N512FromN256(a).Mul(numeric.N512FromN256(b))
				if !product.IsExact() || product.Div(n512.FromN256(b)).N256() != a {
					t.Fatalf("N512 lost digits for %s * %s", x, y)
				}
				if w == 18 && n512.FromN384(n384.FromN192(a.N192()).Mul(n384.FromN192(b.N192()))) != product {
					t.Fatalf("N384 disagrees on %s * %s", x, y)
				}
			}
		}
	}
}

func TestWideConversions(t *testing.T) {
	for _, s := range []string{"~1", "~-0", "1e-37", "-1e-37", "~~-0.123"} {
		x := numeric.MustFromString(s)
		a, b := n384.FromN256(x), n512.FromN256(x)
		if !a.IsApproximate() || !b.IsApproximate() || n512.FromN384(a) != b || b.N256().AsExact() != x.AsExact() {
			t.Fatalf("widened %s to %s and %s", x, a, b)
		}
	}
	for _, s := range []string{"1e-72", "-1e-72", "~1", "~~1", "-1e35"} {
		x := n384.MustFromString(s)
		y := n512.FromN384(x)
		if y.N384() != x || y.N256() != x.N256() || y.N192() != x.N192() || y.N128() != x.N128() {
			t.Fatalf("conversion paths disagree on %s", s)
		}
	}
	over := numeric.MustFromString("1e36")
	if !n384.FromN256(over).HasOverflow() || !n512.FromN256(over).IsNaN() || !n512.MustFromString(over.String()).IsNaN() || !n512.MustFromString(n384.FromN256(over).String()).IsNaN() {
		t.Fatal("overflow must become NaN only when whole range grows")
	}
	if n512.MustFromString("-1e-72").N256().String() != "~-0" || !n512.MustFromString("1e36").N384().HasOverflow() {
		t.Fatal("bad narrowing")
	}
	for _, s := range []string{"1e-19", "-1e-19", "~1"} {
		x := numeric.N128MustFromString(s)
		if !n384.FromN128(x).IsApproximate() || !n512.FromN128(x).IsApproximate() {
			t.Fatalf("lost uncertainty on %s", x)
		}
	}
}

func TestWideIntegers(t *testing.T) {
	for _, s := range []string{"0", "42", strings.Repeat("9", 36), strings.Repeat("9", 72), "1" + strings.Repeat("0", 72), numeric.U256MaxValue().String()} {
		u := numeric.U256MustFromString(s)
		a, b := n384.FromU256(u), n512.FromU256(u)
		if a.HasOverflow() != (len(s) > 36) || b.HasOverflow() != (len(s) > 72) {
			t.Fatalf("range for %s", u)
		}
		if v, ok := b.U256(); !b.HasOverflow() && (!ok || v != u) {
			t.Fatalf("N512 from %s, got %s", u, v)
		}
		if v, ok := a.U256(); !a.HasOverflow() && (!ok || v != u) {
			t.Fatalf("N384 from %s, got %s", u, v)
		}
	}
	for _, i := range []numeric.I128{numeric.I128MinValue(), numeric.I128MaxValue()} {
		if v, ok := n512.FromI128(i).I128(); !ok || v != i {
			t.Fatal("I128", i, v)
		}
	}
	for _, i := range []numeric.I256{numeric.I256MinValue(), numeric.I256MaxValue()} {
		if !n512.FromI256(i).HasOverflow() {
			t.Fatal("I256", i)
		}
	}
	maxU := numeric.U128MaxValue()
	if v, ok := n512.FromU128(maxU).U128(); !ok || v != maxU {
		t.Fatal("U128", v)
	}
	if v, ok := n512.MustFromString("1e40").I128(); ok || v != numeric.I128Zero() {
		t.Fatal("I128 overflow", v)
	}
	if v, ok := n512.MustFromString("-1").U256(); ok || v != numeric.U256Zero() {
		t.Fatal("negative U256", v)
	}
	if v, ok := n512.MustFromString("-0.1").U128(); !ok || v != numeric.U128Zero() {
		t.Fatal("truncated U128", v)
	}
}

func ExampleN512FromN256() {
	x := numeric.MustFromString("1e30")
	y := numeric.MustFromString("1e20")
	product := numeric.N512FromN256(x).Mul(numeric.N512FromN256(y))
	result := product.Div(numeric.N512MustFromString("1e18")).N256()
	fmt.Println(result, result.IsExact())
	// Output: 100000000000000000000000000000000 true
}

func TestWideResultFlags(t *testing.T) {
	t.Run("N384", func(t *testing.T) { checkWideFlags(t, 36, n384.MustFromString, n384.Sum, n384.Avg) })
	t.Run("N512", func(t *testing.T) { checkWideFlags(t, 72, n512.MustFromString, n512.Sum, n512.Avg) })
}

func checkWideFlags[T wideDecimal[T]](t *testing.T, whole int, p func(string) T, sum, avg func(...T) T) {
	t.Helper()
	maxText := strings.Repeat("9", whole) + "." + strings.Repeat("9", 72)
	maxVal, unit := p(maxText), p("1e-72")
	over, under := p("<1"), p("-<1")
	check := func(name string, got, want T) {
		t.Helper()
		if got != want {
			t.Errorf("%s: got %s, want %s", name, got, want)
		}
	}

	// Only the discarded tail distinguishes these two sides of a tie.
	check("half down", p("2.5").Round(0, numeric.RoundHalfDown), p("2"))
	check("above half", p("2.5"+strings.Repeat("0", 71)+"1").Round(0, numeric.RoundHalfDown), p("3"))
	check("last place tie unknown", p("~-0").Round(72, numeric.RoundHalfEven), p("~~-0"))
	check("directed last place", p("~0").Round(72, numeric.RoundCeiling), unit)
	check("carry out of last place", p("~"+maxText).Round(72, numeric.RoundAway), over)
	check("carry to whole part", p("0."+strings.Repeat("9", 72)).Round(71, numeric.RoundHalfUp), p("1"))
	check("rounding past maximum", maxVal.Round(2, numeric.RoundHalfUp), over)
	check("odd tick tie unknown", p("~1e-72").Quantize(p("3e-72"), numeric.RoundHalfEven), p("~~0"))
	check("tick past maximum", maxVal.Quantize(p("1"), numeric.RoundCeiling), over)

	half := fmt.Sprintf("5e%d", whole-1)
	check("tie at half the limit", p(half).Round(-whole, numeric.RoundHalfEven), p("0"))
	check("tail above half the limit", p("~"+half).Round(-whole, numeric.RoundHalfEven), over)
	check("past whole range", over.Round(-whole-1, numeric.RoundTowards), p("NaN"))
	check("adding past limit", maxVal.Add(unit), over)
	check("negative carry", p("-"+maxText).Add(p("-1e-72")), under)
	check("overflow times 1.1", over.Mul(p("1.1")), over)
	check("overflow times marked billion", over.Mul(p("~1e9")), p("~<1"))

	// A single discarded tail survives cancellation. On a change of sign
	// the magnitude must be reduced by one unit before truncating.
	nines := strings.Repeat("9", 72)
	check("negative tail", sum(p("1"), p("~-1")), p("~-0"))
	check("positive difference", sum(p("2"), p("~-1")), p("~0."+nines))
	check("negative difference", sum(p("-2"), p("~1")), p("~-0."+nines))
	check("sum overflow", sum(maxVal, unit), over)
	check("opposite overflows", sum(over, under), p("NaN"))
	check("two overflows offset by one finite amount", sum(over, over, p("-1")), over)
	check("possible cancellation", sum(over, p("~-0")), p("NaN"))
	check("all negative overflows", avg(under, under), under)
	check("unknown average", avg(under, p("1")), p("NaN"))
	check("square with discarded digits", unit.Pow(2), p("~0"))
	check("square of truncated zero", p("~-0").Pow(2), p("~0"))
}
