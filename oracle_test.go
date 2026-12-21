package numeric

import (
	"fmt"
	"math/big"
	"math/rand"
	"strings"
	"testing"
)

// The tests in this file check every arithmetic operation against math/big,
// for both widths, using one generic body. The oracle works on the scaled
// integer: a value v is the integer v * 10^36.

// num is the method set the two types share, which lets one test body drive
// both.
type num[T any] interface {
	Add(T) T
	Sub(T) T
	Mul(T) T
	Div(T) T
	DivRem(T) (T, T)
	Mod(T) T
	Neg() T
	Abs() T
	Pow(int) T
	Round(int, RoundMode) T
	Quantize(T, RoundMode) T
	Cmp(T) int
	IsEqual(T) bool
	IsLessThan(T) bool
	IsLessThanEqual(T) bool
	IsGreaterThan(T) bool
	IsGreaterEqual(T) bool
	IsNegative() bool
	IsPositive() bool
	IsInteger() bool
	Sign() int
	IsZero() bool
	IsNaN() bool
	HasOverflow() bool
	HasUnderflow() bool
	IsTruncated() bool
	IsApproximate() bool
	IsExact() bool
	AsExact() T
	Float64() float64
	Int64() (int64, bool)
	Int() int64
	Min(T) T
	Max(T) T
	String() string
	StringFixed(int) string
}

// kind bundles what the generic tests need to know about one type.
type kind[T num[T]] struct {
	name        string
	wholeDigits int
	parse       func(string) (T, error)
	fromInt     func(int64) T
	fromFloat   func(float64) T
	sum, avg    func(...T) T
	strict      func(string) (T, error)
	strictBytes func([]byte) (T, error)
}

var (
	kind24 = kind[Numeric24]{"Numeric24", 18, Numeric24FromString, Numeric24FromInt, Numeric24FromFloat64, Numeric24Sum, Numeric24Avg, Numeric24Parse, Numeric24ParseBytes}
	kind32 = kind[Numeric]{"Numeric", 36, FromString, FromInt, FromFloat64, Sum, Avg, Parse, ParseBytes}
)

func (k kind[T]) must(t testing.TB, s string) T {
	t.Helper()
	v, err := k.parse(s)
	if err != nil {
		t.Fatalf("%s: parse %q: %v", k.name, s, err)
	}
	return v
}

// limit returns 10^(wholeDigits+36), the first scaled magnitude out of range.
func (k kind[T]) limit() *big.Int {
	return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(k.wholeDigits+fracDigits)), nil)
}

var bigScale = new(big.Int).Exp(big.NewInt(10), big.NewInt(fracDigits), nil)

// scaled converts the text of a finite value to its scaled integer.
func scaled(t testing.TB, s string) *big.Int {
	t.Helper()
	s = strings.TrimLeft(s, "~")
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	whole, frac, _ := strings.Cut(s, ".")
	if len(frac) > fracDigits {
		t.Fatalf("too many decimals in %q", s)
	}
	frac += strings.Repeat("0", fracDigits-len(frac))
	b, ok := new(big.Int).SetString(whole+frac, 10)
	if !ok {
		t.Fatalf("not a number: %q", s)
	}
	if neg {
		b.Neg(b)
	}
	return b
}

// unscaled is the inverse of scaled: the canonical text of a scaled integer.
func unscaled(b *big.Int) string {
	neg := b.Sign() < 0
	s := new(big.Int).Abs(b).String()
	if len(s) <= fracDigits {
		s = strings.Repeat("0", fracDigits-len(s)+1) + s
	}
	whole, frac := s[:len(s)-fracDigits], strings.TrimRight(s[len(s)-fracDigits:], "0")
	out := whole
	if frac != "" {
		out += "." + frac
	}
	if neg {
		out = "-" + out
	}
	return out
}

// random returns the text of a value biased toward the cases that break
// multi-limb arithmetic: runs of nines and zeros, digits on limb boundaries,
// very large and very small magnitudes.
func (k kind[T]) random(r *rand.Rand) string {
	wholeLens := []int{0, 0, 1, 2, 5, 9, 10, 17, 18, 19, 27, 28, 35, 36}
	fracLens := []int{0, 0, 1, 2, 5, 9, 10, 18, 19, 27, 28, 35, 36}
	var sb strings.Builder
	if r.Intn(2) == 0 {
		sb.WriteByte('-')
	}
	wd := wholeLens[r.Intn(len(wholeLens))]
	for wd > k.wholeDigits {
		wd = wholeLens[r.Intn(len(wholeLens))]
	}
	fd := fracLens[r.Intn(len(fracLens))]
	style := r.Intn(5)
	digit := func() byte {
		switch style {
		case 0:
			return '9'
		case 1:
			if r.Intn(5) == 0 {
				return byte('0' + r.Intn(10))
			}
			return '0'
		case 2:
			if r.Intn(5) == 0 {
				return byte('0' + r.Intn(10))
			}
			return '9'
		}
		return byte('0' + r.Intn(10))
	}
	if wd == 0 {
		sb.WriteByte('0')
	}
	for i := range wd {
		c := digit()
		if i == 0 && c == '0' {
			c = '1'
		}
		sb.WriteByte(c)
	}
	if fd > 0 {
		sb.WriteByte('.')
		for range fd {
			sb.WriteByte(digit())
		}
	}
	return sb.String()
}

// expect checks got against an exact scaled result. exact says whether that
// result is the whole truth or was truncated to get it.
func expect[T num[T]](t *testing.T, k kind[T], what string, got T, want *big.Int, exact bool) {
	t.Helper()
	if new(big.Int).Abs(want).Cmp(k.limit()) >= 0 {
		if !got.HasOverflow() {
			t.Errorf("%s %s = %s, want overflow", k.name, what, got)
		} else if (got.Sign() < 0) != (want.Sign() < 0) {
			t.Errorf("%s %s = %s, overflow has the wrong sign", k.name, what, got)
		}
		return
	}
	if got.IsNaN() || got.HasOverflow() {
		t.Errorf("%s %s = %s, want %s", k.name, what, got, unscaled(want))
		return
	}
	wantText := unscaled(want)
	if !exact {
		// An inexact result is written with a leading '~', and an inexact
		// negative that truncated to zero keeps its sign.
		if want.Sign() == 0 {
			if s := got.String(); s != "~0" && s != "~-0" {
				t.Errorf("%s %s = %s, want an inexact zero", k.name, what, s)
			}
			return
		}
		wantText = "~" + wantText
	}
	if s := got.String(); s != wantText {
		t.Errorf("%s %s = %s, want %s", k.name, what, s, wantText)
	}
}

// truncDiv returns a/b truncated toward zero and whether it was exact.
func truncDiv(a, b *big.Int) (*big.Int, bool) {
	q, r := new(big.Int).QuoRem(a, b, new(big.Int))
	return q, r.Sign() == 0
}

func testArithmetic[T num[T]](t *testing.T, k kind[T], iterations int) {
	r := seeded(20261219)
	for i := 0; i < iterations && !t.Failed(); i++ {
		checkArithmetic(t, k, k.random(r), k.random(r))
	}
}

// checkArithmetic checks every binary operation on one pair of finite, exact
// values, given as text.
func checkArithmetic[T num[T]](t *testing.T, k kind[T], xs, ys string) {
	x, y := k.must(t, xs), k.must(t, ys)
	bx, by := scaled(t, xs), scaled(t, ys)
	in := fmt.Sprintf("(%s, %s)", xs, ys)

	expect(t, k, "add"+in, x.Add(y), new(big.Int).Add(bx, by), true)
	expect(t, k, "sub"+in, x.Sub(y), new(big.Int).Sub(bx, by), true)

	prod, exact := truncDiv(new(big.Int).Mul(bx, by), bigScale)
	expect(t, k, "mul"+in, x.Mul(y), prod, exact)

	if c := x.Cmp(y); c != bx.Cmp(by) {
		t.Errorf("%s cmp%s = %d, want %d", k.name, in, c, bx.Cmp(by))
	}
	if x.IsEqual(y) != (bx.Cmp(by) == 0) {
		t.Errorf("%s IsEqual%s = %v", k.name, in, x.IsEqual(y))
	}
	if x.Sign() != bx.Sign() {
		t.Errorf("%s sign(%s) = %d", k.name, xs, x.Sign())
	}
	expect(t, k, "neg("+xs+")", x.Neg(), new(big.Int).Neg(bx), true)
	expect(t, k, "abs("+xs+")", x.Abs(), new(big.Int).Abs(bx), true)

	if by.Sign() == 0 {
		if !x.Div(y).IsNaN() {
			t.Errorf("%s div%s = %s, want NaN", k.name, in, x.Div(y))
		}
		return
	}
	quo, exact := truncDiv(new(big.Int).Mul(bx, bigScale), by)
	expect(t, k, "div"+in, x.Div(y), quo, exact)

	// DivRem: integer quotient and exact remainder.
	iq, ir := new(big.Int).QuoRem(bx, by, new(big.Int))
	q, rem := x.DivRem(y)
	expect(t, k, "divrem.q"+in, q, new(big.Int).Mul(iq, bigScale), true)
	expect(t, k, "divrem.r"+in, rem, ir, true)
	expect(t, k, "mod"+in, x.Mod(y), ir, true)
}

func TestArithmeticAgainstBig(t *testing.T) {
	n := soak(400_000)
	if quick() {
		n = 20_000
	}
	t.Run("Numeric24", func(t *testing.T) { testArithmetic(t, kind24, n) })
	t.Run("Numeric", func(t *testing.T) { testArithmetic(t, kind32, n) })
}

var allModes = []RoundMode{RoundTowards, RoundAway, RoundHalfDown, RoundHalfUp, RoundHalfEven, RoundCeiling, RoundFloor}

// bigRound rounds a/b to an integer under mode, the reference for both Round
// and Quantize.
func bigRound(a, b *big.Int, mode RoundMode) *big.Int {
	q, r := new(big.Int).QuoRem(a, b, new(big.Int))
	if r.Sign() == 0 {
		return q
	}
	neg := (a.Sign() < 0) != (b.Sign() < 0)
	twice := new(big.Int).Abs(r)
	twice.Lsh(twice, 1)
	half := twice.Cmp(new(big.Int).Abs(b))
	odd := q.Bit(0) == 1
	up := false
	switch mode {
	case RoundAway:
		up = true
	case RoundHalfDown:
		up = half > 0
	case RoundHalfUp:
		up = half >= 0
	case RoundHalfEven:
		up = half > 0 || (half == 0 && odd)
	case RoundCeiling:
		up = !neg
	case RoundFloor:
		up = neg
	default:
		// RoundTowards: never up.
	}
	if up {
		if neg {
			q.Sub(q, big.NewInt(1))
		} else {
			q.Add(q, big.NewInt(1))
		}
	}
	return q
}

func testRounding[T num[T]](t *testing.T, k kind[T], iterations int) {
	r := seeded(7)
	for i := 0; i < iterations && !t.Failed(); i++ {
		places := r.Intn(fracDigits+k.wholeDigits+6) - k.wholeDigits - 3
		mode := allModes[r.Intn(len(allModes))]
		checkRounding(t, k, k.random(r), k.random(r), places, mode)
	}
}

// checkRounding checks Round of xs to places, and Quantize of xs to the step
// ys, under mode.
func checkRounding[T num[T]](t *testing.T, k kind[T], xs, ys string, places int, mode RoundMode) {
	x, bx := k.must(t, xs), scaled(t, xs)
	what := fmt.Sprintf("round(%s, %d, %v)", xs, places, mode)
	got := x.Round(places, mode)

	want := new(big.Int).Set(bx)
	if places < fracDigits {
		unit := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(fracDigits-places)), nil)
		want = bigRound(bx, unit, mode)
		want.Mul(want, unit)
	}
	expect(t, k, what, got, want, true)
	if again := got.Round(places, mode); any(again) != any(got) {
		t.Errorf("%s %s = %s, but rounding that again gives %s", k.name, what, got, again)
	}

	y, by := k.must(t, ys), scaled(t, ys)
	what = fmt.Sprintf("quantize(%s, %s, %v)", xs, ys, mode)
	got = x.Quantize(y, mode)
	if by.Sign() == 0 {
		if !got.IsNaN() {
			t.Errorf("%s %s = %s, want NaN", k.name, what, got)
		}
		return
	}
	step := new(big.Int).Abs(by)
	want = bigRound(bx, step, mode)
	want.Mul(want, step)
	expect(t, k, what, got, want, true)
	// A result in range is a multiple of the step and stays put. One that
	// left the range no longer knows which multiple it was.
	if again := got.Quantize(y, mode); !got.HasOverflow() && any(again) != any(got) {
		t.Errorf("%s %s = %s, but quantizing that again gives %s", k.name, what, got, again)
	}
}

func TestRoundingAgainstBig(t *testing.T) {
	n := soak(300_000)
	if quick() {
		n = 20_000
	}
	t.Run("Numeric24", func(t *testing.T) { testRounding(t, kind24, n) })
	t.Run("Numeric", func(t *testing.T) { testRounding(t, kind32, n) })
}

// TestTextRoundTrip checks that every value prints as the canonical text of
// its scaled integer and reads back unchanged.
func testTextRoundTrip[T num[T]](t *testing.T, k kind[T], iterations int) {
	r := seeded(99)
	for i := 0; i < iterations && !t.Failed(); i++ {
		xs := k.random(r)
		x := k.must(t, xs)
		want := unscaled(scaled(t, xs))
		if got := x.String(); got != want {
			t.Errorf("%s String(%s) = %s, want %s", k.name, xs, got, want)
		}
		back := k.must(t, x.String())
		if any(back) != any(x) {
			t.Errorf("%s %s did not round-trip through text", k.name, xs)
		}
	}
}

func TestTextRoundTrip(t *testing.T) {
	t.Run("Numeric24", func(t *testing.T) { testTextRoundTrip(t, kind24, soak(100_000)) })
	t.Run("Numeric", func(t *testing.T) { testTextRoundTrip(t, kind32, soak(100_000)) })
}

// testRoundTruncated rounds values that are known to be truncations of a
// longer true value, and checks the result against the rounding of that true
// value. This is the property the inexact mark is there to protect: the
// digits lost below the last place must still steer the rounding, and where
// they did, the result must still say so.
func testRoundTruncated[T num[T]](t *testing.T, k kind[T], iterations int) {
	r := seeded(41)
	ten := big.NewInt(10)
	pow := func(n int) *big.Int { return new(big.Int).Exp(ten, big.NewInt(int64(n)), nil) }
	for i := 0; i < iterations && !t.Failed(); i++ {
		// The stored fraction: some digits, then a run that ends on a
		// boundary (all zeros, or a five and zeros) more often than not.
		keep := r.Intn(fracDigits + 1)
		frac := make([]byte, fracDigits)
		for j := range frac {
			frac[j] = '0'
			if j < keep {
				frac[j] = byte('0' + r.Intn(10))
			}
		}
		if keep < fracDigits {
			switch r.Intn(4) {
			case 0:
				frac[keep] = '5'
			case 1:
				frac[keep] = byte('0' + r.Intn(10))
			}
		}
		// The digits beyond the last place, at least one of them non-zero.
		extra := 1 + r.Intn(9)
		tail := make([]byte, extra)
		for j := range tail {
			tail[j] = byte('0' + r.Intn(10))
		}
		if strings.Trim(string(tail), "0") == "" {
			tail[r.Intn(extra)] = byte('1' + r.Intn(9))
		}
		whole := "0"
		switch r.Intn(4) {
		case 0:
			whole = fmt.Sprint(r.Intn(1000))
		case 1:
			whole = strings.Repeat("9", k.wholeDigits)
		}
		sign := []string{"", "-"}[r.Intn(2)]
		text := sign + whole + "." + string(frac) + string(tail)

		x := k.must(t, text)
		// The true value as an integer in units of 10^-(36+extra).
		truth, _ := new(big.Int).SetString(sign+whole+string(frac)+string(tail), 10)

		places := keep + r.Intn(5) - 2
		if r.Intn(8) == 0 {
			places = r.Intn(fracDigits+k.wholeDigits+8) - k.wholeDigits - 3
		}
		mode := allModes[r.Intn(len(allModes))]
		got := x.Round(places, mode)
		what := fmt.Sprintf("round(%s, %d, %v)", text, places, mode)

		half := mode == RoundHalfDown || mode == RoundHalfUp || mode == RoundHalfEven
		if places >= fracDigits && half {
			// Whether the lost digits reach half a unit cannot be known: the
			// digits come back as they went in, claiming nothing.
			if got.String() != "~"+x.String() {
				t.Errorf("%s %s = %s, want the digits of %s, approximate", k.name, what, got, x)
			}
			continue
		}
		// Otherwise the result is the true value rounded, and exact. Past
		// the last stored place that means rounding the lost digits at it.
		at := min(places, fracDigits)
		want := bigRound(truth, pow(fracDigits+extra-at), mode)
		want.Mul(want, pow(fracDigits-at))
		expect(t, k, what, got, want, true)
		if strings.HasPrefix(got.String(), "~") {
			t.Errorf("%s %s = %s: a rounded result is exact", k.name, what, got)
		}
		// Rounding is idempotent: a second pass changes nothing.
		if again := got.Round(places, mode); any(again) != any(got) {
			t.Errorf("%s %s = %s, but rounding that again gives %s", k.name, what, got, again)
		}

		// Quantize to the same unit must agree in every respect.
		if places > -k.wholeDigits {
			step := k.must(t, unscaled(pow(fracDigits-places)))
			if q := x.Quantize(step, mode); any(q) != any(got) {
				t.Errorf("%s quantize(%s, %s, %v) = %s, but Round gave %s", k.name, text, step, mode, q, got)
			}
		}
	}
}

func TestRoundTruncatedAgainstBig(t *testing.T) {
	n := soak(200_000)
	if quick() {
		n = 20_000
	}
	t.Run("Numeric24", func(t *testing.T) { testRoundTruncated(t, kind24, n) })
	t.Run("Numeric", func(t *testing.T) { testRoundTruncated(t, kind32, n) })
}

// An interval of possible true values. A nil bound is infinite. It is the
// meaning of each operand in the special-value oracle: an exact value is a
// point, and an overflow is everything from the limit of the range outward.
type interval struct{ lo, hi *big.Rat }

func point(v *big.Rat) interval { return interval{v, v} }

func (a interval) isPoint() bool { return a.lo != nil && a.hi != nil && a.lo.Cmp(a.hi) == 0 }

// mulBound multiplies two bounds, either of which may be infinite with the
// given sign. Numeric24Zero times infinity is zero, as it must be for the bound of a
// product of intervals.
func mulBound(a *big.Rat, aInf int, b *big.Rat, bInf int) (*big.Rat, int) {
	sign := func(v *big.Rat, inf int) int {
		if v == nil {
			return inf
		}
		return v.Sign()
	}
	sa, sb := sign(a, aInf), sign(b, bInf)
	switch {
	case sa == 0 || sb == 0:
		return new(big.Rat), 0
	case a == nil || b == nil:
		return nil, sa * sb
	}
	return new(big.Rat).Mul(a, b), 0
}

func (a interval) add(b interval) interval {
	var r interval
	if a.lo != nil && b.lo != nil {
		r.lo = new(big.Rat).Add(a.lo, b.lo)
	}
	if a.hi != nil && b.hi != nil {
		r.hi = new(big.Rat).Add(a.hi, b.hi)
	}
	return r
}

func (a interval) neg() interval {
	var r interval
	if a.hi != nil {
		r.lo = new(big.Rat).Neg(a.hi)
	}
	if a.lo != nil {
		r.hi = new(big.Rat).Neg(a.lo)
	}
	return r
}

func (a interval) mul(b interval) interval {
	// The extremes of a product lie among the products of the bounds.
	var r interval
	loInf, hiInf := false, false
	first := true
	for _, x := range [2]struct {
		v   *big.Rat
		inf int
	}{{a.lo, -1}, {a.hi, 1}} {
		for _, y := range [2]struct {
			v   *big.Rat
			inf int
		}{{b.lo, -1}, {b.hi, 1}} {
			p, inf := mulBound(x.v, x.inf, y.v, y.inf)
			switch {
			case inf < 0:
				loInf = true
			case inf > 0:
				hiInf = true
			default:
				if first || p.Cmp(r.lo) < 0 {
					r.lo = p
				}
				if first || p.Cmp(r.hi) > 0 {
					r.hi = p
				}
				first = false
			}
		}
	}
	if loInf {
		r.lo = nil
	}
	if hiInf {
		r.hi = nil
	}
	return r
}

// recip returns 1/a for an interval that does not contain zero. The
// reciprocal of an infinite bound is a zero the interval only approaches;
// open reports that.
func (a interval) recip() (r interval, open bool) {
	inv := func(v *big.Rat) *big.Rat {
		if v == nil {
			open = true
			return new(big.Rat)
		}
		return new(big.Rat).Inv(v)
	}
	return interval{inv(a.hi), inv(a.lo)}, open
}

// testSpecialModel checks the rule for special values against what it claims
// to mean. Every operand stands for a set of possible true values, and the
// operation is carried out on the sets. The library must answer with:
//
//   - the value, if only one result is possible;
//   - an overflow, if every possible result is out of range on one side;
//   - NaN otherwise.
//
// So an overflow is never claimed for a result that might be in range, and
// never withheld from one that cannot be.
func testSpecialModel[T num[T]](t *testing.T, k kind[T]) {
	limit := new(big.Rat).SetFrac(k.limit(), bigScale)
	negLimit := new(big.Rat).Neg(limit)
	operands := []string{
		"<1", "-<1", "0", "1", "-1", "2", "-2", "0.5", "-0.5",
		"0.999999999999999999999999999999999999", "1.000000000000000000000000000000000001",
		"0.000000000000000000000000000000000001", "-0.000000000000000000000000000000000001",
		"3", "0.25", "-1000000", k.sub("MAX"), "-" + k.sub("MAX"),
	}
	meaning := func(s string) interval {
		switch s {
		case "<1":
			return interval{limit, nil}
		case "-<1":
			return interval{nil, negLimit}
		}
		return point(new(big.Rat).SetFrac(scaled(t, s), bigScale))
	}
	zero := new(big.Rat)
	ops := []struct {
		name string
		do   func(a, b T) T
		on   func(a, b interval) (r interval, open, undefined bool)
	}{
		{"add", func(a, b T) T { return a.Add(b) }, func(a, b interval) (interval, bool, bool) { return a.add(b), false, false }},
		{"sub", func(a, b T) T { return a.Sub(b) }, func(a, b interval) (interval, bool, bool) { return a.add(b.neg()), false, false }},
		{"mul", func(a, b T) T { return a.Mul(b) }, func(a, b interval) (interval, bool, bool) { return a.mul(b), false, false }},
		{"div", func(a, b T) T { return a.Div(b) }, func(a, b interval) (interval, bool, bool) {
			if b.isPoint() && b.lo.Sign() == 0 {
				return interval{}, false, true
			}
			inv, open := b.recip()
			// Numeric24Zero times a set that only approaches zero is still zero.
			if a.isPoint() && a.lo.Sign() == 0 {
				open = false
			}
			return a.mul(inv), open, false
		}},
	}
	for _, op := range ops {
		for _, as := range operands {
			for _, bs := range operands {
				if !strings.Contains(as+bs, "<") {
					continue // two finite operands are the arithmetic oracle's business
				}
				a, b := k.must(t, as), k.must(t, bs)
				got := op.do(a, b)
				r, open, undefined := op.on(meaning(as), meaning(bs))
				what := fmt.Sprintf("%s %s(%s, %s) = %s", k.name, op.name, as, bs, got)
				switch {
				case undefined:
					if !got.IsNaN() {
						t.Errorf("%s, want NaN: the operation is undefined", what)
					}
				case r.isPoint() && !open:
					// Only zero can come out of an overflow as a single value.
					if r.lo.Cmp(zero) != 0 || got.String() != "0" {
						t.Errorf("%s, want exactly %s", what, r.lo.FloatString(2))
					}
				case r.lo != nil && r.lo.Cmp(limit) >= 0:
					if !got.HasOverflow() || got.Sign() < 0 {
						t.Errorf("%s, want a positive overflow: every possible result is at least the limit", what)
					}
				case r.hi != nil && r.hi.Cmp(negLimit) <= 0:
					if !got.HasOverflow() || got.Sign() > 0 {
						t.Errorf("%s, want a negative overflow: every possible result is at most minus the limit", what)
					}
				default:
					if !got.IsNaN() {
						t.Errorf("%s, want NaN: the result may lie in range (%s to %s)", what, bound(r.lo), bound(r.hi))
					}
				}
			}
		}
	}
}

// testOverflowRounding checks Round and Quantize of an overflow. Rounding is
// monotonic, so of all the values an overflow may stand for, the one at the
// limit of the range rounds closest to zero. If even that lands at or beyond
// the limit every possible result is out of range and the answer must be an
// overflow. Otherwise some result is in range, and it must be NaN.
func testOverflowRounding[T num[T]](t *testing.T, k kind[T]) {
	limit := k.limit()
	check := func(what string, got T, unit *big.Int, mode RoundMode, neg bool) {
		t.Helper()
		edge := new(big.Int).Set(limit)
		if neg {
			edge.Neg(edge)
		}
		nearest := bigRound(edge, unit, mode)
		nearest.Mul(nearest, unit)
		certain := nearest.CmpAbs(limit) >= 0
		stillOver := got.HasOverflow() && (got.Sign() < 0) == neg
		switch {
		case certain && !stillOver:
			t.Errorf("%s %s = %s, want an overflow: no rounding brings it into range", k.name, what, got)
		case !certain && !got.IsNaN():
			t.Errorf("%s %s = %s, want NaN: the value at the limit rounds into range", k.name, what, got)
		}
	}
	for _, in := range []string{"<1", "-<1"} {
		x := k.must(t, in)
		for _, mode := range allModes {
			for places := -k.wholeDigits - 4; places <= fracDigits+2; places++ {
				unit := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(max(fracDigits-places, 0))), nil)
				check(fmt.Sprintf("round(%s, %d, %v)", in, places, mode), x.Round(places, mode), unit, mode, in[0] == '-')
			}
			// Two fifths of the limit leaves it exactly half way between
			// multiples, and a little either side of that just off it.
			tie := new(big.Int).Div(new(big.Int).Mul(limit, big.NewInt(2)), big.NewInt(5))
			for _, step := range []string{
				unscaled(tie), unscaled(new(big.Int).Add(tie, big.NewInt(1))), unscaled(new(big.Int).Sub(tie, big.NewInt(1))),
				"1", "-1", "0.25", "0.000000000000000000000000000000000001", "3", "7", "0.3", "1000", "1024",
				"0.000000000000000000000000000000000007", "999999999999999999", "6", "125", "0.125", "1e17", "3e17", k.sub("MAX"),
			} {
				q := k.must(t, step)
				unit := new(big.Int).Abs(scaled(t, q.String()))
				check(fmt.Sprintf("quantize(%s, %s, %v)", in, step, mode), x.Quantize(q, mode), unit, mode, in[0] == '-')
			}
		}
	}
}

func TestOverflowRoundingModel(t *testing.T) {
	run(t, testOverflowRounding[Numeric24], testOverflowRounding[Numeric])
}

// testSpecialSums applies the same model to Sum, Avg and Pow: the answer for
// operands that include an overflow must be an overflow exactly when every
// value the result could have is out of range on one side.
func testSpecialSums[T num[T]](t *testing.T, k kind[T]) {
	limit := new(big.Rat).SetFrac(k.limit(), bigScale)
	negLimit := new(big.Rat).Neg(limit)
	operands := []string{
		"<1", "-<1", "0", "1", "-1", "2", "-3",
		"0.000000000000000000000000000000000001", "-0.000000000000000000000000000000000001",
		"0.000000000000000000000000000000000002",
		k.sub("MAX"), "-" + k.sub("MAX"),
		// Inexact values: each stands for something less than one unit in
		// the last place further from zero than its digits.
		"~0", "~-0", "~1", "~-1", "~-0.000000000000000000000000000000000001",
	}
	unit := new(big.Rat).SetFrac(big.NewInt(1), bigScale)
	meaning := func(s string) interval {
		switch s {
		case "<1":
			return interval{limit, nil}
		case "-<1":
			return interval{nil, negLimit}
		}
		v := new(big.Rat).SetFrac(scaled(t, s), bigScale)
		switch {
		case !strings.HasPrefix(s, "~"):
			return point(v)
		case strings.Contains(s, "-"):
			return interval{new(big.Rat).Sub(v, unit), v}
		}
		return interval{v, new(big.Rat).Add(v, unit)}
	}
	judge := func(what string, got T, r interval) {
		t.Helper()
		switch {
		case r.lo != nil && r.lo.Cmp(limit) >= 0:
			if !got.HasOverflow() || got.Sign() < 0 {
				t.Errorf("%s %s = %s, want a positive overflow", k.name, what, got)
			}
		case r.hi != nil && r.hi.Cmp(negLimit) <= 0:
			if !got.HasOverflow() || got.Sign() > 0 {
				t.Errorf("%s %s = %s, want a negative overflow", k.name, what, got)
			}
		default:
			if !got.IsNaN() {
				t.Errorf("%s %s = %s, want NaN: the result may lie in range (%s to %s)", k.name, what, got, bound(r.lo), bound(r.hi))
			}
		}
	}
	scale := func(r interval, by *big.Rat) interval {
		if r.lo != nil {
			r.lo = new(big.Rat).Mul(r.lo, by)
		}
		if r.hi != nil {
			r.hi = new(big.Rat).Mul(r.hi, by)
		}
		return r
	}
	try := func(in []string) {
		if !strings.Contains(strings.Join(in, " "), "<") {
			return
		}
		vals := make([]T, len(in))
		total := point(new(big.Rat))
		for i, s := range in {
			vals[i] = k.must(t, s)
			total = total.add(meaning(s))
		}
		judge(fmt.Sprintf("Sum(%v)", in), k.sum(vals...), total)
		judge(fmt.Sprintf("Avg(%v)", in), k.avg(vals...), scale(total, big.NewRat(1, int64(len(in)))))
	}
	for _, as := range operands {
		for _, bs := range operands {
			try([]string{as, bs})
			for _, cs := range operands {
				try([]string{as, bs, cs})
				// Four and five values, in order, are enough for two or
				// three inexact values to pull against an overflow at once.
				for _, ds := range operands {
					if cs > ds || bs > cs {
						continue
					}
					try([]string{as, bs, cs, ds})
					try([]string{as, bs, cs, ds, "~-0"})
					try([]string{as, bs, cs, ds, "~0"})
				}
			}
		}
	}
	for _, in := range []string{"<1", "-<1"} {
		x := k.must(t, in)
		// A huge exponent, even and odd, of either sign: 2^62 where an int has
		// 64 bits and 2^30 where it has 32.
		const huge = int(^uint(0)>>2) + 1
		for _, e := range []int{-huge, -3, -2, -1, 1, 2, 3, 4, huge - 1, huge} {
			got := x.Pow(e)
			what := fmt.Sprintf("%s Pow(%s, %d) = %s", k.name, in, e, got)
			switch {
			case e < 0:
				// The reciprocal of something huge: small, but not known.
				if !got.IsNaN() {
					t.Errorf("%s, want NaN: the result is in range and unknown", what)
				}
			case !got.HasOverflow() || (got.Sign() < 0) != (in[0] == '-' && e&1 != 0):
				t.Errorf("%s, want an overflow of the sign the true power has", what)
			}
		}
	}
}

func TestSpecialSumModel(t *testing.T) {
	run(t, testSpecialSums[Numeric24], testSpecialSums[Numeric])
}

func bound(v *big.Rat) string {
	if v == nil {
		return "unbounded"
	}
	return v.FloatString(3)
}

func TestSpecialValueModel(t *testing.T) {
	run(t, testSpecialModel[Numeric24], testSpecialModel[Numeric])
}

// testInexactRounding checks Round and Quantize of an inexact value against
// what the mark means. An inexact value stands for something strictly between
// its stored digits and one unit in the last place further from zero.
// Rounding is a step function, and across that one unit it can change only in
// the middle, where a half-way point between two multiples may fall. So the
// values a quarter and three quarters of the way across say everything there
// is to know: if they round alike that multiple is the answer, exact, and if
// they do not the answer cannot be known: the stored digits are rounded, which
// gives one of the two, and the result is marked approximate.
func testInexactRounding[T num[T]](t *testing.T, k kind[T]) {
	limit := k.limit()
	four := big.NewInt(4)
	undecided := 0
	check := func(what string, x, got T, unit *big.Int, mode RoundMode) {
		t.Helper()
		neg := strings.Contains(x.String(), "-")
		across := func(quarters int64) *big.Int {
			v := new(big.Int).Abs(scaled(t, x.String()))
			v.Mul(v, four).Add(v, big.NewInt(quarters))
			if neg {
				v.Neg(v)
			}
			return bigRound(v, new(big.Int).Mul(unit, four), mode)
		}
		near, far := across(1), across(3)
		if near.Cmp(far) != 0 {
			undecided++
			digits := across(0)
			digits.Mul(digits, unit)
			want := "~~" + unscaled(digits)
			if digits.Sign() == 0 && neg {
				want = "~~-0"
			}
			if digits.CmpAbs(limit) >= 0 {
				if !got.HasOverflow() || !got.HasUnderflow() {
					t.Errorf("%s %s = %s, want an overflow that claims nothing", k.name, what, got)
				}
			} else if got.String() != want {
				t.Errorf("%s %s = %s, want %s: it rounds to %s or %s multiples and nothing says which", k.name, what, got, want, near, far)
			}
			return
		}
		want := near.Mul(near, unit)
		if want.CmpAbs(limit) >= 0 {
			if !got.HasOverflow() || (got.Sign() < 0) != neg {
				t.Errorf("%s %s = %s, want an overflow", k.name, what, got)
			}
			return
		}
		if got.String() != unscaled(want) {
			t.Errorf("%s %s = %s, want %s", k.name, what, got, unscaled(want))
		}
	}
	r := seeded(61)
	random := soak(400)
	steps := make([]string, 0, 18+random)
	steps = append(steps,
		"0.000000000000000000000000000000000001", "0.000000000000000000000000000000000002",
		"0.000000000000000000000000000000000003", "0.000000000000000000000000000000000005",
		"0.000000000000000000000000000000000007", "0.000000000000000000000000000000000009",
		"0.00000000000000000000000000000000001", "0.000000000000000000000000000000000011",
		"0.000000000000000000000000001000000001", "0.3", "0.7", "0.25", "1", "3", "7", "1000000007",
		"0.333333333333333333333333333333333333", "999999999.999999999999999999999999999999999999",
	)
	for range random {
		steps = append(steps, unscaled(new(big.Int).Add(new(big.Int).Rand(r, big.NewInt(1_000_000)), big.NewInt(1))))
	}
	for _, step := range steps {
		q := k.must(t, step)
		unit := scaled(t, step)
		// Remainders around nothing, the half-way point and a whole step.
		half := new(big.Int).Rsh(unit, 1)
		for _, rem := range []int64{0, 1, 2, -2, -1} {
			for _, base := range []*big.Int{new(big.Int), half, unit} {
				for _, count := range []int64{0, 1, 2, r.Int63n(1_000_000), -1} {
					stored := new(big.Int).Add(base, big.NewInt(rem))
					if count < 0 {
						// Near the top of the range.
						top := new(big.Int).Div(limit, unit)
						stored.Add(stored, top.Mul(top.Sub(top, big.NewInt(2)), unit))
					} else {
						stored.Add(stored, new(big.Int).Mul(unit, big.NewInt(count)))
					}
					if stored.Sign() < 0 || stored.Cmp(limit) >= 0 {
						continue
					}
					for _, sign := range []string{"~", "~-"} {
						x := k.must(t, sign+unscaled(stored))
						for _, mode := range allModes {
							check(fmt.Sprintf("quantize(%s, %s, %v)", x, step, mode), x, x.Quantize(q, mode), unit, mode)
						}
					}
				}
			}
		}
	}
	// Round is Quantize by a power of ten, down to the last place.
	for range soak(4_000) {
		x := k.must(t, "~"+strings.TrimPrefix(k.random(r), "~"))
		places := r.Intn(k.wholeDigits+fracDigits+2) - k.wholeDigits
		unit := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(fracDigits-places)), nil)
		for _, mode := range allModes {
			check(fmt.Sprintf("round(%s, %d, %v)", x, places, mode), x, x.Round(places, mode), unit, mode)
		}
	}
	if undecided == 0 {
		t.Errorf("%s: no case was undecided, so the test did not reach what it is for", k.name)
	}
}

func TestInexactRoundingModel(t *testing.T) {
	run(t, testInexactRounding[Numeric24], testInexactRounding[Numeric])
}
