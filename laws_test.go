package numeric

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"testing"
)

// The oracle tests compare each operation with math/big. The tests in this
// file need no oracle at all, so a mistake in the oracle cannot hide a
// mistake in the library:
//
//   - TestLaws checks the laws of arithmetic that must hold between the
//     operations themselves: a product divided by one factor gives the other,
//     a quotient and remainder rebuild the dividend, adding the same amount
//     to both sides keeps their order, and so on.
//
//   - TestWidthsAgree runs every operation in both types on the same values.
//     Numeric and Numeric24 multiply and divide with different code, sized to
//     their limbs, and take different routes through Pow, so agreement
//     between them is a check on each.

// shortValue returns a value with few digits, so that products and powers of
// such values are often exact and the laws that need exact results apply.
func shortValue(r *rand.Rand) string {
	var sb strings.Builder
	if r.Intn(2) == 0 {
		sb.WriteByte('-')
	}
	fmt.Fprintf(&sb, "%d", r.Int63n(int64(math.Pow10(r.Intn(8)))+1))
	if d := r.Intn(7); d > 0 {
		fmt.Fprintf(&sb, ".%0*d", d, r.Int63n(int64(math.Pow10(d))))
	}
	return sb.String()
}

func TestLaws(t *testing.T) {
	n := soak(60_000)
	if quick() {
		n = 6_000
	}
	t.Run("Numeric24", func(t *testing.T) { testLaws(t, kind24, n) })
	t.Run("Numeric", func(t *testing.T) { testLaws(t, kind32, n) })
}

//nolint:gocritic // a test of the laws of arithmetic compares a value with itself on purpose
func testLaws[T num[T]](t *testing.T, k kind[T], n int) {
	t.Helper()
	r := seeded(41)
	zero, one, nan := k.fromInt(0), k.fromInt(1), k.must(t, "NaN")
	ulp := k.must(t, "0."+strings.Repeat("0", fracDigits-1)+"1")
	same := func(a, b T) bool { return a.String() == b.String() }
	usable := func(v T) bool { return !v.IsNaN() && !v.HasOverflow() }

	for i := 0; i < n && !t.Failed(); i++ {
		gen := k.random
		if i%2 == 1 {
			gen = shortValue
		}
		x, y, z := k.must(t, gen(r)), k.must(t, gen(r)), k.must(t, gen(r))
		switch i % 16 { // equal values, which random ones almost never are
		case 3:
			y = x
		case 7:
			z = y
		case 11:
			y = x.Neg()
		}
		fail := func(law string, got ...T) {
			t.Helper()
			t.Errorf("%s: %s fails for x=%s y=%s z=%s: %v", k.name, law, x, y, z, got)
		}

		// Order.
		order := x.Cmp(y)
		if order != -y.Cmp(x) || order < -1 || order > 1 {
			fail("Cmp(x,y) = -Cmp(y,x), and is -1, 0 or 1")
		}
		if x.IsEqual(y) != (order == 0) || x.IsLessThan(y) != (order < 0) || x.IsLessThanEqual(y) != (order <= 0) ||
			x.IsGreaterThan(y) != (order > 0) || x.IsGreaterEqual(y) != (order >= 0) {
			fail("the comparison predicates say what Cmp says")
		}
		if !x.IsLessThanEqual(x) || !x.IsGreaterEqual(x) || x.IsLessThan(x) || x.IsGreaterThan(x) {
			fail("x <= x and x >= x, but not x < x or x > x")
		}
		if x.IsNegative() != (x.Sign() < 0) || x.IsPositive() != (x.Sign() > 0) || x.IsZero() != (x.Sign() == 0) || x.Sign() != x.Cmp(zero) {
			fail("Sign, IsNegative, IsPositive and IsZero say what comparing with zero says")
		}
		if x.IsInteger() != (x.Round(0, RoundTowards).Cmp(x) == 0) {
			fail("x is a whole number exactly when truncating it changes nothing")
		}
		// NaN is not ordered against anything: every predicate is false.
		for _, v := range []T{x, nan} {
			if v.IsEqual(nan) || nan.IsEqual(v) || v.IsLessThan(nan) || nan.IsLessThan(v) || v.IsLessThanEqual(nan) || nan.IsLessThanEqual(v) ||
				v.IsGreaterThan(nan) || nan.IsGreaterThan(v) || v.IsGreaterEqual(nan) || nan.IsGreaterEqual(v) {
				fail("no comparison with NaN is true", v)
			}
			if !v.Min(nan).IsNaN() || !nan.Min(v).IsNaN() || !v.Max(nan).IsNaN() || !nan.Max(v).IsNaN() {
				fail("Min and Max with NaN are NaN", v)
			}
		}
		if nan.IsNegative() || nan.IsPositive() || nan.IsZero() || nan.IsInteger() || nan.IsExact() {
			fail("NaN is not negative, positive, zero, whole or exact")
		}
		if x.Cmp(x) != 0 || !x.IsEqual(x) {
			fail("x = x")
		}
		if x.Cmp(y) <= 0 && y.Cmp(z) <= 0 && x.Cmp(z) > 0 {
			fail("x <= y and y <= z gives x <= z")
		}
		lo, hi := x.Min(y), x.Max(y)
		if inOrder, swapped := same(lo, x) && same(hi, y), same(lo, y) && same(hi, x); lo.Cmp(hi) > 0 || (!inOrder && !swapped) {
			fail("Min and Max pick one each", lo, hi)
		}

		// Addition and subtraction are exact, so they obey every law that
		// does not leave the range.
		sum := x.Add(y)
		if !same(sum, y.Add(x)) {
			fail("x+y = y+x", sum, y.Add(x))
		}
		if !same(x.Sub(y), x.Add(y.Neg())) {
			fail("x-y = x+(-y)", x.Sub(y), x.Add(y.Neg()))
		}
		if !same(x.Neg().Neg(), x) || !same(x.Add(zero), x) || !x.Sub(x).IsZero() {
			fail("-(-x) = x, x+0 = x, x-x = 0")
		}
		if usable(sum) {
			if !sum.IsExact() || !same(sum.Sub(y), x) {
				fail("(x+y)-y = x", sum, sum.Sub(y))
			}
			if l, rr := sum.Add(z), x.Add(y.Add(z)); usable(l) && usable(rr) && usable(y.Add(z)) && !same(l, rr) {
				fail("(x+y)+z = x+(y+z)", l, rr)
			}
		}
		if d := x.Sub(y); usable(d) && d.Sign() != x.Cmp(y) {
			fail("sign of x-y = Cmp(x,y)", d)
		}
		if x.Cmp(y) <= 0 {
			if a, b := x.Add(z), y.Add(z); usable(a) && usable(b) && a.Cmp(b) > 0 {
				fail("x <= y gives x+z <= y+z", a, b)
			}
		}
		if !same(x.Abs(), x.Neg().Abs()) || x.Abs().Sign() < 0 {
			fail("|x| = |-x| >= 0")
		}

		// Multiplication.
		prod := x.Mul(y)
		if !same(prod, y.Mul(x)) {
			fail("x*y = y*x", prod, y.Mul(x))
		}
		if !same(x.Mul(one), x) || !x.Mul(zero).IsZero() || !same(x.Mul(one.Neg()), x.Neg()) {
			fail("x*1 = x, x*0 = 0, x*-1 = -x")
		}
		if !same(x.Neg().Mul(y), prod.Neg()) {
			fail("(-x)*y = -(x*y)", x.Neg().Mul(y), prod.Neg())
		}
		if usable(prod) && prod.IsExact() && !y.IsZero() {
			if back := prod.Div(y); !back.IsExact() || !same(back, x) {
				fail("(x*y)/y = x when x*y is exact", prod, back)
			}
		}
		if yz := y.Add(z); usable(yz) {
			l, a, b := x.Mul(yz), x.Mul(y), x.Mul(z)
			if l.IsExact() && a.IsExact() && b.IsExact() && a.Add(b).IsExact() && !same(l, a.Add(b)) {
				fail("x*(y+z) = x*y + x*z when all are exact", l, a.Add(b))
			}
		}
		if x.Cmp(y) <= 0 && !z.IsZero() {
			a, b := x.Mul(z), y.Mul(z)
			if usable(a) && usable(b) && a.Cmp(b)*z.Sign() > 0 {
				fail("x <= y keeps or reverses its order when multiplied by z", a, b)
			}
			a, b = x.Div(z), y.Div(z)
			if usable(a) && usable(b) && a.Cmp(b)*z.Sign() > 0 {
				fail("x <= y keeps or reverses its order when divided by z", a, b)
			}
		}

		// Division.
		if !same(x.Div(one), x) {
			fail("x/1 = x")
		}
		if !x.IsZero() {
			if q := x.Div(x); !q.IsExact() || !same(q, one) {
				fail("x/x = 1", q)
			}
		}
		if !y.IsZero() {
			q := x.Div(y)
			if !same(x.Neg().Div(y), q.Neg()) || !same(x.Div(y.Neg()), q.Neg()) {
				fail("(-x)/y = x/(-y) = -(x/y)", q)
			}
			if back := q.Mul(y); usable(q) && usable(back) {
				// q is x/y cut short by less than one unit in the last place,
				// and the product is cut short by less than one more.
				gap := x.Sub(back).Abs()
				limit := y.Abs().Add(one).Mul(ulp).Add(ulp)
				switch {
				case q.IsExact() && (!back.IsExact() || !same(back, x)):
					fail("(x/y)*y = x when x/y is exact", q, back)
				case back.Abs().Cmp(x.Abs()) > 0:
					fail("|(x/y)*y| <= |x|", q, back)
				case usable(limit) && gap.Cmp(limit) > 0:
					fail("x - (x/y)*y is within the error of one truncation", q, back, gap)
				}
			}

			quo, rem := x.DivRem(y)
			if !same(rem, x.Mod(y)) {
				fail("Mod is the remainder of DivRem", rem, x.Mod(y))
			}
			if !rem.IsExact() || rem.Abs().Cmp(y.Abs()) >= 0 || (!rem.IsZero() && rem.Sign() != x.Sign()) {
				fail("the remainder is exact, smaller than y and has the sign of x", rem)
			}
			if usable(quo) {
				if !quo.IsExact() || !same(quo.Round(0, RoundTowards), quo) {
					fail("the quotient of DivRem is a whole number", quo)
				}
				if back := quo.Mul(y).Add(rem); !same(back, x) {
					fail("q*y + r = x", quo, rem, back)
				}
			}
		}

		// Powers.
		if !same(x.Pow(0), one) || !same(x.Pow(1), x) || !same(x.Pow(2), x.Mul(x)) {
			fail("x^0 = 1, x^1 = x, x^2 = x*x", x.Pow(0), x.Pow(1), x.Pow(2), x.Mul(x))
		}
		if !x.IsZero() && !same(x.Pow(-1), one.Div(x)) {
			fail("x^-1 = 1/x", x.Pow(-1), one.Div(x))
		}
		a, b := r.Intn(7), r.Intn(7)
		if pa, pb := x.Pow(a), x.Pow(b); pa.IsExact() && pb.IsExact() {
			if got, want := x.Pow(a+b), pa.Mul(pb); !same(got, want) {
				fail(fmt.Sprintf("x^%d * x^%d = x^%d when both are exact", a, b, a+b), got, want)
			}
		}
		if e := r.Intn(9); e%2 == 0 {
			if p := x.Pow(e); usable(p) && p.Sign() < 0 {
				fail(fmt.Sprintf("x^%d >= 0", e), p)
			}
		} else if p := x.Pow(e); !same(p.Neg(), x.Neg().Pow(e)) {
			fail(fmt.Sprintf("(-x)^%d = -(x^%d)", e, e), p, x.Neg().Pow(e))
		}

		// Rounding.
		places := r.Intn(fracDigits + 1)
		step := k.must(t, "1e-"+fmt.Sprint(places))
		for mode := RoundTowards; mode <= RoundHalfEven; mode++ {
			got := x.Round(places, mode)
			if !usable(got) {
				continue
			}
			if !got.IsExact() || !same(got.Round(places, mode), got) {
				fail(fmt.Sprintf("Round(%d, %v) is exact and stable", places, mode), got)
			}
			if !same(got, x.Quantize(step, mode)) {
				fail(fmt.Sprintf("Round(%d, %v) = Quantize(1e-%d)", places, mode, places), got, x.Quantize(step, mode))
			}
			gap := got.Sub(x)
			wrong := gap.Abs().Cmp(step) >= 0
			switch mode {
			case RoundTowards:
				wrong = wrong || got.Abs().Cmp(x.Abs()) > 0
			case RoundAway:
				wrong = wrong || got.Abs().Cmp(x.Abs()) < 0
			case RoundFloor:
				wrong = wrong || gap.Sign() > 0
			case RoundCeiling:
				wrong = wrong || gap.Sign() < 0
			default: // the modes that round to the nearest
				wrong = wrong || gap.Abs().Add(gap.Abs()).Cmp(step) > 0
			}
			if wrong {
				fail(fmt.Sprintf("Round(%d, %v) is on the right side of x and close enough", places, mode), got)
			}
			if lo, hi := x.Round(places, RoundFloor), x.Round(places, RoundCeiling); usable(lo) && usable(hi) &&
				(got.Cmp(lo) < 0 || got.Cmp(hi) > 0 || (!same(got, lo) && !same(got, hi))) {
				fail(fmt.Sprintf("Round(%d, %v) is the floor or the ceiling", places, mode), got, lo, hi)
			}
		}
		if !same(x.Round(fracDigits, RoundHalfEven), x) {
			fail("rounding to every place changes nothing")
		}

		// Text, sums and averages.
		if back := k.must(t, x.String()); !same(back, x) || back.Cmp(x) != 0 {
			fail("parsing the text of x gives x", back)
		}
		if !same(k.sum(x, y, z), k.sum(z, x, y)) || !same(k.sum(x, y, z), k.sum(y, z, x)) {
			fail("Sum does not depend on order", k.sum(x, y, z), k.sum(z, x, y), k.sum(y, z, x))
		}
		if !same(k.sum(x, y), sum) || !same(k.avg(x, x, x), x) || !same(k.avg(x), x) {
			fail("Sum(x,y) = x+y, Avg(x,x,x) = x", k.sum(x, y), k.avg(x, x, x))
		}
		if avg := k.avg(x, y); usable(avg) {
			if avg.Cmp(lo) < 0 || avg.Cmp(hi) > 0 {
				fail("Avg(x,y) lies between x and y", avg)
			}
		}
	}
}

// agree reports whether narrow is what the compact type must give for an
// operation whose result in the wide type is wide: the same value and marks
// if it fits, an overflow of the same sign if it does not.
func agree(wide Numeric, narrow Numeric24) bool {
	negative := func(s string) bool { return strings.HasPrefix(strings.TrimLeft(s, "~"), "-") }
	switch {
	case wide.IsNaN():
		return narrow.IsNaN()
	case wide.HasOverflow() || wide.Abs().Cmp(numeric24Limit) >= 0:
		return narrow.HasOverflow() && negative(wide.String()) == negative(narrow.String())
	}
	return wide.String() == narrow.String()
}

// numeric24Limit is 1e18, the first whole number Numeric24 cannot hold.
var numeric24Limit = MustFromString("1e18")

func TestWidthsAgree(t *testing.T) {
	n := soak(100_000)
	if quick() {
		n = 10_000
	}
	r := seeded(43)
	for i := 0; i < n && !t.Failed(); i++ {
		gen := kind24.random
		if i%3 == 1 {
			gen = shortValue
		}
		xs, ys := gen(r), gen(r)
		if r.Intn(10) == 0 {
			xs = "~" + xs // an operand that is already inexact follows the same rules
		}
		x, y := Numeric24MustFromString(xs), Numeric24MustFromString(ys)
		wx, wy := x.Numeric(), y.Numeric()
		if wx.String() != x.String() || wx.Numeric24() != x {
			t.Fatalf("%s does not survive widening and narrowing", x)
		}
		check := func(op string, wide Numeric, narrow Numeric24) {
			t.Helper()
			if !agree(wide, narrow) {
				t.Errorf("%s of %s and %s: Numeric gives %s, Numeric24 gives %s", op, x, y, wide, narrow)
			}
		}
		check("Add", wx.Add(wy), x.Add(y))
		check("Sub", wx.Sub(wy), x.Sub(y))
		check("Mul", wx.Mul(wy), x.Mul(y))
		check("Div", wx.Div(wy), x.Div(y))
		check("Mod", wx.Mod(wy), x.Mod(y))
		wq, wr := wx.DivRem(wy)
		q, rem := x.DivRem(y)
		check("DivRem quotient", wq, q)
		check("DivRem remainder", wr, rem)
		check("Neg", wx.Neg(), x.Neg())
		check("Abs", wx.Abs(), x.Abs())
		check("Min", wx.Min(wy), x.Min(y))
		check("Max", wx.Max(wy), x.Max(y))
		check("Sum", Sum(wx, wy, wx), Numeric24Sum(x, y, x))
		check("Avg", Avg(wx, wy, wy), Numeric24Avg(x, y, y))

		exp := r.Intn(25) - 8
		if r.Intn(20) == 0 {
			exp = r.Intn(4000) - 1000
		}
		check(fmt.Sprintf("Pow(%d)", exp), wx.Pow(exp), x.Pow(exp))

		places := r.Intn(fracDigits + 2)
		mode := RoundMode(r.Intn(int(RoundHalfEven) + 1))
		check(fmt.Sprintf("Round(%d, %v)", places, mode), wx.Round(places, mode), x.Round(places, mode))
		check(fmt.Sprintf("Quantize(%v)", mode), wx.Quantize(wy, mode), x.Quantize(y, mode))

		if wx.Cmp(wy) != x.Cmp(y) || wx.IsEqual(wy) != x.IsEqual(y) || wx.Sign() != x.Sign() {
			t.Errorf("the two types order %s and %s differently", x, y)
		}
		if wx.IsExact() != x.IsExact() || wx.IsZero() != x.IsZero() || wx.IsInteger() != x.IsInteger() {
			t.Errorf("the two types describe %s differently", x)
		}
		if a, b := wx.Float64(), x.Float64(); math.Float64bits(a) != math.Float64bits(b) {
			t.Errorf("Float64 of %s: Numeric gives %v, Numeric24 gives %v", x, a, b)
		}
		wi, wok := wx.Int64()
		ni, nok := x.Int64()
		if wi != ni || wok != nok || wx.Int() != x.Int() {
			t.Errorf("Int64 of %s: Numeric gives %d %v, Numeric24 gives %d %v", x, wi, wok, ni, nok)
		}
		if a, b := wx.StringFixed(places), x.StringFixed(places); a != b {
			t.Errorf("StringFixed(%d) of %s: Numeric gives %s, Numeric24 gives %s", places, x, a, b)
		}
		wb, err1 := wx.MarshalJSON()
		nb, err2 := x.MarshalJSON()
		if err1 != nil || err2 != nil || string(wb) != string(nb) {
			t.Errorf("JSON of %s: Numeric gives %s (%v), Numeric24 gives %s (%v)", x, wb, err1, nb, err2)
		}
	}
}

// An overflow multiplied or divided is still an overflow only when the other
// operand certainly moves it further out. The decision looks at every limb
// of that operand, so this tries one of every size: a single non-zero digit
// in each whole position, exact and inexact, either side of one.
func TestOverflowScaledByEverySize(t *testing.T) {
	t.Run("Numeric24", func(t *testing.T) { testOverflowScaled(t, kind24) })
	t.Run("Numeric", func(t *testing.T) { testOverflowScaled(t, kind32) })
}

func testOverflowScaled[T num[T]](t *testing.T, k kind[T]) {
	t.Helper()
	over := k.must(t, "<1")
	kindOf := func(v T) string {
		switch {
		case v.IsNaN():
			return "NaN"
		case v.HasOverflow():
			return "overflow"
		}
		return "finite"
	}
	check := func(y, wantMul, wantDiv string) {
		t.Helper()
		for _, sign := range []string{"", "-"} {
			v := k.must(t, strings.Replace(y, "#", sign, 1))
			if got := kindOf(over.Mul(v)); got != wantMul {
				t.Errorf("%s: overflow * %s is %s, want %s", k.name, v, got, wantMul)
			}
			if got := kindOf(v.Mul(over)); got != wantMul {
				t.Errorf("%s: %s * overflow is %s, want %s", k.name, v, got, wantMul)
			}
			if got := kindOf(over.Div(v)); got != wantDiv {
				t.Errorf("%s: overflow / %s is %s, want %s", k.name, v, got, wantDiv)
			}
		}
	}
	for zeros := range k.wholeDigits {
		big := "1" + strings.Repeat("0", zeros)
		// At least one: multiplying keeps the overflow out, dividing may not.
		// An exact one leaves it where it is under either.
		check("#"+big, "overflow", map[bool]string{true: "overflow", false: "NaN"}[zeros == 0])
		check("#"+big+".25", "overflow", "NaN")
		if zeros > 0 {
			check("~#"+big+".25", "overflow", "NaN")
			check("~#"+big, "overflow", "NaN")
		}
	}
	// Inexact and near one: its true size is not known well enough for either.
	for _, near := range []string{"~#1", "~#1.25", "~#1.999999999", "~#0.5", "~#0.75", "~#0.999999999999999999999999999999999999"} {
		check(near, "NaN", "NaN")
	}
	check("~#2", "overflow", "NaN")
	for zeros := range fracDigits {
		small := "0." + strings.Repeat("0", zeros)
		// Below one: dividing keeps the overflow out, multiplying may not.
		check("#"+small+"1", "NaN", "overflow")
		check("~#"+small+"1", "NaN", "overflow")
		if zeros < fracDigits-1 {
			check("#"+small+"49", "NaN", "overflow")
			check("~#"+small+"49", "NaN", "overflow")
		}
	}
}
