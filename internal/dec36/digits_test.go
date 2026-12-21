package dec36

import (
	"math"
	"strings"
	"testing"
)

// digits is what Precision, Scale and RoundSignificant need of a type.
type digits[T any] interface {
	num[T]
	Precision() int
	Scale() int
	RoundSignificant(int, RoundMode) T
}

func TestSignificantDigits(t *testing.T) {
	tests := []struct {
		in               string
		precision, scale int
	}{
		{"0", 1, 0},
		{"1", 1, 0},
		{"-1", 1, 0},
		{"12.5", 3, 1},
		{"1200", 4, 0},
		{"0.05", 1, 2},
		{"-0.0505", 3, 4},
		{"1000000000", 10, 0},
		{"999999999", 9, 0},
		{"0.000000001", 1, 9},
		{"0.0000000001", 1, 10},
		{"1.000000001", 10, 9},
		{"123456789012345678.123456789012345678901234567890123456", 54, 36},
		{"0.000000000000000000000000000000000001", 1, 36},
		{"100000000000000000", 18, 0},
		{"~0.333333333333333333333333333333333333", 36, 36},
		{"~~2.5", 2, 1},
		{"~0", 1, 0},
		{"NaN", 0, 0},
		{"<1", 0, 0},
		{"-<1", 0, 0},
	}
	for _, tt := range tests {
		n, w := N192MustFromString(tt.in), MustFromString(tt.in)
		if n.Precision() != tt.precision || n.Scale() != tt.scale {
			t.Errorf("N192 %s: precision %d, scale %d; want %d, %d", tt.in, n.Precision(), n.Scale(), tt.precision, tt.scale)
		}
		if w.Precision() != tt.precision || w.Scale() != tt.scale {
			t.Errorf("Numeric %s: precision %d, scale %d; want %d, %d", tt.in, w.Precision(), w.Scale(), tt.precision, tt.scale)
		}
	}
	if w := MustFromString("123456789012345678901234567890123456.5"); w.Precision() != 37 || w.Scale() != 1 {
		t.Errorf("36 whole digits and one decimal: precision %d, scale %d", w.Precision(), w.Scale())
	}
}

func TestRoundSignificant(t *testing.T) {
	tests := []struct {
		in     string
		digits int
		mode   RoundMode
		want   string
	}{
		{"123.456", 2, RoundHalfEven, "120"},
		{"123.456", 4, RoundHalfEven, "123.5"},
		{"123.456", 6, RoundHalfEven, "123.456"},
		{"123.456", 9, RoundHalfEven, "123.456"},
		{"123.456", 1, RoundAway, "200"},
		{"-123.456", 1, RoundTowards, "-100"},
		{"-123.456", 1, RoundFloor, "-200"},
		{"0.05049", 2, RoundHalfEven, "0.05"},
		{"0.05051", 2, RoundHalfEven, "0.051"},
		{"0.0505", 2, RoundHalfEven, "0.05"},
		{"0.0515", 2, RoundHalfEven, "0.052"},
		{"0.0505", 2, RoundHalfUp, "0.051"},
		{"9.96", 2, RoundHalfEven, "10"},
		{"999999999", 3, RoundHalfUp, "1000000000"},
		{"0.000000000000000000000000000000000001", 1, RoundAway, "0.000000000000000000000000000000000001"},
		{"0.000000000000000000000000000000000019", 1, RoundHalfUp, "0.00000000000000000000000000000000002"},
		// More digits than any value has is all of them, however many are
		// asked for, on a value below one as on any other.
		{"0.05", 73, RoundHalfEven, "0.05"},
		{"0.05", math.MaxInt, RoundHalfEven, "0.05"},
		{"-0.000000000000000000000000000000000001", math.MaxInt, RoundAway, "-0.000000000000000000000000000000000001"},
		{"123.456", math.MaxInt, RoundFloor, "123.456"},
		// As Round at or beyond its last place, a truncated value cannot be
		// rounded there: what follows its digits is not known.
		{"~0.05", math.MaxInt, RoundHalfEven, "~~0.05"},
		{"0", 3, RoundHalfEven, "0"},
		{"~0", 3, RoundHalfEven, "~0"},
		{"1", 0, RoundHalfEven, "NaN"},
		{"1", -1, RoundHalfEven, "NaN"},
		{"1", 1, RoundMode(99), "NaN"},
		{"NaN", 2, RoundHalfEven, "NaN"},
		{"<1", 2, RoundHalfEven, "<MAX"},
		// A truncated value is its digits and a little more, and rounds to an
		// exact result; an approximate one stays approximate. As Round.
		{"~0.333333333333333333333333333333333333", 2, RoundHalfEven, "0.33"},
		{"~2.5", 1, RoundHalfEven, "3"},
		{"~~2.5", 1, RoundHalfEven, "~~2"},
		{"~~0.999999999999999999999999999999999999", 8, RoundHalfEven, "~~1"},
	}
	for _, tt := range tests {
		if got := N192MustFromString(tt.in).RoundSignificant(tt.digits, tt.mode).String(); got != kind192.sub(tt.want) {
			t.Errorf("N192 (%s).RoundSignificant(%d, %s) = %s, want %s", tt.in, tt.digits, tt.mode, got, kind192.sub(tt.want))
		}
		if got := MustFromString(tt.in).RoundSignificant(tt.digits, tt.mode).String(); got != kind256.sub(tt.want) {
			t.Errorf("Numeric (%s).RoundSignificant(%d, %s) = %s, want %s", tt.in, tt.digits, tt.mode, got, kind256.sub(tt.want))
		}
	}
	// Rounding to a unit beyond the top of the range carries out of it.
	if got := MustFromString("999999999999999999999999999999999999").RoundSignificant(1, RoundAway); !got.HasOverflow() {
		t.Errorf("rounding the largest whole number up to one digit gave %s, want an overflow", got)
	}
}

// TestSignificantDigitsAgainstText checks the three methods on generated
// values against the printed digits, which are counted independently, and
// against Round at the place the count gives.
func TestSignificantDigitsAgainstText(t *testing.T) {
	t.Run("N192", func(t *testing.T) { testSignificantDigits(t, kind192, soak(20_000)) })
	t.Run("Numeric", func(t *testing.T) { testSignificantDigits(t, kind256, soak(20_000)) })
}

func testSignificantDigits[T digits[T]](t *testing.T, k kind[T], n int) {
	t.Helper()
	r := seeded(41)
	for range n {
		in := k.random(r)
		v := k.must(t, in)
		if v.IsNaN() || v.HasOverflow() {
			continue
		}
		// Count the digits of the text: the whole part without leading
		// zeros, and the decimals as printed, which never end in a zero.
		text := strings.TrimLeft(v.String(), "~-")
		whole, frac, _ := strings.Cut(text, ".")
		whole = strings.TrimLeft(whole, "0")
		wantScale := len(frac)
		wantPrecision := len(whole) + len(frac)
		top := len(whole) - 1
		if whole == "" {
			lead := len(frac) - len(strings.TrimLeft(frac, "0"))
			wantPrecision = len(frac) - lead
			top = -lead - 1
		}
		if v.IsZero() {
			wantPrecision = 1
		}
		if v.Precision() != wantPrecision || v.Scale() != wantScale {
			t.Fatalf("%s %s: precision %d, scale %d; the text has %d and %d", k.name, v, v.Precision(), v.Scale(), wantPrecision, wantScale)
		}
		if v.IsZero() {
			continue
		}
		digits, mode := 1+r.Intn(40), RoundMode(r.Intn(7))
		got, want := v.RoundSignificant(digits, mode), v.Round(digits-1-top, mode)
		if got.String() != want.String() {
			t.Fatalf("%s (%s).RoundSignificant(%d, %s) = %s, Round at that place gives %s", k.name, v, digits, mode, got, want)
		}
		// The result has no digit below the place rounded to: without the
		// zeros that only hold its place, it is at most that many digits.
		kept := strings.Trim(strings.ReplaceAll(strings.TrimLeft(got.String(), "~-"), ".", ""), "0")
		if !got.HasOverflow() && len(kept) > digits {
			t.Fatalf("%s (%s).RoundSignificant(%d, %s) = %s, which keeps %d digits", k.name, v, digits, mode, got, len(kept))
		}
	}
}
