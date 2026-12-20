package numeric

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The tests in this file came out of a mutation-testing run by an independent
// reviewer: 7,301 small changes were made to the code one at a time, and
// these are the cases that the rest of the suite did not notice. Each fails
// for at least one such change. Where the rules have changed since the run,
// the expected values here are worked out from the documented rule, not taken
// from the code.

// An overflow times, or divided by, a value of 1e9 or more. cmpOne has to look
// at the whole limbs above the units limb, which no other test reaches.
func testMutationKillOverflowScaledByLargeValue[T num[T]](t *testing.T, k kind[T]) {
	tests := []struct {
		name string
		op   func(a, b T) T
		x, y string
		want string
	}{
		{"mul", T.Mul, "<1", "1000000000", "<MAX"},
		{"mul", T.Mul, "1000000000", "<1", "<MAX"},
		{"mul", T.Mul, "-<1", "5000000000.5", "-<MAX"},
		{"mul", T.Mul, "<1", "100000000000000000", "<MAX"},
		{"div", T.Div, "<1", "1000000000", "NaN"},
		// A divisor just above one in the first fraction limb.
		{"div", T.Div, "<1", "1.5", "NaN"},
		{"div", T.Div, "<1", "1.000000001", "NaN"},
		{"div", T.Div, "-<1", "1.000000000000000001", "NaN"},
		{"mul", T.Mul, "<1", "1.5", "<MAX"},
		{"div", T.Div, "<1", "-100000000000000000", "NaN"},
		{"mod", T.Mod, "<1", "1000000000", "NaN"},
	}
	for _, tc := range tests {
		x, y := k.must(t, tc.x), k.must(t, tc.y)
		if got, want := tc.op(x, y).String(), k.sub(tc.want); got != want {
			t.Errorf("%s(%s, %s) = %s, want %s", tc.name, tc.x, tc.y, got, want)
		}
	}
	for _, y := range []string{"1000000000", "1.5", "1.000000001"} {
		q, r := k.must(t, "<1").DivRem(k.must(t, y))
		if !q.IsNaN() || !r.IsNaN() {
			t.Errorf("DivRem(<1, %s) = %s, %s; want NaN, NaN", y, q, r)
		}
	}
}

// The same for the whole limbs that only Numeric has.
func TestMutationKillOverflowScaledByLargeValueWide(t *testing.T) {
	over := MustFromString("<1")
	for _, y := range []string{"1e9", "1e18", "1e27", "-1e35", "1000000000000000000.5"} {
		v := MustFromString(y)
		if got := over.Mul(v); !got.HasOverflow() || got.Sign() != v.Sign() {
			t.Errorf("<1 * %s = %s, want an overflow of the same sign", y, got)
		}
		if got := v.Mul(over); !got.HasOverflow() || got.Sign() != v.Sign() {
			t.Errorf("%s * <1 = %s, want an overflow of the same sign", y, got)
		}
		if got := over.Div(v); !got.IsNaN() {
			t.Errorf("<1 / %s = %s, want NaN", y, got)
		}
	}
}

func TestMutationKillOverflowScaledByLargeValue(t *testing.T) {
	run(t, testMutationKillOverflowScaledByLargeValue[Numeric24], testMutationKillOverflowScaledByLargeValue[Numeric])
}

// UnmarshalJSON called directly, as a decoder other than encoding/json might,
// with string escapes the existing tests do not cover: an escape at the very
// end of the string, escaped signs and digits, hex digits in every position,
// and malformed or truncated escapes. A bad escape must be an error and leave
// the receiver alone.
func TestMutationKillJSONEscapes(t *testing.T) {
	good := []struct{ in, want string }{
		{`"\u0031"`, "1"}, // the escape ends the string
		{`"1\u0039"`, "19"},
		{`"\u002b1"`, "1"},
		{`"\u002d1"`, "-1"},
		{`"\u002D1\u002E5"`, "-1.5"},
		{`"\u007e\u003C1"`, "~<1"},
		{`"1\u0065\u002B2"`, "100"},
		{`"1\u00452"`, "100"},
	}
	for _, tc := range good {
		var n Numeric24
		if err := n.UnmarshalJSON([]byte(tc.in)); err != nil || n != Numeric24MustFromString(tc.want) {
			t.Errorf("UnmarshalJSON(%s) = %s, %v; want %s", tc.in, n, err, tc.want)
		}
	}

	bad := []string{
		`"1\"`, `"\"`, // a backslash with nothing after it
		`"12\u003"`, `"\u00"`, `"\u0"`, `"\u"`, `"\u003`, // truncated
		`"\u1031"`, `"\uf031"`, `"\ug031"`, // the first hex digit counts
		`"\u0131"`, `"\u0100"`, `"\uff31"`, // not ASCII, though the low byte is a digit
		`"\u003g"`, `"1\u003G5"`, `"\u00g1"`, `"\u003x"`, // not hex digits
		`"1\u000:"`, `"\u003/"`, // the characters either side of the digits
		`"1\b"`, `"1\n2"`, `"\x31"`, `"1\a"`, // escapes a number cannot contain, or not where they are
		`12"`, `"12`, // a quote at one end only
	}
	for _, in := range bad {
		data := []byte(in)
		data = slices.Clip(data) // nothing readable past the end
		n := Numeric24FromInt(7)
		err := n.UnmarshalJSON(data)
		if !errors.Is(err, ErrParseFormatNumeric) {
			t.Errorf("UnmarshalJSON(%s) error = %v, want one wrapping ErrParseFormatNumeric", in, err)
		}
		if n != Numeric24FromInt(7) {
			t.Errorf("UnmarshalJSON(%s) changed the receiver to %s", in, n)
		}
	}
}

// Avg divides the exact total by a count that is split into three limbs. No
// test can pass Avg more than 1e9 values, so the upper two limbs of the count
// are only reachable by driving the accumulator directly.
func TestMutationKillAvgCountAboveOneLimb(t *testing.T) {
	tests := []struct {
		x     string
		count int64
		want  string
	}{
		{"6000000000", 3_000_000_000, "2"},
		{"1", 3_000_000_000, "~0.000000000333333333333333333333333333"},
		{"-21000000033", 7_000_000_011, "-3"},
		{"3000000021000000033", 1_000_000_007_000_000_011, "3"},
		{"-5000000000000000000000000000", 5_000_000_000_000_000_000, "-1000000000"},
	}
	for _, tc := range tests {
		if int64(int(tc.count)) != tc.count {
			t.Skip("int is too narrow to count this many values")
		}
		var s wideSum
		x := MustFromString(tc.x).limbs()
		s.add(x[:])
		var zl f32
		s.avg(zl[:], int(tc.count))
		z := zl.pack()
		if got := z.String(); got != tc.want {
			t.Errorf("total %s over %d values = %s, want %s", tc.x, tc.count, got, tc.want)
		}
	}
}

// With no guard digits the bounds on a power can straddle the top of the wide
// format (1e45): the lower bound fits and the upper does not. These inputs are
// chosen so that x^e is within a few parts in 1e36 of 1e45. A reciprocal is
// then certainly below one unit, and a positive power certainly out of range.
func TestMutationKillPowBoundsStraddleWideLimit(t *testing.T) {
	saved := powFracSteps
	defer func() { powFracSteps = saved }()
	powFracSteps = []int{4}

	for _, tc := range []struct {
		x string
		e int
	}{
		{"5.179474679231211134755174677960953365", 63},
		{"4.393970560760791177159360028024216623", 70},
		{"4.134646229406208200958458847401391813", 73},
		{"2.610157215682536785339580652991155333", 108},
		{"2.166810320805334472250384452926572929", 134},
	} {
		if got := Numeric24MustFromString(tc.x).Pow(-tc.e).String(); got != "~0" {
			t.Errorf("Numeric Pow(%s, %d) = %s, want ~0", tc.x, -tc.e, got)
		}
		if got := MustFromString(tc.x).Pow(-tc.e).String(); got != "~0" {
			t.Errorf("Numeric Pow(%s, %d) = %s, want ~0", tc.x, -tc.e, got)
		}
	}
	// Positive powers whose last step is the one that straddles the limit.
	for _, tc := range []struct {
		x string
		e int
	}{
		{"4.393970560760791177159360028024216623", 70},
		{"2.610157215682536785339580652991155333", 108},
		{"2.192345972483446951517571691709933221", 132},
		{"2.166810320805334472250384452926572929", 134},
	} {
		if got := MustFromString(tc.x).Pow(tc.e); !got.HasOverflow() || got.Sign() < 0 {
			t.Errorf("Numeric Pow(%s, %d) = %s, want a positive overflow", tc.x, tc.e, got)
		}
	}
}

// With no guard digits, 1/x^e can be bracketed by Q and Q+1 where the upper
// bound divides exactly. The truth is strictly below that bound, so it
// truncates to Q. Here x^2 (or x^3, x^4) is a hair above 2.5, 1.25 and 6.25.
func TestMutationKillPowRecipExactUpperBound(t *testing.T) {
	saved := powFracSteps
	defer func() { powFracSteps = saved }()
	powFracSteps = []int{4}

	for _, tc := range []struct {
		x    string
		e    int
		want string
	}{
		{"1.581138830084189665999446772216359267", -2, "~0.399999999999999999999999999999999999"},
		{"1.118033988749894848204586834365638118", -2, "~0.799999999999999999999999999999999999"},
		{"1.842015749320193302889911416789903611", -3, "~0.159999999999999999999999999999999999"},
		{"1.581138830084189665999446772216359267", -4, "~0.159999999999999999999999999999999999"},
	} {
		if got := Numeric24MustFromString(tc.x).Pow(tc.e).String(); got != tc.want {
			t.Errorf("Numeric Pow(%s, %d) = %s, want %s", tc.x, tc.e, got, tc.want)
		}
		if got := MustFromString(tc.x).Pow(tc.e).String(); got != tc.want {
			t.Errorf("Numeric Pow(%s, %d) = %s, want %s", tc.x, tc.e, got, tc.want)
		}
	}
}

// Special values in the second operand, and flags on an addition that
// overflows. The existing table has a NaN on the left of a multiplication but
// not on the right, and only exact operands where a sum leaves the range.
func testMutationKillSpecialOperands[T num[T]](t *testing.T, k kind[T]) {
	tests := []struct {
		name string
		op   func(a, b T) T
		x, y string
		want string
	}{
		{"mul", T.Mul, "1", "NaN", "NaN"},
		{"mul", T.Mul, "0", "NaN", "NaN"},
		{"mul", T.Mul, "<1", "NaN", "NaN"},
		{"mul", T.Mul, "~0", "NaN", "NaN"},
		// An overflow scaled by something below one is unknown, however
		// many of the operands are marked inexact.
		{"mul", T.Mul, "~0.5", "~<1", "NaN"},
		{"mul", T.Mul, "~<1", "~0", "NaN"},
		{"mul", T.Mul, "~-<1", "~0.999999999999999999999999999999999999", "NaN"},
		{"add", T.Add, "MAX", "~1", "~<MAX"},
		{"add", T.Add, "~1", "MAX", "~<MAX"},
		{"add", T.Add, "~MAX", "~MAX", "~<MAX"},
		{"sub", T.Sub, "~MAX", "-1", "~<MAX"},
		{"add", T.Add, "-MAX", "~-1", "~-<MAX"},
		// A quotient that leaves the range is an exact overflow, whatever
		// digits the division had to drop.
		{"div", T.Div, "MAX", "0.17", "<MAX"},
		{"div", T.Div, "-MAX", "0.17", "-<MAX"},
		{"div", T.Div, "5", "0.000000000000000000000000000000000003", "<MAX"},
	}
	for _, tc := range tests {
		x, y := k.must(t, k.sub(tc.x)), k.must(t, k.sub(tc.y))
		if got, want := tc.op(x, y).String(), k.sub(tc.want); got != want {
			t.Errorf("%s(%s, %s) = %s, want %s", tc.name, tc.x, tc.y, got, want)
		}
	}
}

func TestMutationKillSpecialOperands(t *testing.T) {
	run(t, testMutationKillSpecialOperands[Numeric24], testMutationKillSpecialOperands[Numeric])
}

// divWide at its full width with a quotient digit that is estimated one too
// large, so that the add-back step runs with a divisor of wideMax limbs. The
// estimate comes from the top limbs only: 5e8 / 5e8 = 1, but the divisor's
// last limb makes it larger than the dividend, so the true quotient is zero.
func TestMutationKillDivWideAddBackFullWidth(t *testing.T) {
	for _, m := range []int{3, wideMax - 1, wideMax} {
		u, v, q := make([]uint32, wideMax), make([]uint32, wideMax), make([]uint32, wideMax)
		u[wideMax-m] = radix / 2
		v[wideMax-m] = radix / 2
		v[wideMax-1] = 1
		// u = 5e8 * radix^(m-1), v = u + 1.
		if rem := divWide(q, u, v); !rem || !isZeroMag(q) {
			t.Errorf("divWide with a %d-limb divisor: quotient %v, remainder %v; want zero and true", m, q, rem)
		}
		// u*radix / v = radix - 1 remainder 5e8*radix^(m-1) - (radix - 1), once
		// more through the add-back step when the dividend has room to shift.
		if m < wideMax {
			copy(u, u[1:])
			u[wideMax-1] = 0
			clear(q)
			rem := divWide(q, u, v)
			if !rem || q[wideMax-1] != maxLimb || !isZeroMag(q[:wideMax-1]) {
				t.Errorf("divWide with a %d-limb divisor: quotient %v, remainder %v; want 999999999 and true", m, q, rem)
			}
		}
	}
}

// A power just below the top of the type, computed first at a precision too
// low to place it: the upper bound is past the top while the lower bound, and
// the truth, are not. That must be retried with more precision, not reported
// as an overflow.
func TestMutationKillPowUpperBoundPastMax(t *testing.T) {
	saved := powFracSteps
	defer func() { powFracSteps = saved }()
	powFracSteps = []int{4, wideMaxFrac}

	for _, tc := range []struct {
		x    string
		e    int
		want string
	}{
		{"3.511191734215131321348645897086215042", 33, "~999999999999999999.999999999999999999810355055216882938"},
		{"3.383855153428234082473783616745620300", 34, "~999999999999999999.99999999999999999986417632601734512"},
		{"1.823348000868441165871640818221622013", 69, "~999999999999999999.999999999999999998355348420852119544"},
	} {
		if got := Numeric24MustFromString(tc.x).Pow(tc.e).String(); got != tc.want {
			t.Errorf("Numeric Pow(%s, %d) = %s, want %s", tc.x, tc.e, got, tc.want)
		}
	}
	for _, tc := range []struct {
		x    string
		e    int
		want string
	}{
		{"3.511191734215131321348645897086215042", 66, "~999999999999999999999999999999999999.620710110433765876860046017066780099"},
		{"3.383855153428234082473783616745620300", 68, "~999999999999999999999999999999999999.728352652034690240700598286921718463"},
	} {
		if got := MustFromString(tc.x).Pow(tc.e).String(); got != tc.want {
			t.Errorf("Numeric Pow(%s, %d) = %s, want %s", tc.x, tc.e, got, tc.want)
		}
	}
}

// With the working precision at the type's own, one truncated product leaves
// the upper bound exactly one unit above the lower. The truth lies strictly
// between them, so the lower bound is the answer and nothing needs retrying.
// A square is one multiplication and a power whose last product is the only
// inexact one is settled before the bounds are needed, so Pow no longer gets
// here with a single truncation; the bounds are driven directly.
func TestMutationKillPowSingleTruncation(t *testing.T) {
	for _, tc := range []struct {
		x    string
		want string
	}{
		{"1.000000000000000000000000000000000001", "1.000000000000000000000000000000000002"},
		{"3.000000000000000000000000000000000007", "9.000000000000000000000000000000000042"},
		{"0.999999999999999999999999999999999999", "0.999999999999999999999999999999999998"},
	} {
		x24, x := Numeric24MustFromString(tc.x), MustFromString(tc.x)
		l24, l := x24.limbs(), x.limbs()
		var zl24 f24
		var zl f32
		work := make([]uint32, 5*(wideWhole+fracLimbs))
		st := powTry(zl24[:], l24[:], 2, false, fracLimbs, work)
		if z24 := zl24.pack(); st != powInexact || z24.String() != tc.want {
			t.Errorf("Numeric24 powTry(%s^2) = %s, status %d; want %s, inexact", tc.x, z24, st, tc.want)
		}
		clear(work)
		st = powTry(zl[:], l[:], 2, false, fracLimbs, work)
		if z := zl.pack(); st != powInexact || z.String() != tc.want {
			t.Errorf("Numeric powTry(%s^2) = %s, status %d; want %s, inexact", tc.x, z, st, tc.want)
		}
		// Through the public API the same squares are one multiplication.
		if got := x.Pow(2).String(); got != "~"+tc.want {
			t.Errorf("Pow(%s, 2) = %s, want ~%s", tc.x, got, tc.want)
		}
		if got := x.Neg().Pow(2).String(); got != "~"+tc.want {
			t.Errorf("Pow(-%s, 2) = %s, want ~%s", tc.x, got, tc.want)
		}
	}
}

// Parser corners the table in testParse does not reach: white space other
// than a blank and a newline, the characters next to the digits in ASCII, a
// dropped non-zero digit followed by dropped zeros, and digits lost at both
// ends of the same number.
func testMutationKillParse[T num[T]](t *testing.T, k kind[T]) {
	zeros := strings.Repeat("0", 36)
	good := []struct{ in, want string }{
		{" NaN", "NaN"},
		{"\t\nNaN\r\n", "NaN"},
		{"\v\f\r 1.5 \r\f\v", "1.5"},
		{"\r1", "1"},
		{"0." + zeros + "10", "~0"},
		{"0." + zeros + "1000000000", "~0"},
		{"1." + zeros + "50", "~1"},
		{"-2." + zeros + "0100", "~-2"},
		// Too large and with a digit below the last place: an overflow, and
		// an overflow says nothing more about what was dropped.
		{"1" + zeros + zeros + "." + zeros + "1", "<MAX"},
		{"-1" + zeros + zeros + "." + zeros + "1", "-<MAX"},
	}
	for _, tc := range good {
		got, err := k.parse(tc.in)
		if err != nil || got.String() != k.sub(tc.want) {
			t.Errorf("parse(%q) = %s, %v; want %s", tc.in, got, err, k.sub(tc.want))
		}
	}

	bad := []struct {
		in   string
		want error
	}{
		{":", ErrInvalidCharacter}, // the character after '9'
		{"1:", ErrInvalidCharacter},
		{":1", ErrInvalidCharacter},
		{"1.:", ErrInvalidCharacter},
		{"1e:", ErrInvalidCharacter},
		{"1e1:", ErrInvalidCharacter},
		{"/", ErrInvalidCharacter}, // the character before '0'
		{"1/2", ErrInvalidCharacter},
		{"\x0e1", ErrInvalidCharacter}, // the control character after '\r'
		{"1\x0e", ErrInvalidCharacter},
		{"\x081", ErrInvalidCharacter}, // and the one before '\t'
		{".x", ErrNoDigitsInInput},
		{"-.x", ErrNoDigitsInInput},
	}
	for _, tc := range bad {
		got, err := k.parse(tc.in)
		if !errors.Is(err, tc.want) || !errors.Is(err, ErrParseFormatNumeric) || !got.IsNaN() {
			t.Errorf("parse(%q) = %s, %v; want NaN and %v", tc.in, got, err, tc.want)
		}
	}
}

func TestMutationKillParse(t *testing.T) {
	run(t, testMutationKillParse[Numeric24], testMutationKillParse[Numeric])
}

// The text of a parse error: how much of the input is echoed, and how the
// offending byte is described.
func TestMutationKillParseErrorText(t *testing.T) {
	whole := strings.Repeat("x", maxErrorEcho)
	_, err := Numeric24FromString(whole)
	if err == nil || !strings.HasSuffix(err.Error(), ": "+strconv.Quote(whole)) {
		t.Errorf("input of exactly maxErrorEcho bytes: error %v does not echo it whole", err)
	}
	_, err = Numeric24FromString(whole + "y")
	if want := ": " + strconv.Quote(whole) + "... (" + strconv.Itoa(maxErrorEcho+1) + " bytes)"; err == nil || !strings.HasSuffix(err.Error(), want) {
		t.Errorf("input one byte longer: error %v does not end in %s", err, want)
	}

	for _, tc := range []struct{ in, want string }{
		{"\x7f", `invalid character: '\x7f'`},
		{"\x80", "byte 0x80"},
		{"\xff", "byte 0xff"},
		{"1e5x", `invalid character: 'x'`},
	} {
		_, err := Numeric24FromString(tc.in)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("Numeric24FromString(%q): error %v does not contain %s", tc.in, err, tc.want)
		}
	}
}

// The longest text any value has is an inexact negative overflow of the wide
// type: three markers, 72 digits and the decimal point. It must still fit the
// stack buffer String formats into, so that the returned string stays the
// only allocation.
func TestMutationKillLongestTextAllocations(t *testing.T) {
	v := MustFromString("~-<1")
	if got := len(v.String()); got != 3+72+1 {
		t.Fatalf("longest text is %d bytes, want 76", got)
	}
	if SkipAllocationTests() {
		t.Skip("allocation counts are not meaningful under coverage or the race detector")
	}
	short := Numeric24MustFromString("-1.5")
	var out []byte
	runAllocs(t, []allocCase{
		{"String of the longest value", 1, func() { allocInt = len(v.String()) }},
		// The marshalers return a new slice, sized right the first time.
		{"MarshalJSON of the longest value", 1, func() { out, _ = v.MarshalJSON() }},
		{"MarshalText of the longest value", 1, func() { out, _ = v.MarshalText() }},
		{"MarshalJSON", 1, func() { out, _ = short.MarshalJSON() }},
		{"MarshalBinary", 1, func() { out, _ = short.MarshalBinary() }},
		{"MarshalBinary 32", 1, func() { out, _ = v.MarshalBinary() }},
	})
	if len(out) != 32 {
		t.Errorf("Numeric binary encoding is %d bytes, want 32", len(out))
	}
}

// divWide through the add-back step with a limb of the restored remainder
// that comes to exactly zero with a carry: the comparison that detects the
// carry has to be >=, not >. The operands were found by differential fuzzing
// of that mutant; the expected quotient is recomputed here with math/big.
func TestMutationKillDivWideAddBackCarry(t *testing.T) {
	u := []uint32{
		0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
		499999998, 469958962, 615643428, 369521310, 886520184, 245471842,
		208464275, 819748765, 793297164, 999999984, 459252299, 999999999,
		999999982, 500000000, 469958459, 939916921, 999999998, 999999998,
	}
	v := []uint32{499999999, 500, 555560881, 1000, 633392961, 2, 999999999, 0, 9, 0, 0, 0, 0, 500000001}

	toBig := func(x []uint32) *big.Int {
		b := new(big.Int)
		for _, d := range x {
			b.Mul(b, big.NewInt(radix)).Add(b, big.NewInt(int64(d)))
		}
		return b
	}
	want, wantRem := new(big.Int).QuoRem(toBig(u), toBig(v), new(big.Int))

	q := make([]uint32, len(u))
	rem := divWide(q, u, v)
	if got := toBig(q); got.Cmp(want) != 0 || rem != (wantRem.Sign() != 0) {
		t.Errorf("divWide = %s remainder %v, want %s remainder %v", got, rem, want, wantRem.Sign() != 0)
	}
}

// Int64 of whole numbers around 2^64, where the whole part no longer fits the
// uint64 it is gathered into. The existing table jumps from just past 2^63 to
// 1e19 and 1e30 and misses the values whose wrapped remainder looks valid.
func TestMutationKillInt64Beyond64Bits(t *testing.T) {
	tests := []struct {
		in   string
		want int64
		ok   bool
	}{
		{"18446744073709551615", math.MaxInt64, false}, // 2^64 - 1
		{"18446744073709551616", math.MaxInt64, false}, // 2^64
		{"18446744073709551617", math.MaxInt64, false},
		{"18999999999999999999", math.MaxInt64, false},
		{"19000000000000000000", math.MaxInt64, false},
		{"19999999999999999999.5", math.MaxInt64, false},
		{"27670116110564327424", math.MaxInt64, false}, // 2^64 + 2^63
		{"36893488147419103232", math.MaxInt64, false}, // 2^65
		{"-18999999999999999999", math.MinInt64, false},
		{"-19000000000000000000", math.MinInt64, false},
		{"-36893488147419103232", math.MinInt64, false},
	}
	for _, tc := range tests {
		n := MustFromString(tc.in)
		if got, ok := n.Int64(); got != tc.want || ok != tc.ok {
			t.Errorf("Numeric(%s).Int64() = %d, %v; want %d, %v", tc.in, got, ok, tc.want, tc.ok)
		}
		if got := n.Int(); got != tc.want {
			t.Errorf("Numeric(%s).Int() = %d, want %d", tc.in, got, tc.want)
		}
	}
}

// UnmarshalBinary must reject a flag bit on every limb that has no flag, not
// only the last, and name the length it wants.
func TestMutationKillBinaryFlagBits(t *testing.T) {
	bin, _ := Numeric24MustFromString("-1.5").MarshalBinary()
	for limb := 4; limb < len(bin)/4; limb++ {
		data := append([]byte(nil), bin...)
		data[4*limb] |= 0x80
		n := Numeric24FromInt(7)
		if err := n.UnmarshalBinary(data); !errors.Is(err, ErrInvalidBinary) || n != Numeric24FromInt(7) {
			t.Errorf("Numeric: flag bit on limb %d: got %s, %v; want ErrInvalidBinary and no change", limb, n, err)
		}
	}
	bin32, _ := MustFromString("-1.5").MarshalBinary()
	for limb := 4; limb < len(bin32)/4; limb++ {
		data := append([]byte(nil), bin32...)
		data[4*limb] |= 0x80
		n := FromInt(7)
		if err := n.UnmarshalBinary(data); !errors.Is(err, ErrInvalidBinary) || n != FromInt(7) {
			t.Errorf("Numeric: flag bit on limb %d: got %s, %v; want ErrInvalidBinary and no change", limb, n, err)
		}
	}

	var n Numeric24
	if err := n.UnmarshalBinary(bin[:5]); err == nil || !strings.Contains(err.Error(), "got 5 bytes, want 24") {
		t.Errorf("short input: error %v, want it to say got 5 bytes, want 24", err)
	}
	var n32 Numeric
	if err := n32.UnmarshalBinary(bin); err == nil || !strings.Contains(err.Error(), "got 24 bytes, want 32") {
		t.Errorf("Numeric encoding given to Numeric: error %v, want it to say got 24 bytes, want 32", err)
	}
}

// fmt verbs in the combinations the existing table leaves out: zero padding
// under the text verbs and for NaN, a precision of zero under %s, %f with
// more than nine and with 37 decimals, and %f of a value that rounds out of
// range.
func TestMutationKillFormat(t *testing.T) {
	limit := kind24.max()
	tests := []struct{ format, in, want string }{
		// The '0' flag pads with zeros only under the numeric verbs.
		{"%06v", "1.5", "   1.5"},
		{"%07v", "-1.5", "   -1.5"},
		{"%06s", "1.5", "   1.5"},
		{"%07q", "1.5", `  "1.5"`},
		{"%06.2f", "NaN", "   NaN"},
		{"%06d", "NaN", "   NaN"},
		{"%06g", "NaN", "   NaN"},
		{"%+e", "NaN", "NaN"},
		{"%+.1f", "NaN", "NaN"},

		// %d truncates toward zero, and a zero has no sign.
		{"%d", "-0.6", "0"},
		{"%d", "-0.04", "0"},
		{"%d", "-1.96", "-1"},
		{"%+d", "0.6", "+0"},

		{"%.0s", "1.5", ""},
		{"%.1s", "-1.5", "-"},

		// Digits past the first fraction limb survive %f.
		{"%.12f", "0.123456789012", "0.123456789012"},
		{"%.10f", "0.12345678915", "0.1234567892"},
		{"%.36f", "0.000000000000000000000000000000000001", "0.000000000000000000000000000000000001"},
		// One and thirty-three places more than the type holds.
		{"%.37f", "1.5", "1.5" + strings.Repeat("0", 36)},
		{"%.69f", "0.25", "0.25" + strings.Repeat("0", 67)},

		// Rounding for display can leave the range, which prints as the
		// limit of the range: the value is finite.
		{"%.0f", limit, "1000000000000000000"},
		{"%.2f", "-" + limit, "-1000000000000000000.00"},
		{"%22.0f", limit, "   1000000000000000000"},
	}
	for _, tc := range tests {
		if got := fmt.Sprintf(tc.format, Numeric24MustFromString(tc.in)); got != tc.want {
			t.Errorf("Sprintf(%q, %s) = %q, want %q", tc.format, tc.in, got, tc.want)
		}
	}
}

// Quantize to a step whose trailing limbs are all zero. The division cancels
// those limbs against the dividend, and the cancelled dividend limbs include
// the ones that carry the flag bits. An inexact value has lost digits beyond
// its last place, away from zero, so a mode that rounds away from zero moves
// it a whole step even when its stored digits are a multiple of the step,
// and the result is exact.
func testMutationKillQuantizeFlagLimbsCancelled[T num[T]](t *testing.T, k kind[T]) {
	tests := []struct {
		x, q string
		mode RoundMode
		want string
	}{
		{"3", "1", RoundAway, "3"},
		{"~3", "1", RoundAway, "4"},
		{"~3", "1", RoundCeiling, "4"},
		{"~3", "1", RoundFloor, "3"},
		{"~3", "1", RoundTowards, "3"},
		{"~3", "1", RoundHalfUp, "3"},
		{"~-3", "1", RoundFloor, "-4"},
		{"~-3", "1", RoundCeiling, "-3"},
		{"-5000000000", "1000000000", RoundAway, "-5000000000"},
		{"5000000000", "1000000000", RoundCeiling, "5000000000"},
		{"~5000000000", "1000000000", RoundAway, "6000000000"},
		{"~5000000000", "1000000000", RoundCeiling, "6000000000"},
		{"~5000000000", "1000000000", RoundHalfEven, "5000000000"},
		{"~-5000000000", "1000000000", RoundFloor, "-6000000000"},
		{"~-5000000000", "1000000000", RoundAway, "-6000000000"},
		{"~-5000000000", "1000000000", RoundTowards, "-5000000000"},
		{"~5000000000.5", "1000000000", RoundAway, "6000000000"},
		// Exactly half a step, with digits lost beyond it: above half.
		{"~5500000000", "1000000000", RoundHalfDown, "6000000000"},
		{"5500000000", "1000000000", RoundHalfDown, "5000000000"},
	}
	for _, tc := range tests {
		got := k.must(t, tc.x).Quantize(k.must(t, tc.q), tc.mode)
		if got.String() != tc.want {
			t.Errorf("%s Quantize(%s, %s, %v) = %s, want %s", k.name, tc.x, tc.q, tc.mode, got, tc.want)
		}
	}
}

func TestMutationKillQuantizeFlagLimbsCancelled(t *testing.T) {
	run(t, testMutationKillQuantizeFlagLimbsCancelled[Numeric24], testMutationKillQuantizeFlagLimbsCancelled[Numeric])
}

// DivRem with flags on either operand: which operand each flag of the result
// is taken from. An overflow divided by an exact value of one or less in
// size, or by an inexact one below a half, is certainly still out of range;
// by an inexact value nearer one it may not be. The remainder of an overflow
// is never known.
func testMutationKillDivRemFlags[T num[T]](t *testing.T, k kind[T]) {
	tests := []struct{ x, y, q, r string }{
		{"7", "~2", "~~3", "~~1"},
		{"-7", "~2", "~~-3", "~~-1"},
		{"~7", "~2", "~~3", "~~1"},
		{"<1", "~1", "NaN", "NaN"},
		{"<1", "~0.5", "NaN", "NaN"},
		{"<1", "~0.4", "~<MAX", "NaN"},
		{"~<1", "1", "~<MAX", "NaN"},
		{"-<1", "-0.5", "<MAX", "NaN"},
		{"-<1", "0.5", "-<MAX", "NaN"},
		{"~-<1", "-1", "~<MAX", "NaN"},
	}
	for _, tc := range tests {
		q, r := k.must(t, tc.x).DivRem(k.must(t, tc.y))
		if q.String() != k.sub(tc.q) || r.String() != k.sub(tc.r) {
			t.Errorf("%s DivRem(%s, %s) = %s, %s; want %s, %s", k.name, tc.x, tc.y, q, r, k.sub(tc.q), tc.r)
		}
	}
}

func TestMutationKillDivRemFlags(t *testing.T) {
	run(t, testMutationKillDivRemFlags[Numeric24], testMutationKillDivRemFlags[Numeric])
}

// Rounding corners: a unit one place above the top digit, where the half-way
// decision has to see every lower limb, and an inexact negative zero, which
// stands for a value just below zero.
func testMutationKillRoundCorners[T num[T]](t *testing.T, k kind[T]) {
	// half is exactly half of the first unit beyond the range of the type, and
	// above adds one to its second limb, leaving every other limb zero.
	half := "5" + strings.Repeat("0", k.wholeDigits-1)
	above := "5" + strings.Repeat("0", 16) + "1" + strings.Repeat("0", k.wholeDigits-18)
	tests := []struct {
		in     string
		places int
		mode   RoundMode
		want   string
	}{
		{above, -k.wholeDigits, RoundHalfDown, "<MAX"},
		{above, -k.wholeDigits, RoundHalfEven, "<MAX"},
		{"-" + above, -k.wholeDigits, RoundHalfDown, "-<MAX"},
		{half[:k.wholeDigits-1] + "1", -k.wholeDigits, RoundHalfDown, "<MAX"},
		{half, -k.wholeDigits, RoundHalfDown, "0"},
		{half, -k.wholeDigits, RoundHalfUp, "<MAX"},

		// At or beyond the last place a rounding to nearest has nothing to
		// decide, and leaves the value as it is.
		{"~-0", 36, RoundHalfUp, "~~-0"},
		{"~-0", 40, RoundTowards, "0"},
		{"~-0", 40, RoundCeiling, "0"},
		{"~-0", 0, RoundHalfUp, "0"},
		{"~-0", 0, RoundTowards, "0"},
		// Down from just below zero is one whole unit below zero.
		{"~-0", 0, RoundFloor, "-1"},
		{"~-0", 2, RoundAway, "-0.01"},
		{"~0", 0, RoundCeiling, "1"},
	}
	for _, tc := range tests {
		got := k.must(t, tc.in).Round(tc.places, tc.mode)
		if got.String() != k.sub(tc.want) {
			t.Errorf("%s Round(%s, %d, %v) = %s, want %s", k.name, tc.in, tc.places, tc.mode, got, k.sub(tc.want))
		}
		var zero T
		if tc.want == "0" && any(got) != any(zero) {
			t.Errorf("%s Round(%s, %d, %v) is not the canonical zero", k.name, tc.in, tc.places, tc.mode)
		}
	}
}

func TestMutationKillRoundCorners(t *testing.T) {
	run(t, testMutationKillRoundCorners[Numeric24], testMutationKillRoundCorners[Numeric])
}

// Quantize with special operands: the sign and the inexact mark of the
// result. An overflow stays one when the limit of the range, rounded the same
// way, is still out of range; with a step that is itself inexact that can
// only be said of a mode that rounds outward.
func testMutationKillQuantizeSpecial[T num[T]](t *testing.T, k kind[T]) {
	tests := []struct {
		x, q string
		mode RoundMode
		want string
	}{
		{"<1", "1", RoundTowards, "<MAX"},
		{"<1", "0.5", RoundFloor, "<MAX"},
		{"-<1", "1", RoundTowards, "-<MAX"},
		{"-<1", "1", RoundHalfUp, "-<MAX"},
		{"<1", "-1", RoundTowards, "<MAX"},
		{"<1", "~1", RoundTowards, "NaN"},
		{"<1", "~-1", RoundHalfUp, "NaN"},
		{"<1", "~1", RoundAway, "~<MAX"},
		{"-<1", "~1", RoundFloor, "~-<MAX"},
		{"-<1", "~1", RoundCeiling, "NaN"},
		{"~<1", "1", RoundHalfUp, "~<MAX"},
		{"1.234", "~0.01", RoundHalfUp, "~~1.23"},
		{"-1.234", "~0.01", RoundHalfUp, "~~-1.23"},
		{"-1.234", "~-0.01", RoundTowards, "~~-1.23"},
	}
	for _, tc := range tests {
		got := k.must(t, tc.x).Quantize(k.must(t, tc.q), tc.mode)
		if got.String() != k.sub(tc.want) {
			t.Errorf("%s Quantize(%s, %s, %v) = %s, want %s", k.name, tc.x, tc.q, tc.mode, got, k.sub(tc.want))
		}
	}
}

func TestMutationKillQuantizeSpecial(t *testing.T) {
	run(t, testMutationKillQuantizeSpecial[Numeric24], testMutationKillQuantizeSpecial[Numeric])
}

// Float64 of a value too small for the nine-decimal shortcut must not take
// it: the digits beyond the ninth place are all there is.
func TestMutationKillFloat64TinyValues(t *testing.T) {
	for _, in := range []string{
		"0.000000000000000001", "0.000000000000000000000000001", "0.000000000000000000000000000000000001",
		"1.000000000000000001", "0.000000001000000001", "-0.000000000000000001",
		"0.000000000000000001000000001", "123.000000000000000000000000001",
	} {
		want, err := strconv.ParseFloat(in, 64)
		if err != nil {
			t.Fatal(err)
		}
		if got := MustFromString(in).Float64(); got != want {
			t.Errorf("Numeric(%s).Float64() = %v, want %v", in, got, want)
		}
		if got := Numeric24MustFromString(in).Float64(); got != want {
			t.Errorf("Numeric24(%s).Float64() = %v, want %v", in, got, want)
		}
	}
}

// The tests below came out of a third run, over every source file of the
// final code: 3,380 mutants. The review in pull request 1 has the figures.

// The error from the strict parsers says why the text was refused, and
// echoes it under the same limit as every other parse error.
func TestMutationKillStrictErrorText(t *testing.T) {
	t.Run("Numeric24", func(t *testing.T) { testStrictErrorText(t, kind24) })
	t.Run("Numeric", func(t *testing.T) { testStrictErrorText(t, kind32) })
}

func testStrictErrorText[T num[T]](t *testing.T, k kind[T]) {
	t.Helper()
	atLimit := "0." + strings.Repeat("0", maxErrorEcho-3) + "1" // exactly maxErrorEcho bytes, and inexact
	for _, tc := range []struct{ in, want string }{
		{"NaN", `: not a number: "NaN"`},
		{"", `: not a number: ""`},
		{"1e40", `: out of range: "1e40"`},
		{"-<1", `: out of range: "-<1"`},
		{"~1", `: inexact: "~1"`},
		{"1e-37", `: inexact: "1e-37"`},
		{atLimit, ": inexact: " + strconv.Quote(atLimit)},
		{atLimit + "1", ": inexact: " + strconv.Quote(atLimit) + "... (" + strconv.Itoa(maxErrorEcho+1) + " bytes)"},
	} {
		for name, parse := range map[string]func() (T, error){
			"Parse":      func() (T, error) { return k.strict(tc.in) },
			"ParseBytes": func() (T, error) { return k.strictBytes([]byte(tc.in)) },
		} {
			got, err := parse()
			if !errors.Is(err, ErrNotExact) || !strings.HasSuffix(err.Error(), tc.want) || !got.IsNaN() {
				t.Errorf("%s %s(%q) = %s, %v; want NaN and an ErrNotExact ending in %s", k.name, name, tc.in, got, err, tc.want)
			}
		}
	}
}

// The divider is handed work areas for the quotient and the remainder, and
// must not depend on what they held before.
func TestMutationKillDivMagIgnoresOldContents(t *testing.T) {
	r := seeded(53)
	for range soak(20_000) {
		n := 6 + 2*r.Intn(2)
		x, y := make([]uint32, n), make([]uint32, n)
		for i := range x {
			if r.Intn(3) > 0 {
				x[i] = uint32(r.Intn(radix))
			}
			if r.Intn(3) == 0 {
				y[i] = uint32(r.Intn(radix))
			}
		}
		if isZeroMag(y) {
			y[r.Intn(n)] = 1
		}
		shift, qEnd := 0, n-1-fracLimbs
		if r.Intn(2) == 0 {
			shift, qEnd = fracLimbs, n-1
		}
		cleanQ, cleanR := make([]uint32, n), make([]uint32, n)
		want := divMag(cleanQ, cleanR, x, y, shift, qEnd)
		dirtyQ, dirtyR := make([]uint32, n), make([]uint32, n)
		for i := range dirtyQ {
			dirtyQ[i], dirtyR[i] = uint32(r.Intn(radix)), uint32(r.Intn(radix))
		}
		got := divMag(dirtyQ, dirtyR, x, y, shift, qEnd)
		if got != want || !slices.Equal(dirtyQ, cleanQ) || !slices.Equal(dirtyR, cleanR) {
			t.Fatalf("divMag(%v, %v, shift %d) into used work areas gave %v %v %+v, into clean ones %v %v %+v",
				x, y, shift, dirtyQ, dirtyR, got, cleanQ, cleanR, want)
		}
	}
}

// The tests below came out of an independent re-check of the mutants that
// survived the third run: three reviewers were given the survivors, without
// the reasons they had been judged harmless, and asked to break each one.

// An append into a slice that already has room allocates nothing, one into
// nil allocates once, and reading a long JSON string that has no escapes
// copies nothing.
func TestMutationKillAppendAndJSONAllocations(t *testing.T) {
	if SkipAllocationTests() {
		t.Skip("allocation counts are not meaningful under coverage or the race detector")
	}
	wide := MustFromString("-123456789012345678901234567890123456.123456789012345678901234567890123456")
	narrow := Numeric24MustFromString("-123456789012345678.123456789012345678901234567890123456")
	long := []byte(`"` + strings.Repeat("0", 200) + `12.5"`)
	var out []byte
	var n Numeric
	var n24 Numeric24
	var err error
	runAllocs(t, []allocCase{
		{"AppendBinary to nil", 1, func() { out, _ = wide.AppendBinary(nil) }},
		{"Numeric24 AppendBinary to nil", 1, func() { out, _ = narrow.AppendBinary(nil) }},
		{"UnmarshalJSON of 206 bytes without escapes", 0, func() { err = n.UnmarshalJSON(long) }},
		{"Numeric24 UnmarshalJSON of 206 bytes without escapes", 0, func() { err = n24.UnmarshalJSON(long) }},
	})
	if err != nil || n.String() != "12.5" || n24.String() != "12.5" || len(out) != 24 {
		t.Errorf("read %s and %s, %v; wrote %d bytes", n, n24, err, len(out))
	}
	// The marshalers return a slice of exactly the size of what they wrote.
	for name, b := range map[string][]byte{
		"Numeric.MarshalBinary":   must(wide.MarshalBinary()),
		"Numeric24.MarshalBinary": must(narrow.MarshalBinary()),
	} {
		if cap(b) != len(b) {
			t.Errorf("%s returned %d bytes in a slice with room for %d", name, len(b), cap(b))
		}
	}
}

func must(b []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return b
}

// Which error a JSON escape gives. An escape that cannot be part of a number
// is refused as an invalid character before the text is parsed; one that can
// be decoded is decoded, and the parser then says what is wrong with the
// text.
func TestMutationKillJSONEscapeErrors(t *testing.T) {
	for _, tc := range []struct {
		json string
		want error
	}{
		{`"--\u0080"`, ErrInvalidCharacter},   // not ASCII: refused as an escape
		{`"--\u00ff"`, ErrInvalidCharacter},   //
		{`"--\u007f"`, ErrMultipleMinusSigns}, // the last ASCII code: decoded, then parsed
		{`"--\u002f"`, ErrMultipleMinusSigns}, // a hex digit f
		{`"--\u002F"`, ErrMultipleMinusSigns},
		{`"--\n"`, ErrMultipleMinusSigns},
		{`"--\q"`, ErrInvalidCharacter},
		// An escape for white space is white space, and so cannot stand in
		// the middle of a number, where dropping it would join two.
		{`"1\t2"`, ErrInvalidCharacter},
		{`"1\f2"`, ErrInvalidCharacter},
		{`"1\r2"`, ErrInvalidCharacter},
		{`"1\n2"`, ErrInvalidCharacter},
		{`"1\b2"`, ErrInvalidCharacter},
	} {
		var n Numeric
		var n24 Numeric24
		for _, err := range []error{n.UnmarshalJSON([]byte(tc.json)), n24.UnmarshalJSON([]byte(tc.json))} {
			if !errors.Is(err, tc.want) || !errors.Is(err, ErrParseFormatNumeric) {
				t.Errorf("UnmarshalJSON(%s): %v, want %v", tc.json, err, tc.want)
			}
		}
	}
}

// writeLog is an fmt.State that records each Write, to see how formatted
// output is delivered and not only what it adds up to.
type writeLog struct {
	fmt.State

	writes []string
}

func (w *writeLog) Write(b []byte) (int, error) {
	w.writes = append(w.writes, string(b))
	return w.State.Write(b)
}

type logged struct {
	n   Numeric
	log *[]string
}

func (l logged) Format(f fmt.State, verb rune) {
	w := &writeLog{State: f}
	l.n.Format(w, verb)
	*l.log = w.writes
}

// Formatted output arrives in as few writes as it needs: one when there is
// nothing to pad, and never an empty one.
func TestMutationKillFormatWrites(t *testing.T) {
	for _, tc := range []struct {
		format string
		value  string
		want   []string
	}{
		{"%d", "12345", []string{"12345"}},
		{"%5d", "12345", []string{"12345"}},  // exactly the width
		{"%05d", "12345", []string{"12345"}}, //
		{"%3d", "-12345", []string{"-12345"}},
		{"%03d", "-12345", []string{"-12345"}}, // wider than the width
		{"%7d", "12345", []string{"  ", "12345"}},
		{"%-7d", "12345", []string{"12345", "  "}},
		{"%33d", "5", []string{strings.Repeat(" ", 32), "5"}}, // exactly one block of padding
		{"%34d", "5", []string{strings.Repeat(" ", 32), " ", "5"}},
		{"%8.2f", "1.005", []string{"    ", "1.01"}},
		{"%s", "1.5", []string{"1.5"}},
		{"%5s", "1.5", []string{"  ", "1.5"}},
	} {
		var writes []string
		out := fmt.Sprintf(tc.format, logged{MustFromString(tc.value), &writes})
		if !slices.Equal(writes, tc.want) || out != strings.Join(tc.want, "") {
			t.Errorf("Sprintf(%q, %s) = %q in writes %q, want %q", tc.format, tc.value, out, writes, tc.want)
		}
	}
}
