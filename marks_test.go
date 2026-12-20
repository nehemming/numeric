package numeric

import (
	"encoding"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"math/rand"
	"strings"
	"testing"
)

// This file checks what the marks on a result claim, against exact rational
// arithmetic. It is the test behind the statement that a result with no mark
// is exactly right.
//
// The claims are these. A result with no mark is the true result. A result
// marked '~' is truncated: the true result cut short at the last decimal
// place, and not equal to it. A result marked '<' is truly out of range. A
// result marked '~~' is approximate and claims nothing, and nor does one
// marked '~<': out of range on the digits of an operand that was not exact.
//
// An exact operand has one true value, its own. A truncated operand stands
// for every value strictly between its stored one and the next one further
// from zero, so the test tries several: a hair above the stored value, a
// quarter, a half and three quarters of the way across, and a hair short of
// the far end. For each choice the true result is worked out with big.Rat,
// and the library's one answer has to be right for all of them at once.
//
// An approximate operand has no bound on its true value, so nothing computed
// from one may be anything but approximate, NaN or out of range, except where
// the result does not depend on the operand at all.

// operand is a value handed to the library, with what it may truly be.
type operand struct {
	text   string
	stored *big.Int // scaled by 1e36, signed
	neg    bool     // the sign as written, which an inexact zero keeps
	mark   int      // 0 exact, 1 truncated, 2 approximate
}

func newOperand(t testing.TB, mark int, text string) operand {
	t.Helper()
	return operand{
		text:   strings.Repeat("~", mark) + text,
		stored: scaled(t, text),
		neg:    strings.HasPrefix(text, "-"),
		mark:   mark,
	}
}

// lost is how far past its stored digits a truncated value may truly be, in
// units of the last place.
var lost = func() []*big.Rat {
	hair := new(big.Rat).SetFrac(big.NewInt(1), new(big.Int).Exp(big.NewInt(10), big.NewInt(60), nil))
	return []*big.Rat{
		hair, big.NewRat(1, 4), big.NewRat(1, 2), big.NewRat(3, 4), new(big.Rat).Sub(big.NewRat(1, 1), hair),
	}
}()

// truths returns the true values the operand may have, scaled by 1e36. An
// approximate operand is given its stored value only so that the arithmetic
// can go on; nothing is checked against it.
func (o operand) truths() []*big.Rat {
	v := new(big.Rat).SetInt(o.stored)
	if o.mark != 1 {
		return []*big.Rat{v}
	}
	out := make([]*big.Rat, 0, len(lost))
	for _, d := range lost {
		if o.neg {
			out = append(out, new(big.Rat).Sub(v, d))
		} else {
			out = append(out, new(big.Rat).Add(v, d))
		}
	}
	return out
}

// combos calls f with every choice of true value for the operands.
func combos(ops []operand, f func(v []*big.Rat)) {
	choice := make([]*big.Rat, len(ops))
	var rec func(i int)
	rec = func(i int) {
		if i == len(ops) {
			f(choice)
			return
		}
		for _, v := range ops[i].truths() {
			choice[i] = v
			rec(i + 1)
		}
	}
	rec(0)
}

var ratScale = new(big.Rat).SetInt(bigScale)

// ratTrunc cuts a scaled rational short toward zero.
func ratTrunc(v *big.Rat) *big.Int {
	return new(big.Int).Quo(v.Num(), v.Denom())
}

// ratRound rounds v to a multiple of step under mode.
func ratRound(v, step *big.Rat, mode RoundMode) *big.Rat {
	w := new(big.Rat).Quo(v, new(big.Rat).Abs(step))
	k := bigRound(w.Num(), w.Denom(), mode)
	return new(big.Rat).Mul(new(big.Rat).SetInt(k), new(big.Rat).Abs(step))
}

// checkClaim checks what the marks of got claim against the true results,
// one for each choice of the operands' true values. A nil truth is a result
// that does not exist, such as a division by zero.
func checkClaim[T num[T]](t *testing.T, k kind[T], what string, got T, ops []operand, truths []*big.Rat) {
	t.Helper()
	inexact, approx := false, false
	for _, o := range ops {
		inexact = inexact || o.mark != 0
		approx = approx || o.mark == 2
	}
	text := got.String()
	fail := func(format string, args ...any) {
		t.Helper()
		t.Errorf("%s %s = %s: %s", k.name, what, text, fmt.Sprintf(format, args...))
	}
	if got.IsNaN() {
		return // claims nothing
	}
	if got.HasOverflow() && got.HasUnderflow() {
		if !inexact {
			fail("an overflow marked inexact, of exact operands")
		}
		return // a judgement on digits that were not exact
	}
	if got.IsApproximate() {
		if !inexact {
			fail("approximate, of exact operands")
		}
		if got.HasOverflow() || got.IsTruncated() || got.IsExact() {
			fail("approximate and something else")
		}
		return
	}
	if approx {
		// Nothing certain comes of a value that claims nothing, which may
		// stand for no number at all: not even zero times it.
		fail("from an approximate operand, and not approximate")
		return
	}
	if msg := claimError(t, k, got, truths); msg != "" {
		fail("%s", msg)
	}
}

// claimError checks a result that claims something, exact, truncated or
// certainly out of range, against the true results, and returns what is
// wrong with it or nothing. A result that claims nothing passes.
func claimError[T num[T]](t *testing.T, k kind[T], got T, truths []*big.Rat) string {
	t.Helper()
	if got.IsNaN() || got.IsApproximate() || got.HasOverflow() && got.HasUnderflow() {
		return ""
	}
	text := got.String()
	neg := strings.Contains(text, "-")
	for _, v := range truths {
		if v == nil {
			return "a result, where one choice of the true operands has none"
		}
		switch {
		case got.HasOverflow():
			if new(big.Rat).Abs(v).Cmp(new(big.Rat).SetInt(k.limit())) < 0 || (v.Sign() < 0) != neg {
				return fmt.Sprintf("but the true result may be %s/1e36, in range", v.FloatString(40))
			}
		case got.IsExact():
			if v.Cmp(new(big.Rat).SetInt(scaled(t, text))) != 0 {
				return fmt.Sprintf("exact, but the true result may be %s/1e36", v.FloatString(40))
			}
		case got.IsTruncated():
			if ratTrunc(v).Cmp(scaled(t, text)) != 0 || v.IsInt() || (v.Sign() < 0) != neg {
				return fmt.Sprintf("truncated, but the true result may be %s/1e36", v.FloatString(40))
			}
		default:
			return "carries no mark the test knows"
		}
	}
	return ""
}

// markedOperand makes an operand with the given mark from the generator the
// other oracles use, with small and awkward values mixed in.
func markedOperand[T num[T]](t testing.TB, k kind[T], r *rand.Rand, mark int) operand {
	small := []string{
		"0", "-0", "1", "-1", "2", "-2", "0.5", "-0.5", "3", "10",
		"0.000000000000000000000000000000000001", "-0.000000000000000000000000000000000001",
		"0.000000000000000000000000000000000002", "0.999999999999999999999999999999999999",
		"1.000000000000000000000000000000000001", "0.333333333333333333333333333333333333",
		"-0.666666666666666666666666666666666666", "100", "0.01", "7",
	}
	text := small[r.Intn(len(small))]
	switch r.Intn(5) {
	case 0, 1:
		text = k.random(r)
	case 2:
		text = unscaled(new(big.Int).Sub(k.limit(), big.NewInt(1+r.Int63n(3)))) // at the top of the range
		if r.Intn(2) == 0 {
			text = "-" + text
		}
	}
	if mark == 0 && text == "-0" {
		text = "0"
	}
	return newOperand(t, mark, text)
}

func TestMarksAreSound(t *testing.T) {
	testMarksAreSound(t, kind24)
	testMarksAreSound(t, kind32)
}

func testMarksAreSound[T num[T]](t *testing.T, k kind[T]) {
	r := seeded(71)
	seen := map[string]int{}
	for i := range soak(30_000) {
		// The marks of the operands: mostly exact and truncated, which is
		// where the claims are, with approximate ones mixed in.
		marks := [3]int{}
		for j := range marks {
			switch r.Intn(8) {
			case 0, 1, 2:
				marks[j] = 1
			case 3:
				marks[j] = 2
			}
		}
		x, y, w := markedOperand(t, k, r, marks[0]), markedOperand(t, k, r, marks[1]), markedOperand(t, k, r, marks[2])
		if i%4 == 0 {
			// Near-cancelling pairs, where a subtraction leaves only what
			// was lost.
			d := new(big.Int).Add(x.stored, big.NewInt(r.Int63n(5)-2))
			if d.CmpAbs(k.limit()) >= 0 {
				d.Set(x.stored)
			}
			text := unscaled(d)
			if text == "0" && r.Intn(2) == 0 {
				text = "-0"
			}
			if marks[1] == 0 && text == "-0" {
				text = "0"
			}
			y = newOperand(t, marks[1], text)
		}
		step := markedOperand(t, k, r, 0)
		if r.Intn(3) == 0 {
			step = newOperand(t, 0, unscaled(big.NewInt(1+r.Int63n(40)))) // a few units of the last place
		}
		checkMarks(t, k, x, y, w, step, r.Intn(9)-3, r.Intn(44)-4, allModes[r.Intn(len(allModes))], seen)
	}

	// The test has not passed by never meeting the cases it is about.
	for _, want := range []string{
		"+ truncated", "+ approximate", "+ exact", "+ overflow", "- truncated", "* truncated", "* approximate",
		"/ truncated", "/ approximate", "/ by a whole number", "sum truncated", "sum approximate", "avg truncated", "avg approximate",
		"pow truncated", "pow approximate", "round exact", "round approximate",
		"quantize exact", "quantize approximate", "divrem approximate",
		"min exact", "min truncated", "min approximate", "max truncated", "max approximate",
	} {
		if seen[want] == 0 {
			t.Errorf("%s: the test never met %q", k.name, want)
		}
	}
	// A rounded value is on a mark of the scale or it is not known to be:
	// rounding never returns the true value cut short.
	if n := seen["round truncated"] + seen["quantize truncated"]; n != 0 {
		t.Errorf("%s: %d roundings returned a truncated value", k.name, n)
	}
}

// checkMarks puts three operands through every operation and checks what the
// marks of each result claim. e is a power, places and mode a rounding, and
// step an exact step to quantize to. seen counts the kinds of result met.
func checkMarks[T num[T]](t *testing.T, k kind[T], x, y, w, step operand, e, places int, mode RoundMode, seen map[string]int) {
	t.Helper()
	limit := new(big.Rat).SetInt(k.limit())
	note := func(op string, got T) {
		switch {
		case got.IsNaN():
			seen[op+" NaN"]++
		case got.HasOverflow():
			seen[op+" overflow"]++
		case got.IsApproximate():
			seen[op+" approximate"]++
		case got.IsTruncated():
			seen[op+" truncated"]++
		default:
			seen[op+" exact"]++
		}
	}
	// keeps checks that an operation the documentation says keeps a truncated
	// value truncated did so: the result is not merely sound, but as good as
	// promised.
	keeps := func(what string, got T) {
		t.Helper()
		if !got.IsNaN() && !got.HasOverflow() && !got.IsTruncated() {
			t.Errorf("%s %s = %s, want a truncated value", k.name, what, got)
		}
	}
	{
		a, b, c := k.must(t, x.text), k.must(t, y.text), k.must(t, w.text)

		two := func(op string, got T, f func(p, q *big.Rat) *big.Rat) {
			t.Helper()
			var truths []*big.Rat
			combos([]operand{x, y}, func(v []*big.Rat) { truths = append(truths, f(v[0], v[1])) })
			what := fmt.Sprintf("%s %s %s", x.text, op, y.text)
			checkClaim(t, k, what, got, []operand{x, y}, truths)
			note(op, got)
			// A result that is only approximate still has the digits its
			// operands give as they are stored.
			if got.IsApproximate() {
				if v := f(new(big.Rat).SetInt(x.stored), new(big.Rat).SetInt(y.stored)); v != nil {
					if want := ratTrunc(v); scaled(t, got.String()).Cmp(want) != 0 {
						t.Errorf("%s %s = %s, want the digits of %s", k.name, what, got, unscaled(want))
					}
				}
			}
		}
		two("+", a.Add(b), func(p, q *big.Rat) *big.Rat { return new(big.Rat).Add(p, q) })
		two("-", a.Sub(b), func(p, q *big.Rat) *big.Rat { return new(big.Rat).Sub(p, q) })
		two("*", a.Mul(b), func(p, q *big.Rat) *big.Rat {
			return new(big.Rat).Quo(new(big.Rat).Mul(p, q), ratScale)
		})
		two("/", a.Div(b), func(p, q *big.Rat) *big.Rat {
			if q.Sign() == 0 {
				return nil
			}
			return new(big.Rat).Mul(new(big.Rat).Quo(p, q), ratScale)
		})
		two("min", a.Min(b), func(p, q *big.Rat) *big.Rat {
			if p.Cmp(q) < 0 {
				return p
			}
			return q
		})
		two("max", a.Max(b), func(p, q *big.Rat) *big.Rat {
			if p.Cmp(q) > 0 {
				return p
			}
			return q
		})
		if x.mark+y.mark == 1 {
			keeps(x.text+" + "+y.text, a.Add(b))
			keeps(x.text+" - "+y.text, a.Sub(b))
		}
		one := new(big.Int).Set(bigScale)
		if x.mark == 1 && y.mark == 0 && new(big.Int).Abs(y.stored).Cmp(one) == 0 {
			keeps(x.text+" * "+y.text, a.Mul(b))
			keeps(y.text+" * "+x.text, b.Mul(a))
		}
		if x.mark == 1 && y.mark == 0 && y.stored.Sign() != 0 && new(big.Int).Rem(y.stored, one).Sign() == 0 {
			keeps(x.text+" / "+y.text, a.Div(b))
			seen["/ by a whole number"]++
		}

		// The whole quotient and the remainder.
		q, rem := a.DivRem(b)
		var qs, rs []*big.Rat
		combos([]operand{x, y}, func(v []*big.Rat) {
			if v[1].Sign() == 0 {
				qs, rs = append(qs, nil), append(rs, nil)
				return
			}
			whole := new(big.Rat).SetInt(ratTrunc(new(big.Rat).Quo(v[0], v[1])))
			qs = append(qs, new(big.Rat).Mul(whole, ratScale))
			rs = append(rs, new(big.Rat).Sub(v[0], new(big.Rat).Mul(whole, v[1])))
		})
		// A quotient out of range leaves no remainder to check.
		checkClaim(t, k, fmt.Sprintf("quotient of %s by %s", x.text, y.text), q, []operand{x, y}, qs)
		if !q.HasOverflow() {
			checkClaim(t, k, fmt.Sprintf("remainder of %s by %s", x.text, y.text), rem, []operand{x, y}, rs)
		}
		note("divrem", q)

		// Negation and the absolute value.
		var negs, abss []*big.Rat
		combos([]operand{x}, func(v []*big.Rat) {
			negs, abss = append(negs, new(big.Rat).Neg(v[0])), append(abss, new(big.Rat).Abs(v[0]))
		})
		checkClaim(t, k, "-("+x.text+")", a.Neg(), []operand{x}, negs)
		checkClaim(t, k, "|"+x.text+"|", a.Abs(), []operand{x}, abss)
		if x.mark == 1 {
			keeps("-("+x.text+")", a.Neg())
			keeps("|"+x.text+"|", a.Abs())
		}

		// Sums and means of three.
		var sums, means []*big.Rat
		combos([]operand{x, y, w}, func(v []*big.Rat) {
			s := new(big.Rat).Add(new(big.Rat).Add(v[0], v[1]), v[2])
			sums, means = append(sums, s), append(means, new(big.Rat).Quo(s, big.NewRat(3, 1)))
		})
		list := fmt.Sprintf("(%s, %s, %s)", x.text, y.text, w.text)
		sum, avg := k.sum(a, b, c), k.avg(a, b, c)
		checkClaim(t, k, "Sum"+list, sum, []operand{x, y, w}, sums)
		checkClaim(t, k, "Avg"+list, avg, []operand{x, y, w}, means)
		note("sum", sum)
		note("avg", avg)
		if x.mark+y.mark+w.mark == 1 {
			keeps("Sum"+list, sum)
			keeps("Avg"+list, avg)
		}

		// Small powers.
		var pows []*big.Rat
		combos([]operand{x}, func(v []*big.Rat) {
			p := new(big.Rat).Set(ratScale) // one
			base := new(big.Rat).Quo(v[0], ratScale)
			if e < 0 && base.Sign() == 0 {
				pows = append(pows, nil)
				return
			}
			n := e
			if n < 0 {
				n, base = -n, new(big.Rat).Inv(base)
			}
			for range n {
				p.Mul(p, base)
			}
			pows = append(pows, p)
		})
		pow := a.Pow(e)
		if e == 0 && !pow.IsNaN() {
			// Any number to the power zero is one, whatever it truly is. A
			// value that claims nothing may not be a number.
			want := "1"
			if x.mark == 2 {
				want = "~~1"
			}
			if pow.String() != want {
				t.Errorf("%s (%s)^0 = %s, want %s", k.name, x.text, pow, want)
			}
		} else {
			checkClaim(t, k, fmt.Sprintf("(%s)^%d", x.text, e), pow, []operand{x}, pows)
		}
		note("pow", pow)

		// Rounding to a number of places and to a step. Here the claim is
		// about the true value rounded, and for a truncated value the
		// library has two honest answers: the rounded value, exactly, when
		// every value it may stand for rounds to the same one, and otherwise
		// its digits rounded and marked approximate.
		// More places than the type holds are taken as all it holds.
		unit := new(big.Rat).SetFrac(bigScale, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(min(max(places, 0), fracDigits))), nil))
		if places < 0 {
			unit.Mul(unit, new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(-places)), nil)))
		}
		checkRoundingClaim(t, k, fmt.Sprintf("Round(%s, %d, %v)", x.text, places, mode), a.Round(places, mode), x, unit, mode, limit)
		note("round", a.Round(places, mode))

		if step.stored.Sign() != 0 {
			got := a.Quantize(k.must(t, step.text), mode)
			checkRoundingClaim(t, k, fmt.Sprintf("Quantize(%s, %s, %v)", x.text, step.text, mode), got, x, new(big.Rat).SetInt(step.stored), mode, limit)
			note("quantize", got)
		}
		// A step that is not exact has no exact multiples.
		if y.mark != 0 && y.stored.Sign() != 0 {
			if got := a.Quantize(b, mode); !got.IsNaN() && !got.HasOverflow() && !got.IsApproximate() {
				t.Errorf("%s Quantize(%s, %s, %v) = %s, want an approximate value", k.name, x.text, y.text, mode, got)
			}
		}
	}
}

// checkRoundingClaim checks got, the rounding of x to a multiple of unit.
func checkRoundingClaim[T num[T]](t *testing.T, k kind[T], what string, got T, x operand, unit *big.Rat, mode RoundMode, limit *big.Rat) {
	t.Helper()
	fail := func(format string, args ...any) {
		t.Helper()
		t.Errorf("%s %s = %s: %s", k.name, what, got, fmt.Sprintf(format, args...))
	}
	if x.mark == 2 {
		// The stored digits, rounded, and still approximate.
		want := ratRound(new(big.Rat).SetInt(x.stored), unit, mode)
		switch {
		case got.IsNaN():
			fail("NaN")
		case new(big.Rat).Abs(want).Cmp(limit) >= 0:
			if !got.HasOverflow() {
				fail("want an overflow")
			}
		case !got.IsApproximate():
			fail("want an approximate value")
		case !want.IsInt():
			// Finer than the type holds: the value as it was.
			if got.String() != k.must(t, x.text).String() {
				fail("want it unchanged")
			}
		case scaled(t, got.String()).Cmp(want.Num()) != 0:
			fail("want the digits of %s", unscaled(want.Num()))
		}
		return
	}
	// Every value x may stand for, rounded.
	var rounded []*big.Rat
	for _, v := range x.truths() {
		rounded = append(rounded, ratRound(v, unit, mode))
	}
	agree := true
	for _, v := range rounded[1:] {
		agree = agree && v.Cmp(rounded[0]) == 0
	}
	want := rounded[0]
	switch {
	case got.IsNaN():
		fail("NaN")
	case !agree:
		// What x lost decides. One of the two answers is the stored digits
		// rounded, and that is what comes back, claiming nothing.
		digits := ratRound(new(big.Rat).SetInt(x.stored), unit, mode)
		switch {
		case new(big.Rat).Abs(digits).Cmp(limit) >= 0:
			if !got.HasOverflow() || !got.HasUnderflow() {
				fail("want an overflow that claims nothing")
			}
		case !got.IsApproximate() || scaled(t, got.String()).Cmp(digits.Num()) != 0:
			fail("want ~~%s, as the rounded value may be %s or %s", unscaled(digits.Num()),
				rounded[0].FloatString(0), rounded[len(rounded)-1].FloatString(0))
		}
	case new(big.Rat).Abs(want).Cmp(limit) >= 0:
		if !got.HasOverflow() || strings.Contains(got.String(), "-") != (want.Sign() < 0) {
			fail("want an overflow")
		}
	case !got.IsExact() || scaled(t, got.String()).Cmp(want.Num()) != 0:
		fail("want exactly %s", unscaled(want.Num()))
	}
}

// The two kinds of inexact value by example: how each is written and read,
// what the predicates say of it, and what AsExact makes of it.
func TestMarkKinds(t *testing.T) { run(t, testMarkKinds[Numeric24], testMarkKinds[Numeric]) }

func testMarkKinds[T num[T], P numPtr[T]](t *testing.T, k kind[T]) {
	long := "0." + strings.Repeat("3", 40)
	short := "0." + strings.Repeat("3", 36)
	tests := []struct {
		in, text                          string
		exact, inexact, truncated, approx bool
		asExact                           string
	}{
		{"1.5", "1.5", true, false, false, false, "1.5"},
		{"~1.5", "~1.5", false, true, true, false, "1.5"},
		{"~~1.5", "~~1.5", false, true, false, true, "1.5"},
		{"~-~1.5", "~~-1.5", false, true, false, true, "-1.5"},
		{"-~~1.5", "~~-1.5", false, true, false, true, "-1.5"},
		{"~0", "~0", false, true, true, false, "0"},
		{"~-0", "~-0", false, true, true, false, "0"},
		{"~~-0", "~~-0", false, true, false, true, "0"},
		// Text with more digits than fit is cut short, which is what the
		// single mark means; text that says it is approximate stays so.
		{long, "~" + short, false, true, true, false, short},
		{"~" + long, "~" + short, false, true, true, false, short},
		{"~~" + long, "~~" + short, false, true, false, true, short},
		// An overflow has no digits to be either kind: one mark, at most.
		{"<1", "<MAX", false, false, false, false, "<MAX"},
		{"~<1", "~<MAX", false, true, false, false, "~<MAX"},
		{"~~<1", "~<MAX", false, true, false, false, "~<MAX"},
		{"~~-<1", "~-<MAX", false, true, false, false, "~-<MAX"},
		{"NaN", "NaN", false, false, false, false, "NaN"},
	}
	for _, tc := range tests {
		v := k.must(t, tc.in)
		if got := v.String(); got != k.sub(tc.text) {
			t.Errorf("%s: %q reads as %s, want %s", k.name, tc.in, got, k.sub(tc.text))
		}
		if v.IsExact() != tc.exact || v.HasUnderflow() != tc.inexact || v.IsTruncated() != tc.truncated || v.IsApproximate() != tc.approx {
			t.Errorf("%s: %s: exact %v, inexact %v, truncated %v, approximate %v; want %v, %v, %v, %v", k.name, v,
				v.IsExact(), v.HasUnderflow(), v.IsTruncated(), v.IsApproximate(), tc.exact, tc.inexact, tc.truncated, tc.approx)
		}
		if got := v.AsExact(); got.String() != k.sub(tc.asExact) || (tc.exact || tc.inexact && !v.HasOverflow()) != got.IsExact() {
			t.Errorf("%s: AsExact(%s) = %s, want %s", k.name, v, got, k.sub(tc.asExact))
		}
		if v.IsInteger() && !tc.exact {
			t.Errorf("%s: %s counts as a whole number", k.name, v)
		}
		// Every encoding carries the mark there and back.
		var back T
		if err := P(&back).UnmarshalText([]byte(v.String())); err != nil || back.String() != v.String() {
			t.Errorf("%s: %s through text: %s, %v", k.name, v, back, err)
		}
		bin, err := any(v).(encoding.BinaryMarshaler).MarshalBinary()
		if err == nil {
			err = P(&back).UnmarshalBinary(bin)
		}
		if err != nil || back.String() != v.String() || back.IsApproximate() != v.IsApproximate() {
			t.Errorf("%s: %s through binary: %s, %v", k.name, v, back, err)
		}
		js, err := any(v).(json.Marshaler).MarshalJSON()
		if err == nil {
			err = P(&back).UnmarshalJSON(js)
		}
		if err != nil || back.String() != v.String() {
			t.Errorf("%s: %s through JSON %s: %s, %v", k.name, v, js, back, err)
		}
		// The strict parser takes nothing that carries a mark.
		if _, err := k.strict(v.String()); (err == nil) != tc.exact {
			t.Errorf("%s: Parse(%s): %v", k.name, v, err)
		}
	}
	if _, err := k.parse("~~~1"); !errors.Is(err, ErrMultipleUnderflowSymbols) {
		t.Errorf("%s: three marks: %v", k.name, err)
	}

	// Comparison is of the digits. Min and Max, which must pick one of two
	// values that compare equal, take the marks in a fixed order.
	one, cut, near := k.must(t, "1"), k.must(t, "~1"), k.must(t, "~~1")
	if one.Cmp(near) != 0 || !cut.IsEqual(near) {
		t.Errorf("%s: the marks take part in a comparison", k.name)
	}
	for _, tc := range []struct {
		a, b     T
		min, max string
	}{
		{one, cut, "1", "~1"}, {one.Neg(), cut.Neg(), "~-1", "-1"},
		// An approximate value may truly be on either side of the other, so
		// neither answer is more than approximate.
		{cut, near, "~~1", "~~1"}, {one, near, "~~1", "~~1"}, {cut.Neg(), near.Neg(), "~~-1", "~~-1"},
	} {
		for _, p := range [][2]T{{tc.a, tc.b}, {tc.b, tc.a}} {
			if lo, hi := p[0].Min(p[1]), p[0].Max(p[1]); lo.String() != tc.min || hi.String() != tc.max {
				t.Errorf("%s: Min and Max of %s and %s are %s and %s, want %s and %s", k.name, p[0], p[1], lo, hi, tc.min, tc.max)
			}
		}
	}

	// The numeric verbs print the digits and leave the marks out.
	for _, tc := range []struct{ format, in, want string }{
		{"%v", "~~1.5", "~~1.5"}, {"%s", "~~-1.5", "~~-1.5"}, {"%.2f", "~~1.5", "1.50"}, {"%d", "~~-7.9", "-7"},
		{"%q", "~~1.5", `"~~1.5"`}, {"%8v", "~~1.5", "   ~~1.5"},
	} {
		if got := fmt.Sprintf(tc.format, k.must(t, tc.in)); got != tc.want {
			t.Errorf("%s: Sprintf(%q, %s) = %q, want %q", k.name, tc.format, tc.in, got, tc.want)
		}
	}
}

// Rounding by example. An exact or a truncated value rounds to an exact
// result, because what it truly is settles the answer. An approximate value
// has its digits rounded and is approximate still.
func TestRoundingKeepsWhatItCannotSettle(t *testing.T) {
	run(t, testRoundingKeepsWhatItCannotSettle[Numeric24], testRoundingKeepsWhatItCannotSettle[Numeric])
}

func testRoundingKeepsWhatItCannotSettle[T num[T]](t *testing.T, k kind[T]) {
	for _, tc := range []struct {
		in     string
		places int
		mode   RoundMode
		want   string
	}{
		{"~2", 0, RoundCeiling, "3"}, // two and a little more
		{"~2", 0, RoundFloor, "2"},
		{"~2.5", 0, RoundHalfEven, "3"}, // just past the half
		{"~~2", 0, RoundCeiling, "~~2"}, // about two: on which side is not known
		{"~~2.5", 0, RoundHalfEven, "~~2"},
		{"~~2.5", 0, RoundHalfUp, "~~3"},
		{"~~2.567", 2, RoundHalfUp, "~~2.57"},
		{"~~-0.4", 0, RoundTowards, "~~-0"},
		{"~~2.5", 36, RoundAway, "~~2.5"},
		{"~~2.5", 99, RoundHalfUp, "~~2.5"},
		{"~2.5", 36, RoundAway, "2.500000000000000000000000000000000001"},
		{"~2.5", 99, RoundAway, "2.500000000000000000000000000000000001"}, // as many places as there are
		{"~2.5", 36, RoundHalfUp, "~~2.5"},                                // what was lost decides, and is not known
		{"~~MAX", 2, RoundAway, "~<MAX"},
		{"~~5", -k.wholeDigits, RoundHalfUp, "~~0"},
		{"~~5" + strings.Repeat("0", k.wholeDigits-1), -k.wholeDigits, RoundHalfUp, "~<MAX"},
	} {
		if got := k.must(t, k.sub(tc.in)).Round(tc.places, tc.mode); got.String() != k.sub(tc.want) {
			t.Errorf("%s: Round(%s, %d, %v) = %s, want %s", k.name, tc.in, tc.places, tc.mode, got, k.sub(tc.want))
		}
	}

	// The case that gave the rule its reason. A third is cut short; taking it
	// from one leaves two thirds, cut short, and that rounds as two thirds
	// does. Three thirds is only close to one, and says so until told
	// otherwise.
	third := k.fromInt(1).Div(k.fromInt(3))
	rest := k.fromInt(1).Sub(third)
	if rest.String() != "~0."+strings.Repeat("6", 36) || rest.Round(2, RoundHalfUp).String() != "0.67" ||
		rest.Round(36, RoundCeiling).String() != "0."+strings.Repeat("6", 35)+"7" {
		t.Errorf("%s: 1 - 1/3 = %s, which rounds to %s", k.name, rest, rest.Round(2, RoundHalfUp))
	}
	whole := third.Mul(k.fromInt(3))
	if whole.String() != "~~0."+strings.Repeat("9", 36) || whole.Round(2, RoundHalfUp).String() != "~~1" ||
		whole.Round(2, RoundHalfUp).AsExact().String() != "1" {
		t.Errorf("%s: 1/3 * 3 = %s, which rounds to %s", k.name, whole, whole.Round(2, RoundHalfUp))
	}
	// The ceiling of three less a little more than one is two, not three.
	if got := k.fromInt(3).Sub(k.must(t, "~1")).Round(0, RoundCeiling); got.String() != "2" {
		t.Errorf("%s: the ceiling of 3 - ~1 is %s, want 2", k.name, got)
	}
}

// The mark survives a change of width.
func TestMarksAcrossWidths(t *testing.T) {
	for _, in := range []string{"1.5", "~1.5", "~~1.5", "~~-0", "~-0"} {
		narrow := Numeric24MustFromString(in)
		wide := narrow.Numeric()
		if wide.String() != in || wide.Numeric24() != narrow || wide.IsApproximate() != narrow.IsApproximate() {
			t.Errorf("%s widens to %s and narrows to %s", in, wide, wide.Numeric24())
		}
	}
	if got := MustFromString("~~1e20").Numeric24(); got.String() != "~<"+kind24.max() {
		t.Errorf("an approximate value too wide to narrow becomes %s", got)
	}
}

// Chains. The test above takes one operation at a time, on operands made for
// it. This one follows a value through several, carrying along the true
// values it may have, so that what one operation returns is what the next is
// given: a result that claimed too much, or a mark that an operation dropped,
// shows as soon as anything is built on it.

// link is a value part of the way along a chain, with the true values it may
// have, scaled by 1e36. truths is nil for a value that claims nothing.
type link[T num[T]] struct {
	v      T
	truths []*big.Rat
}

// claims reports whether a value says anything of the true value it stands
// for: whether it is exact, truncated or certainly out of range.
func claims[T num[T]](v T) bool {
	return !v.IsNaN() && !v.IsApproximate() && (!v.HasOverflow() || !v.HasUnderflow())
}

// leaf makes a value to start a chain with or to combine into one.
func leaf[T num[T]](t *testing.T, k kind[T], r *rand.Rand) link[T] {
	switch r.Intn(16) {
	case 0:
		return link[T]{v: k.must(t, []string{"~<1", "~-<1"}[r.Intn(2)])}
	case 1:
		return link[T]{v: k.must(t, markedOperand(t, k, r, 2).text)}
	case 2, 3, 4, 5, 6:
		o := markedOperand(t, k, r, 1)
		return link[T]{k.must(t, o.text), o.truths()}
	}
	o := markedOperand(t, k, r, 0)
	return link[T]{k.must(t, o.text), o.truths()}
}

// few keeps a handful of the true values: the least, the greatest and some
// between, and a value there is none of if there is any.
func few(vs []*big.Rat) []*big.Rat {
	const keep = 6
	var out []*big.Rat
	for _, v := range vs {
		if v == nil {
			return []*big.Rat{nil}
		}
		dup := false
		for _, o := range out {
			dup = dup || o.Cmp(v) == 0
		}
		if !dup {
			out = append(out, v)
		}
	}
	if len(out) <= keep {
		return out
	}
	lo, hi := 0, 0
	for i, v := range out {
		if v.Cmp(out[lo]) < 0 {
			lo = i
		}
		if v.Cmp(out[hi]) > 0 {
			hi = i
		}
	}
	picked := []*big.Rat{out[lo], out[hi]}
	for i := 0; len(picked) < keep; i++ {
		if j := i * len(out) / keep; j != lo && j != hi {
			picked = append(picked, out[j])
		}
	}
	return picked
}

func TestMarkChains(t *testing.T) {
	testMarkChains(t, kind24)
	testMarkChains(t, kind32)
}

func testMarkChains[T num[T]](t *testing.T, k kind[T]) {
	r := seeded(73)
	seen := map[string]int{}
	for range soak(25_000) {
		cur := leaf(t, k, r)
		trail := cur.v.String()
		for depth := 1; depth <= 2+r.Intn(5); depth++ {
			next, what, ok := chainStep(t, k, r, cur, seen)
			trail += " | " + what + " = " + next.v.String()
			if !ok {
				t.Errorf("%s chain: %s", k.name, trail)
				break
			}
			if next.v.IsNaN() {
				break
			}
			if next.truths != nil {
				seen[fmt.Sprintf("claims at depth %d", min(depth, 4))]++
			}
			cur = next
		}
	}
	for _, want := range []string{
		"claims at depth 4", "min by a value that claims nothing", "divrem by a value that claims nothing",
		"rounding undecided", "truncated from truncated", "exact from truncated", "certain overflow carried on",
		"nothing certain of a value that claims nothing",
	} {
		if seen[want] == 0 {
			t.Errorf("%s: the chains never met %q", k.name, want)
		}
	}
}

// chainStep puts cur through one more operation, chosen at random, and
// checks the result against the true values. It returns the result as the
// next link, a description of the step, and whether the result stood up.
func chainStep[T num[T]](t *testing.T, k kind[T], r *rand.Rand, cur link[T], seen map[string]int) (link[T], string, bool) {
	t.Helper()
	other := leaf(t, k, r)
	ops := []link[T]{cur, other}
	var got T
	var what string
	var f func(v []*big.Rat) *big.Rat

	sub := func(p, q *big.Rat) *big.Rat { return new(big.Rat).Sub(p, q) }
	quo := func(p, q *big.Rat) *big.Rat {
		if q.Sign() == 0 {
			return nil
		}
		return new(big.Rat).Mul(new(big.Rat).Quo(p, q), ratScale)
	}
	whole := func(p, q *big.Rat) *big.Rat {
		return new(big.Rat).SetInt(ratTrunc(new(big.Rat).Quo(p, q)))
	}
	mode := allModes[r.Intn(len(allModes))]
	switch op := r.Intn(21); op {
	case 0:
		got, what = cur.v.Add(other.v), "+ "+other.v.String()
		f = func(v []*big.Rat) *big.Rat { return new(big.Rat).Add(v[0], v[1]) }
	case 1:
		got, what = cur.v.Sub(other.v), "- "+other.v.String()
		f = func(v []*big.Rat) *big.Rat { return sub(v[0], v[1]) }
	case 2:
		got, what = other.v.Sub(cur.v), "taken from "+other.v.String()
		f = func(v []*big.Rat) *big.Rat { return sub(v[1], v[0]) }
	case 3:
		got, what = cur.v.Mul(other.v), "* "+other.v.String()
		f = func(v []*big.Rat) *big.Rat { return new(big.Rat).Quo(new(big.Rat).Mul(v[0], v[1]), ratScale) }
	case 4:
		got, what = cur.v.Div(other.v), "/ "+other.v.String()
		f = func(v []*big.Rat) *big.Rat { return quo(v[0], v[1]) }
	case 5:
		got, what = other.v.Div(cur.v), "into "+other.v.String()
		f = func(v []*big.Rat) *big.Rat { return quo(v[1], v[0]) }
	case 6:
		got, what, ops = cur.v.Neg(), "negated", ops[:1]
		f = func(v []*big.Rat) *big.Rat { return new(big.Rat).Neg(v[0]) }
	case 7:
		got, what, ops = cur.v.Abs(), "abs", ops[:1]
		f = func(v []*big.Rat) *big.Rat { return new(big.Rat).Abs(v[0]) }
	case 8, 9:
		got, what = cur.v.Min(other.v), "min "+other.v.String()
		if op == 9 {
			got, what = other.v.Max(cur.v), "max "+other.v.String()
		}
		f = func(v []*big.Rat) *big.Rat {
			if (v[0].Cmp(v[1]) < 0) == (op == 8) {
				return v[0]
			}
			return v[1]
		}
		if other.truths == nil {
			seen["min by a value that claims nothing"]++
		}
	case 10, 11:
		places := r.Intn(44) - 5
		if r.Intn(3) == 0 {
			places = fracDigits
		}
		got, what, ops = cur.v.Round(places, mode), fmt.Sprintf("round %d %v", places, mode), ops[:1]
		unit := new(big.Rat).SetFrac(bigScale, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(min(max(places, 0), fracDigits))), nil))
		if places < 0 {
			unit.Mul(unit, new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(-places)), nil)))
		}
		f = func(v []*big.Rat) *big.Rat { return ratRound(v[0], unit, mode) }
	case 12, 13:
		if op == 13 {
			// A step of a few units of the last place, where what a
			// truncated value lost can decide a half mode.
			o := newOperand(t, 0, unscaled(big.NewInt(1+r.Int63n(40))))
			other = link[T]{k.must(t, o.text), o.truths()}
			ops[1] = other
		}
		got, what = cur.v.Quantize(other.v, mode), fmt.Sprintf("quantize %s %v", other.v, mode)
		f = func(v []*big.Rat) *big.Rat {
			if v[1].Sign() == 0 {
				return nil
			}
			return ratRound(v[0], v[1], mode)
		}
	case 14, 15, 16:
		var q, rem T
		if op == 16 {
			q, rem = other.v.DivRem(cur.v)
			ops[0], ops[1] = other, cur
			what = "whole times into " + other.v.String()
		} else {
			q, rem = cur.v.DivRem(other.v)
			what = "whole times " + other.v.String()
		}
		if ops[1].truths == nil {
			seen["divrem by a value that claims nothing"]++
		}
		got = q
		f = func(v []*big.Rat) *big.Rat {
			if v[1].Sign() == 0 {
				return nil
			}
			return new(big.Rat).Mul(whole(v[0], v[1]), ratScale)
		}
		if op == 15 {
			got, what = rem, "remainder by "+other.v.String()
			f = func(v []*big.Rat) *big.Rat {
				if v[1].Sign() == 0 {
					return nil
				}
				return sub(v[0], new(big.Rat).Mul(whole(v[0], v[1]), v[1]))
			}
		}
	case 17:
		e := r.Intn(7) - 2
		got, what, ops = cur.v.Pow(e), fmt.Sprintf("to the power %d", e), ops[:1]
		f = func(v []*big.Rat) *big.Rat {
			p, base := new(big.Rat).Set(ratScale), new(big.Rat).Quo(v[0], ratScale)
			n := e
			if n < 0 {
				if base.Sign() == 0 {
					return nil
				}
				n, base = -n, new(big.Rat).Inv(base)
			}
			for range n {
				p.Mul(p, base)
			}
			return p
		}
	case 18, 19:
		third := leaf(t, k, r)
		ops = append(ops, third)
		got, what = k.sum(other.v, cur.v, third.v), fmt.Sprintf("summed with %s and %s", other.v, third.v)
		div := big.NewRat(1, 1)
		if op == 19 {
			got, what, div = k.avg(third.v, other.v, cur.v), fmt.Sprintf("averaged with %s and %s", other.v, third.v), big.NewRat(3, 1)
		}
		f = func(v []*big.Rat) *big.Rat {
			return new(big.Rat).Quo(new(big.Rat).Add(new(big.Rat).Add(v[0], v[1]), v[2]), div)
		}
	default:
		// Written out and read back, which must change nothing.
		got, what, ops = k.must(t, cur.v.String()), "through text", ops[:1]
		f = func(v []*big.Rat) *big.Rat { return v[0] }
		if got.String() != cur.v.String() || got.IsApproximate() != cur.v.IsApproximate() {
			return link[T]{v: got}, what + ", which changed it", false
		}
	}

	// What the result may truly be: nothing is known of it if nothing is
	// known of an operand, unless it does not depend on them.
	known := true
	for _, o := range ops {
		known = known && o.truths != nil
	}
	if !known {
		// Not even zero times it, or its power zero: it may stand for no
		// number at all, as the quotient of a division truly by zero does.
		if claims(got) {
			return link[T]{v: got}, what + ", which claims something of an operand that claims nothing", false
		}
		seen["nothing certain of a value that claims nothing"]++
		return link[T]{v: got}, what, true
	}
	var truths []*big.Rat
	choice := make([]*big.Rat, len(ops))
	var each func(i int)
	each = func(i int) {
		if i == len(ops) {
			truths = append(truths, f(choice))
			return
		}
		for _, v := range ops[i].truths {
			choice[i] = v
			each(i + 1)
		}
	}
	each(0)
	truths = few(truths)
	if msg := claimError(t, k, got, truths); msg != "" {
		return link[T]{v: got}, what + ": " + msg, false
	}
	if !claims(got) {
		if (what[0] == 'r' || what[0] == 'q') && cur.v.IsTruncated() && got.IsApproximate() && ops[len(ops)-1].v.IsExact() {
			seen["rounding undecided"]++
		}
		return link[T]{v: got}, what, true
	}
	for _, v := range truths {
		if v.Num().BitLen() > 6000 {
			return link[T]{v: k.must(t, "NaN")}, what + " (true values too long to carry on)", true
		}
	}
	switch {
	case got.HasOverflow():
		seen["certain overflow carried on"]++
	case got.IsTruncated() && cur.v.IsTruncated():
		seen["truncated from truncated"]++
	case got.IsExact() && cur.v.IsTruncated():
		seen["exact from truncated"]++
	}
	return link[T]{got, truths}, what, true
}

// Nothing certain comes of a value that claims nothing: an approximate value,
// or an overflow that was only judged to be one. Such a value may truly be
// any number and, where it came of a division that was truly by zero, no
// number at all, so there is no operation whose result can be known without
// knowing it. This is the rule with no exceptions, and it is checked with
// none: every operation, with such a value in every place an operand can
// stand, against every kind of value in the other places.
func testNothingCertainOfNothing[T num[T]](t *testing.T, k kind[T]) {
	nothing := []string{
		"~~0", "~~-0", "~~1", "~~-1", "~~2", "~~-2.5", "~~0." + strings.Repeat("0", fracDigits-1) + "1",
		"~~" + k.max(), "~~-" + k.max(), "~<1", "~-<1",
	}
	others := append([]string{
		"0", "1", "-1", "2", "-3", "0.5", "10", k.max(), "-" + k.max(), "0." + strings.Repeat("0", fracDigits-1) + "1",
		"~0", "~-0", "~1", "~-1", "~0.5", "~" + k.max(), "<1", "-<1",
	}, nothing...)
	checked := 0
	check := func(got T, what string, args ...any) {
		t.Helper()
		checked++
		if claims(got) {
			t.Errorf("%s "+what+" = %s, which claims something of a value that claims nothing", append(append([]any{k.name}, args...), got)...)
		}
	}
	for _, ns := range nothing {
		n := k.must(t, ns)
		check(n.Neg(), "-(%s)", ns)
		check(n.Abs(), "|%s|", ns)
		check(k.must(t, n.String()), "%s through text", ns)
		check(k.sum(n), "sum of %s", ns)
		check(k.avg(n), "avg of %s", ns)
		for _, e := range []int{math.MinInt, -1001, -3, -2, -1, 0, 1, 2, 3, 1001, math.MaxInt} {
			check(n.Pow(e), "(%s)^%d", ns, e)
		}
		for _, mode := range allModes {
			for _, places := range []int{math.MinInt, -99, -40, -36, -18, -1, 0, 1, 18, 35, 36, 37, 99, math.MaxInt} {
				check(n.Round(places, mode), "round(%s, %d, %v)", ns, places, mode)
			}
		}
		for _, os := range others {
			o := k.must(t, os)
			check(n.Add(o), "%s + %s", ns, os)
			check(o.Add(n), "%s + %s", os, ns)
			check(n.Sub(o), "%s - %s", ns, os)
			check(o.Sub(n), "%s - %s", os, ns)
			check(n.Mul(o), "%s * %s", ns, os)
			check(o.Mul(n), "%s * %s", os, ns)
			check(n.Div(o), "%s / %s", ns, os)
			check(o.Div(n), "%s / %s", os, ns)
			check(n.Mod(o), "%s mod %s", ns, os)
			check(o.Mod(n), "%s mod %s", os, ns)
			q, r := n.DivRem(o)
			check(q, "quotient of %s by %s", ns, os)
			check(r, "remainder of %s by %s", ns, os)
			q, r = o.DivRem(n)
			check(q, "quotient of %s by %s", os, ns)
			check(r, "remainder of %s by %s", os, ns)
			check(n.Min(o), "min(%s, %s)", ns, os)
			check(o.Min(n), "min(%s, %s)", os, ns)
			check(n.Max(o), "max(%s, %s)", ns, os)
			check(o.Max(n), "max(%s, %s)", os, ns)
			check(k.sum(n, o), "sum(%s, %s)", ns, os)
			check(k.sum(o, n, o), "sum(%s, %s, %s)", os, ns, os)
			check(k.avg(o, n), "avg(%s, %s)", os, ns)
			check(k.avg(n, o, o), "avg(%s, %s, %s)", ns, os, os)
			for _, mode := range allModes {
				check(n.Quantize(o, mode), "quantize(%s, %s, %v)", ns, os, mode)
				check(o.Quantize(n, mode), "quantize(%s, %s, %v)", os, ns, mode)
			}
		}
	}
	if checked < 10_000 {
		t.Errorf("%s: only %d results were checked", k.name, checked)
	}
}

func TestNothingCertainOfNothing(t *testing.T) {
	testNothingCertainOfNothing(t, kind24)
	testNothingCertainOfNothing(t, kind32)

	// Across the widths too. Narrowed, such a value is at most an overflow
	// that is only judged to be one.
	for _, s := range []string{"~~1", "~~-2", "~~0", "~<1", "~-<1", "~~1e30", "~~-1e30"} {
		wide := MustFromString(s)
		if got := wide.Numeric24(); claims(got) {
			t.Errorf("(%s).Numeric24() = %s, which claims something", s, got)
		}
		if narrow, err := Numeric24FromString(s); err == nil {
			if got := narrow.Numeric(); claims(got) {
				t.Errorf("Numeric24 %s widened = %s, which claims something", s, got)
			}
		}
	}
}

// The text of an overflow holds the largest value of the type that wrote it.
// Read by the wider type, that of the narrower would otherwise be taken for
// an overflow of the wider: a claim that the value is beyond a range it may
// well be inside. It is NaN there, as the conversion of such a value is.
func TestOverflowTextAcrossWidths(t *testing.T) {
	a := Numeric24FromInt(600_000_000_000_000_000)
	for _, narrow := range []Numeric24{a.Add(a), a.Add(a).Neg(), a.Mul(Numeric24FromInt(2)), Numeric24MustFromString("~<1"), Numeric24MustFromString("~-<1")} {
		if !narrow.HasOverflow() {
			t.Fatalf("%s is not an overflow", narrow)
		}
		text := narrow.String()
		if got := narrow.Numeric(); !got.IsNaN() {
			t.Errorf("(%s).Numeric() = %s, want NaN", text, got)
		}
		got, err := FromString(text)
		if err != nil || !got.IsNaN() {
			t.Errorf("FromString(%q) = %s, %v; want NaN", text, got, err)
		}
		if got, err := FromString("  " + text + " "); err != nil || !got.IsNaN() {
			t.Errorf("FromString(%q, spaced) = %s, %v; want NaN", text, got, err)
		}
		var viaText, viaJSON Numeric
		raw, err := narrow.MarshalText()
		if err != nil {
			t.Fatal(err)
		}
		if err := viaText.UnmarshalText(raw); err != nil || !viaText.IsNaN() {
			t.Errorf("UnmarshalText(%q) = %s, %v; want NaN", raw, viaText, err)
		}
		if raw, err = narrow.MarshalJSON(); err != nil {
			t.Fatal(err)
		}
		if err := viaJSON.UnmarshalJSON(raw); err != nil || !viaJSON.IsNaN() {
			t.Errorf("UnmarshalJSON(%s) = %s, %v; want NaN", raw, viaJSON, err)
		}
		// What follows from it is then not known either.
		five := MustFromString("5000000000000000000")
		if q, r := five.DivRem(got); !q.IsNaN() || !r.IsNaN() || !got.Min(five).IsNaN() {
			t.Errorf("%s read wide: DivRem gave %s and %s, Min %s; want NaN", text, q, r, got.Min(five))
		}
		// Its own type reads it back as it was.
		if back := Numeric24MustFromString(text); back != narrow {
			t.Errorf("Numeric24 read %q back as %s", text, back)
		}
	}

	// Nothing else is touched: the digits after '<' are not read as a value,
	// and each type reads its own overflow back.
	limit24 := Numeric24MustFromString("<1").String()[1:]
	for _, tc := range []struct{ in, want string }{
		{"<1", "<MAX"}, {"-<1", "-<MAX"}, {"~<1", "~<MAX"}, {"<0", "<MAX"}, {"<1e99", "<MAX"}, {"<1e-99", "<MAX"},
		{"<MAX", "<MAX"}, {"-<MAX", "-<MAX"}, {"~-<MAX", "~-<MAX"},
		// One digit away from the largest Numeric24, either way, or scaled.
		{"<" + limit24[:len(limit24)-1] + "8", "<MAX"},
		{"<" + limit24[:len(limit24)-1], "<MAX"},
		{"<9" + limit24, "<MAX"},
		{"<8" + limit24[1:], "<MAX"},                     // its first digit
		{"<" + limit24[:9] + "8" + limit24[10:], "<MAX"}, // one in its second group of nine
		{"<" + limit24[:20] + "8" + limit24[21:], "<MAX"},
		{"<" + limit24 + "e1", "<MAX"},
		{"<" + limit24 + "9", "<MAX"},
		{"<" + limit24 + "0", "NaN"}, // the same value, written longer
		{"<0" + limit24, "NaN"},
		{"<+" + limit24, "NaN"},
		{"-<" + limit24, "NaN"},
		{"~<" + limit24, "NaN"},
		{"~-<" + limit24, "NaN"},
	} {
		want := strings.ReplaceAll(tc.want, "MAX", kind32.max())
		got, err := FromString(strings.ReplaceAll(tc.in, "MAX", kind32.max()))
		if err != nil || got.String() != want {
			t.Errorf("FromString(%q) = %s, %v; want %s", tc.in, got, err, want)
		}
	}
	wide := MustFromString("<1")
	if got, err := Numeric24FromString(wide.String()); err != nil || got.String() != "<"+kind24.max() {
		t.Errorf("Numeric24 read the text of a Numeric overflow as %s, %v", got, err)
	}
}

// A zero is shown without a sign by the forms that are for display, whatever
// sign its marks keep, and whatever number of places it is shown to.
func TestDisplayedZeroHasNoSign(t *testing.T) {
	for _, in := range []string{"-0.004", "~-0.004", "~~-0.004", "~-0", "~~-0", "0", "~0", "~~0"} {
		for _, n := range []fmt.Formatter{MustFromString(in), Numeric24MustFromString(in)} {
			fixed := n.(interface{ StringFixed(int) string })
			for _, tc := range []struct{ got, want string }{
				{fixed.StringFixed(2), "0.00"},
				{fixed.StringFixed(0), "0"},
				{fmt.Sprintf("%.2f", n), "0.00"},
				{fmt.Sprintf("%.1f", n), "0.0"},
				{fmt.Sprintf("%d", n), "0"},
				{fmt.Sprintf("%+d", n), "+0"},
				{fmt.Sprintf("%5.1f|", n), "  0.0|"},
			} {
				if tc.got != tc.want {
					t.Errorf("%T %s displayed as %q, want %q", n, in, tc.got, tc.want)
				}
			}
			if strings.HasSuffix(in, "0") && len(in) <= 4 {
				if got := fixed.StringFixed(fracDigits); got != "0."+strings.Repeat("0", fracDigits) {
					t.Errorf("%T %s at every place: %q", n, in, got)
				}
			}
		}
	}
	// A value that is not zero at the places shown keeps its sign, and loses
	// it at the places where it is.
	for _, tc := range []struct{ got, want string }{
		{MustFromString("~~-0.006").StringFixed(2), "-0.01"},
		{MustFromString("-0.4").StringFixed(1), "-0.4"},
		{MustFromString("-0.4").StringFixed(0), "0"},
		{fmt.Sprintf("%d|%.0f|%.1f", MustFromString("-0.4"), MustFromString("-0.4"), MustFromString("-0.4")), "0|0|-0.4"},
		{fmt.Sprintf("%d|%.0f", MustFromString("-0.6"), MustFromString("-0.6")), "0|-1"},
	} {
		if tc.got != tc.want {
			t.Errorf("displayed as %q, want %q", tc.got, tc.want)
		}
	}
	// %s takes a precision, as it does for a string.
	if got := fmt.Sprintf("%.3s|%6.2s|%-6.2s|", FromInt(12345), FromInt(12345), FromInt(12345)); got != "123|    12|12    |" {
		t.Errorf("%%s with a precision: %q", got)
	}
}
