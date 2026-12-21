package numeric_test

import (
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"os"

	"github.com/nehemming/numeric"
)

func Example() {
	price := numeric.MustFromString("19.99")
	qty := numeric.FromInt(3)
	rate := numeric.MustFromString("0.0725")

	net := price.Mul(qty)
	tax := net.Mul(rate).Round(2, numeric.RoundHalfEven)
	fmt.Println(net, tax, net.Add(tax))
	// Output: 59.97 4.35 64.32
}

// Results that cannot be held exactly are marked instead of being silently
// rounded: '~' for lost decimal digits, '<' for a magnitude beyond the range.
func Example_inexact() {
	third := numeric.FromInt(1).Div(numeric.FromInt(3))
	fmt.Println(third)
	fmt.Println(third.IsExact(), third.HasUnderflow())

	// Rounding is a decision about the digits to keep, so its result is exact.
	fmt.Println(third.Round(4, numeric.RoundHalfUp))

	// A result too large for the type is marked as an overflow.
	big := numeric.MustFromString("1e20")
	fmt.Println(big.Mul(big).HasOverflow())
	// Output:
	// ~0.333333333333333333333333333333333333
	// false true
	// 0.3333
	// true
}

func ExampleFromString() {
	n, err := numeric.FromString("123.456")
	fmt.Println(n, err)

	n, err = numeric.FromString("1.5e3")
	fmt.Println(n, err)

	n, err = numeric.FromString("12x")
	fmt.Println(n, err)
	// Output:
	// 123.456 <nil>
	// 1500 <nil>
	// NaN invalid numeric format: invalid character: 'x': "12x"
}

func ExampleFromInt() {
	fmt.Println(numeric.FromInt(-42))
	// Output: -42
}

func ExampleFromFloat64() {
	// The shortest decimal that round-trips the float is used, so 0.1 is 0.1.
	fmt.Println(numeric.FromFloat64(0.1))
	fmt.Println(numeric.FromFloat64(3.14159).Round(3, numeric.RoundHalfUp))
	// Output:
	// 0.1
	// 3.142
}

func ExampleSum() {
	fmt.Println(numeric.Sum(numeric.FromInt(1), numeric.MustFromString("2.5"), numeric.MustFromString("-0.25")))
	// Output: 3.25
}

func ExampleAvg() {
	// The mean is the exact total divided once, so values near the top of
	// the range average correctly although their sum is out of range.
	limit := numeric.MustFromString("999999999999999999999999999999999999")
	fmt.Println(numeric.Avg(numeric.FromInt(1), numeric.FromInt(2), numeric.FromInt(2)))
	fmt.Println(numeric.Avg(limit, limit, limit))
	fmt.Println(numeric.Avg())
	// Output:
	// ~1.666666666666666666666666666666666666
	// 999999999999999999999999999999999999
	// NaN
}

func ExampleNumeric_Pow() {
	rate := numeric.MustFromString("1.05")
	fmt.Println(rate.Pow(2))
	fmt.Println(numeric.FromInt(2).Pow(-3))
	// Ten years of daily compounding: the true value, truncated once.
	daily := numeric.MustFromString("1.000137")
	fmt.Println(daily.Pow(3650).StringFixed(12))
	// Output:
	// 1.1025
	// 0.125
	// 1.648747237775
}

func ExampleNumeric_Add() {
	x := numeric.MustFromString("0.1")
	y := numeric.MustFromString("0.2")
	fmt.Println(x.Add(y))
	// Output: 0.3
}

func ExampleNumeric_Sub() {
	x := numeric.MustFromString("5")
	y := numeric.MustFromString("3.2")
	fmt.Println(x.Sub(y))
	// Output: 1.8
}

func ExampleNumeric_Mul() {
	x := numeric.MustFromString("2")
	y := numeric.MustFromString("3.5")
	fmt.Println(x.Mul(y))
	// Output: 7
}

func ExampleNumeric_Div() {
	x := numeric.MustFromString("7")
	fmt.Println(x.Div(numeric.FromInt(2)))
	fmt.Println(x.Div(numeric.FromInt(0)))
	// Output:
	// 3.5
	// NaN
}

func ExampleNumeric_DivRem() {
	x := numeric.MustFromString("-10")
	y := numeric.MustFromString("3")
	q, r := x.DivRem(y)
	fmt.Println(q, r)
	// Output: -3 -1
}

func ExampleNumeric_Mod() {
	x := numeric.MustFromString("7.5")
	fmt.Println(x.Mod(numeric.FromInt(2)))
	// Output: 1.5
}

func ExampleNumeric_Neg() {
	fmt.Println(numeric.FromInt(42).Neg(), numeric.Zero.Neg())
	// Output: -42 0
}

func ExampleNumeric_Abs() {
	fmt.Println(numeric.MustFromString("-3.14").Abs())
	// Output: 3.14
}

func ExampleNumeric_Round() {
	n := numeric.MustFromString("2.345")
	fmt.Println(n.Round(2, numeric.RoundHalfUp))
	fmt.Println(n.Round(2, numeric.RoundHalfEven))
	fmt.Println(n.Round(2, numeric.RoundTowards))
	fmt.Println(n.Round(2, numeric.RoundCeiling))

	// Negative places round to tens, hundreds and so on.
	fmt.Println(numeric.FromInt(1250).Round(-2, numeric.RoundHalfEven))
	// Output:
	// 2.35
	// 2.34
	// 2.34
	// 2.35
	// 1200
}

func ExampleNumeric_Truncate() {
	fmt.Println(numeric.MustFromString("-2.999").Truncate(1))
	// Output: -2.9
}

func ExampleNumeric_Floor() {
	fmt.Println(numeric.MustFromString("2.5").Floor(), numeric.MustFromString("-2.5").Floor())
	// Output: 2 -3
}

func ExampleNumeric_Ceil() {
	fmt.Println(numeric.MustFromString("2.5").Ceil(), numeric.MustFromString("-2.5").Ceil())
	// Output: 3 -2
}

// Quantize rounds to a multiple of a step, such as an exchange's tick size.
func ExampleNumeric_Quantize() {
	price := numeric.MustFromString("101.37")
	tick := numeric.MustFromString("0.25")
	fmt.Println(price.Quantize(tick, numeric.RoundFloor))
	fmt.Println(price.Quantize(tick, numeric.RoundHalfUp))
	// Output:
	// 101.25
	// 101.25
}

func ExampleNumeric_Cmp() {
	x := numeric.FromInt(2)
	y := numeric.FromInt(3)
	fmt.Println(x.Cmp(y), y.Cmp(x), x.Cmp(x)) //nolint:gocritic // comparing a value with itself is the point
	// Output: -1 1 0
}

func ExampleNumeric_IsEqual() {
	x := numeric.MustFromString("3.00")
	y := numeric.MustFromString("3")
	fmt.Println(x.IsEqual(y), x == y)

	// NaN is not equal to anything through the predicates, itself included.
	fmt.Println(numeric.NaN().IsEqual(numeric.NaN()))
	// Output:
	// true true
	// false
}

func ExampleNumeric_IsLessThan() {
	fmt.Println(numeric.MustFromString("2.5").IsLessThan(numeric.FromInt(3)))
	// Output: true
}

func ExampleNumeric_IsLessThanEqual() {
	x := numeric.MustFromString("2.5")
	fmt.Println(x.IsLessThanEqual(x))
	// Output: true
}

func ExampleNumeric_IsGreaterThan() {
	fmt.Println(numeric.FromInt(5).IsGreaterThan(numeric.FromInt(2)))
	// Output: true
}

func ExampleNumeric_IsGreaterEqual() {
	fmt.Println(numeric.FromInt(5).IsGreaterEqual(numeric.FromInt(5)))
	// Output: true
}

func ExampleNumeric_Min() {
	fmt.Println(numeric.FromInt(5).Min(numeric.FromInt(2)), numeric.FromInt(5).Max(numeric.FromInt(2)))
	// Output: 2 5
}

func ExampleNumeric_Sign() {
	fmt.Println(numeric.FromInt(-1).Sign(), numeric.Zero.Sign(), numeric.MustFromString("3.14").Sign())
	// Output: -1 0 1
}

func ExampleNumeric_IsZero() {
	fmt.Println(numeric.Zero.IsZero(), numeric.MustFromString("0.000000000000000000000000000000000001").IsZero())
	// Output: true false
}

func ExampleNumeric_IsNaN() {
	fmt.Println(numeric.NaN().IsNaN(), numeric.Zero.IsNaN())
	// Output: true false
}

func ExampleNumeric_HasOverflow() {
	// 37 whole digits is one more than can be held.
	n, _ := numeric.FromString("1e36")
	fmt.Println(n.HasOverflow(), n)
	// Output: true <999999999999999999999999999999999999.999999999999999999999999999999999999
}

func ExampleNumeric_HasUnderflow() {
	// 37 decimal places is one more than can be held.
	n, _ := numeric.FromString("0.0000000000000000000000000000000000001")
	fmt.Println(n.HasUnderflow(), n)
	// Output: true ~0
}

func ExampleNumeric_Int64() {
	v, ok := numeric.MustFromString("-12.9").Int64()
	fmt.Println(v, ok)
	// Output: -12 true
}

func ExampleNumeric_StringFixed() {
	fmt.Println(numeric.MustFromString("1234.5").StringFixed(2))
	fmt.Println(numeric.MustFromString("0.125").StringFixed(2))
	// Output:
	// 1234.50
	// 0.13
}

// AppendText writes into a caller-owned buffer and does not allocate.
func ExampleNumeric_AppendText() {
	buf := make([]byte, 0, 64)
	buf = append(buf, "total="...)
	buf, _ = numeric.MustFromString("64.32").AppendText(buf)
	fmt.Println(string(buf))
	// Output: total=64.32
}

func ExampleNumeric_Format() {
	n := numeric.MustFromString("1234.5678")
	fmt.Printf("%v|%.2f|%10.1f|%-10d|%+.3f\n", n, n, n, n, n)
	// Output: 1234.5678|1234.57|    1234.6|1234      |+1234.568
}

func ExampleNumeric_MarshalText() {
	text, _ := numeric.MustFromString("1.23").MarshalText()
	fmt.Println(string(text))
	// Output: 1.23
}

func ExampleNumeric_UnmarshalText() {
	var n numeric.Numeric
	if err := n.UnmarshalText([]byte("456.78")); err != nil {
		panic(err)
	}
	fmt.Println(n)
	// Output: 456.78
}

// Writing to an encoder with encoding/json/v2 allocates nothing: the value is
// written straight into the encoder's buffer.
func ExampleNumeric_MarshalJSONTo() {
	type order struct {
		Price numeric.Numeric `json:"price"`
		Qty   numeric.Numeric `json:"qty"`
	}
	enc := jsontext.NewEncoder(os.Stdout)
	for _, o := range []order{
		{numeric.MustFromString("42.42"), numeric.FromInt(3)},
		{numeric.MustFromString("42.43"), numeric.FromInt(5)},
	} {
		if err := jsonv2.MarshalEncode(enc, &o); err != nil {
			panic(err)
		}
	}
	// Output:
	// {"price":"42.42","qty":"3"}
	// {"price":"42.43","qty":"5"}
}

// Values travel as JSON strings, so no consumer can lose digits by reading
// them as floating point.
func ExampleNumeric_MarshalJSON() {
	type order struct {
		Price numeric.Numeric `json:"price"`
		Qty   numeric.Numeric `json:"qty"`
	}
	out, err := json.Marshal(order{numeric.MustFromString("42.42"), numeric.FromInt(3)})
	if err != nil {
		panic(err)
	}
	fmt.Println(string(out))

	var back order
	if err := json.Unmarshal(out, &back); err != nil {
		panic(err)
	}
	fmt.Println(back.Price.Mul(back.Qty))
	// Output:
	// {"price":"42.42","qty":"3"}
	// 127.26
}

func ExampleNumeric_UnmarshalJSON() {
	var n numeric.Numeric
	if err := n.UnmarshalJSON([]byte(`"789.01"`)); err != nil {
		panic(err)
	}
	fmt.Println(n)
	// Output: 789.01
}

// Numeric24 has the same 36 decimal places and half the whole digits, in three
// quarters of the space.
func ExampleNumeric24() {
	price := numeric.Numeric24MustFromString("101.37")
	qty := numeric.Numeric24FromInt(250)
	fmt.Println(price.Mul(qty))

	// A product that needs more than 18 whole digits does not fit, and says so.
	n := numeric.Numeric24MustFromString("999999999999999999")
	fmt.Println(n.Mul(n))
	// The same product fits in a Numeric.
	fmt.Println(n.Numeric().Mul(n.Numeric()))
	// Output:
	// 25342.5
	// <999999999999999999.999999999999999999999999999999999999
	// 999999999999999998000000000000000001
}

func ExampleNumeric_Numeric24() {
	n := numeric.MustFromString("1.5")
	c := n.Numeric24()
	fmt.Println(c, c.Numeric() == n)

	// Narrowing a value that is out of range gives an overflow.
	wide := numeric.MustFromString("1000000000000000000")
	fmt.Println(wide.Numeric24().HasOverflow())
	// Output:
	// 1.5 true
	// true
}

// One side of an order book, banded to a tick of 0.10. Asks are rounded up
// and bids down, so the banded book never shows a tighter spread than the
// real one.
func ExampleBand() {
	type Level struct{ Price, Qty numeric.Numeric }
	level := func(price, qty string) Level {
		return Level{numeric.MustFromString(price), numeric.MustFromString(qty)}
	}
	price := func(l *Level) *numeric.Numeric { return &l.Price }
	addQty := func(band, l *Level) { band.Qty = band.Qty.Add(l.Qty) }
	tick := numeric.MustFromString("0.1")

	asks := []Level{
		level("100.01", "5"), level("100.04", "1.5"), level("100.10", "2"),
		level("100.13", "0.25"), level("100.38", "10"),
	}
	bids := []Level{
		level("99.99", "3"), level("99.95", "4"), level("99.90", "1"),
		level("99.84", "2.5"), level("99.61", "8"),
	}

	for _, l := range numeric.Band(nil, asks, tick, numeric.RoundCeiling, price, addQty) {
		fmt.Println("ask", l.Price.StringFixed(2), l.Qty)
	}
	for _, l := range numeric.Band(nil, bids, tick, numeric.RoundFloor, price, addQty) {
		fmt.Println("bid", l.Price.StringFixed(2), l.Qty)
	}

	// Output:
	// ask 100.10 8.5
	// ask 100.20 0.25
	// ask 100.40 10
	// bid 99.90 8
	// bid 99.80 2.5
	// bid 99.60 8
}

// Bands of unequal width: trades grouped by size, with a count and a total
// kept for each group. The items need not be sorted.
func ExampleBandFunc() {
	type Bucket struct {
		Size, Total numeric.Numeric
		Trades      int
	}
	trade := func(size string) Bucket {
		v := numeric.MustFromString(size)
		return Bucket{Size: v, Total: v, Trades: 1}
	}
	// The band of a size is the largest threshold it reaches.
	thresholds := []numeric.Numeric{numeric.FromInt(1), numeric.FromInt(10), numeric.FromInt(100)}
	sizeBand := func(size numeric.Numeric) numeric.Numeric {
		band := numeric.Zero
		for _, t := range thresholds {
			if size.IsGreaterEqual(t) {
				band = t
			}
		}
		return band
	}

	trades := []Bucket{trade("0.4"), trade("25"), trade("3"), trade("180"), trade("7.5"), trade("12")}
	buckets := numeric.BandFunc(nil, trades, sizeBand,
		func(b *Bucket) *numeric.Numeric { return &b.Size },
		func(band, t *Bucket) {
			band.Total = band.Total.Add(t.Total)
			band.Trades += t.Trades
		})
	for _, b := range buckets {
		fmt.Printf("from %s: %d trades, %s in all\n", b.Size, b.Trades, b.Total)
	}

	// Output:
	// from 0: 1 trades, 0.4 in all
	// from 1: 2 trades, 10.5 in all
	// from 10: 2 trades, 37 in all
	// from 100: 1 trades, 180 in all
}

// Parse is the strict form of FromString: it accepts only text that is an
// ordinary number the type holds exactly, so it suits input that is not
// trusted.
func ExampleParse() {
	for _, in := range []string{"12.50", "", "NaN", "~1", "1e40", "0.1234567890123456789012345678901234567"} {
		v, err := numeric.Parse(in)
		fmt.Printf("%q: %v, exact number: %v\n", in, v, err == nil)
	}
	_, err := numeric.Parse("1e40")
	fmt.Println(errors.Is(err, numeric.ErrNotExact))
	// Output:
	// "12.50": 12.5, exact number: true
	// "": NaN, exact number: false
	// "NaN": NaN, exact number: false
	// "~1": NaN, exact number: false
	// "1e40": NaN, exact number: false
	// "0.1234567890123456789012345678901234567": NaN, exact number: false
	// true
}

// IsExact is the one check to make on a result before relying on every
// digit of it.
func ExampleNumeric_IsExact() {
	one, three := numeric.FromInt(1), numeric.FromInt(3)
	half := one.Div(numeric.FromInt(2))
	third := one.Div(three)
	fmt.Println(half, half.IsExact())
	fmt.Println(third, third.IsExact())
	fmt.Println(one.Div(numeric.Zero).IsExact())
	// Output:
	// 0.5 true
	// ~0.333333333333333333333333333333333333 false
	// false
}

func ExampleNumeric_Max() {
	a, b := numeric.MustFromString("1.5"), numeric.MustFromString("-2")
	fmt.Println(a.Max(b), a.Min(b), a.Max(numeric.NaN()))
	// Output: 1.5 -2 NaN
}

// Float64 gives the nearest float, for display or for code that needs one.
func ExampleNumeric_Float64() {
	fmt.Println(numeric.MustFromString("0.1").Float64())
	fmt.Println(numeric.MustFromString("12345.6789").Float64())
	fmt.Println(numeric.FromInt(1).Div(numeric.FromInt(3)).Float64())
	// Output:
	// 0.1
	// 12345.6789
	// 0.3333333333333333
}

func ExampleNumeric_IsInteger() {
	fmt.Println(numeric.MustFromString("42").IsInteger(), numeric.MustFromString("42.5").IsInteger())
	// Output: true false
}

// The binary form is fixed in size and holds the marks as well as the digits,
// so every value survives a round trip, NaN and overflow included.
func ExampleNumeric_MarshalBinary() {
	for _, in := range []string{"-12.5", "~0.333333333333333333333333333333333333", "NaN"} {
		data, err := numeric.MustFromString(in).MarshalBinary()
		if err != nil {
			panic(err)
		}
		var back numeric.Numeric
		if err := back.UnmarshalBinary(data); err != nil {
			panic(err)
		}
		fmt.Println(len(data), back)
	}
	// Output:
	// 32 -12.5
	// 32 ~0.333333333333333333333333333333333333
	// 32 NaN
}

// AppendFixed formats into a buffer the caller owns, with a fixed number of
// decimal places, and so without allocating.
func ExampleNumeric_AppendFixed() {
	buf := make([]byte, 0, 64)
	buf = append(buf, "total: "...)
	buf = numeric.MustFromString("1234.5").AppendFixed(buf, 2)
	fmt.Println(string(buf))
	// Output: total: 1234.50
}

// A truncated value is the true result cut short, and a result with no mark
// is exactly right: so what is left of one after a third is taken away is
// still the true value cut short, and rounds to an exact answer.
func ExampleNumeric_IsTruncated() {
	one, three := numeric.FromInt(1), numeric.FromInt(3)
	third := one.Div(three)
	rest := one.Sub(third)
	fmt.Println(third, third.IsTruncated())
	fmt.Println(rest, rest.IsTruncated())
	fmt.Println(rest.Round(2, numeric.RoundHalfUp))
	// Output:
	// ~0.333333333333333333333333333333333333 true
	// ~0.666666666666666666666666666666666666 true
	// 0.67
}

// A value computed from one that was not exact is approximate: close to the
// true result, with nothing to say how close. Rounding it rounds the digits
// and leaves the mark.
func ExampleNumeric_IsApproximate() {
	one, three := numeric.FromInt(1), numeric.FromInt(3)
	whole := one.Div(three).Mul(three)
	fmt.Println(whole, whole.IsApproximate())
	fmt.Println(whole.Round(2, numeric.RoundHalfUp))
	// Output:
	// ~~0.999999999999999999999999999999999999 true
	// ~~1
}

// AsExact accepts the digits of an inexact value as they are, which is the
// caller's decision to make and never the library's.
func ExampleNumeric_AsExact() {
	one, three := numeric.FromInt(1), numeric.FromInt(3)
	rounded := one.Div(three).Mul(three).Round(2, numeric.RoundHalfUp)
	fmt.Println(rounded, rounded.IsExact())
	accepted := rounded.AsExact()
	fmt.Println(accepted, accepted.IsExact())
	// Output:
	// ~~1 false
	// 1 true
}
