package dec36

import (
	"fmt"
	"math"
	"math/big"
	"math/rand"
	"slices"
	"strings"
	"testing"
)

// bigPow returns the scaled true value of x^e truncated toward zero, and
// whether that truncation was exact. ok is false when the power is undefined.
func bigPow(bx *big.Int, e int) (want *big.Int, exact, ok bool) {
	if e == 0 {
		return new(big.Int).Set(bigScale), true, true
	}
	n := e
	if n < 0 {
		n = -n
	}
	// x^n = bx^n / scale^n, so scaled it is bx^n / scale^(n-1).
	p := new(big.Int).Exp(bx, big.NewInt(int64(n)), nil)
	if e > 0 {
		den := new(big.Int).Exp(bigScale, big.NewInt(int64(n-1)), nil)
		want, exact = truncDiv(p, den)
		return want, exact, true
	}
	if bx.Sign() == 0 {
		return nil, false, false
	}
	// 1/x^n scaled is scale^(n+1) / bx^n.
	num := new(big.Int).Exp(bigScale, big.NewInt(int64(n+1)), nil)
	want, exact = truncDiv(num, p)
	return want, exact, true
}

// checkPow checks x^e against math/big. mayGiveUp allows NaN, for runs that
// lower the working precision on purpose; a result that is not NaN must
// always be right.
func checkPow[T num[T]](t *testing.T, k kind[T], xs string, e int, mayGiveUp bool) {
	t.Helper()
	x, bx := k.must(t, xs), scaled(t, xs)
	got := x.Pow(e)
	what := fmt.Sprintf("pow(%s, %d)", xs, e)
	want, exact, ok := bigPow(bx, e)
	if !ok {
		if !got.IsNaN() {
			t.Errorf("%s %s = %s, want NaN", k.name, what, got)
		}
		return
	}
	if got.IsNaN() {
		if !mayGiveUp {
			t.Errorf("%s %s = NaN, want %s", k.name, what, unscaled(want))
		}
		return
	}
	// An inexact zero keeps the sign of the true value, which truncDiv has
	// lost: check it here.
	if !exact && want.Sign() == 0 && new(big.Int).Abs(want).Cmp(k.limit()) < 0 {
		wantText := "~0"
		if bx.Sign() < 0 && e%2 != 0 {
			wantText = "~-0"
		}
		if got.String() != wantText {
			t.Errorf("%s %s = %s, want %s", k.name, what, got, wantText)
		}
		return
	}
	expect(t, k, what, got, want, exact)
}

// powBase returns a base for a power test. Most are close to one, where large
// exponents stay in range; the rest are general values.
func (k kind[T]) powBase(t testing.TB, r *rand.Rand) string {
	switch r.Intn(6) {
	case 0:
		return k.random(r)
	case 1:
		// A small whole number, perhaps with a few decimals.
		s := fmt.Sprint(r.Intn(40) - 20)
		if r.Intn(2) == 0 {
			s += "." + fmt.Sprint(r.Intn(1000))
		}
		return s
	case 2:
		// A tiny value.
		return strings.TrimPrefix(fmt.Sprintf("%s0.%s%d", []string{"", "-"}[r.Intn(2)], strings.Repeat("0", r.Intn(30)), 1+r.Intn(999)), "+")
	}
	// 1 plus or minus a little, at a random decimal position.
	sign := []string{"", "-"}[r.Intn(2)]
	places := 1 + r.Intn(fracDigits)
	digits := fmt.Sprint(1 + r.Intn(9999))
	if len(digits) > places {
		digits = digits[:places]
	}
	frac := strings.Repeat("0", places-len(digits)) + digits
	if r.Intn(2) == 0 {
		return sign + "1." + frac
	}
	// Just below one: 0.999...
	b := new(big.Int).Sub(bigScale, scaled(t, "0."+frac))
	return sign + unscaled(b)
}

func testPow[T num[T]](t *testing.T, k kind[T], iterations int, mayGiveUp bool) {
	r := seeded(31)
	for i := 0; i < iterations && !t.Failed(); i++ {
		xs := k.powBase(t, r)
		var e int
		switch r.Intn(10) {
		case 0:
			e = r.Intn(2001) - 1000
		case 1, 2:
			e = r.Intn(201) - 100
		default:
			e = r.Intn(41) - 20
		}
		checkPow(t, k, xs, e, mayGiveUp)
	}
}

func TestPowAgainstBig(t *testing.T) {
	n := soak(60_000)
	if quick() {
		n = 4_000
	}
	t.Run("N192", func(t *testing.T) { testPow(t, kind192, n, false) })
	t.Run("Numeric", func(t *testing.T) { testPow(t, kind256, n, false) })
}

// TestPowPrecisionSteps lowers the working precision so that the later steps,
// and the final refusal, are exercised. Whatever the precision, an answer
// that is given must be the right one.
func TestPowPrecisionSteps(t *testing.T) {
	saved := powFracSteps
	defer func() { powFracSteps = saved }()

	n := soak(20_000)
	if quick() {
		n = 2_000
	}
	for _, steps := range [][]int{{4}, {4, 5}, {5, 6, 7}, {4, 6, 9, 14, 22, wideMaxFrac}, {wideMaxFrac}} {
		powFracSteps = steps
		// A full ladder ending at the maximum must never give up.
		mayGiveUp := steps[len(steps)-1] != wideMaxFrac
		t.Run(fmt.Sprint(steps), func(t *testing.T) {
			testPow(t, kind192, n, mayGiveUp)
			testPow(t, kind256, n, mayGiveUp)
		})
	}

	// With four fraction limbs there are no guard digits at all, so an
	// inexact power can only be given when the bounds happen to agree.
	powFracSteps = []int{4}
	gaveUp := 0
	r := seeded(5)
	for range 2000 {
		if kind192.must(t, kind192.powBase(t, r)).Pow(7).IsNaN() {
			gaveUp++
		}
	}
	if gaveUp == 0 {
		t.Error("no power was refused without guard digits: the give-up path is not being reached")
	}
}

func testPowSpecial[T num[T]](t *testing.T, k kind[T]) {
	tests := []struct {
		in   string
		exp  int
		want string
	}{
		{"2", 10, "1024"},
		{"-2", 3, "-8"},
		{"-2", 4, "16"},
		{"1.5", 2, "2.25"},
		{"2", -1, "0.5"},
		{"2", -2, "0.25"},
		{"-2", -3, "-0.125"},
		{"3", -1, "~0.333333333333333333333333333333333333"},
		{"-3", -1, "~-0.333333333333333333333333333333333333"},
		{"10", -36, "0.000000000000000000000000000000000001"},
		{"10", -37, "~0"},
		{"-10", -37, "~-0"},
		{"-10", -38, "~0"},
		{"0.1", 36, "0.000000000000000000000000000000000001"},
		{"0.1", 37, "~0"},
		{"-0.1", 37, "~-0"},
		{"0.000000000000000001", 2, "0.000000000000000000000000000000000001"},
		{"0.000000000000000001", 3, "~0"},
		{"1", math.MaxInt, "1"},
		{"1", math.MinInt, "1"},
		{"-1", math.MaxInt, "-1"},
		{"-1", math.MinInt, "1"},
		{"-1", math.MinInt + 1, "-1"},
		{"2", math.MaxInt, "<MAX"},
		{"-2", math.MaxInt, "-<MAX"},
		{"2", math.MinInt, "~0"},
		{"-2", math.MinInt + 1, "~-0"},
		{"0.5", math.MaxInt, "~0"},
		{"0.5", math.MinInt, "<MAX"},
		// (1 ± 1e-36)^n with n = 2^63-1 is 1 ± n*1e-36 + n(n-1)/2 * 1e-72 ...,
		// which is 1 ± 9.223372036854775807e-18 + 4.25e-35. Far too large an
		// exponent for math/big to confirm, but easy to work out by hand.
		{"0.999999999999999999999999999999999999", math.MaxInt, "~0.999999999999999990776627963145224235"},
		{"1.000000000000000000000000000000000001", math.MaxInt, "~1.000000000000000009223372036854775849"},
		{"1.000000000000000000000000000000000001", math.MinInt, "~0.999999999999999990776627963145224234"},

		// N192Zero exponent.
		{"0", 0, "1"},
		{"123.456", 0, "1"},
		{"<1", 0, "1"},
		{"-<1", 0, "1"},
		{"~5", 0, "1"},
		{"~0", 0, "1"},
		{"~<1", 0, "~~1"}, // it may stand for no number at all
		{"~-<1", 0, "~~1"},
		{"NaN", 0, "NaN"},

		// N192Zero base.
		{"0", 5, "0"},
		{"0", -5, "NaN"},
		{"~0", 3, "~0"},
		{"~-0", 3, "~-0"},
		{"~-0", 2, "~0"},
		{"~0", -1, "NaN"},

		// Overflow and taint.
		{"<1", 2, "<MAX"},
		{"-<1", 2, "<MAX"},
		{"-<1", 3, "-<MAX"},
		{"~<1", 3, "~<MAX"},
		{"<1", -1, "NaN"},
		{"NaN", 3, "NaN"},
		{"~2", 3, "~~8"}, // a power of a value that is not exact is approximate
		{"~2", -1, "~~0.5"},
		{"~-2", 3, "~~-8"},
		{"~2", 2, "~~4"},
		{"~2", 1, "~2"}, // the first power is the value itself
		{"~~2", 1, "~~2"},
		{"~~2", 0, "~~1"},
		{"~~-2", 0, "~~1"},
		{"~~0", 0, "~~1"},
		{"~2", 0, "1"},
		{"~0", 0, "1"},
		{"MAX", 1, "MAX"},
		{"MAX", 2, "<MAX"},
		{"-MAX", 3, "-<MAX"},
		{"MAX", -1, "~0." + strings.Repeat("0", k.wholeDigits-1) + "1"},
	}
	for _, tc := range tests {
		if (tc.exp == math.MaxInt || tc.exp == math.MinInt) && strings.Contains(tc.in, "9999999999") != strings.Contains(tc.in, "0000000001") && math.MaxInt != math.MaxInt64 {
			continue // these expectations were worked out for a 64-bit int
		}
		got := k.must(t, k.sub(tc.in)).Pow(tc.exp)
		if got.String() != k.sub(tc.want) {
			t.Errorf("%s Pow(%s, %d) = %s, want %s", k.name, tc.in, tc.exp, got, k.sub(tc.want))
		}
	}

	// The largest power of ten in range, and the first out of it.
	ten := k.must(t, "10")
	if got := ten.Pow(k.wholeDigits - 1).String(); got != "1"+strings.Repeat("0", k.wholeDigits-1) {
		t.Errorf("%s 10^%d = %s", k.name, k.wholeDigits-1, got)
	}
	if got := ten.Pow(k.wholeDigits); !got.HasOverflow() {
		t.Errorf("%s 10^%d = %s, want overflow", k.name, k.wholeDigits, got)
	}
	// The reciprocal of the smallest value is the first power of ten out of
	// range for Numeric and far out of range for N192.
	tiny := k.must(t, "0.000000000000000000000000000000000001")
	if got := tiny.Pow(-1); !got.HasOverflow() {
		t.Errorf("%s (1e-36)^-1 = %s, want overflow", k.name, got)
	}
}

func TestPowSpecial(t *testing.T) { run(t, testPowSpecial[N192], testPowSpecial[Numeric]) }

// TestPowIsNotRepeatedMultiplication pins the property that distinguishes Pow
// from a loop of Mul: one truncation, not one per step.
func TestPowIsNotRepeatedMultiplication(t *testing.T) {
	x := N192MustFromString("1.000000000000000000000000000000000001")
	loop := N192FromInt(1)
	for range 1000 {
		loop = loop.Mul(x)
	}
	pow := x.Pow(1000)
	want, _, _ := bigPow(scaled(t, x.String()), 1000)
	if got := strings.TrimPrefix(pow.String(), "~"); got != unscaled(want) {
		t.Errorf("Pow = %s, want %s", got, unscaled(want))
	}
	if loop.IsEqual(pow) {
		t.Log("the loop happened to agree for this input")
	}

	third := N192FromInt(1).Div(N192FromInt(3)).Round(36, RoundTowards)
	loop = N192FromInt(1)
	for range 30 {
		loop = loop.Mul(third)
	}
	if pow := third.Pow(30); loop.IsEqual(pow) {
		// (1/3)^30 is about 4.9e-15: repeated truncation loses the low digits.
		t.Errorf("Pow(1/3, 30) = %s equals the repeated product; expected the product to have drifted", pow)
	}
}

// TestWideArithmetic checks the wide multiply and divide directly.
func TestWideArithmetic(t *testing.T) {
	r := seeded(77)
	radixBig := big.NewInt(radix)
	toBig := func(x []uint32) *big.Int {
		b := new(big.Int)
		for _, d := range x {
			b.Mul(b, radixBig).Add(b, big.NewInt(int64(d)))
		}
		return b
	}
	fill := func(x []uint32) {
		clear(x)
		// A random span of non-zero limbs, with extreme digits favoured.
		lo := r.Intn(len(x))
		hi := lo + r.Intn(len(x)-lo)
		for i := lo; i <= hi; i++ {
			switch r.Intn(4) {
			case 0:
				x[i] = maxLimb
			case 1:
				x[i] = uint32(r.Intn(3))
			default:
				x[i] = uint32(r.Intn(radix))
			}
		}
	}
	for i := 0; i < soak(40_000) && !t.Failed(); i++ {
		w := 1 + r.Intn(wideMax)
		frac := r.Intn(w)
		x, y, z := make([]uint32, w), make([]uint32, w), make([]uint32, w)
		fill(x)
		fill(y)

		over, inexact := mulWide(z, x, y, frac)
		prod := new(big.Int).Mul(toBig(x), toBig(y))
		scale := new(big.Int).Exp(radixBig, big.NewInt(int64(frac)), nil)
		q, rem := new(big.Int).QuoRem(prod, scale, new(big.Int))
		capacity := new(big.Int).Exp(radixBig, big.NewInt(int64(w)), nil)
		wantOver := q.Cmp(capacity) >= 0
		if over != wantOver || inexact != (rem.Sign() != 0) {
			t.Fatalf("mulWide(%v, %v, %d): over %v inexact %v, want %v %v", x, y, frac, over, inexact, wantOver, rem.Sign() != 0)
		}
		if !over && toBig(z).Cmp(q) != 0 {
			t.Fatalf("mulWide(%v, %v, %d) = %v, want %s", x, y, frac, z, q)
		}

		// Division: u may be longer or shorter than v.
		u, v := make([]uint32, w), make([]uint32, 1+r.Intn(wideMax))
		fill(u)
		fill(v)
		if isZeroMag(v) {
			v[len(v)-1] = 1
		}
		qq := make([]uint32, w)
		hasRem := divWide(qq, u, v)
		wantQ, wantR := new(big.Int).QuoRem(toBig(u), toBig(v), new(big.Int))
		if toBig(qq).Cmp(wantQ) != 0 || hasRem != (wantR.Sign() != 0) {
			t.Fatalf("divWide(%v, %v) = %v rem %v, want %s rem %v", u, v, qq, hasRem, wantQ, wantR.Sign() != 0)
		}
	}
}

func testSumAvg[T num[T]](t *testing.T, k kind[T], iterations int) {
	r := seeded(13)
	for i := 0; i < iterations && !t.Failed(); i++ {
		count := 1 + r.Intn(12)
		if r.Intn(20) == 0 {
			count = 1 + r.Intn(300)
		}
		vals := make([]T, count)
		texts := make([]string, count)
		total := new(big.Int)
		same := r.Intn(8) == 0 // many copies of one extreme value
		for j := range vals {
			texts[j] = k.random(r)
			if same {
				texts[j] = k.sub("MAX")
				if r.Intn(4) == 0 {
					texts[j] = "-" + texts[j]
				}
			}
			vals[j] = k.must(t, texts[j])
			total.Add(total, scaled(t, texts[j]))
		}
		in := strings.Join(texts, ", ")
		sum := k.sum(vals...)
		expect(t, k, "sum("+in+")", sum, total, true)

		mean, exact := truncDiv(total, big.NewInt(int64(count)))
		got := k.avg(vals...)
		if !exact && mean.Sign() == 0 {
			// The sign of an inexact zero mean is the sign of the total.
			want := "~0"
			if total.Sign() < 0 {
				want = "~-0"
			}
			if got.String() != want {
				t.Errorf("%s avg(%s) = %s, want %s", k.name, in, got, want)
			}
			continue
		}
		expect(t, k, "avg("+in+")", got, mean, exact)

		// Neither depends on the order of the values.
		slices.Reverse(vals)
		if any(k.sum(vals...)) != any(sum) || any(k.avg(vals...)) != any(got) {
			t.Errorf("%s sum or avg of (%s) depends on order", k.name, in)
		}
	}
}

func TestSumAvgAgainstBig(t *testing.T) {
	n := soak(60_000)
	if quick() {
		n = 5_000
	}
	t.Run("N192", func(t *testing.T) { testSumAvg(t, kind192, n) })
	t.Run("Numeric", func(t *testing.T) { testSumAvg(t, kind256, n) })
}

func testSumAvgSpecial[T num[T]](t *testing.T, k kind[T]) {
	p := func(in ...string) []T {
		out := make([]T, len(in))
		for i, s := range in {
			out[i] = k.must(t, k.sub(s))
		}
		return out
	}
	tests := []struct {
		in       []string
		sum, avg string
	}{
		{nil, "0", "NaN"},
		{[]string{"5"}, "5", "5"},
		{[]string{"1", "2"}, "3", "1.5"},
		{[]string{"1", "2", "2"}, "5", "~1.666666666666666666666666666666666666"},
		{[]string{"-1", "-2", "-2"}, "-5", "~-1.666666666666666666666666666666666666"},
		{[]string{"1", "-1"}, "0", "0"},
		{[]string{"-0.000000000000000000000000000000000001", "0"}, "-0.000000000000000000000000000000000001", "~-0"},

		// The total leaves the range; the mean does not.
		{[]string{"MAX", "MAX"}, "<MAX", "MAX"},
		{[]string{"MAX", "MAX", "MAX"}, "<MAX", "MAX"},
		{[]string{"-MAX", "-MAX"}, "-<MAX", "-MAX"},
		{[]string{"MAX", "1", "-1"}, "MAX", strings.Repeat("3", k.wholeDigits) + "." + strings.Repeat("3", 36)},
		{[]string{"MAX", "MAX", "-MAX"}, "MAX", strings.Repeat("3", k.wholeDigits) + "." + strings.Repeat("3", 36)},

		// Special values.
		{[]string{"1", "NaN"}, "NaN", "NaN"},
		{[]string{"<1", "NaN"}, "NaN", "NaN"},
		{[]string{"<1"}, "<MAX", "<MAX"},
		{[]string{"-<1"}, "-<MAX", "-<MAX"},
		{[]string{"<1", "1"}, "<MAX", "NaN"},
		{[]string{"-<1", "1", "2"}, "NaN", "NaN"}, // pulled back toward zero
		{[]string{"-<1", "1", "-2"}, "-<MAX", "NaN"},
		{[]string{"-<1", "1", "-1"}, "-<MAX", "NaN"},
		{[]string{"<1", "1", "-1", "~-0"}, "NaN", "NaN"},
		{[]string{"<1", "1", "-1", "~0"}, "~<MAX", "NaN"},
		{[]string{"<1", "-1"}, "NaN", "NaN"},
		// Two overflows are two limits out: no finite value brings them back.
		{[]string{"<1", "<1", "-1"}, "<MAX", "NaN"},
		{[]string{"<1", "-MAX", "<1"}, "<MAX", "NaN"},
		{[]string{"-<1", "MAX", "-<1"}, "-<MAX", "NaN"},
		{[]string{"<1", "-MAX", "<1", "-MAX"}, "NaN", "NaN"},
		{[]string{"<1", "-MAX", "<1", "-0.000000000000000000000000000000000001"}, "<MAX", "NaN"},
		{[]string{"<1", "-MAX", "<1", "-0.000000000000000000000000000000000001", "~-0"}, "NaN", "NaN"},
		{[]string{"<1", "-MAX", "<1", "-0.000000000000000000000000000000000001", "~0"}, "~<MAX", "NaN"},
		{[]string{"<1", "0"}, "<MAX", "NaN"},
		{[]string{"<1", "-<1"}, "NaN", "NaN"},
		{[]string{"<1", "<1"}, "<MAX", "<MAX"},
		{[]string{"-<1", "-<1", "~-<1"}, "~-<MAX", "~-<MAX"},
		{[]string{"~-0"}, "~-0", "~-0"},
		{[]string{"~-0", "~-0"}, "~~-0", "~~-0"},
		{[]string{"~-0", "1", "-1"}, "~-0", "~-0"},
		{[]string{"~0", "~-0"}, "~~0", "~~0"},
		// One truncated value among exact ones: the true total, cut short.
		{[]string{"3", "~-1"}, "~1." + strings.Repeat("9", 36), "~0." + strings.Repeat("9", 36)},
		{[]string{"~1", "2", "4"}, "~7", "~2." + strings.Repeat("3", 36)},
		{[]string{"~1", "~2"}, "~~3", "~~1.5"},
		{[]string{"~~1", "2"}, "~~3", "~~1.5"},
		{[]string{"~-1", "1"}, "~-0", "~-0"},
		{[]string{"~1", "2"}, "~3", "~1.5"},
		{[]string{"~1", "-1"}, "~0", "~0"},
		{[]string{"~<1"}, "~<MAX", "~<MAX"},
	}
	for _, tc := range tests {
		vals := p(tc.in...)
		if got := k.sum(vals...).String(); got != k.sub(tc.sum) {
			t.Errorf("%s Sum(%v) = %s, want %s", k.name, tc.in, got, k.sub(tc.sum))
		}
		if got := k.avg(vals...).String(); got != k.sub(tc.avg) {
			t.Errorf("%s Avg(%v) = %s, want %s", k.name, tc.in, got, k.sub(tc.avg))
		}
	}
}

func TestSumAvgSpecial(t *testing.T) {
	run(t, testSumAvgSpecial[N192], testSumAvgSpecial[Numeric])
}

// powTry is normally reached only after powNative has given up, so its exact
// path is exercised here directly: at every working precision, a power that
// is exact comes back exact.
func TestPowTryExact(t *testing.T) {
	for _, frac := range []int{4, 8, 12, 20, wideMaxFrac} {
		for _, tc := range []struct {
			base string
			exp  uint64
			want string
		}{
			{"2", 10, "1024"},
			{"1.5", 3, "3.375"},
			{"0.1", 36, "0.000000000000000000000000000000000001"},
			{"10", 17, "100000000000000000"},
		} {
			x := N192MustFromString(tc.base).limbs()
			var zl f192
			work := make([]uint32, 5*(wideWhole+frac))
			st := powTry(zl[:], x[:], tc.exp, false, frac, work)
			z := zl.pack()
			if st != powExact {
				t.Errorf("powTry(%s^%d) at %d limbs: status %d, want exact", tc.base, tc.exp, frac, st)
				continue
			}
			if z.String() != tc.want {
				t.Errorf("powTry(%s^%d) at %d limbs = %s, want %s", tc.base, tc.exp, frac, z, tc.want)
			}
		}
	}
}

// A carry out of the type's limbs has to ripple through guard limbs that are
// full, which takes more values than a test can add: start from full ones.
func TestWideSumCarryRipple(t *testing.T) {
	var acc wideSum
	guard := len(acc.pos) - len(f256{})
	for i := 1; i < len(acc.pos); i++ {
		acc.pos[i] = maxLimb
	}
	one := MustFromString("0.000000000000000000000000000000000001").limbs()
	acc.add(one[:])
	if acc.pos[0] != 1 {
		t.Fatalf("carry did not reach the top limb: %v", acc.pos)
	}
	for i := 1; i < len(acc.pos); i++ {
		if acc.pos[i] != 0 {
			t.Fatalf("limb %d (guard limbs end at %d) was not cleared by the carry: %v", i, guard, acc.pos)
		}
	}
	var zl f256
	acc.sum(zl[:])
	z := zl.pack()
	if !z.HasOverflow() || z.Sign() < 0 {
		t.Errorf("a total far beyond the range = %s, want a positive overflow", z)
	}
}

// If 0 < p < 1, then 1/p has no finite upper bound. Retry with
// more precision instead of attempting to divide by the lower bound.
func TestPowerReciprocalOpenBound(t *testing.T) {
	var lo, hi, q, r [wideWhole + fracLimbs]uint32
	hi[wideWhole-1] = 1
	var z f256
	if st := powRecip(z[:], lo[:], hi[:], q[:], r[:], false); st != powUnsure {
		t.Errorf("open reciprocal bound: status %d", st)
	}
}
