package n128_test

import (
	"math/big"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/nehemming/numeric/n128"
)

// This type has no arithmetic of its own: each operation is done at 36
// decimal places and cut short at the eighteenth. The tests here do not
// take that on trust. They check every operation against exact arithmetic
// on rationals, which knows nothing of how the result was reached.

// cases returns how many generated cases to run in place of n: a tenth in
// short mode and under the race detector, which finds nothing more in the
// rest, and NUMERIC_SOAK times as many when that is set.
func cases(n int) int {
	if v, err := strconv.Atoi(os.Getenv("NUMERIC_SOAK")); err == nil && v > 0 {
		n *= v
	}
	if testing.Short() || raceEnabled {
		n = max(n/10, 1)
	}
	return n
}

var (
	modes = []n128.RoundMode{
		n128.RoundTowards, n128.RoundAway, n128.RoundHalfDown, n128.RoundHalfUp,
		n128.RoundHalfEven, n128.RoundCeiling, n128.RoundFloor,
	}
)

func pow10(n int) *big.Int { return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil) }

// rat returns the value of an exact n as a rational.
func rat(t testing.TB, n n128.Numeric) *big.Rat {
	t.Helper()
	r, ok := new(big.Rat).SetString(strings.TrimLeft(n.String(), "~"))
	if !ok || n.IsNaN() || n.HasOverflow() {
		t.Fatalf("%s is not a number", n)
	}
	return r
}

// units returns r in units of the last place, cut short toward zero, and
// whether that dropped anything.
func units(r *big.Rat) (*big.Int, bool) {
	scaled := new(big.Rat).Mul(r, new(big.Rat).SetInt(pow10(18)))
	q := new(big.Int).Quo(scaled.Num(), scaled.Denom()) // toward zero
	return q, !scaled.IsInt()
}

// text returns what the type prints for the true result r of an operation
// on exact operands: r cut short at the last place, marked if that dropped
// digits, or an overflow.
func text(r *big.Rat) string {
	u, inexact := units(r)
	var b strings.Builder
	if inexact {
		b.WriteByte('~')
	}
	if r.Sign() < 0 {
		b.WriteByte('-')
	}
	u.Abs(u)
	if u.Cmp(pow10(36)) >= 0 {
		return strings.TrimLeft(b.String(), "~") + "<999999999999999999.999999999999999999"
	}
	if u.Sign() == 0 && !inexact {
		return "0"
	}
	whole, frac := new(big.Int).QuoRem(u, pow10(18), new(big.Int))
	b.WriteString(whole.String())
	if frac.Sign() != 0 {
		f := frac.String()
		b.WriteString("." + strings.TrimRight(strings.Repeat("0", 18-len(f))+f, "0"))
	}
	return b.String()
}

// round returns r rounded to a multiple of step under mode.
func round(r, step *big.Rat, mode n128.RoundMode) *big.Rat {
	q := new(big.Rat).Quo(r, step)
	down := new(big.Int).Quo(q.Num(), q.Denom()) // toward zero
	rest := new(big.Rat).Sub(q, new(big.Rat).SetInt(down))
	rest.Abs(rest)
	half := rest.Cmp(big.NewRat(1, 2))
	neg := r.Sign() < 0
	up := false
	switch mode {
	case n128.RoundTowards:
	case n128.RoundAway:
		up = rest.Sign() != 0
	case n128.RoundHalfDown:
		up = half > 0
	case n128.RoundHalfUp:
		up = half >= 0
	case n128.RoundHalfEven:
		up = half > 0 || half == 0 && down.Bit(0) == 1
	case n128.RoundCeiling:
		up = rest.Sign() != 0 && !neg
	case n128.RoundFloor:
		up = rest.Sign() != 0 && neg
	}
	if up {
		if neg {
			down.Sub(down, big.NewInt(1))
		} else {
			down.Add(down, big.NewInt(1))
		}
	}
	return new(big.Rat).Mul(new(big.Rat).SetInt(down), step)
}

// random returns the text of a number the type holds exactly, of every
// size: mostly ordinary, often short, sometimes at the edge of the range.
func random(r *rand.Rand) string {
	switch r.Intn(40) {
	case 0:
		return []string{"0", "1", "-1", "0.000000000000000001", "-0.000000000000000001", "0.5", "2", "10", "3", "0.1"}[r.Intn(10)]
	case 1:
		return []string{"999999999999999999.999999999999999999", "-999999999999999999.999999999999999999", "999999999999999999", "0.999999999999999999", "500000000000000000", "-0.000000000000000005"}[r.Intn(6)]
	}
	digits := func(most int) string {
		n := r.Intn(most + 1)
		if r.Intn(3) == 0 {
			n = min(n, 3)
		}
		b := make([]byte, n)
		for i := range b {
			b[i] = byte('0' + r.Intn(10))
			if r.Intn(6) == 0 {
				b[i] = "09"[r.Intn(2)]
			}
		}
		return string(b)
	}
	s := "0" + digits(18)
	if f := digits(18); f != "" {
		s += "." + f
	}
	if r.Intn(2) == 0 {
		s = "-" + s
	}
	return s
}

func must(t testing.TB, s string) n128.Numeric {
	t.Helper()
	n, err := n128.FromString(s)
	if err != nil {
		t.Fatalf("FromString(%q): %v", s, err)
	}
	return n
}

// TestArithmeticAgainstRationals checks each operation on exact operands
// against the true result.
func TestArithmeticAgainstRationals(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for range cases(200_000) {
		x, y := must(t, random(r)), must(t, random(r))
		if !x.IsExact() || !y.IsExact() {
			t.Fatalf("%s or %s was not read exactly", x, y)
		}
		rx, ry := rat(t, x), rat(t, y)
		check := func(op string, got n128.Numeric, want *big.Rat) {
			t.Helper()
			if got.String() != text(want) {
				t.Fatalf("%s %s %s = %s, want %s", x, op, y, got, text(want))
			}
		}
		check("+", x.Add(y), new(big.Rat).Add(rx, ry))
		check("-", x.Sub(y), new(big.Rat).Sub(rx, ry))
		check("*", x.Mul(y), new(big.Rat).Mul(rx, ry))
		if x.Cmp(y) != rx.Cmp(ry) || x.IsEqual(y) != (rx.Cmp(ry) == 0) || x.IsLessThan(y) != (rx.Cmp(ry) < 0) {
			t.Fatalf("%s compared with %s gives %d", x, y, x.Cmp(y))
		}
		check("neg", x.Neg(), new(big.Rat).Neg(rx))
		check("abs", x.Abs(), new(big.Rat).Abs(rx))
		check("sum", n128.Sum(x, y, x), new(big.Rat).Add(new(big.Rat).Add(rx, ry), rx))
		check("avg", n128.Avg(x, y, x), new(big.Rat).Quo(new(big.Rat).Add(new(big.Rat).Add(rx, ry), rx), big.NewRat(3, 1)))

		if ry.Sign() == 0 {
			if q := x.Div(y); !q.IsNaN() {
				t.Fatalf("%s / 0 = %s, want NaN", x, q)
			}
			continue
		}
		quo := new(big.Rat).Quo(rx, ry)
		check("/", x.Div(y), quo)

		// DivRem: a whole quotient, toward zero, and what is left.
		whole := new(big.Rat).SetInt(new(big.Int).Quo(quo.Num(), quo.Denom()))
		rem := new(big.Rat).Sub(rx, new(big.Rat).Mul(whole, ry))
		q, m := x.DivRem(y)
		if q.String() != text(whole) || m.String() != text(rem) || x.Mod(y) != m {
			t.Fatalf("%s DivRem %s = %s, %s; want %s, %s", x, y, q, m, text(whole), text(rem))
		}

		mode := modes[r.Intn(len(modes))]
		if got, want := x.Quantize(y, mode), round(rx, new(big.Rat).Abs(ry), mode); got.String() != text(want) {
			t.Fatalf("(%s).Quantize(%s, %s) = %s, want %s", x, y, mode, got, text(want))
		}
	}
}

func TestRoundAgainstRationals(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	for range cases(200_000) {
		x := must(t, random(r))
		rx := rat(t, x)
		places, mode := r.Intn(42)-20, modes[r.Intn(len(modes))]
		step := new(big.Rat).SetFrac(big.NewInt(1), pow10(min(places, 18)+20))
		step.Mul(step, new(big.Rat).SetInt(pow10(20)))
		want := round(rx, step, mode)
		if got := x.Round(places, mode); got.String() != text(want) {
			t.Fatalf("(%s).Round(%d, %s) = %s, want %s", x, places, mode, got, text(want))
		}
		if got, want := x.Truncate(places), round(rx, step, n128.RoundTowards); got.String() != text(want) {
			t.Fatalf("(%s).Truncate(%d) = %s, want %s", x, places, got, text(want))
		}
		if got, want := x.Floor(), round(rx, big.NewRat(1, 1), n128.RoundFloor); got.String() != text(want) {
			t.Fatalf("(%s).Floor() = %s, want %s", x, got, text(want))
		}
		if got, want := x.Ceil(), round(rx, big.NewRat(1, 1), n128.RoundCeiling); got.String() != text(want) {
			t.Fatalf("(%s).Ceil() = %s, want %s", x, got, text(want))
		}
	}
}

func TestPowAgainstRationals(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	for range cases(20_000) {
		s := random(r)
		if r.Intn(2) == 0 {
			s = strconv.FormatFloat(r.Float64()*4-2, 'f', r.Intn(8), 64) // near one, where powers stay in range
		}
		x, exp := must(t, s), r.Intn(13)-4
		rx := rat(t, x)
		if rx.Sign() == 0 && exp < 0 {
			if got := x.Pow(exp); !got.IsNaN() {
				t.Fatalf("(%s).Pow(%d) = %s, want NaN", x, exp, got)
			}
			continue
		}
		want := big.NewRat(1, 1)
		for range max(exp, -exp) {
			want.Mul(want, rx)
		}
		if exp < 0 {
			want.Inv(want)
		}
		if got := x.Pow(exp); got.String() != text(want) {
			t.Fatalf("(%s).Pow(%d) = %s, want %s", x, exp, got, text(want))
		}
	}
}

// TestMarksAreTrue is the test of the guarantee. A truncated value stands
// for a true value it is known to be cut short from. Here the true value is
// kept alongside, and whatever an operation claims of its result is checked
// against the operation on the true value: a result with no mark must be
// that exactly, and one marked '~' must be that cut short, on the same side
// of zero. A result marked '~~' claims nothing.
//
// This is where a value of 18 places differs from one of 36: what it lost is
// less than a unit in the eighteenth place, not the thirty-sixth.
func TestMarksAreTrue(t *testing.T) {
	r := rand.New(rand.NewSource(4))
	var exact, truncated, approximate int
	for range cases(100_000) {
		a, b := must(t, random(r)), must(t, random(r))
		if b.IsZero() {
			continue
		}
		// The true value x is cut short from.
		x, tx := a.Div(b), new(big.Rat).Quo(rat(t, a), rat(t, b))
		if r.Intn(4) == 0 {
			x, tx = a.Mul(b), new(big.Rat).Mul(rat(t, a), rat(t, b))
		}
		if !x.IsTruncated() {
			continue
		}
		y := must(t, random(r))
		if r.Intn(3) == 0 {
			y = n128.FromInt(int64(r.Intn(9) - 4))
		}
		ry := rat(t, y)
		mode, places := modes[r.Intn(len(modes))], r.Intn(24)-2

		claim := func(op string, got n128.Numeric, truth *big.Rat) {
			t.Helper()
			switch {
			case got.IsNaN() || got.HasOverflow() || got.IsApproximate():
				approximate++
				return
			case got.IsExact():
				exact++
				if rat(t, got).Cmp(truth) != 0 {
					t.Fatalf("%s of %s (truly %s) and %s: %s is given as exact, and the true result is %s", op, x, tx.FloatString(40), y, got, truth.FloatString(40))
				}
			default:
				truncated++
				if got.String() != text(truth) {
					t.Fatalf("%s of %s (truly %s) and %s: %s is given as cut short, and the true result cut short is %s", op, x, tx.FloatString(40), y, got, text(truth))
				}
			}
		}
		claim("add", x.Add(y), new(big.Rat).Add(tx, ry))
		claim("sub", x.Sub(y), new(big.Rat).Sub(tx, ry))
		claim("sub from", y.Sub(x), new(big.Rat).Sub(ry, tx))
		claim("mul", x.Mul(y), new(big.Rat).Mul(tx, ry))
		claim("neg", x.Neg(), new(big.Rat).Neg(tx))
		claim("abs", x.Abs(), new(big.Rat).Abs(tx))
		claim("sum", n128.Sum(y, x, y), new(big.Rat).Add(tx, new(big.Rat).Add(ry, ry)))
		claim("avg", n128.Avg(y, x), new(big.Rat).Quo(new(big.Rat).Add(tx, ry), big.NewRat(2, 1)))
		claim("avg of 3", n128.Avg(y, x, y), new(big.Rat).Quo(new(big.Rat).Add(tx, new(big.Rat).Add(ry, ry)), big.NewRat(3, 1)))
		claim("square", x.Pow(2), new(big.Rat).Mul(tx, tx))
		claim("first power", x.Pow(1), tx)
		if ry.Sign() != 0 {
			claim("div", x.Div(y), new(big.Rat).Quo(tx, ry))
			claim("quantize", x.Quantize(y, mode), round(tx, new(big.Rat).Abs(ry), mode))
			// Steps of an odd number of units, where the half-way point lies
			// among the digits that were lost.
			odd := n128.FromInt(int64(2*r.Intn(50) + 1)).Mul(must(t, "0.000000000000000001"))
			claim("quantize odd", x.Quantize(odd, mode), round(tx, rat(t, odd), mode))
		}
		if tx.Sign() != 0 {
			claim("div into", y.Div(x), new(big.Rat).Quo(ry, tx))
		}
		step := new(big.Rat).SetFrac(big.NewInt(1), pow10(min(places, 18)+20))
		step.Mul(step, new(big.Rat).SetInt(pow10(20)))
		claim("round", x.Round(places, mode), round(tx, step, mode))
		claim("truncate", x.Truncate(places), round(tx, step, n128.RoundTowards))
		claim("floor", x.Floor(), round(tx, big.NewRat(1, 1), n128.RoundFloor))
		claim("ceil", x.Ceil(), round(tx, big.NewRat(1, 1), n128.RoundCeiling))
	}
	// The test means nothing if the results it can check never turn up.
	if n := cases(100_000); exact < n || truncated < n {
		t.Errorf("%d exact and %d truncated results were checked, and %d claimed nothing: too few", exact, truncated, approximate)
	}
}

// TestRoundAtTheLastPlace pins the case that sets this type apart: rounding
// a truncated value where every digit is kept.
func TestRoundAtTheLastPlace(t *testing.T) {
	third := n128.FromInt(1).Div(n128.FromInt(3))
	if third.String() != "~0.333333333333333333" {
		t.Fatalf("1/3 = %s", third)
	}
	for _, tt := range []struct {
		places int
		mode   n128.RoundMode
		want   string
	}{
		{18, n128.RoundTowards, "0.333333333333333333"},
		{18, n128.RoundAway, "0.333333333333333334"},
		{18, n128.RoundCeiling, "0.333333333333333334"},
		{18, n128.RoundFloor, "0.333333333333333333"},
		{18, n128.RoundHalfEven, "~~0.333333333333333333"}, // what was lost decides, and is not known
		{18, n128.RoundHalfUp, "~~0.333333333333333333"},
		{30, n128.RoundAway, "0.333333333333333334"}, // places beyond the last are the last
		{30, n128.RoundHalfDown, "~~0.333333333333333333"},
		{17, n128.RoundHalfEven, "0.33333333333333333"},
		{2, n128.RoundHalfEven, "0.33"},
	} {
		if got := third.Round(tt.places, tt.mode).String(); got != tt.want {
			t.Errorf("(1/3).Round(%d, %s) = %s, want %s", tt.places, tt.mode, got, tt.want)
		}
	}
	nines := must(t, "~999999999999999999.999999999999999999")
	if got := nines.Round(18, n128.RoundAway); !got.HasOverflow() || got.IsNegative() {
		t.Errorf("the largest value, cut short, rounded away at the last place is %s, want an overflow", got)
	}
	if got := nines.Neg().Round(20, n128.RoundFloor); !got.HasOverflow() || !got.IsNegative() {
		t.Errorf("the smallest value, cut short, rounded down is %s, want a negative overflow", got)
	}
}
