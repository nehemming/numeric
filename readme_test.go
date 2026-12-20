package numeric_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/nehemming/numeric"
)

// The README shows short samples with the value each line gives. This test
// runs every one of them, so the page a new user reads first cannot drift
// from what the library does.
func TestReadmeSamples(t *testing.T) {
	is := func(what string, got fmt.Stringer, want string) {
		t.Helper()
		if got.String() != want {
			t.Errorf("README: %s is %s, the page says %s", what, got, want)
		}
	}

	// Quick start.
	price := numeric.MustFromString("19.99")
	qty := numeric.FromInt(3)
	rate := numeric.MustFromString("0.0725")
	net := price.Mul(qty)
	tax := net.Mul(rate).Round(2, numeric.RoundHalfEven)
	total := net.Add(tax)
	is("net", net, "59.97")
	is("tax", tax, "4.35")
	is("total", total, "64.32")

	// Creating values.
	a := numeric.FromInt(42)
	b, err := numeric.FromString("1.2345")
	if err != nil {
		t.Errorf("README: FromString(1.2345): %v", err)
	}
	c := numeric.MustFromString("1.5e3")
	d := numeric.FromFloat64(0.1)
	var zero numeric.Numeric
	is("FromInt(42)", a, "42")
	is(`FromString("1.2345")`, b, "1.2345")
	is(`MustFromString("1.5e3")`, c, "1500")
	is("FromFloat64(0.1)", d, "0.1")
	is("the zero value", zero, "0")

	// Parse refuses what FromString accepts with a mark.
	for _, input := range []string{"NaN", "", "1e40", "0.1234567890123456789012345678901234567"} {
		if _, err := numeric.Parse(input); err == nil {
			t.Errorf("README: Parse(%q) gave no error", input)
		}
	}
	if _, err := numeric.Parse("0.1234567890123456789012345678901234567"); !errors.Is(err, numeric.ErrNotExact) {
		t.Errorf("README: Parse of 37 decimals: error %v, the page says ErrNotExact", err)
	}

	// Arithmetic.
	q, r := numeric.FromInt(17).DivRem(numeric.FromInt(5))
	is("17 DivRem 5, quotient", q, "3")
	is("17 DivRem 5, remainder", r, "2")
	is("2^3", numeric.FromInt(2).Pow(3), "8")
	is("2^-2", numeric.FromInt(2).Pow(-2), "0.25")
	is("Sum", numeric.Sum(a, b, c), "1543.2345")
	is("Avg", numeric.Avg(numeric.FromInt(1), numeric.FromInt(2), numeric.FromInt(6)), "3")

	// Rounding.
	n := numeric.MustFromString("2.345")
	is("Round(2, RoundHalfUp)", n.Round(2, numeric.RoundHalfUp), "2.35")
	is("Round(2, RoundHalfEven)", n.Round(2, numeric.RoundHalfEven), "2.34")
	is("Truncate(1)", n.Truncate(1), "2.3")
	is("Floor", n.Floor(), "2")
	is("Ceil", n.Ceil(), "3")
	is("1250 Round(-2, RoundHalfEven)", numeric.FromInt(1250).Round(-2, numeric.RoundHalfEven), "1200")
	is("Quantize", numeric.MustFromString("101.37").Quantize(numeric.MustFromString("0.25"), numeric.RoundFloor), "101.25")

	// Comparison.
	if a.Cmp(b) != 1 || a.IsEqual(b) || a.IsLessThan(b) || a.IsLessThanEqual(b) || !a.IsGreaterThan(b) || !a.IsGreaterEqual(b) {
		t.Error("README: 42 and 1.2345 do not compare as the page says")
	}
	if a.Min(b) != b || a.Max(b) != a || a.Sign() != 1 || a.Neg().Sign() != -1 || zero.Sign() != 0 {
		t.Error("README: Min, Max or Sign differ from the page")
	}
	if a.IsZero() || a.IsNegative() || !a.IsPositive() || !a.IsInteger() || b.IsInteger() {
		t.Error("README: the predicates differ from the page")
	}

	// Conversion.
	n = numeric.MustFromString("1234.5")
	if n.String() != "1234.5" || n.StringFixed(2) != "1234.50" || n.Float64() != 1234.5 || n.Int() != 1234 {
		t.Errorf("README: conversions of 1234.5 give %s %s %v %d", n.String(), n.StringFixed(2), n.Float64(), n.Int())
	}
	if v, ok := n.Int64(); v != 1234 || !ok {
		t.Errorf("README: Int64 of 1234.5 gives %d %v", v, ok)
	}

	// The compact type.
	px := numeric.Numeric24MustFromString("101.37")
	is("Numeric24Sum", numeric.Numeric24Sum(px, px), "202.74")
	wide := px.Numeric()
	is("widening", wide, "101.37")
	is("narrowing", wide.Numeric24(), "101.37")
	if !numeric.MustFromString("1e20").Numeric24().HasOverflow() {
		t.Error("README: narrowing a value that does not fit is not an overflow")
	}

	// Banding.
	type Level struct{ Price, Qty numeric.Numeric }
	levels := []Level{
		{numeric.MustFromString("100.01"), numeric.FromInt(5)},
		{numeric.MustFromString("100.04"), numeric.FromInt(7)},
		{numeric.MustFromString("100.10"), numeric.FromInt(2)},
	}
	tick := numeric.MustFromString("0.1")
	var asks []Level
	asks = numeric.Band(asks[:0], levels, tick, numeric.RoundCeiling,
		func(l *Level) *numeric.Numeric { return &l.Price },
		func(band, l *Level) { band.Qty = band.Qty.Add(l.Qty) })
	if len(asks) != 1 || asks[0].Price.String() != "100.1" || asks[0].Qty.String() != "14" {
		t.Errorf("README: banding gives %v, the page says one level at 100.10 holding all three", asks)
	}

	// Inexact and overflow marks.
	third := numeric.FromInt(1).Div(numeric.FromInt(3))
	is("1/3", third, "~0.333333333333333333333333333333333333")
	if third.IsExact() {
		t.Error("README: 1/3 is exact")
	}
	rounded := third.Round(4, numeric.RoundHalfUp)
	is("1/3 rounded", rounded, "0.3333")
	if !rounded.IsExact() {
		t.Error("README: 1/3 rounded to four places is not exact")
	}
	if !third.IsTruncated() || third.IsApproximate() {
		t.Error("README: 1/3 should be truncated")
	}
	one, three := numeric.FromInt(1), numeric.FromInt(3)
	is("1 - 1/3", one.Sub(third), "~0.666666666666666666666666666666666666")
	is("1 - 1/3 rounded", one.Sub(third).Round(2, numeric.RoundHalfUp), "0.67")
	whole := third.Mul(three)
	is("1/3 * 3", whole, "~~0.999999999999999999999999999999999999")
	is("1/3 * 3 rounded", whole.Round(2, numeric.RoundHalfUp), "~~1")
	is("1/3 * 3 rounded and accepted", whole.Round(2, numeric.RoundHalfUp).AsExact(), "1")
	is("~~2.567 rounded", numeric.MustFromString("~~2.567").Round(2, numeric.RoundHalfUp), "~~2.57")
	is("the ceiling of ~2", numeric.MustFromString("~2").Ceil(), "3")
	if _, err := numeric.FromString("~~~1.23"); err == nil {
		t.Error("README: three marks should be an error")
	}
	big := numeric.MustFromString("1e20")
	is("1e20 squared", big.Mul(big), "<999999999999999999999999999999999999.999999999999999999999999999999999999")
	if !big.Mul(big).HasOverflow() {
		t.Error("README: 1e20 squared is not an overflow")
	}

	// Formatting without allocation, and JSON.
	n = numeric.MustFromString("1234.5")
	buf := n.AppendFixed(nil, 2)
	var w bytes.Buffer
	fmt.Fprintf(&w, "%.2f", &n)
	if string(buf) != "1234.50" || w.String() != "1234.50" {
		t.Errorf("README: AppendFixed gives %s and %%.2f gives %s", buf, w.String())
	}
	type Order struct {
		Price numeric.Numeric `json:"price"`
		Qty   numeric.Numeric `json:"qty"`
	}
	out, err := json.Marshal(Order{numeric.MustFromString("42.42"), numeric.FromInt(3)})
	if err != nil || string(out) != `{"price":"42.42","qty":"3"}` {
		t.Errorf("README: JSON is %s (%v)", out, err)
	}
	var back Order
	if err := json.Unmarshal(out, &back); err != nil || back.Price.String() != "42.42" || back.Qty.String() != "3" {
		t.Errorf("README: JSON read back as %v (%v)", back, err)
	}
}
