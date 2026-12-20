package checks

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/nehemming/numeric"
)

const decimals = 36

// number is the method set Numeric24 and Numeric share.
type number[T any] interface {
	Add(T) T
	Sub(T) T
	Mul(T) T
	Div(T) T
	DivRem(T) (T, T)
	Mod(T) T
	Neg() T
	Abs() T
	Pow(int) T
	Round(int, numeric.RoundMode) T
	Truncate(int) T
	Floor() T
	Ceil() T
	Cmp(T) int
	Sign() int
	IsNaN() bool
	HasOverflow() bool
	IsExact() bool
	Int64() (int64, bool)
	Float64() float64
	String() string
	StringFixed(int) string
}

type kind[T number[T]] struct {
	name      string
	whole     int32
	parse     func(string) (T, error)
	fromFloat func(float64) T
	sum, avg  func(...T) T
}

var (
	narrow = kind[numeric.Numeric24]{"Numeric24", 18, numeric.Numeric24FromString, numeric.Numeric24FromFloat64, numeric.Numeric24Sum, numeric.Numeric24Avg}
	wide   = kind[numeric.Numeric]{"Numeric", 36, numeric.FromString, numeric.FromFloat64, numeric.Sum, numeric.Avg}
)

func (k kind[T]) limit() decimal.Decimal { return decimal.New(1, k.whole) }

func (k kind[T]) max() string {
	return strings.Repeat("9", int(k.whole)) + "." + strings.Repeat("9", decimals)
}

// want is the text numeric must produce for the true result d.
func (k kind[T]) want(d decimal.Decimal) string {
	return k.wantTruncated(d.Truncate(decimals), d)
}

// wantTruncated is want for a result already truncated to 36 places, where
// exact is the value it was truncated from.
func (k kind[T]) wantTruncated(t, exact decimal.Decimal) string {
	if t.Abs().Cmp(k.limit()) >= 0 {
		if t.Sign() < 0 {
			return "-<" + k.max()
		}
		return "<" + k.max()
	}
	switch {
	case t.Equal(exact):
		return t.String()
	case !t.IsZero():
		return "~" + t.String()
	case exact.Sign() < 0:
		return "~-0" // an inexact zero keeps the sign of what was lost
	}
	return "~0"
}

// wantQuotient is want for a quotient truncated to 36 places with remainder
// rem, where sign is the sign of the true quotient.
func (k kind[T]) wantQuotient(quo, rem decimal.Decimal, sign int) string {
	exact := quo
	if !rem.IsZero() {
		// Any value on the far side of quo from zero marks the result inexact.
		exact = quo.Add(decimal.New(int64(sign), -decimals-1))
	}
	return k.wantTruncated(quo, exact)
}

func (k kind[T]) check(t *testing.T, what string, got T, want string) {
	t.Helper()
	if got.String() != want {
		t.Errorf("%s %s = %s, shopspring says %s", k.name, what, got, want)
	}
}

// modes pairs each rounding mode with its shopspring equivalent. Shopspring
// has no half-down mode; the package's own math/big tests cover that one.
var modes = []struct {
	mode  numeric.RoundMode
	round func(decimal.Decimal, int32) decimal.Decimal
}{
	{numeric.RoundHalfUp, decimal.Decimal.Round},
	{numeric.RoundHalfEven, decimal.Decimal.RoundBank},
	{numeric.RoundCeiling, decimal.Decimal.RoundCeil},
	{numeric.RoundFloor, decimal.Decimal.RoundFloor},
	{numeric.RoundAway, decimal.Decimal.RoundUp},
	{numeric.RoundTowards, decimal.Decimal.RoundDown},
}

// compare checks every operation on the pair (as, bs) against shopspring. It
// reports false when the inputs are not finite exact values of this type, in
// which case nothing was compared.
func compare[T number[T]](t *testing.T, k kind[T], as, bs string, places int) bool {
	t.Helper()
	da, erra := decimal.NewFromString(as)
	db, errb := decimal.NewFromString(bs)
	a, errna := k.parse(as)
	b, errnb := k.parse(bs)
	if erra != nil || errb != nil || errna != nil || errnb != nil {
		return false
	}
	if a.String() != k.want(da) || b.String() != k.want(db) {
		t.Errorf("%s parsed (%s, %s) as (%s, %s), shopspring says (%s, %s)", k.name, as, bs, a, b, k.want(da), k.want(db))
		return false
	}
	if !a.IsExact() || !b.IsExact() || a.HasOverflow() || b.HasOverflow() {
		return false
	}
	in := fmt.Sprintf("(%s, %s)", as, bs)

	k.check(t, "add"+in, a.Add(b), k.want(da.Add(db)))
	k.check(t, "sub"+in, a.Sub(b), k.want(da.Sub(db)))
	k.check(t, "mul"+in, a.Mul(b), k.want(da.Mul(db)))
	k.check(t, "neg("+as+")", a.Neg(), k.want(da.Neg()))
	k.check(t, "abs("+as+")", a.Abs(), k.want(da.Abs()))
	k.check(t, "floor("+as+")", a.Floor(), k.want(da.Floor()))
	k.check(t, "ceil("+as+")", a.Ceil(), k.want(da.Ceil()))
	if got := a.Cmp(b); got != da.Cmp(db) {
		t.Errorf("%s cmp%s = %d, shopspring says %d", k.name, in, got, da.Cmp(db))
	}
	if got := a.Sign(); got != da.Sign() {
		t.Errorf("%s sign(%s) = %d, shopspring says %d", k.name, as, got, da.Sign())
	}

	// Rounding, in every mode shopspring has.
	p32 := int32(places)
	for _, m := range modes {
		what := fmt.Sprintf("round(%s, %d, %v)", as, places, m.mode)
		k.check(t, what, a.Round(places, m.mode), k.want(m.round(da, p32)))
	}
	// Shopspring's Truncate ignores negative places, so those are compared
	// with RoundDown, which is what numeric's Truncate is defined as.
	k.check(t, fmt.Sprintf("truncate(%s, %d)", as, places), a.Truncate(places), k.want(da.RoundDown(p32)))
	if places >= 0 {
		k.check(t, fmt.Sprintf("truncate(%s, %d)", as, places), a.Truncate(places), k.want(da.Truncate(p32)))
	}
	// numeric clamps StringFixed to the 36 places it can hold.
	if places >= 0 && places <= decimals && da.Round(p32).Abs().Cmp(k.limit()) < 0 {
		if got, want := a.StringFixed(places), da.StringFixed(p32); got != want {
			t.Errorf("%s StringFixed(%s, %d) = %s, shopspring says %s", k.name, as, places, got, want)
		}
	}

	// Conversions.
	if whole := da.Truncate(0).BigInt(); whole.IsInt64() {
		if got, ok := a.Int64(); !ok || got != whole.Int64() {
			t.Errorf("%s Int64(%s) = %d, %v, shopspring says %d", k.name, as, got, ok, whole.Int64())
		}
	} else if _, ok := a.Int64(); ok {
		t.Errorf("%s Int64(%s) claims to fit in an int64", k.name, as)
	}
	if got, want := a.Float64(), da.InexactFloat64(); got != want {
		t.Errorf("%s Float64(%s) = %v, shopspring says %v", k.name, as, got, want)
	}

	// Sum and average of the pair and of a few repeats of it. The average is
	// the exact total divided once, which shopspring's own Avg (16 places,
	// rounded) is not.
	for _, vals := range [][]T{{a, b}, {a, b, a}, {a, a, a, b, b, b, a}} {
		ds := make([]decimal.Decimal, len(vals))
		for i, v := range vals {
			ds[i] = da
			if any(v) == any(b) {
				ds[i] = db
			}
		}
		total := decimal.Sum(ds[0], ds[1:]...)
		k.check(t, fmt.Sprintf("sum of %d from %s", len(vals), in), k.sum(vals...), k.want(total))
		mean, rest := total.QuoRem(decimal.New(int64(len(vals)), 0), decimals)
		k.check(t, fmt.Sprintf("avg of %d from %s", len(vals), in), k.avg(vals...), k.wantQuotient(mean, rest, total.Sign()))
	}

	// Integer powers. Shopspring computes a positive one exactly.
	if exp := places % 9; exp != 0 {
		n := exp
		if n < 0 {
			n = -n
		}
		p, err := da.PowInt32(int32(n))
		switch {
		case err != nil:
			t.Errorf("shopspring PowInt32(%s, %d): %v", as, n, err)
		case exp > 0:
			k.check(t, fmt.Sprintf("pow(%s, %d)", as, exp), a.Pow(exp), k.want(p))
		case da.IsZero():
			if got := a.Pow(exp); !got.IsNaN() {
				t.Errorf("%s pow(%s, %d) = %s, want NaN", k.name, as, exp, got)
			}
		default:
			q, rest := decimal.New(1, 0).QuoRem(p, decimals)
			k.check(t, fmt.Sprintf("pow(%s, %d)", as, exp), a.Pow(exp), k.wantQuotient(q, rest, p.Sign()))
		}
	}

	// Division.
	if db.IsZero() {
		if q := a.Div(b); !q.IsNaN() {
			t.Errorf("%s div%s = %s, want NaN", k.name, in, q)
		}
		return true
	}
	quo, rem := da.QuoRem(db, decimals)
	k.check(t, "div"+in, a.Div(b), k.wantQuotient(quo, rem, da.Sign()*db.Sign()))

	iq, ir := da.QuoRem(db, 0)
	q, r := a.DivRem(b)
	k.check(t, "divrem quotient"+in, q, k.want(iq))
	k.check(t, "divrem remainder"+in, r, k.want(ir))
	k.check(t, "mod"+in, a.Mod(b), k.want(da.Mod(db)))
	return true
}

// random returns the text of a value that fits k, biased toward limb
// boundaries and long runs of nines and zeros.
func (k kind[T]) random(r *rand.Rand) string {
	lengths := []int{0, 0, 1, 2, 3, 8, 9, 10, 17, 18, 19, 27, 28, 35, 36}
	whole := lengths[r.Intn(len(lengths))]
	for whole > int(k.whole) {
		whole = lengths[r.Intn(len(lengths))]
	}
	frac := lengths[r.Intn(len(lengths))]
	style := r.Intn(4)
	digit := func() byte {
		switch {
		case style == 0:
			return '9'
		case style == 1 && r.Intn(4) != 0:
			return '0'
		case style == 2 && r.Intn(4) != 0:
			return '9'
		}
		return byte('0' + r.Intn(10))
	}
	var sb strings.Builder
	if r.Intn(2) == 0 {
		sb.WriteByte('-')
	}
	if whole == 0 {
		sb.WriteByte('0')
	}
	for range whole {
		sb.WriteByte(digit())
	}
	if frac > 0 {
		sb.WriteByte('.')
		for range frac {
			sb.WriteByte(digit())
		}
	}
	return sb.String()
}

func testRandom[T number[T]](t *testing.T, k kind[T]) {
	n := soak(150_000)
	if testing.Short() {
		n = 10_000
	}
	r := seeded(1)
	for i := 0; i < n && !t.Failed(); i++ {
		places := r.Intn(decimals+int(k.whole)) - int(k.whole) + 1
		as, bs := k.random(r), k.random(r)
		if !compare(t, k, as, bs, places) && !t.Failed() {
			t.Fatalf("%s: generated inputs (%s, %s) were not comparable", k.name, as, bs)
		}
	}
}

func TestAgainstShopspring(t *testing.T) {
	t.Run("Numeric24", func(t *testing.T) { testRandom(t, narrow) })
	t.Run("Numeric", func(t *testing.T) { testRandom(t, wide) })
}

// TestKnownValues runs the pairs that have gone wrong in the past, together
// with the original hand-written cases.
func TestKnownValues(t *testing.T) {
	pairs := [][2]string{
		{"1", "2"},
		{"9999999", "0.0000000001"},
		{"-1234567.123456789", "7654321.987654321"},
		{"1000000.0000000001", "-1000000.0000000001"},
		{"1.0000000000", "1.0000000000"},
		{"0.0000000001", "-0.0000000001"},
		{"9999999.9999999999", "1"},
		// Each of these gave a wrong answer, or never returned, before the
		// arithmetic was rewritten.
		{"-93758924720332047.05", "0.3"},
		{"277080000003010090.00020002", "-80.050631771"},
		{"0.3", "3.114296132"},
		{"9.999999999999999999999999999999999999", "-2.00000000000000000060002"},
		{"999999999999999999.9", "1"},
		{"0.5000000001", "1"},
		{"-1", "0"},
		{"999999999999999999", "999999999999999999"},
		{"0.000000000000000000000000000000000001", "0.000000000000000000000000000000000001"},
		{"999999999999999999.999999999999999999999999999999999999", "0.000000000000000000000000000000000001"},
	}
	for _, p := range pairs {
		for _, places := range []int{-3, 0, 1, 2, 9, 18, 35, 36} {
			if !compare(t, narrow, p[0], p[1], places) {
				t.Errorf("Numeric24: (%s, %s) was not comparable", p[0], p[1])
			}
			if !compare(t, wide, p[0], p[1], places) {
				t.Errorf("Numeric: (%s, %s) was not comparable", p[0], p[1])
			}
		}
	}
}

// TestFloatConversion checks that both libraries choose the same decimal for
// a float64: the shortest one that converts back to the same float.
func TestFloatConversion(t *testing.T) {
	r := seeded(2)
	for range soak(50_000) {
		f := math.Float64frombits(r.Uint64())
		if math.IsNaN(f) || math.IsInf(f, 0) || math.Abs(f) >= 1e18 || (f != 0 && math.Abs(f) < 1e-30) {
			continue
		}
		d := decimal.NewFromFloat(f)
		if got, want := numeric.Numeric24FromFloat64(f).String(), narrow.want(d); got != want {
			t.Fatalf("Numeric24 Numeric24FromFloat64(%v) = %s, shopspring says %s", f, got, want)
		}
		if got, want := numeric.FromFloat64(f).String(), wide.want(d); got != want {
			t.Fatalf("Numeric Numeric24FromFloat64(%v) = %s, shopspring says %s", f, got, want)
		}
	}
}
