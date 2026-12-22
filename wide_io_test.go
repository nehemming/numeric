package numeric_test

import (
	"encoding"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/nehemming/numeric"
	"github.com/nehemming/numeric/n384"
	"github.com/nehemming/numeric/n512"
)

func TestWideInput(t *testing.T) {
	t.Run("N384", func(t *testing.T) { checkWideInput(t, n384.Parse, n384.MustFromString) })
	t.Run("N512", func(t *testing.T) { checkWideInput(t, n512.Parse, n512.MustFromString) })
}

func checkWideInput[T wideDecimal[T], P interface {
	*T
	json.Unmarshaler
	encoding.BinaryUnmarshaler
}](t *testing.T, parse func(string) (T, error), must func(string) T) {
	t.Helper()
	for _, tc := range []struct {
		in   string
		want error
	}{
		{"~~~1", numeric.ErrMultipleUnderflowSymbols},
		{"<<1", numeric.ErrMultipleOverflowSymbols},
		{"--1", numeric.ErrMultipleMinusSigns},
		{"++1", numeric.ErrMultiplePlusSigns},
		{".", numeric.ErrNoDigitsInInput},
		{"1e-", numeric.ErrNoExponentValue},
		{"1e.2", numeric.ErrInvalidDecimalPoint},
		{"1e2e3", numeric.ErrMultipleExponents},
		{"1e+-2", numeric.ErrMultipleExponentSigns},
		{"1\x00", numeric.ErrInvalidCharacter},
		{"1€", numeric.ErrInvalidCharacter},
		{"1." + strings.Repeat("0", 72) + "1", numeric.ErrNotExact},
		{strings.Repeat("9", 1000), numeric.ErrNotExact},
		{strings.Repeat("9", 1000) + "x", numeric.ErrInvalidCharacter},
	} {
		x, err := parse(tc.in)
		if !errors.Is(err, tc.want) || !x.IsNaN() {
			t.Errorf("Parse(%.30q) = %s, %v, want NaN and %v", tc.in, x, err, tc.want)
		} else if len(err.Error()) > 256 {
			t.Errorf("error echoed %d bytes of input", len(tc.in))
		}
	}
	before := must("17")
	for _, tc := range []struct{ data, want string }{
		{"null", "17"}, {"-1.25", "-1.25"}, {`"\n\t\u0031.2\r\f"`, "1.2"}, {`"1e-72"`, "1e-72"},
	} {
		got := before
		if err := P(&got).UnmarshalJSON([]byte(tc.data)); err != nil || got != must(tc.want) {
			t.Errorf("UnmarshalJSON(%s) = %s, %v, want %s", tc.data, got, err, tc.want)
		}
	}
	for _, s := range []string{`"1\"`, `"\b"`, `"\/"`, `"\u12"`, `"\u00xx"`, `"\u00E9"`, `"\x01"`} {
		got := before
		if err := P(&got).UnmarshalJSON([]byte(s)); !errors.Is(err, numeric.ErrParseFormatNumeric) || got != before {
			t.Errorf("invalid JSON %s: got %s, %v", s, got, err)
		}
	}

	// Inject an invalid digit, a flag in the wrong limb, then an approximate
	// mark without the required inexact mark. Errors must preserve the receiver.
	data, err := must("0").MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		limb  int
		value uint32
	}{{0, 1_000_000_000}, {5, 1 << 31}, {4, 1 << 31}} {
		clear(data)
		binary.BigEndian.PutUint32(data[4*tc.limb:], tc.value)
		got := before
		if err := P(&got).UnmarshalBinary(data); !errors.Is(err, numeric.ErrInvalidBinary) || got != before {
			t.Errorf("corrupt limb %d: got %s, %v", tc.limb, got, err)
		}
	}
}

func TestWideFormatting(t *testing.T) {
	t.Run("N384", func(t *testing.T) { checkWideFormatting(t, 36, n384.MustFromString) })
	t.Run("N512", func(t *testing.T) { checkWideFormatting(t, 72, n512.MustFromString) })
}

func checkWideFormatting[T interface {
	fmt.Formatter
	StringFixed(int) string
}](t *testing.T, whole int, parse func(string) T) {
	t.Helper()
	maxText := strings.Repeat("9", whole) + "." + strings.Repeat("9", 72)
	limit := "1" + strings.Repeat("0", whole) + ".00"
	for _, tc := range []struct{ spec, in, want string }{
		{"%.3s", "12.5", "12."}, {"%d", "-12.99", "-12"}, {"%d", "-0.99", "0"},
		{"%+08.2f", "1.5", "+0001.50"}, {"% .1f", "2", " 2.0"}, {"%-5s", "12", "12   "},
		{"%5s", "12", "   12"}, {"%f", "NaN", "NaN"}, {"%f", "<1", "+Inf"}, {"%f", "-<1", "-Inf"},
		{"%.2f", maxText, limit}, {"%.2f", "-" + maxText, "-" + limit}, {"%.74f", "1e-72", "0." + strings.Repeat("0", 71) + "100"},
		{"%e", "-1.25", "-1.250000e+00"}, {"%g", "1.25", "1.25"}, {"%+g", "1.25", "+1.25"},
		{"%x", "42", fmt.Sprintf("%%!x(%T=42)", parse("42"))},
	} {
		if got := fmt.Sprintf(tc.spec, parse(tc.in)); got != tc.want {
			t.Errorf("%s on %s: got %q, want %q", tc.spec, tc.in, got, tc.want)
		}
	}
	if got := parse("-" + maxText).StringFixed(2); got != "-"+limit {
		t.Errorf("StringFixed at lower limit: %s", got)
	}
}

func TestWideIntegerConversions(t *testing.T) {
	if numeric.N384Zero() != n384.Zero() || numeric.N512Zero() != n512.Zero() || !n384.Zero().IsZero() || !n512.Zero().IsZero() {
		t.Fatal("zero constructors disagree")
	}
	// An empty expected value denotes a failed conversion.
	for _, tc := range []struct{ input, signed, unsigned string }{
		{"-123.75", "-123", ""}, {"42.5", "42", "42"}, {"-0.75", "0", "0"},
		{"NaN", "", ""}, {"<1", "", ""},
	} {
		a, b := n384.MustFromString(tc.input), n512.MustFromString(tc.input)
		if n384.FromCore(a.Core()) != a || n512.FromCore(b.Core()) != b {
			t.Fatalf("core round trip of %s", tc.input)
		}
		checkWideInteger(t, a, tc.signed, tc.unsigned)
		checkWideInteger(t, b, tc.signed, tc.unsigned)
	}
	if u, ok := n512.MustFromString("1e40").U128(); ok || u != numeric.U128Zero() {
		t.Errorf("1e40 as U128 = %v, %v", u, ok)
	}
	x := n512.MustFromString("-" + strings.Repeat("9", 72))
	if v, ok := x.I256(); !ok || v.String() != x.String() {
		t.Errorf("large signed integer = %v, %v", v, ok)
	}
}

func checkWideInteger(t *testing.T, x interface {
	fmt.Stringer
	I128() (numeric.I128, bool)
	U128() (numeric.U128, bool)
	I256() (numeric.I256, bool)
	U256() (numeric.U256, bool)
}, signed, unsigned string) {
	t.Helper()
	check := func(name string, want string, v fmt.Stringer, ok bool) {
		t.Helper()
		fits := want != ""
		if !fits {
			want = "0"
		}
		if v.String() != want || ok != fits {
			t.Errorf("%T %s to %s = %v, %v, want %s, %v", x, x, name, v, ok, want, fits)
		}
	}
	i, ok := x.I128()
	check("I128", signed, i, ok)
	j, ok := x.I256()
	check("I256", signed, j, ok)
	u, ok := x.U128()
	check("U128", unsigned, u, ok)
	v, ok := x.U256()
	check("U256", unsigned, v, ok)
}

func TestWideNumericLimits(t *testing.T) {
	for _, v := range []int64{math.MinInt64, math.MaxInt64} {
		if n384.ValidateIntRange(v) != nil || n512.ValidateIntRange(v) != nil {
			t.Errorf("unexpected range error for %d", v)
		}
		if got, ok := n384.FromInt(v).Int64(); !ok || got != v {
			t.Errorf("N384 round trip of %d = %d, %v", v, got, ok)
		}
		if got, ok := n512.FromInt(v).Int64(); !ok || got != v {
			t.Errorf("N512 round trip of %d = %d, %v", v, got, ok)
		}
	}
	for _, n := range []interface {
		Int64() (int64, bool)
		Float64() float64
	}{n384.MustFromString("18446744073709551616"), n512.MustFromString("18446744073709551616")} {
		if got, ok := n.Int64(); ok || got != math.MaxInt64 {
			t.Errorf("2^64 to int64 = %d, %v", got, ok)
		}
		if got := n.Float64(); got != 0x1p64 {
			t.Errorf("2^64 to float64 = %g", got)
		}
	}
	if n384.MustFromString("99999999.25").Float64() != 99999999.25 || n512.MustFromString("99999999.25").Float64() != 99999999.25 {
		t.Fatal("float conversion lost cents")
	}
	if !n384.FromFloat64(math.Inf(-1)).IsNegative() || !n512.FromFloat64(math.Inf(-1)).IsNegative() {
		t.Fatal("negative infinity lost its sign")
	}
}
