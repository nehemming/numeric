package numeric

import (
	"encoding"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"slices"
	"strings"
	"testing"
)

// Every test here runs against both Numeric24 and Numeric through the generic
// helpers in oracle_test.go. Where the two differ only in range, the expected
// text uses MAX for the largest value the type can hold.

// run executes a test body once per type.
func run(t *testing.T, f24 func(*testing.T, kind[Numeric24]), f32 func(*testing.T, kind[Numeric])) {
	t.Run(kind24.name, func(t *testing.T) { f24(t, kind24) })
	t.Run(kind32.name, func(t *testing.T) { f32(t, kind32) })
}

// max returns the text of the largest value of the type.
func (k kind[T]) max() string {
	return strings.Repeat("9", k.wholeDigits) + "." + strings.Repeat("9", fracDigits)
}

// sub replaces MAX in an expectation with the type's largest value.
func (k kind[T]) sub(s string) string { return strings.ReplaceAll(s, "MAX", k.max()) }

func (k kind[T]) is32() bool { return k.wholeDigits == 36 }

func testParse[T num[T]](t *testing.T, k kind[T]) {
	// want32 is given only where Numeric's wider range changes the answer.
	tests := []struct{ in, want, want32 string }{
		{"0", "0", ""},
		{"-0", "0", ""},
		{"+0", "0", ""},
		{"0.0", "0", ""},
		{"-0.000", "0", ""},
		{"00012.3400", "12.34", ""},
		{".5", "0.5", ""},
		{"5.", "5", ""},
		{"-.5", "-0.5", ""},
		{"+42.1", "42.1", ""},
		{"  12.5  ", "12.5", ""},
		{"\t7\n", "7", ""},

		// Exponents.
		{"1e3", "1000", ""},
		{"1E3", "1000", ""},
		{"1e+2", "100", ""},
		{"1.5e-3", "0.0015", ""},
		{"0.1e1", "1", ""},
		{"100e-2", "1", ""},
		{"0e99", "0", ""},
		{"0e-99", "0", ""},
		{"0.000e99999999999999999999999999", "0", ""},
		{"1e17", "100000000000000000", ""},
		{"1e18", "<MAX", "1000000000000000000"},
		{"0.000001e24", "<MAX", "1000000000000000000"},
		{"1e35", "<MAX", "100000000000000000000000000000000000"},
		{"1e36", "<MAX", ""},
		{"-1e20", "-<MAX", "-100000000000000000000"},
		{"1e-36", "0.000000000000000000000000000000000001", ""},
		{"1e-37", "~0", ""},
		{"-1e-37", "~-0", ""},
		{"123456789e-50", "~0.000000000000000000000000000000000000", "~0.000000000000000000000000000000000000"},

		// Exponents far outside anything representable must not wrap round.
		{"1e18446744073709551617", "<MAX", ""},
		{"1e9223372036854775808", "<MAX", ""},
		{"1e-18446744073709551617", "~0", ""},
		{"-1e-9223372036854775808", "~-0", ""},

		// Range limits.
		{"999999999999999999", "999999999999999999", ""},
		{"999999999999999999.999999999999999999999999999999999999", "999999999999999999.999999999999999999999999999999999999", ""},
		{"-999999999999999999.999999999999999999999999999999999999", "-999999999999999999.999999999999999999999999999999999999", ""},
		{"1999999999999999999", "<MAX", "1999999999999999999"},
		{"999999999999999999.9999999999999999999999999999999999991", "~999999999999999999.999999999999999999999999999999999999", ""},
		{"1.0000000000000000000000000000000000001", "~1", ""},
		{"12345678901234567.1234567890123456789012345678901234567", "~12345678901234567.123456789012345678901234567890123456", ""},
		{"0." + strings.Repeat("0", 200), "0", ""},
		{strings.Repeat("0", 200) + "1", "1", ""},
		{strings.Repeat("9", 37), "<MAX", ""},

		// Markers.
		{"NaN", "NaN", ""},
		{"", "NaN", ""},
		{"   ", "NaN", ""},
		{"~1.23", "~1.23", ""},
		{"-~1", "~-1", ""},
		{"~0", "~0", ""},
		{"~-0", "~-0", ""},
		{"<1.23", "<MAX", ""},
		{"-<1", "-<MAX", ""},
		{"~-<1", "~-<MAX", ""},
		{"<~-5", "~-<MAX", ""},
	}
	for _, tc := range tests {
		want := tc.want
		if k.is32() && tc.want32 != "" {
			want = tc.want32
		}
		want = k.sub(want)
		// The 123456789e-50 case is written long-hand above only to make the
		// intent readable; the canonical form trims the zeros.
		if strings.HasPrefix(want, "~0.") && strings.Trim(want[3:], "0") == "" {
			want = "~0"
		}
		got, err := k.parse(tc.in)
		if err != nil {
			t.Errorf("parse(%q): unexpected error: %v", abbreviate(tc.in), err)
			continue
		}
		if got.String() != want {
			t.Errorf("parse(%q) = %s, want %s", abbreviate(tc.in), got, want)
		}
		// Whatever was parsed must read back to the identical value.
		if back := k.must(t, got.String()); any(back) != any(got) {
			t.Errorf("parse(%q): %s did not round-trip", abbreviate(tc.in), got)
		}
	}
}

func abbreviate(s string) string {
	if len(s) > 60 {
		return s[:60] + "..."
	}
	return s
}

func TestParse(t *testing.T) { run(t, testParse[Numeric24], testParse[Numeric]) }

func testParseErrors[T num[T]](t *testing.T, k kind[T]) {
	tests := []struct {
		in   string
		want error
	}{
		{"abc", ErrInvalidCharacter},
		{"abc.def", ErrInvalidCharacter},
		{"1-2", ErrInvalidCharacter},
		{"1.5-", ErrInvalidCharacter},
		{"1-e5", ErrInvalidCharacter},
		{"1 2", ErrInvalidCharacter},
		{"1_000", ErrInvalidCharacter},
		{"1,000", ErrInvalidCharacter},
		{"0x10", ErrInvalidCharacter},
		{"1e5x", ErrInvalidCharacter},
		{"1ex", ErrInvalidCharacter},
		{"nan", ErrInvalidCharacter},
		{"NaN1", ErrInvalidCharacter},
		{"-NaN", ErrInvalidCharacter},
		{"Inf", ErrInvalidCharacter},
		{"1~", ErrInvalidCharacter},
		{"１２３", ErrInvalidCharacter}, // full-width digits are not digits
		{"1.2.3", ErrInvalidDecimalPoint},
		{"1e5.2", ErrInvalidDecimalPoint},
		{"1e", ErrNoExponentValue},
		{"1e+", ErrNoExponentValue},
		{"1.5E-", ErrNoExponentValue},
		{"1e5e2", ErrMultipleExponents},
		{"1ee5", ErrMultipleExponents},
		{"1e+-5", ErrMultipleExponentSigns},
		{"1e5-", ErrMultipleExponentSigns},
		{"e5", ErrNoDigitsInInput},
		{".", ErrNoDigitsInInput},
		{".e5", ErrNoDigitsInInput},
		{"+", ErrNoDigitsInInput},
		{"-", ErrNoDigitsInInput},
		{"~", ErrNoDigitsInInput},
		{"<", ErrNoDigitsInInput},
		{"~-<", ErrNoDigitsInInput},
		{"--1", ErrMultipleMinusSigns},
		{"+-1", ErrMultipleMinusSigns},
		{"-+1", ErrMultiplePlusSigns},
		{"++1", ErrMultiplePlusSigns},
		{"~~~1", ErrMultipleUnderflowSymbols},
		{"~-~<~1", ErrMultipleUnderflowSymbols},
		{"<<1", ErrMultipleOverflowSymbols},
	}
	for _, tc := range tests {
		got, err := k.parse(tc.in)
		if !errors.Is(err, tc.want) {
			t.Errorf("parse(%q): error = %v, want %v", tc.in, err, tc.want)
		}
		if !errors.Is(err, ErrParseFormatNumeric) {
			t.Errorf("parse(%q): error %v does not wrap ErrParseFormatNumeric", tc.in, err)
		}
		// A caller that ignores the error must not be handed a usable number.
		if !got.IsNaN() {
			t.Errorf("parse(%q) returned %s alongside an error, want NaN", tc.in, got)
		}
	}
}

func TestParseErrors(t *testing.T) { run(t, testParseErrors[Numeric24], testParseErrors[Numeric]) }

// TestParseHostileInput checks the parser against input built to hurt it:
// it must neither panic nor let a huge rejected input balloon the error.
func TestParseHostileInput(t *testing.T) {
	huge := strings.Repeat("9", 1<<20)
	for _, in := range []string{
		huge,
		"0." + huge,
		huge + "e-" + huge,
		"1e" + huge,
		"1e-" + huge,
		strings.Repeat("~", 1000),
		strings.Repeat("-", 1000),
		strings.Repeat(".", 1000),
		strings.Repeat("e", 1000),
		"\x00\xff\xfe",
	} {
		n, err := Numeric24FromString(in)
		if err != nil && len(err.Error()) > 4*maxErrorEcho+200 {
			t.Errorf("error for %d-byte input is %d bytes long", len(in), len(err.Error()))
		}
		_ = n.String()
		n32, _ := FromString(in)
		_ = n32.String()
	}

	_, err := Numeric24FromString(huge + "x")
	if err == nil || !strings.Contains(err.Error(), "bytes)") {
		t.Errorf("long invalid input: error %v does not report its truncation", err)
	}
	// Control characters in the input must be escaped, not echoed raw.
	_, err = Numeric24FromString("1\n2")
	if err == nil || strings.Contains(err.Error(), "\n") {
		t.Errorf("error %q contains a raw newline", err)
	}
}

func testSpecialArithmetic[T num[T]](t *testing.T, k kind[T]) {
	type op func(T, T) T
	add := func(a, b T) T { return a.Add(b) }
	sub := func(a, b T) T { return a.Sub(b) }
	mul := func(a, b T) T { return a.Mul(b) }
	div := func(a, b T) T { return a.Div(b) }
	mod := func(a, b T) T { return a.Mod(b) }
	third := "0." + strings.Repeat("3", fracDigits)
	tests := []struct {
		name string
		op   op
		x, y string
		want string
	}{
		{"add", add, "NaN", "1", "NaN"},
		{"add", add, "1", "NaN", "NaN"},
		{"add", add, "<1", "1", "<MAX"},
		{"add", add, "1", "<1", "<MAX"},
		// Moved back toward zero by any amount, an overflow may be in range
		// again: MAX + 1 - 1 is MAX.
		{"add", add, "-1", "<1", "NaN"},
		{"add", add, "<1", "-1", "NaN"},
		{"add", add, "1", "-<1", "NaN"},
		{"add", add, "-<1", "1", "NaN"},
		{"add", add, "<1", "-0.000000000000000000000000000000000001", "NaN"},
		{"add", add, "<1", "~-0", "NaN"},
		{"sub", sub, "<1", "1", "NaN"},
		{"sub", sub, "-<1", "-1", "NaN"},
		{"sub", sub, "1", "<1", "NaN"},
		// Moved further out, or not at all, it is still an overflow.
		{"add", add, "-<1", "-1", "-<MAX"},
		{"add", add, "-1", "-<1", "-<MAX"},
		{"add", add, "<1", "0", "<MAX"},
		{"add", add, "0", "-<1", "-<MAX"},
		{"add", add, "<1", "~0", "~<MAX"},
		{"add", add, "-<1", "~-0", "~-<MAX"},
		{"sub", sub, "<1", "-1", "<MAX"},
		{"sub", sub, "<1", "0", "<MAX"},
		{"sub", sub, "-<1", "0", "-<MAX"},
		{"sub", sub, "-<1", "1", "-<MAX"},
		{"sub", sub, "0", "<1", "-<MAX"},
		{"sub", sub, "-1", "<1", "-<MAX"},
		{"sub", sub, "<1", "~-0", "~<MAX"},
		{"add", add, "<1", "<1", "<MAX"},
		{"add", add, "<1", "-<1", "NaN"},
		{"add", add, "MAX", "0.000000000000000000000000000000000001", "<MAX"},
		{"add", add, "MAX", "0", "MAX"},
		{"add", add, "-5", "5", "0"},
		{"add", add, "~1", "1", "~2"},
		{"add", add, "~1", "-1", "~0"},
		{"sub", sub, "<1", "<1", "NaN"},
		{"sub", sub, "-<1", "<1", "-<MAX"},
		{"sub", sub, "-MAX", "0.000000000000000000000000000000000001", "-<MAX"},
		{"sub", sub, "0", "0", "0"},
		{"sub", sub, "5", "5", "0"},
		{"sub", sub, "0", "5", "-5"},
		// The stored values cancel: what is left has the sign of whatever the
		// one inexact operand dropped.
		{"sub", sub, "1", "~1", "~-0"},
		{"sub", sub, "~1", "1", "~0"},
		{"sub", sub, "~1", "~1", "~~0"}, // two truncated values: only approximate
		{"sub", sub, "-1", "~-1", "~0"},
		{"sub", sub, "0", "~0", "~-0"},
		{"sub", sub, "~-0", "0", "~-0"},
		{"add", add, "~-0", "0", "~-0"},
		{"add", add, "0", "~-0", "~-0"},
		{"add", add, "~0", "~-0", "~~0"},
		{"add", add, "~-0", "~-0", "~~-0"},
		// A truncated value and an exact one give the true sum, cut short:
		// one unit less than the stored digits when the exact one outweighs
		// it from the other side of zero.
		{"sub", sub, "3", "~1", "~1." + strings.Repeat("9", 36)},
		{"add", add, "~-1", "3", "~1." + strings.Repeat("9", 36)},
		{"add", add, "~1", "-3", "~-1." + strings.Repeat("9", 36)},
		{"sub", sub, "~3", "1", "~2"},
		{"add", add, "~1", "2", "~3"},
		{"sub", sub, "0.000000000000000000000000000000000001", "~0", "~0"},
		{"add", add, "~~1", "2", "~~3"},
		{"sub", sub, "3", "~~1", "~~2"},
		{"add", add, "~1", "~2", "~~3"},
		{"add", add, "~-1", "1", "~-0"},
		// Exactly zero times or divided by anything is exactly zero.
		{"mul", mul, "~5", "0", "0"},
		{"mul", mul, "0", "~-5", "0"},
		{"mul", mul, "~<1", "0", "~~0"}, // it may stand for no number at all
		{"mul", mul, "<1", "0", "0"},
		{"mul", mul, "-<1", "0", "0"},
		{"mul", mul, "0", "-<1", "0"},
		{"mul", mul, "~0", "5", "~~0"},
		{"div", div, "0", "<1", "0"},
		{"div", div, "0", "~-5", "0"},
		{"div", div, "0", "~0", "NaN"},
		{"div", div, "~0", "<1", "NaN"},
		{"sub", sub, "NaN", "NaN", "NaN"},

		{"mul", mul, "NaN", "0", "NaN"},
		{"mul", mul, "-1", "0", "0"}, // never a negative zero
		{"mul", mul, "0", "-1", "0"},
		{"mul", mul, "<1", "0", "0"},
		{"mul", mul, "0", "<1", "0"},
		{"mul", mul, "<1", "~0", "NaN"},
		{"mul", mul, "<1", "-2", "-<MAX"},
		{"mul", mul, "<1", "1", "<MAX"},
		{"mul", mul, "-1", "<1", "-<MAX"},
		{"mul", mul, "<1", "~1", "NaN"}, // an inexact one may be either side of one
		// An inexact factor has an error of unknown size, so it has to be
		// well clear of one.
		{"mul", mul, "<1", "~1.000000000000000000000000000000000001", "NaN"},
		{"mul", mul, "<1", "~1.999999999999999999999999999999999999", "NaN"},
		{"mul", mul, "~-2", "<1", "~-<MAX"},
		{"mul", mul, "<1", "~1000000000", "~<MAX"},
		{"mul", mul, "~-5000000000.5", "<1", "~-<MAX"},
		{"mul", mul, "<1", "~2", "~<MAX"},
		{"mul", mul, "<1", "<1", "<MAX"},
		{"mul", mul, "-<1", "<1", "-<MAX"},
		// Scaled down, an overflow may or may not be back in range.
		{"mul", mul, "<1", "0.5", "NaN"},
		{"mul", mul, "0.999999999999999999999999999999999999", "<1", "NaN"},
		{"mul", mul, "<1", "~0.5", "NaN"},
		{"mul", mul, "-<1", "-<1", "<MAX"},
		{"mul", mul, "MAX", "MAX", "<MAX"},
		{"mul", mul, "-MAX", "MAX", "-<MAX"},
		{"mul", mul, "1e-20", "1e-20", "~0"},
		{"mul", mul, "-1e-20", "1e-20", "~-0"},
		{"mul", mul, "~2", "3", "~~6"}, // what was lost is tripled
		{"mul", mul, "~2", "1", "~2"},
		{"mul", mul, "-1", "~2", "~-2"},
		{"mul", mul, "~~2", "1", "~~2"},
		{"mul", mul, "~~2", "0", "~~0"},
		{"mul", mul, "~~-2", "0", "~~0"},
		{"mul", mul, "~2", "0", "0"},
		{"mul", mul, "0.5", "0.5", "0.25"},

		{"div", div, "1", "0", "NaN"},
		{"div", div, "0", "0", "NaN"},
		{"div", div, "1", "~0", "NaN"},
		{"div", div, "0", "5", "0"},
		{"div", div, "0", "-5", "0"},
		{"div", div, "1", "3", "~" + third},
		{"div", div, "-1", "3", "~-" + third},
		{"div", div, "~6", "2", "~3"}, // by a whole number: still the true value cut short
		{"div", div, "~7", "-2", "~-3.5"},
		{"div", div, "~1", "3", "~" + third},
		{"div", div, "~6", "0.5", "~~12"},
		{"div", div, "6", "~2", "~~3"},
		{"div", div, "~~6", "2", "~~3"},
		{"div", div, "0", "~~3", "~~0"}, // an approximate divisor may be zero
		{"div", div, "0", "~<1", "~~0"}, // and so may one only judged to be out of range
		{"div", div, "0", "<1", "0"},
		{"div", div, "0", "~0", "NaN"}, // digits of zero divide nothing
		{"div", div, "0", "~3", "0"},
		{"div", div, "<1", "1", "<MAX"},
		{"div", div, "<1", "-1", "-<MAX"},
		{"div", div, "<1", "0.5", "<MAX"},
		{"div", div, "-<1", "-0.000000000000000000000000000000000001", "<MAX"},
		{"div", div, "<1", "~0.5", "NaN"}, // an inexact divisor must be well clear of one
		{"div", div, "<1", "~0.999999999999999999999999999999999999", "NaN"},
		{"div", div, "<1", "~0.499999999999999999999999999999999999", "~<MAX"},
		{"div", div, "<1", "~-0.25", "~-<MAX"},
		// Scaled down, an overflow may or may not be back in range.
		{"div", div, "<1", "2", "NaN"},
		{"div", div, "<1", "-2", "NaN"},
		{"div", div, "<1", "1.000000000000000000000000000000000001", "NaN"},
		{"div", div, "<1", "~1", "NaN"},
		{"div", div, "2", "<1", "NaN"},
		{"div", div, "<1", "<1", "NaN"},
		{"div", div, "1", "0.000000000000000000000000000000000001", "<MAX"},
		{"div", div, "NaN", "1", "NaN"},

		{"mod", mod, "5.5", "2", "1.5"},
		{"mod", mod, "-5.5", "2", "-1.5"},
		{"mod", mod, "5.5", "-2", "1.5"},
		{"mod", mod, "6", "2", "0"},
		{"mod", mod, "-6", "2", "0"},
		{"mod", mod, "1", "0", "NaN"},
		{"mod", mod, "<1", "2", "NaN"},
		{"mod", mod, "1", "<1", "1"}, // a finite value is all remainder
		{"mod", mod, "~-1", "<1", "~-1"},
		{"mod", mod, "<1", "<1", "NaN"},
		{"mod", mod, "0", "~3", "0"},
		// The quotient here is far too large to hold; the remainder is not.
		{"mod", mod, "100000000000000000", "0.000000000000000000000000000000000003", "0.000000000000000000000000000000000001"},
	}
	for _, tc := range tests {
		x, y := k.must(t, k.sub(tc.x)), k.must(t, k.sub(tc.y))
		if got, want := tc.op(x, y).String(), k.sub(tc.want); got != want {
			t.Errorf("%s(%s, %s) = %s, want %s", tc.name, tc.x, tc.y, got, want)
		}
	}
}

func TestSpecialArithmetic(t *testing.T) {
	run(t, testSpecialArithmetic[Numeric24], testSpecialArithmetic[Numeric])
}

func testDivRem[T num[T]](t *testing.T, k kind[T]) {
	tests := []struct{ x, y, q, r, q32 string }{
		{"7", "2", "3", "1", ""},
		{"-7", "2", "-3", "-1", ""},
		{"7", "-2", "-3", "1", ""},
		{"-7", "-2", "3", "-1", ""},
		{"1", "3", "0", "1", ""},
		{"10", "0.3", "33", "0.1", ""},
		{"0", "5", "0", "0", ""},
		{"1e17", "0.001", "<MAX", "0", "100000000000000000000"},
		{"1", "0", "NaN", "NaN", ""},
		{"NaN", "1", "NaN", "NaN", ""},
		{"<1", "2", "NaN", "NaN", ""},
		{"<1", "1", "<MAX", "NaN", ""},
		{"<1", "-0.5", "-<MAX", "NaN", ""},
		{"1", "<1", "0", "1", ""},
		{"-5", "-<1", "0", "-5", ""},
		{"~5", "<1", "0", "~5", ""},
		{"<1", "<1", "NaN", "NaN", ""},
		{"0", "~3", "0", "0", ""},
		{"0", "<1", "0", "0", ""},
		{"~7", "2", "~~3", "~~1", ""},
		{"0", "~~3", "~~0", "~~0", ""},
		{"~~5", "<1", "~~0", "~~5", ""},
		// An overflow reached through an inexact value is only judged to be
		// out of range: it may truly be any size, or zero.
		{"5", "~<1", "~~0", "~~5", ""},
		{"-5", "~-<1", "~~0", "~~-5", ""},
		{"~5", "~<1", "~~0", "~~5", ""},
		{"~~5", "~<1", "~~0", "~~5", ""},
		{"0", "~<1", "~~0", "~~0", ""},
		{"5", "<1", "0", "5", ""},
		{"~5", "<1", "0", "~5", ""},
	}
	for _, tc := range tests {
		wantQ := tc.q
		if k.is32() && tc.q32 != "" {
			wantQ = tc.q32
		}
		q, r := k.must(t, tc.x).DivRem(k.must(t, tc.y))
		if q.String() != k.sub(wantQ) || r.String() != k.sub(tc.r) {
			t.Errorf("DivRem(%s, %s) = %s, %s; want %s, %s", tc.x, tc.y, q, r, k.sub(wantQ), tc.r)
		}
	}
}

func TestDivRem(t *testing.T) { run(t, testDivRem[Numeric24], testDivRem[Numeric]) }

func testRound[T num[T]](t *testing.T, k kind[T]) {
	tests := []struct {
		in     string
		places int
		mode   RoundMode
		want   string
		want32 string
	}{
		{"123.987", 0, RoundTowards, "123", ""},
		{"-123.987", 0, RoundTowards, "-123", ""},
		{"123.001", 0, RoundAway, "124", ""},
		{"-123.001", 0, RoundAway, "-124", ""},
		{"123", 0, RoundAway, "123", ""},
		{"2.5", 0, RoundHalfDown, "2", ""},
		{"2.5", 0, RoundHalfUp, "3", ""},
		{"2.5", 0, RoundHalfEven, "2", ""},
		{"3.5", 0, RoundHalfEven, "4", ""},
		{"-2.5", 0, RoundHalfUp, "-3", ""},
		{"-2.5", 0, RoundHalfDown, "-2", ""},
		{"-2.5", 0, RoundHalfEven, "-2", ""},
		{"-2.5", 0, RoundCeiling, "-2", ""},
		{"-2.5", 0, RoundFloor, "-3", ""},
		{"2.1", 0, RoundCeiling, "3", ""},
		{"2.1", 0, RoundFloor, "2", ""},
		{"-0.4", 0, RoundHalfUp, "0", ""}, // no negative zero
		{"-0.4", 0, RoundCeiling, "0", ""},
		{"1.2345", 2, RoundHalfUp, "1.23", ""},
		{"1.235", 2, RoundHalfUp, "1.24", ""},
		{"1.225", 2, RoundHalfEven, "1.22", ""},
		{"1.999999999", 9, RoundHalfUp, "1.999999999", ""},
		{"1.9999999995", 9, RoundHalfUp, "2", ""}, // carry across a limb
		{"0.999999999999999999999999999999999999", 35, RoundHalfUp, "1", ""},

		// Half-way decisions must look at every discarded digit, not only
		// those in the same limb as the cut.
		{"0.5000000001", 0, RoundHalfDown, "1", ""},
		{"0.50000000000000000001", 0, RoundHalfDown, "1", ""},
		{"0.500000000000000000000000000000000001", 0, RoundHalfEven, "1", ""},
		{"2.5000000000000000000000000001", 0, RoundHalfEven, "3", ""},

		// Places at and beyond the precision leave the value alone.
		{"1.5", 36, RoundHalfUp, "1.5", ""},
		{"1.5", 40, RoundHalfUp, "1.5", ""},
		{"1.5", math.MaxInt, RoundHalfUp, "1.5", ""},
		// An inexact value there has only its lost digits to round. A directed
		// mode can tell which way they fall; a half mode cannot tell whether
		// they reach half a unit, and leaves the value as it is.
		{"~1.2", 36, RoundAway, "1.200000000000000000000000000000000001", ""},
		{"~1.2", 36, RoundTowards, "1.2", ""},
		{"~1.2", 36, RoundCeiling, "1.200000000000000000000000000000000001", ""},
		{"~1.2", 36, RoundFloor, "1.2", ""},
		{"~-1.2", math.MaxInt, RoundFloor, "-1.200000000000000000000000000000000001", ""},
		{"~-1.2", 36, RoundCeiling, "-1.2", ""},
		{"~0", 36, RoundAway, "0.000000000000000000000000000000000001", ""},
		{"~-0", 36, RoundTowards, "0", ""},
		{"~MAX", 36, RoundAway, "<MAX", ""},
		{"~1.2", 40, RoundHalfEven, "~~1.2", ""},
		{"~1.2", 36, RoundHalfUp, "~~1.2", ""},
		{"~1.2", 36, RoundHalfDown, "~~1.2", ""},

		// Rounding clears the inexact marker. An inexact value has lost
		// digits beyond the last place, away from zero, and they decide a
		// rounding that the stored digits leave on the boundary.
		{"~1.25", 1, RoundHalfUp, "1.3", ""},
		{"~1.25", 1, RoundHalfDown, "1.3", ""},
		{"~1.25", 1, RoundHalfEven, "1.3", ""},
		{"~1.35", 1, RoundHalfEven, "1.4", ""},
		{"~-1.25", 1, RoundHalfDown, "-1.3", ""},
		{"~1.2", 1, RoundAway, "1.3", ""},
		{"~1.2", 1, RoundTowards, "1.2", ""},
		{"~1.2", 1, RoundCeiling, "1.3", ""},
		{"~1.2", 1, RoundFloor, "1.2", ""},
		{"~-1.2", 1, RoundCeiling, "-1.2", ""},
		{"~-1.2", 1, RoundFloor, "-1.3", ""},
		{"~2", 0, RoundCeiling, "3", ""},
		{"~-0", 0, RoundFloor, "-1", ""},
		{"~-0", 0, RoundCeiling, "0", ""},
		{"~0", 2, RoundAway, "0.01", ""},
		{"~0", 2, RoundTowards, "0", ""},
		{"~0", 2, RoundHalfUp, "0", ""},
		{"~-0", 2, RoundHalfEven, "0", ""},
		// Off the boundary the lost digits cannot matter and the result is exact.
		{"~1.2", 1, RoundHalfUp, "1.2", ""},
		{"~1.2", 1, RoundHalfEven, "1.2", ""},
		{"~1.21", 1, RoundAway, "1.3", ""},
		{"~1.21", 1, RoundTowards, "1.2", ""},
		{"~1.26", 1, RoundHalfDown, "1.3", ""},
		{"~1.24", 1, RoundHalfUp, "1.2", ""},
		{"~MAX", 0, RoundAway, "<MAX", ""},
		// An overflow is still one unless the rounding unit is larger than the range.
		{"<1", -18, RoundTowards, "<MAX", ""},
		{"<1", -19, RoundTowards, "NaN", "<MAX"},
		{"<1", -36, RoundTowards, "NaN", "<MAX"},
		{"<1", -37, RoundAway, "<MAX", ""}, // rounded further out
		{"<1", -37, RoundCeiling, "<MAX", ""},
		{"<1", -37, RoundFloor, "NaN", ""},
		{"-<1", -37, RoundFloor, "-<MAX", ""},
		{"-<1", -37, RoundCeiling, "NaN", ""},
		{"<1", -37, RoundHalfUp, "NaN", ""},
		{"<1", math.MinInt, RoundAway, "<MAX", ""},
		{"<1", 2, RoundMode(99), "NaN", ""},

		// Left of the decimal point.
		{"12345", -2, RoundHalfUp, "12300", ""},
		{"12350", -2, RoundHalfEven, "12400", ""},
		{"12350", -2, RoundTowards, "12300", ""},
		{"-12351", -2, RoundFloor, "-12400", ""},
		{"499", -3, RoundHalfUp, "0", ""},
		{"500", -3, RoundHalfUp, "1000", ""},
		{"5", -17, RoundHalfUp, "0", ""},

		// A unit beyond the range leaves zero, or an overflow when the mode
		// rounds up to it.
		{"1", -18, RoundHalfUp, "0", ""},
		{"499999999999999999.9", -18, RoundHalfUp, "0", ""},
		{"500000000000000000", -18, RoundHalfUp, "<MAX", "1000000000000000000"},
		{"500000000000000000", -18, RoundHalfEven, "0", ""},
		{"500000000000000000", -18, RoundHalfDown, "0", ""},
		{"500000000000000000.1", -18, RoundHalfDown, "<MAX", "1000000000000000000"},
		{"-500000000000000000", -18, RoundHalfUp, "-<MAX", "-1000000000000000000"},
		{"MAX", -36, RoundHalfUp, "0", "<MAX"},
		{"1", -36, RoundHalfUp, "0", ""},
		{"1", -36, RoundAway, "<MAX", ""},
		{"1", -36, RoundCeiling, "<MAX", ""},
		{"-1", -36, RoundCeiling, "0", ""},
		{"-0.1", -40, RoundFloor, "-<MAX", ""},
		{"0", -40, RoundAway, "0", ""},
		{"~0", -40, RoundAway, "<MAX", ""}, // a tiny amount, rounded away to a unit beyond the range
		{"~0", -40, RoundHalfUp, "0", ""},
		{"~-0", -40, RoundTowards, "0", ""},
		{"MAX", -37, RoundHalfUp, "0", ""},
		{"1", math.MinInt, RoundHalfUp, "0", ""},
		{"1", math.MinInt, RoundAway, "<MAX", ""},
		{"1", math.MinInt, RoundMode(99), "NaN", ""},

		// A carry off the top of the range is an overflow, not a wrap to zero.
		{"999999999999999999.9", 0, RoundHalfUp, "<MAX", "1000000000000000000"},
		{"-999999999999999999.5", 0, RoundAway, "-<MAX", "-1000000000000000000"},
		{"MAX", 35, RoundHalfUp, "<MAX", ""},
		{"MAX", 0, RoundTowards, strings.Repeat("9", k.wholeDigits), ""},

		{"NaN", 0, RoundHalfUp, "NaN", ""},
		{"<1", 0, RoundHalfUp, "<MAX", ""},
		{"-<1", 2, RoundTowards, "-<MAX", ""},
		{"1.5", 0, RoundMode(99), "NaN", ""},
		{"1.5", 40, RoundMode(-1), "NaN", ""},
	}
	for _, tc := range tests {
		want := tc.want
		if k.is32() && tc.want32 != "" {
			want = tc.want32
		}
		got := k.must(t, k.sub(tc.in)).Round(tc.places, tc.mode)
		if got.String() != k.sub(want) {
			t.Errorf("Round(%s, %d, %v) = %s, want %s", tc.in, tc.places, tc.mode, got, k.sub(want))
		}
		// The mark survives only where the table says so.
		if !got.IsNaN() && !got.HasOverflow() && !got.IsExact() && !strings.HasPrefix(want, "~") {
			t.Errorf("Round(%s, %d, %v) = %s is not exact", tc.in, tc.places, tc.mode, got)
		}
	}
}

func TestRound(t *testing.T) { run(t, testRound[Numeric24], testRound[Numeric]) }

func TestRoundHelpers(t *testing.T) {
	tests := []struct{ in, trunc0, trunc2, floor, ceil string }{
		{"123.987", "123", "123.98", "123", "124"},
		{"-123.987", "-123", "-123.98", "-124", "-123"},
		{"1.5", "1", "1.5", "1", "2"},
		{"-1.5", "-1", "-1.5", "-2", "-1"},
		{"7", "7", "7", "7", "7"},
		{"-0.2", "0", "-0.2", "-1", "0"},
		{"NaN", "NaN", "NaN", "NaN", "NaN"},
	}
	for _, tc := range tests {
		n, n32 := Numeric24MustFromString(tc.in), MustFromString(tc.in)
		got := []string{n.Truncate(0).String(), n.Truncate(2).String(), n.Floor().String(), n.Ceil().String()}
		got32 := []string{n32.Truncate(0).String(), n32.Truncate(2).String(), n32.Floor().String(), n32.Ceil().String()}
		want := []string{tc.trunc0, tc.trunc2, tc.floor, tc.ceil}
		if !slices.Equal(got, want) || !slices.Equal(got32, want) {
			t.Errorf("%s: truncate/floor/ceil = %v and %v, want %v", tc.in, got, got32, want)
		}
	}
}

func testQuantize[T num[T]](t *testing.T, k kind[T]) {
	tests := []struct {
		x, q string
		mode RoundMode
		want string
	}{
		{"1.2345", "0.01", RoundHalfUp, "1.23"},
		{"1.235", "0.01", RoundHalfUp, "1.24"},
		{"1.235", "0.01", RoundHalfEven, "1.24"},
		{"1.225", "0.01", RoundHalfEven, "1.22"},
		{"7", "2", RoundHalfUp, "8"},
		{"7", "2", RoundHalfDown, "6"},
		{"7", "2", RoundHalfEven, "8"},
		{"5", "2", RoundHalfEven, "4"},
		{"17", "5", RoundTowards, "15"},
		{"17", "5", RoundAway, "20"},
		{"-17", "5", RoundFloor, "-20"},
		{"-17", "5", RoundCeiling, "-15"},
		{"17", "-5", RoundAway, "20"}, // the sign of the quantum is ignored
		{"15", "5", RoundAway, "15"},
		{"0.2", "0.5", RoundHalfUp, "0"},
		{"-0.2", "0.5", RoundHalfUp, "0"},
		{"101.37", "0.25", RoundHalfUp, "101.25"},
		{"101.375", "0.25", RoundHalfUp, "101.5"},
		{"1", "0", RoundHalfUp, "NaN"},
		{"NaN", "1", RoundHalfUp, "NaN"},
		{"1", "NaN", RoundHalfUp, "NaN"},
		{"<1", "1", RoundHalfUp, "<MAX"},
		{"1", "<1", RoundHalfUp, "NaN"},
		{"1", "1", RoundMode(42), "NaN"},
		// As for Round: exact, the lost digits deciding a boundary case.
		{"~1.234", "0.01", RoundHalfUp, "1.23"},
		{"~1.23", "0.01", RoundAway, "1.24"},
		{"~1.23", "0.01", RoundTowards, "1.23"},
		{"~1.235", "0.01", RoundHalfEven, "1.24"},
		{"~1.125", "0.25", RoundHalfDown, "1.25"},
		{"~0", "0.25", RoundCeiling, "0.25"},
		{"~-0", "0.25", RoundCeiling, "0"},
		{"1.234", "~0.01", RoundHalfUp, "~~1.23"}, // a multiple of an inexact step
		{"~3", "~3", RoundCeiling, "~~3"},         // worked out on the digits as they are stored
		{"~2", "~2", RoundAway, "~~2"},
		// What a truncated value lost decides between two multiples of an odd
		// step: its digits are rounded, and no more is claimed.
		{"~0.000000000000000000000000000000000001", "0.000000000000000000000000000000000003", RoundHalfUp, "~~0"},
		{"~0.000000000000000000000000000000000004", "0.000000000000000000000000000000000003", RoundHalfDown, "~~0.000000000000000000000000000000000003"},
		{"~-0.000000000000000000000000000000000001", "0.000000000000000000000000000000000003", RoundHalfEven, "~~-0"},
		{"~0.000000000000000000000000000000000001", "0.000000000000000000000000000000000003", RoundCeiling, "0.000000000000000000000000000000000003"},
		{"~0.000000000000000000000000000000000002", "0.000000000000000000000000000000000003", RoundHalfUp, "0.000000000000000000000000000000000003"},
		// An overflow is still one only if no rounding could bring it back.
		{"<1", "0.25", RoundTowards, "<MAX"},
		{"-<1", "1000", RoundAway, "-<MAX"},
		{"<1", "3", RoundTowards, "NaN"},
		{"<1", "7", RoundAway, "<MAX"}, // rounded further out
		{"<1", "7", RoundCeiling, "<MAX"},
		{"<1", "7", RoundFloor, "NaN"},
		{"-<1", "7", RoundFloor, "-<MAX"},
		{"<1", "7", RoundHalfUp, "NaN"},
		{"<1", "~1", RoundTowards, "NaN"},
		{"<1", "~1", RoundAway, "~<MAX"},
		{"1.234", "~0.01", RoundHalfUp, "~~1.23"}, // a multiple of an inexact step
		{"~~1.234", "0.01", RoundHalfUp, "~~1.23"},
		{"~1.234", "0.01", RoundHalfUp, "1.23"},
		{"<1", "1", RoundMode(99), "NaN"},
		// x / quantum does not fit in the type, but the answer does.
		{"100000000000000000", "0.000000000000000000000000000000000003", RoundTowards, "99999999999999999.999999999999999999999999999999999999"},
		{"MAX", "0.5", RoundAway, "<MAX"},
	}
	for _, tc := range tests {
		got := k.must(t, k.sub(tc.x)).Quantize(k.must(t, tc.q), tc.mode)
		if got.String() != k.sub(tc.want) {
			t.Errorf("Quantize(%s, %s, %v) = %s, want %s", tc.x, tc.q, tc.mode, got, k.sub(tc.want))
		}
	}
}

func TestQuantize(t *testing.T) { run(t, testQuantize[Numeric24], testQuantize[Numeric]) }

func testCompare[T num[T]](t *testing.T, k kind[T]) {
	// Strictly ascending under Cmp, with NaN first.
	ordered := []string{"NaN", "-<1", "-MAX", "-2", "-0.000000000000000000000000000000000001", "0", "0.000000000000000000000000000000000001", "1", "2", "MAX", "<1"}
	vals := make([]T, len(ordered))
	for i, s := range ordered {
		vals[i] = k.must(t, k.sub(s))
	}
	for i, x := range vals {
		for j, y := range vals {
			want := 0
			if i < j {
				want = -1
			} else if i > j {
				want = 1
			}
			if got := x.Cmp(y); got != want {
				t.Errorf("Cmp(%s, %s) = %d, want %d", ordered[i], ordered[j], got, want)
			}
			nan := x.IsNaN() || y.IsNaN()
			if got := x.IsEqual(y); got != (want == 0 && !nan) {
				t.Errorf("IsEqual(%s, %s) = %v", ordered[i], ordered[j], got)
			}
		}
	}

	// A shuffled copy sorts back into order, which needs a consistent total order.
	shuffled := slices.Clone(vals)
	seeded(1).Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
	slices.SortFunc(shuffled, func(a, b T) int { return a.Cmp(b) })
	for i := range vals {
		if shuffled[i].String() != vals[i].String() {
			t.Fatalf("sorted[%d] = %s, want %s", i, shuffled[i], vals[i])
		}
	}

	// Values that differ only in representation compare equal.
	for _, pair := range [][2]string{{"0", "-0"}, {"0", "~0"}, {"0", "~-0"}, {"1", "~1"}, {"<1", "<5"}, {"<1", "~<1"}, {"1.50", "1.5"}} {
		x, y := k.must(t, pair[0]), k.must(t, pair[1])
		if x.Cmp(y) != 0 || !x.IsEqual(y) {
			t.Errorf("%s and %s should compare equal", pair[0], pair[1])
		}
	}
}

func TestCompare(t *testing.T) { run(t, testCompare[Numeric24], testCompare[Numeric]) }

func TestComparisonPredicates(t *testing.T) {
	one, two, nan := Numeric24FromInt(1), Numeric24FromInt(2), Numeric24NaN()
	checks := []struct {
		name string
		got  bool
		want bool
	}{
		{"1 < 2", one.IsLessThan(two), true},
		{"2 < 1", two.IsLessThan(one), false},
		{"1 < 1", one.IsLessThan(one), false},
		{"1 <= 1", one.IsLessThanEqual(one), true},
		{"1 <= 2", one.IsLessThanEqual(two), true},
		{"2 <= 1", two.IsLessThanEqual(one), false},
		{"2 > 1", two.IsGreaterThan(one), true},
		{"1 > 1", one.IsGreaterThan(one), false},
		{"1 >= 1", one.IsGreaterEqual(one), true},
		{"1 >= 2", one.IsGreaterEqual(two), false},
		// Every predicate is false when NaN is involved, as for floats.
		{"NaN < 1", nan.IsLessThan(one), false},
		{"NaN <= 1", nan.IsLessThanEqual(one), false},
		{"1 > NaN", one.IsGreaterThan(nan), false},
		{"1 >= NaN", one.IsGreaterEqual(nan), false},
		{"NaN == NaN", nan.IsEqual(nan), false},
		{"NaN <= NaN", nan.IsLessThanEqual(nan), false},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}

	if got := one.Min(two); !got.IsEqual(one) {
		t.Errorf("Min(1, 2) = %s", got)
	}
	if got := one.Max(two); !got.IsEqual(two) {
		t.Errorf("Max(1, 2) = %s", got)
	}
	if got := two.Min(one); !got.IsEqual(one) {
		t.Errorf("Min(2, 1) = %s", got)
	}
	if got := two.Max(one); !got.IsEqual(two) {
		t.Errorf("Max(2, 1) = %s", got)
	}
	if !one.Min(nan).IsNaN() || !nan.Max(one).IsNaN() {
		t.Error("Min and Max should return NaN when either operand is NaN")
	}
}

func testPredicates[T num[T]](t *testing.T, k kind[T]) {
	tests := []struct {
		in                              string
		sign                            int
		zero, nan, over, under, integer bool
	}{
		{"0", 0, true, false, false, false, true},
		{"-0", 0, true, false, false, false, true},
		{"1", 1, false, false, false, false, true},
		{"-1.5", -1, false, false, false, false, false},
		{"0.000000000000000000000000000000000001", 1, false, false, false, false, false},
		{"~0", 0, true, false, false, true, false},
		{"~-0", 0, true, false, false, true, false},
		{"~-2", -1, false, false, false, true, false},
		{"<1", 1, false, false, true, false, false},
		{"-<1", -1, false, false, true, false, false},
		{"~<1", 1, false, false, true, true, false},
		{"NaN", 0, false, true, false, false, false},
	}
	for _, tc := range tests {
		n := k.must(t, tc.in)
		got := fmt.Sprint(n.Sign(), n.IsZero(), n.IsNaN(), n.HasOverflow(), n.HasUnderflow(), isIntegerOf(n))
		want := fmt.Sprint(tc.sign, tc.zero, tc.nan, tc.over, tc.under, tc.integer)
		if got != want {
			t.Errorf("%s: sign/zero/nan/over/under/integer = %s, want %s", tc.in, got, want)
		}
		if n.IsExact() != (!tc.nan && !tc.over && !tc.under) {
			t.Errorf("%s: IsExact = %v", tc.in, n.IsExact())
		}
	}
}

// isIntegerOf and friends reach methods that are not in the shared interface.
func isIntegerOf(v any) bool {
	return v.(interface{ IsInteger() bool }).IsInteger()
}

func TestPredicates(t *testing.T) {
	run(t, testPredicates[Numeric24], testPredicates[Numeric])

	for _, tc := range []struct {
		in       string
		neg, pos bool
	}{{"-1", true, false}, {"1", false, true}, {"0", false, false}, {"NaN", false, false}, {"~-0", false, false}} {
		n, n32 := Numeric24MustFromString(tc.in), MustFromString(tc.in)
		if n.IsNegative() != tc.neg || n.IsPositive() != tc.pos || n32.IsNegative() != tc.neg || n32.IsPositive() != tc.pos {
			t.Errorf("%s: IsNegative/IsPositive wrong", tc.in)
		}
		if n.IsUnderOverNaN() == n.IsExact() || n32.IsUnderOverNaN() == n32.IsExact() {
			t.Errorf("%s: IsUnderOverNaN should be the opposite of IsExact", tc.in)
		}
	}
}

func TestNegAbs(t *testing.T) {
	tests := []struct{ in, neg, abs string }{
		{"0", "0", "0"},
		{"1.5", "-1.5", "1.5"},
		{"-1.5", "1.5", "1.5"},
		{"~0", "~-0", "~0"},
		{"~-0", "~0", "~0"},
		{"NaN", "NaN", "NaN"},
	}
	for _, tc := range tests {
		n, n32 := Numeric24MustFromString(tc.in), MustFromString(tc.in)
		if n.Neg().String() != tc.neg || n.Abs().String() != tc.abs {
			t.Errorf("Numeric24 %s: neg %s abs %s", tc.in, n.Neg(), n.Abs())
		}
		if n32.Neg().String() != tc.neg || n32.Abs().String() != tc.abs {
			t.Errorf("Numeric %s: neg %s abs %s", tc.in, n32.Neg(), n32.Abs())
		}
	}
	over := Numeric24MustFromString("<1")
	if got := over.Neg().String(); got != kind24.sub("-<MAX") {
		t.Errorf("Neg(overflow) = %s", got)
	}
	if got := over.Neg().Abs().String(); got != kind24.sub("<MAX") {
		t.Errorf("Abs(-overflow) = %s", got)
	}
}

func TestConstructors(t *testing.T) {
	if !Numeric24Zero.IsZero() || Numeric24Zero != (Numeric24{}) || !Zero.IsZero() {
		t.Error("Zero is not the zero value")
	}
	if Numeric24One(false).String() != "1" || Numeric24One(true).String() != "-1" || One(false).String() != "1" || One(true).String() != "-1" {
		t.Error("One is wrong")
	}
	if !Numeric24NaN().IsNaN() || !NaN().IsNaN() {
		t.Error("NaN is not NaN")
	}
	if got := Numeric24Sum().String(); got != "0" {
		t.Errorf("Sum() = %s", got)
	}
	if got := Numeric24Sum(Numeric24FromInt(1), Numeric24FromInt(2), Numeric24MustFromString("0.5")).String(); got != "3.5" {
		t.Errorf("Sum(1, 2, 0.5) = %s", got)
	}
	if got := Numeric24Sum(Numeric24MustFromString("999999999999999999"), Numeric24FromInt(1)).String(); got != kind24.sub("<MAX") {
		t.Errorf("Sum overflow = %s", got)
	}
	if got := Sum(MustFromString("999999999999999999"), FromInt(1)).String(); got != "1000000000000000000" {
		t.Errorf("Sum = %s", got)
	}
	if !Numeric24Sum(Numeric24FromInt(1), Numeric24NaN()).IsNaN() {
		t.Error("Sum with NaN should be NaN")
	}

	defer func() {
		if recover() == nil {
			t.Error("Numeric24MustFromString should panic on invalid input")
		}
	}()
	Numeric24MustFromString("not a number")
}

func TestMustFromStringPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("MustFromString should panic on invalid input")
		}
	}()
	MustFromString("not a number")
}

func TestIntConversion(t *testing.T) {
	// Numeric24FromInt: Numeric24 holds 18 digits, so 1e18 and beyond overflow.
	for _, tc := range []struct {
		in     int64
		want   string
		want32 string
	}{
		{0, "0", "0"},
		{1, "1", "1"},
		{-1, "-1", "-1"},
		{999999999, "999999999", "999999999"},
		{1000000000, "1000000000", "1000000000"},
		{999999999999999999, "999999999999999999", "999999999999999999"},
		{-999999999999999999, "-999999999999999999", "-999999999999999999"},
		{1000000000000000000, "<MAX", "1000000000000000000"},
		{math.MaxInt64, "<MAX", "9223372036854775807"},
		{math.MinInt64, "-<MAX", "-9223372036854775808"},
	} {
		if got := Numeric24FromInt(tc.in).String(); got != kind24.sub(tc.want) {
			t.Errorf("Numeric24FromInt(%d) = %s, want %s", tc.in, got, kind24.sub(tc.want))
		}
		if got := FromInt(tc.in).String(); got != tc.want32 {
			t.Errorf("FromInt(%d) = %s, want %s", tc.in, got, tc.want32)
		}
		if err := ValidateIntRange(tc.in); err != nil {
			t.Errorf("ValidateIntRange(%d) = %v", tc.in, err)
		}
		wantErr := strings.Contains(tc.want, "MAX")
		if err := Numeric24ValidateIntRange(tc.in); (err != nil) != wantErr || (err != nil && !errors.Is(err, ErrIntegerOutOfRange)) {
			t.Errorf("Numeric24ValidateIntRange(%d) = %v", tc.in, err)
		}
	}

	// Int64: every int64 survives a round trip through Numeric.
	r := seeded(3)
	for range 10000 {
		v := int64(r.Uint64())
		if got, ok := FromInt(v).Int64(); !ok || got != v {
			t.Fatalf("FromInt(%d).Int64() = %d, %v", v, got, ok)
		}
		small := v % 1_000_000_000_000_000_000
		if got, ok := Numeric24FromInt(small).Int64(); !ok || got != small {
			t.Fatalf("Numeric24FromInt(%d).Int64() = %d, %v", small, got, ok)
		}
	}

	for _, tc := range []struct {
		in   string
		want int64
		ok   bool
	}{
		{"0", 0, true},
		{"123.9", 123, true},
		{"-123.9", -123, true},
		{"~5.5", 5, true},
		{"NaN", 0, false},
		{"<1", math.MaxInt64, false},
		{"-<1", math.MinInt64, false},
		{"9223372036854775807", math.MaxInt64, true},
		{"9223372036854775807.999", math.MaxInt64, true},
		{"9223372036854775808", math.MaxInt64, false},
		{"-9223372036854775808", math.MinInt64, true},
		{"-9223372036854775808.5", math.MinInt64, true},
		{"-9223372036854775809", math.MinInt64, false},
		{"999999999999999999999999999999999999", math.MaxInt64, false},
	} {
		n := MustFromString(tc.in)
		if got, ok := n.Int64(); got != tc.want || ok != tc.ok {
			t.Errorf("Numeric(%s).Int64() = %d, %v; want %d, %v", tc.in, got, ok, tc.want, tc.ok)
		}
		if got := n.Int(); got != tc.want {
			t.Errorf("Numeric(%s).Int() = %d, want %d", tc.in, got, tc.want)
		}
	}
	if got, ok := Numeric24MustFromString("-<1").Int64(); got != math.MinInt64 || ok {
		t.Errorf("Numeric24(-overflow).Int64() = %d, %v", got, ok)
	}
}

// Variables, so that the sum is computed in float64 at run time rather than
// exactly by the compiler.
var pointOne, pointTwo = 0.1, 0.2

func TestFromFloat64(t *testing.T) {
	for _, tc := range []struct {
		in     float64
		want   string
		want32 string
	}{
		{0, "0", ""},
		{math.Copysign(0, -1), "0", ""},
		{1, "1", ""},
		{-1.5, "-1.5", ""},
		{0.1, "0.1", ""},
		{pointOne + pointTwo, "0.30000000000000004", ""},
		{123456789.125, "123456789.125", ""},
		{1e17, "100000000000000000", ""},
		{1e18, "<MAX", "1000000000000000000"},
		{-1e30, "-<MAX", "-1000000000000000000000000000000"},
		{1e36, "<MAX", ""},
		{1e-36, "0.000000000000000000000000000000000001", ""},
		{1e-40, "~0", ""},
		{-5e-324, "~-0", ""},
		{math.MaxFloat64, "<MAX", ""},
		{math.Inf(1), "<MAX", ""},
		{math.Inf(-1), "-<MAX", ""},
		{math.NaN(), "NaN", ""},
	} {
		want32 := tc.want
		if tc.want32 != "" {
			want32 = tc.want32
		}
		if got := Numeric24FromFloat64(tc.in).String(); got != kind24.sub(tc.want) {
			t.Errorf("Numeric24FromFloat64(%v) = %s, want %s", tc.in, got, kind24.sub(tc.want))
		}
		if got := FromFloat64(tc.in).String(); got != kind32.sub(want32) {
			t.Errorf("FromFloat64(%v) = %s, want %s", tc.in, got, kind32.sub(want32))
		}
	}

	for _, f := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), 1e18, -1e19} {
		if err := Numeric24ValidateFloatRange(f); !errors.Is(err, ErrFloatOutOfRange) {
			t.Errorf("Numeric24ValidateFloatRange(%v) = %v, want ErrFloatOutOfRange", f, err)
		}
	}
	for _, f := range []float64{0, 1.5, -9.9e17, 1e-300} {
		if err := Numeric24ValidateFloatRange(f); err != nil {
			t.Errorf("Numeric24ValidateFloatRange(%v) = %v", f, err)
		}
	}
	if err := ValidateFloatRange(1e30); err != nil {
		t.Errorf("ValidateFloatRange(1e30) = %v", err)
	}
	if err := ValidateFloatRange(1e36); !errors.Is(err, ErrFloatOutOfRange) {
		t.Errorf("ValidateFloatRange(1e36) = %v", err)
	}
}

// testFloat64 checks Float64 against math/big, which rounds correctly, and
// that any float that fits survives a round trip.
func testFloat64[T num[T]](t *testing.T, k kind[T]) {
	r := seeded(11)
	for i := 0; i < 50000 && !t.Failed(); i++ {
		xs := k.random(r)
		want, _ := new(big.Rat).SetFrac(scaled(t, xs), bigScale).Float64()
		if got := k.must(t, xs).Float64(); got != want {
			t.Errorf("Float64(%s) = %v, want %v", xs, got, want)
		}

		// A float within range, with at most 17 significant digits and
		// nothing below the last decimal place, comes back unchanged.
		f := math.Round(r.NormFloat64()*1e15) / 1e6
		if got := k.fromFloat(f).Float64(); got != f {
			t.Errorf("round trip of %v gave %v", f, got)
		}
	}

	for _, tc := range []struct {
		in   string
		want float64
	}{
		{"0", 0},
		{"0.1", 0.1},
		// Half way between two floats, and then a hair above: the digits far
		// to the right decide the rounding, so none may be dropped first.
		{"9007199254740993", 9007199254740992},
		{"9007199254740993.000000000000000001", 9007199254740994},
		{"-9007199254740993.000000000000000001", -9007199254740994},
		{"-0.1", -0.1},
		{"123456789012345678.9", 123456789012345678.9},
		// 2^53+1 sits exactly between two floats and rounds to even; the
		// faintest extra digit must tip it upward.
		{"9007199254740993", 9007199254740992},
		{"9007199254740993.000000000000000000000000000000000001", 9007199254740994},
		{"-9007199254740993.000000000000000000000000000000000001", -9007199254740994},
		{"~1.5", 1.5},
	} {
		if got := k.must(t, tc.in).Float64(); got != tc.want {
			t.Errorf("Float64(%s) = %v, want %v", tc.in, got, tc.want)
		}
	}
	if got := k.must(t, "NaN").Float64(); !math.IsNaN(got) {
		t.Errorf("Float64(NaN) = %v", got)
	}
	if got := k.must(t, "<1").Float64(); !math.IsInf(got, 1) {
		t.Errorf("Float64(overflow) = %v", got)
	}
	if got := k.must(t, "-<1").Float64(); !math.IsInf(got, -1) {
		t.Errorf("Float64(-overflow) = %v", got)
	}
}

func TestFloat64(t *testing.T) { run(t, testFloat64[Numeric24], testFloat64[Numeric]) }

func testStringFixed[T num[T]](t *testing.T, k kind[T]) {
	tests := []struct {
		in     string
		places int
		want   string
	}{
		{"1.5", 2, "1.50"},
		{"1.5", 0, "2"},
		{"-1.5", 0, "-2"},
		{"1.005", 2, "1.01"},
		{"0", 3, "0.000"},
		{"-0.001", 2, "0.00"},
		{"123", 0, "123"},
		{"123", 4, "123.0000"},
		{"~1.2345", 2, "1.23"},
		{"1.5", -3, "2"},
		{"0.123456789012345678901234567890123456", 99, "0.123456789012345678901234567890123456"},
		{"NaN", 2, "NaN"},
		{"<1", 2, "<MAX"},
		{"-<1", 2, "-<MAX"},
	}
	for _, tc := range tests {
		n := k.must(t, tc.in)
		if got := n.StringFixed(tc.places); got != k.sub(tc.want) {
			t.Errorf("StringFixed(%s, %d) = %s, want %s", tc.in, tc.places, got, k.sub(tc.want))
		}
		app := any(n).(interface{ AppendFixed([]byte, int) []byte }).AppendFixed([]byte("x="), tc.places)
		if string(app) != "x="+k.sub(tc.want) {
			t.Errorf("AppendFixed(%s, %d) = %s", tc.in, tc.places, app)
		}
	}
}

func TestStringFixed(t *testing.T) { run(t, testStringFixed[Numeric24], testStringFixed[Numeric]) }

func testFormat[T num[T]](t *testing.T, k kind[T]) {
	tests := []struct{ format, in, want string }{
		{"%v", "123.456", "123.456"},
		{"%+v", "123.456", "123.456"},
		{"%s", "123.456", "123.456"},
		{"%q", "123.456", `"123.456"`},
		{"%#v", "123.456", k.name + "(123.456)"},
		{"%v", "~-1.5", "~-1.5"},
		{"%v", "NaN", "NaN"},
		{"%v", "<1", "<MAX"},
		{"%9s|", "123.456", "  123.456|"},
		{"%-9s|", "123.456", "123.456  |"},
		{"%.3s", "123.456", "123"},
		{"%3s", "123.456", "123.456"},

		{"%d", "123.456", "123"},
		{"%d", "-123.999", "-123"},
		{"%d", "0.5", "0"},
		{"%5d|", "123", "  123|"},
		{"%-5d|", "123", "123  |"},
		{"%05d", "123", "00123"},
		{"%05d", "-123", "-0123"},
		{"%+d", "123", "+123"},
		{"% d", "123", " 123"},
		{"%d", "NaN", "NaN"},
		{"%d", "<1", "+Inf"},
		{"%6d", "-<1", "  -Inf"},
		{"%d", "999999999999999999.9", "999999999999999999"},

		{"%f", "123.456", "123.456000"},
		{"%F", "123.456", "123.456000"},
		{"%.2f", "123.456", "123.46"},
		{"%.0f", "123.456", "123"},
		{"%.0f", "0.5", "1"},
		{"%10.2f|", "123.456", "    123.46|"},
		{"%-10.2f|", "123.456", "123.46    |"},
		{"%010.2f", "123.456", "0000123.46"},
		{"%010.2f", "-123.456", "-000123.46"},
		{"%+.1f", "123.456", "+123.5"},
		{"% .1f", "123.456", " 123.5"},
		{"%.2f", "-0.001", "0.00"},
		{"%.1f", "~1.5", "1.5"},
		// These are the cases a float64 cannot get right.
		{"%.2f", "2.675", "2.68"},
		{"%.2f", "1.005", "1.01"},
		{"%.2f", "999999999999999999.994", "999999999999999999.99"},
		{"%.3f", "123456789012345678.1234", "123456789012345678.123"},
		{"%.40f", "0.5", "0.5000000000000000000000000000000000000000"},
		{"%.80f", "1", "1." + strings.Repeat("0", 80)},
		{"%f", "NaN", "NaN"},
		{"%6f|", "NaN", "   NaN|"},
		{"%f", "<1", "+Inf"},
		{"%f", "-<1", "-Inf"},
		{"%08.2f", "<1", "    +Inf"},

		{"%e", "123.456", "1.234560e+02"},
		{"%E", "123.456", "1.234560E+02"},
		{"%.2e", "123.456", "1.23e+02"},
		{"%g", "123.456", "123.456"},
		{"%G", "0.000001234", "1.234E-06"},
		{"%+g", "1.5", "+1.5"},
		{"%08.3g", "-1.5", "-00001.5"},
		{"%e", "NaN", "NaN"},
		{"%g", "<1", "+Inf"},
		{"%g", "-<1", "-Inf"},

		{"%x", "123.456", "%!x(" + k.name + "=123.456)"},
		{"%t", "NaN", "%!t(" + k.name + "=NaN)"},
		{"%200v|", "1", strings.Repeat(" ", 199) + "1|"},
	}
	for _, tc := range tests {
		if got := fmt.Sprintf(tc.format, k.must(t, tc.in)); got != k.sub(tc.want) {
			t.Errorf("Sprintf(%q, %s) = %q, want %q", tc.format, tc.in, got, k.sub(tc.want))
		}
	}

	// Where a float64 or int64 can hold the value exactly, the numeric verbs
	// must agree with fmt character for character.
	for _, v := range []float64{0, 1, -1, 123.5, -0.25, 1024, 0.125, -99999.75, 1e15} {
		n := k.must(t, fmt.Sprintf("%.6f", v))
		for _, f := range []string{"%f", "%.0f", "%.1f", "%.3f", "%12.2f", "%-12.2f", "%012.2f", "%+.2f", "% .2f", "%+012.3f", "%e", "%.3e", "%E", "%g", "%G", "%15g", "%-15.4e", "%+015.2e"} {
			if got, want := fmt.Sprintf(f, n), fmt.Sprintf(f, v); got != want && !differsByDesign(f, v, want) {
				t.Errorf("Sprintf(%q, %v) = %q, fmt gives %q", f, v, got, want)
			}
		}
		if v == math.Trunc(v) {
			for _, f := range []string{"%d", "%8d", "%-8d", "%08d", "%+d", "% d", "%+08d"} {
				if got, want := fmt.Sprintf(f, n), fmt.Sprintf(f, int64(v)); got != want {
					t.Errorf("Sprintf(%q, %v) = %q, fmt gives %q", f, v, got, want)
				}
			}
		}
	}
}

// differsByDesign reports the cases where fmt and this package are meant to
// disagree on %f: fmt rounds a tie to even where this package rounds it away
// from zero, and fmt prints a negative value that rounds to zero as "-0"
// where this package, which has no negative zero, prints "0".
func differsByDesign(format string, v float64, fmtOutput string) bool {
	if !strings.Contains(format, "f") {
		return false
	}
	if strings.Trim(fmtOutput, " +-0.") == "" && v < 0 {
		return true
	}
	// A tie at the requested precision. The values used are all exact in
	// binary, so this arithmetic is exact too.
	if i := strings.Index(format, "."); i >= 0 {
		shifted := math.Abs(v) * math.Pow10(int(format[i+1]-'0'))
		return shifted-math.Trunc(shifted) == 0.5
	}
	return false
}

func TestFormat(t *testing.T) { run(t, testFormat[Numeric24], testFormat[Numeric]) }

// numPtr is the pointer-receiver half of the shared method set.
type numPtr[T any] interface {
	*T
	encoding.TextUnmarshaler
	encoding.BinaryUnmarshaler
	json.Unmarshaler
}

func testMarshal[T num[T], P numPtr[T]](t *testing.T, k kind[T]) {
	type marshalers interface {
		encoding.TextMarshaler
		encoding.TextAppender
		encoding.BinaryMarshaler
		encoding.BinaryAppender
		json.Marshaler
	}
	for _, in := range []string{"0", "123.456", "-0.000000000000000000000000000000000001", "~1.5", "~-0", "<1", "-<1", "~<1", "NaN", "MAX", "-MAX"} {
		n := k.must(t, k.sub(in))
		m := any(n).(marshalers)
		text := n.String()

		got, err := m.MarshalText()
		if err != nil || string(got) != text {
			t.Errorf("MarshalText(%s) = %q, %v", in, got, err)
		}
		got, err = m.AppendText([]byte("pre:"))
		if err != nil || string(got) != "pre:"+text {
			t.Errorf("AppendText(%s) = %q, %v", in, got, err)
		}
		var back T
		if err := P(&back).UnmarshalText([]byte(text)); err != nil || any(back) != any(n) {
			t.Errorf("UnmarshalText(%s) = %v, %v", text, back, err)
		}

		got, err = m.MarshalJSON()
		if err != nil || string(got) != `"`+text+`"` {
			t.Errorf("MarshalJSON(%s) = %s, %v", in, got, err)
		}
		// encoding/json escapes '<' as \u003c on the way out; whatever it
		// writes must read back to the same value.
		got, err = json.Marshal(n)
		if err != nil {
			t.Errorf("json.Marshal(%s): %v", in, err)
		}
		var viaJSON T
		if err := json.Unmarshal(got, &viaJSON); err != nil || any(viaJSON) != any(n) {
			t.Errorf("json.Unmarshal(%s) = %v, %v", got, viaJSON, err)
		}

		bin, err := m.MarshalBinary()
		if err != nil || len(bin) != (k.wholeDigits+fracDigits)/limbDigits*4 {
			t.Errorf("MarshalBinary(%s): %d bytes, %v", in, len(bin), err)
		}
		app, _ := m.AppendBinary([]byte{0xAA})
		if app[0] != 0xAA || string(app[1:]) != string(bin) {
			t.Errorf("AppendBinary(%s) does not match MarshalBinary", in)
		}
		var viaBin T
		if err := P(&viaBin).UnmarshalBinary(bin); err != nil || any(viaBin) != any(n) {
			t.Errorf("UnmarshalBinary(%s) = %v, %v", in, viaBin, err)
		}
	}

	// JSON forms other than a quoted string.
	start := k.must(t, "7")
	for _, tc := range []struct {
		json    string
		want    string
		wantErr bool
	}{
		{`1.5`, "1.5", false},
		{`-2e3`, "-2000", false},
		{`"1.5"`, "1.5", false},
		{`""`, "NaN", false},
		{`"NaN"`, "NaN", false},
		{`null`, "7", false},         // null leaves the value alone
		{`"\u003c1"`, "<MAX", false}, // as encoding/json writes an overflow
		{`"\u003C1"`, "<MAX", false},
		{`"\u0031\u002e5"`, "1.5", false},
		// White space is ignored around a number however JSON spells it.
		{`"1.5\n"`, "1.5", false},
		{`"\t1.5\r\n"`, "1.5", false},
		{`"\f1.5"`, "1.5", false},
		{`"1.5\u000a"`, "1.5", false},
		{`"1\n.5"`, "7", true},
		{`"1.5\b"`, "7", true},
		{`"1.5\a"`, "7", true},
		{`"1\/2"`, "7", true},
		{`"\u00e9"`, "7", true},
		{`"\u12"`, "7", true},
		{`"\uZZZZ"`, "7", true},
		{`"\x41"`, "7", true},
		{`"1\\"`, "7", true},
		{`"abc"`, "7", true}, // and so does an error
		{`true`, "7", true},
		{`"`, "7", true},
		{`{}`, "7", true},
	} {
		v := start
		err := P(&v).UnmarshalJSON([]byte(tc.json))
		if (err != nil) != tc.wantErr || v.String() != k.sub(tc.want) {
			t.Errorf("UnmarshalJSON(%s) = %s, %v; want %s, error %v", tc.json, v, err, tc.want, tc.wantErr)
		}
	}

	// In a struct, including the null and omitted cases.
	type doc struct {
		A T  `json:"a"`
		B *T `json:"b"`
		C T  `json:"c"`
	}
	var d doc
	d.C = start
	if err := json.Unmarshal([]byte(`{"a":"12.5","b":null,"c":null}`), &d); err != nil {
		t.Fatal(err)
	}
	if d.A.String() != "12.5" || d.B != nil || d.C.String() != "7" {
		t.Errorf("struct decode = %+v", d)
	}
	out, err := json.Marshal(d)
	if err != nil || string(out) != `{"a":"12.5","b":null,"c":"7"}` {
		t.Errorf("struct encode = %s, %v", out, err)
	}

	// Binary input that this package could not have written is rejected, and
	// the destination is left alone.
	good, _ := any(k.must(t, "1.5")).(encoding.BinaryMarshaler).MarshalBinary()
	corrupt := func(mutate func([]byte)) []byte {
		b := slices.Clone(good)
		mutate(b)
		return b
	}
	for name, data := range map[string][]byte{
		"empty":            nil,
		"short":            good[:len(good)-1],
		"long":             append(slices.Clone(good), 0),
		"limb too large":   corrupt(func(b []byte) { copy(b[len(b)-4:], []byte{0x3B, 0x9A, 0xCA, 0x00}) }), // 1e9
		"limb far too big": corrupt(func(b []byte) { copy(b[4:8], []byte{0x7F, 0xFF, 0xFF, 0xFF}) }),
		"stray flag bit":   corrupt(func(b []byte) { b[len(b)-4] |= 0x80 }),
	} {
		v := start
		if err := P(&v).UnmarshalBinary(data); !errors.Is(err, ErrInvalidBinary) || v.String() != "7" {
			t.Errorf("UnmarshalBinary(%s) = %s, %v", name, v, err)
		}
	}

	// Well-formed but non-canonical encodings are normalised, so that there
	// is only ever one representation of each special value.
	negZero := make([]byte, len(good))
	negZero[0] = 0x80
	var v T
	if err := P(&v).UnmarshalBinary(negZero); err != nil || v.String() != "0" || any(v) != any(k.must(t, "0")) {
		t.Errorf("negative zero decoded to %s, %v", v, err)
	}
	junkNaN := corrupt(func(b []byte) { b[4] |= 0x80 })
	if err := P(&v).UnmarshalBinary(junkNaN); err != nil || any(v) != any(k.must(t, "NaN")) {
		t.Errorf("NaN with a payload decoded to %s, %v", v, err)
	}
	junkOver := corrupt(func(b []byte) { b[8] |= 0x80 })
	if err := P(&v).UnmarshalBinary(junkOver); err != nil || any(v) != any(k.must(t, "<1")) {
		t.Errorf("overflow with a payload decoded to %s, %v", v, err)
	}
}

func TestMarshal(t *testing.T) {
	t.Run("Numeric24", func(t *testing.T) { testMarshal[Numeric24, *Numeric24](t, kind24) })
	t.Run("Numeric", func(t *testing.T) { testMarshal[Numeric, *Numeric](t, kind32) })
}

func TestUnmarshalDoesNotRetainInput(t *testing.T) {
	buf := []byte("123.456")
	var n Numeric24
	if err := n.UnmarshalText(buf); err != nil {
		t.Fatal(err)
	}
	copy(buf, "999.999")
	if n.String() != "123.456" {
		t.Errorf("value changed to %s after its input buffer was overwritten", n)
	}
	n2, _ := Numeric24FromBytes(buf)
	if n2.String() != "999.999" {
		t.Errorf("Numeric24FromBytes = %s", n2)
	}
}

func TestConvert(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"0", "0"},
		{"123.456", "123.456"},
		{"-999999999999999999.999999999999999999999999999999999999", "-999999999999999999.999999999999999999999999999999999999"},
		{"~1.5", "~1.5"},
		{"~-0", "~-0"},
		{"NaN", "NaN"},
		// Beyond the narrow range is not known to be beyond the wide one.
		{"<1", "NaN"},
		{"~-<1", "NaN"},
	} {
		wide := Numeric24MustFromString(tc.in).Numeric()
		if wide.String() != tc.want {
			t.Errorf("Numeric24(%s).Numeric() = %s, want %s", tc.in, wide, tc.want)
		}
		if tc.in[len(tc.in)-1] != '1' || !strings.Contains(tc.in, "<") {
			if back := wide.Numeric24(); back != Numeric24MustFromString(tc.in) {
				t.Errorf("%s did not survive widening and narrowing: %s", tc.in, back)
			}
		}
	}
	for _, tc := range []struct{ in, want string }{
		{"999999999999999999.5", "999999999999999999.5"},
		{"1000000000000000000", "<MAX"},
		{"-1000000000000000000.25", "-<MAX"},
		{"~1000000000000000000", "~<MAX"},
		{"100000000000000000000000000000000000", "<MAX"},
		{"NaN", "NaN"},
		{"<1", "<MAX"},
	} {
		if got := MustFromString(tc.in).Numeric24().String(); got != kind24.sub(tc.want) {
			t.Errorf("Numeric(%s).Numeric24() = %s, want %s", tc.in, got, kind24.sub(tc.want))
		}
	}

	// Widening is exact and commutes with arithmetic that stays in range.
	r := seeded(5)
	for range 20000 {
		x, y := Numeric24MustFromString(kind24.random(r)), Numeric24MustFromString(kind24.random(r))
		if x.Numeric().Numeric24() != x {
			t.Fatalf("%s did not round-trip through Numeric", x)
		}
		if sum := x.Add(y); !sum.HasOverflow() && sum.Numeric() != x.Numeric().Add(y.Numeric()) {
			t.Fatalf("widening does not commute with Add for %s and %s", x, y)
		}
		if x.Numeric().Cmp(y.Numeric()) != x.Cmp(y) {
			t.Fatalf("widening changes the order of %s and %s", x, y)
		}
	}
}

func TestRoundModeString(t *testing.T) {
	want := map[RoundMode]string{
		RoundTowards: "towards", RoundAway: "away", RoundHalfDown: "1/2 down", RoundHalfUp: "1/2 up",
		RoundHalfEven: "1/2 even", RoundCeiling: "ceiling", RoundFloor: "floor", RoundMode(99): "",
	}
	for mode, s := range want {
		if mode.String() != s {
			t.Errorf("RoundMode(%d).String() = %q, want %q", int(mode), mode.String(), s)
		}
	}
}

// TestRegressions pins the defects found in the review of the original
// implementation. Each produced a wrong answer, a panic or a hang.
func TestRegressions(t *testing.T) {
	check := func(name, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%s = %s, want %s", name, got, want)
		}
	}
	m := Numeric24MustFromString

	// The expected quotients and products come from math/big.
	div := func(name, xs, ys string) {
		t.Helper()
		quo, exact := truncDiv(new(big.Int).Mul(scaled(t, xs), bigScale), scaled(t, ys))
		expect(t, kind24, name+": "+xs+" / "+ys, m(xs).Div(m(ys)), quo, exact)
	}
	// Div never returned: the quotient loop failed to make progress.
	div("hang", "-93758924720332047.05", "0.3")
	check("hang", m("-93758924720332047.05").Div(m("0.3")).String(),
		"~-312529749067773490.166666666666666666666666666666666666")
	// Div returned wrong digits.
	div("wrong digits", "277080000003010090.00020002", "-80.050631771")
	div("wrong digits", "0.3", "3.114296132")
	div("wrong digits", "-99999999999999999", "-99999999999999999.999999999999999999")
	// Div produced a limb above its range, which printed as a non-digit.
	div("corrupt limb", "99999.99999999999999999999999999999999999", "999999999999999999.99999999999999999999999999999999999")
	div("corrupt limb", "-87329593184328999.664873911", "-259218592158358298.814312605652060696124283737")
	// Div lost or invented the inexact marker.
	div("inexact marker", "-867403317957737348.414749514370033741831547109040895926", "-1")
	div("inexact marker", "999999999999999999", "-9.7708504371")
	// Mul left a carry unresolved, again giving a limb above its range.
	xs, ys := "9.999999999999999999999999999999999999", "-2.00000000000000000060002"
	prod, exact := truncDiv(new(big.Int).Mul(scaled(t, xs), scaled(t, ys)), bigScale)
	expect(t, kind24, "mul carry: "+xs+" * "+ys, m(xs).Mul(m(ys)), prod, exact)
	// Round panicked for 36 or more places and wrapped to zero on carry.
	check("round 36", m("1.5").Round(36, RoundHalfUp).String(), "1.5")
	check("round carry", m("999999999999999999.9").Round(0, RoundHalfUp).String(), kind24.sub("<MAX"))
	// Negative zero was a distinct value.
	check("-1 * 0", Numeric24FromInt(-1).Mul(Numeric24FromInt(0)).String(), "0")
	if !Numeric24FromInt(-1).Mul(Numeric24FromInt(0)).IsEqual(Numeric24Zero) || m("-0").Cmp(Numeric24Zero) != 0 {
		t.Error("negative zero is not equal to zero")
	}
	// The largest 18-digit integer was reported as an overflow.
	check("Numeric24FromInt max", Numeric24FromInt(999999999999999999).String(), "999999999999999999")
	// A positive overflow compared below 1.
	if !m("<1").IsGreaterThan(Numeric24FromInt(1)) {
		t.Error("overflow should be greater than 1")
	}
	// Garbage was accepted as a number.
	for _, in := range []string{"1-2", "1.5-", "1-e5", "+"} {
		if _, err := Numeric24FromString(in); err == nil {
			t.Errorf("Numeric24FromString(%q) should fail", in)
		}
	}
}

func testParseStrict[T num[T]](t *testing.T, k kind[T]) {
	good := []string{"0", "-0", "1", "-1.5", "1e3", "+2.50", " 7 ", "0.000000000000000000000000000000000001", "MAXDIGITS"}
	for _, in := range good {
		in = strings.ReplaceAll(in, "MAXDIGITS", strings.TrimPrefix(k.sub("MAX"), "<"))
		want := k.must(t, in)
		got, err := k.strict(in)
		if err != nil || any(got) != any(want) || !got.IsExact() {
			t.Errorf("%s Parse(%q) = %s, %v; want %s", k.name, in, got, err, want)
		}
		if got, err := k.strictBytes([]byte(in)); err != nil || any(got) != any(want) {
			t.Errorf("%s Numeric24ParseBytes(%q) = %s, %v; want %s", k.name, in, got, err, want)
		}
	}
	// Everything Numeric24FromString accepts with a mark is an error here.
	notExact := []string{
		"", " ", "\t\n", "NaN", "~1", "~0", "~-0", "<1", "-<1", "~<1",
		"1" + strings.Repeat("0", k.wholeDigits), "-1e" + fmt.Sprint(k.wholeDigits), "1e999999999999",
		"0.0000000000000000000000000000000000001", "1e-37", "1.2345678901234567890123456789012345678",
	}
	for _, in := range notExact {
		for name, parse := range map[string]func() (T, error){
			"Parse":      func() (T, error) { return k.strict(in) },
			"ParseBytes": func() (T, error) { return k.strictBytes([]byte(in)) },
		} {
			got, err := parse()
			if !errors.Is(err, ErrNotExact) || errors.Is(err, ErrParseFormatNumeric) || !got.IsNaN() {
				t.Errorf("%s %s(%q) = %s, %v; want NaN and ErrNotExact", k.name, name, in, got, err)
			}
		}
		if _, err := k.parse(in); err != nil {
			t.Errorf("%s Numeric24FromString(%q) = %v; the lenient parse should accept it", k.name, in, err)
		}
	}
	// Malformed text is the same error from both.
	for _, in := range []string{"x", "1..2", "--1", "1e", "~"} {
		got, err := k.strict(in)
		if !errors.Is(err, ErrParseFormatNumeric) || errors.Is(err, ErrNotExact) || !got.IsNaN() {
			t.Errorf("%s Parse(%q) = %s, %v; want NaN and ErrParseFormatNumeric", k.name, in, got, err)
		}
	}
	// The message does not grow with the input.
	if _, err := k.strict(strings.Repeat("9", 5000)); err == nil || len(err.Error()) > 200 {
		t.Errorf("%s Parse of a long overflow: %d-byte error", k.name, len(fmt.Sprint(err)))
	}
}

func TestParseStrict(t *testing.T) { run(t, testParseStrict[Numeric24], testParseStrict[Numeric]) }

// Min and Max do not depend on the order of their operands, even between
// values that compare equal: an inexact value has lost digits on the side
// away from zero, so it counts as further from zero than the exact one.
func testMinMax[T num[T]](t *testing.T, k kind[T]) {
	values := []string{
		"0", "~0", "~-0", "1", "~1", "-1", "~-1", "2", "-2", "0.5", "~0.5",
		"MAX", "~MAX", "-MAX", "<1", "~<1", "-<1", "~-<1",
		"~~0", "~~-0", "~~1", "~~-1", "~~2", "~~MAX",
	}
	for _, as := range values {
		for _, bs := range values {
			a, b := k.must(t, k.sub(as)), k.must(t, k.sub(bs))
			lo, hi := a.Min(b), a.Max(b)
			if any(lo) != any(b.Min(a)) || any(hi) != any(b.Max(a)) {
				t.Errorf("%s Min/Max(%s, %s) depend on order: %s %s against %s %s", k.name, as, bs, lo, hi, b.Min(a), b.Max(a))
			}
			// Between them they return both operands, the smaller first,
			// when both stand for known values. Against a value that claims
			// nothing, neither answer claims anything either, and the digits
			// are still those of the two operands.
			inOrder := any(lo) == any(a) && any(hi) == any(b)
			swapped := any(lo) == any(b) && any(hi) == any(a)
			digits := func(v T) string { return strings.TrimLeft(v.String(), "~") }
			switch {
			case claims(a) && claims(b):
				if !inOrder && !swapped {
					t.Errorf("%s Min/Max(%s, %s) = %s, %s: not the two operands", k.name, as, bs, lo, hi)
				}
			case claims(lo) || claims(hi):
				t.Errorf("%s Min/Max(%s, %s) = %s, %s: claims something of a value that claims nothing", k.name, as, bs, lo, hi)
			case (digits(lo) != digits(a) || digits(hi) != digits(b)) && (digits(lo) != digits(b) || digits(hi) != digits(a)):
				t.Errorf("%s Min/Max(%s, %s) = %s, %s: not the digits of the two operands", k.name, as, bs, lo, hi)
			}
			if lo.Cmp(hi) > 0 {
				t.Errorf("%s Min(%s, %s) = %s is above Max = %s", k.name, as, bs, lo, hi)
			}
		}
	}
	for _, tc := range []struct{ a, b, min, max string }{
		{"1", "~1", "1", "~1"},
		{"-1", "~-1", "~-1", "-1"},
		{"0", "~0", "0", "~0"},
		{"0", "~-0", "~-0", "0"},
		{"~0", "~-0", "~-0", "~0"},
		// Against a value that claims nothing the answer claims nothing.
		{"<1", "~<1", "~<MAX", "~<MAX"},
		{"1", "~~1", "~~1", "~~1"},
		{"1", "~~5", "~~1", "~~5"},
		{"~1", "~~5", "~~1", "~~5"},
		{"0", "~~5", "~~0", "~~5"},
		{"7", "~<1", "~~7", "~<MAX"},
		{"<1", "~~5", "~~5", "~<MAX"},
		{"-<1", "~~5", "~-<MAX", "~~5"},
		{"~~1", "~~5", "~~1", "~~5"},
		{"1", "NaN", "NaN", "NaN"},
	} {
		a, b := k.must(t, tc.a), k.must(t, tc.b)
		if got := a.Min(b).String(); got != k.sub(tc.min) {
			t.Errorf("%s Min(%s, %s) = %s, want %s", k.name, tc.a, tc.b, got, k.sub(tc.min))
		}
		if got := b.Max(a).String(); got != k.sub(tc.max) {
			t.Errorf("%s Max(%s, %s) = %s, want %s", k.name, tc.b, tc.a, got, k.sub(tc.max))
		}
	}
}

func TestMinMax(t *testing.T) {
	run(t, testMinMax[Numeric24], testMinMax[Numeric])
}

// Int saturates where Int64 reports failure, on both types.
func testInt[T num[T]](t *testing.T, k kind[T]) {
	for _, tc := range []struct {
		in   string
		want int64
		ok   bool
	}{
		{"0", 0, true},
		{"123.9", 123, true},
		{"-123.9", -123, true},
		{"~5.5", 5, true},
		{"~-0", 0, true},
		{"NaN", 0, false},
		{"<1", math.MaxInt64, false},
		{"-<1", math.MinInt64, false},
		{"999999999999999999", 999999999999999999, true},
		{"-999999999999999999.5", -999999999999999999, true},
	} {
		n := k.must(t, tc.in)
		if got, ok := n.Int64(); got != tc.want || ok != tc.ok {
			t.Errorf("%s(%s).Int64() = %d, %v; want %d, %v", k.name, tc.in, got, ok, tc.want, tc.ok)
		}
		if got := n.Int(); got != tc.want {
			t.Errorf("%s(%s).Int() = %d, want %d", k.name, tc.in, got, tc.want)
		}
	}
}

func TestInt(t *testing.T) {
	run(t, testInt[Numeric24], testInt[Numeric])
}

// A finite value that rounds up past the range has no overflow text to hide
// behind in a display form: it is written as the limit of the range.
func testFixedAtLimit[T num[T]](t *testing.T, k kind[T]) {
	limit := "1" + strings.Repeat("0", k.wholeDigits)
	for _, tc := range []struct {
		in     string
		places int
		want   string
	}{
		{"MAX", 0, limit},
		{"-MAX", 0, "-" + limit},
		{"MAX", 2, limit + ".00"},
		{"-MAX", 35, "-" + limit + "." + strings.Repeat("0", 35)},
		{"MAX", 36, k.sub("MAX")},
		{"-MAX", 36, "-" + k.sub("MAX")},
	} {
		n := k.must(t, k.sub(tc.in))
		if got := n.StringFixed(tc.places); got != tc.want {
			t.Errorf("%s(%s).StringFixed(%d) = %s, want %s", k.name, tc.in, tc.places, got, tc.want)
		}
		if got := fmt.Sprintf("%.*f", tc.places, any(n)); got != tc.want {
			t.Errorf("%s(%s) under %%.%df = %s, want %s", k.name, tc.in, tc.places, got, tc.want)
		}
	}
	n := k.must(t, k.sub("-MAX"))
	if got, want := fmt.Sprintf("%+.1f|%.38f", any(n.Neg()), any(n)), "+"+limit+".0|-"+k.sub("MAX")+"00"; got != want {
		t.Errorf("%s at the limit with flags and padding = %s, want %s", k.name, got, want)
	}
}

func TestFixedAtLimit(t *testing.T) {
	run(t, testFixedAtLimit[Numeric24], testFixedAtLimit[Numeric])
}

func TestUnmarshalJSONRejectsBrokenEscapes(t *testing.T) {
	for _, in := range []string{`"1\"`, `"\`, `"1\q"`, `"\u00"`, `"\u00zz"`, `"1`, `1"`} {
		n := FromInt(7)
		if err := n.UnmarshalJSON([]byte(in)); err == nil {
			t.Errorf("UnmarshalJSON(%s) = %s, want an error", in, n)
		}
		if n != FromInt(7) {
			t.Errorf("UnmarshalJSON(%s) changed the receiver to %s", in, n)
		}
	}
}
