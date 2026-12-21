package n128_test

import (
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"os"

	"github.com/nehemming/numeric/i128"
	"github.com/nehemming/numeric/i256"
	"github.com/nehemming/numeric/n128"
	"github.com/nehemming/numeric/u128"
	"github.com/nehemming/numeric/u256"
)

// An invoice line: a price, a quantity and a tax rate.
func Example() {
	price := n128.MustFromString("19.99")
	qty := n128.FromInt(3)
	rate := n128.MustFromString("0.0725")

	net := price.Mul(qty)
	tax := net.Mul(rate).Round(2, n128.RoundHalfEven)
	fmt.Println(net, tax, net.Add(tax))
	// Output: 59.97 4.35 64.32
}

// Importing the package under a name of the program's own keeps the choice
// of type in one line: change the import and nothing else.
func Example_alias() {
	// import dec "github.com/nehemming/numeric/n128"
	type Amount = n128.Numeric

	var total Amount
	total = total.Add(n128.MustFromString("12.50"))
	fmt.Println(total)
	// Output: 12.5
}

// A result says when it is not the true one: ~ for the true result cut
// short at the last decimal place, ~~ for one that is only close.
func Example_marks() {
	one, three := n128.FromInt(1), n128.FromInt(3)
	third := one.Div(three)
	fmt.Println(third.IsExact(), third.IsTruncated())
	fmt.Println(third.Round(4, n128.RoundHalfEven)) // certain whatever was cut off

	back := third.Mul(three) // 0.999..., only close to 1
	fmt.Println(back.IsApproximate(), back.Round(8, n128.RoundHalfEven))
	fmt.Println(back.Round(8, n128.RoundHalfEven).AsExact())
	// Output:
	// false true
	// 0.3333
	// true ~~1
	// 1
}

// Bringing an amount back to the places a currency settles in.
func Example_settlement() {
	btc := n128.MustFromString("0.123456789").Div(n128.FromInt(7))
	fmt.Println(btc.Round(8, n128.RoundHalfEven)) // satoshis

	usd := n128.MustFromString("1234.5678")
	fmt.Println(usd.Round(2, n128.RoundHalfEven)) // cents
	fmt.Println(usd.Quantize(n128.MustFromString("0.05"), n128.RoundHalfEven))
	fmt.Println(usd.RoundSignificant(3, n128.RoundHalfEven), usd.Precision(), usd.Scale())
	// Output:
	// 0.01763668
	// 1234.57
	// 1234.55
	// 1230 8 4
}

func ExampleZero() {
	var n n128.Numeric
	fmt.Println(n128.Zero(), n == n128.Zero())
	// Output: 0 true
}

func ExampleOne() {
	fmt.Println(n128.One(false), n128.One(true))
	// Output: 1 -1
}

func ExampleNaN() {
	n := n128.NaN()
	fmt.Println(n, n.IsNaN(), n.Add(n128.FromInt(1)))
	// Output: NaN true NaN
}

func ExampleFromString() {
	for _, s := range []string{"1.50", "1.5e3", "~1.25", "NaN", "1,000"} {
		n, err := n128.FromString(s)
		fmt.Println(n, err != nil)
	}
	// Output:
	// 1.5 false
	// 1500 false
	// ~1.25 false
	// NaN false
	// NaN true
}

func ExampleFromBytes() {
	n, err := n128.FromBytes([]byte("42.5"))
	fmt.Println(n, err)
	// Output: 42.5 <nil>
}

// Parse is for input that has to be an ordinary number.
func ExampleParse() {
	for _, s := range []string{"12.50", "", "NaN", "~1", "1e40"} {
		n, err := n128.Parse(s)
		fmt.Printf("%q: %s, not exact: %v\n", s, n, errors.Is(err, n128.ErrNotExact))
	}
	// Output:
	// "12.50": 12.5, not exact: false
	// "": NaN, not exact: true
	// "NaN": NaN, not exact: true
	// "~1": NaN, not exact: true
	// "1e40": NaN, not exact: true
}

func ExampleParseBytes() {
	n, err := n128.ParseBytes([]byte("0.25"))
	fmt.Println(n, err)
	// Output: 0.25 <nil>
}

func ExampleMustFromString() {
	fee := n128.MustFromString("0.0025") // panics on bad text: for constants
	fmt.Println(fee)
	// Output: 0.0025
}

func ExampleFromInt() {
	fmt.Println(n128.FromInt(-42))
	// Output: -42
}

func ExampleFromFloat64() {
	fmt.Println(n128.FromFloat64(0.1), n128.FromFloat64(1.0/3).IsExact())
	// Output: 0.1 true
}

func ExampleValidateIntRange() {
	fmt.Println(n128.ValidateIntRange(1_000_000))
	// Output: <nil>
}

func ExampleValidateFloatRange() {
	fmt.Println(n128.ValidateFloatRange(1e6), n128.ValidateFloatRange(1e40) != nil)
	// Output: <nil> true
}

func ExampleSum() {
	fmt.Println(n128.Sum(n128.MustFromString("0.1"), n128.MustFromString("0.2"), n128.MustFromString("0.3")))
	// Output: 0.6
}

func ExampleAvg() {
	fmt.Println(n128.Avg(n128.FromInt(1), n128.FromInt(2), n128.FromInt(6)))
	// Output: 3
}

func ExampleNumeric_Add() {
	fmt.Println(n128.MustFromString("0.1").Add(n128.MustFromString("0.2")))
	// Output: 0.3
}

func ExampleNumeric_Sub() {
	fmt.Println(n128.MustFromString("1").Sub(n128.MustFromString("0.9")))
	// Output: 0.1
}

func ExampleNumeric_Mul() {
	fmt.Println(n128.MustFromString("1.5").Mul(n128.MustFromString("-2.5")))
	// Output: -3.75
}

func ExampleNumeric_Div() {
	fmt.Println(n128.FromInt(1).Div(n128.FromInt(8)))
	fmt.Println(n128.FromInt(1).Div(n128.Zero()))
	// Output:
	// 0.125
	// NaN
}

func ExampleNumeric_DivRem() {
	q, r := n128.MustFromString("7.5").DivRem(n128.FromInt(2))
	fmt.Println(q, r)
	// Output: 3 1.5
}

func ExampleNumeric_Mod() {
	fmt.Println(n128.MustFromString("-7.5").Mod(n128.FromInt(2)))
	// Output: -1.5
}

func ExampleNumeric_Pow() {
	fmt.Println(n128.MustFromString("1.5").Pow(3), n128.FromInt(2).Pow(-2))
	// Output: 3.375 0.25
}

func ExampleNumeric_Neg() {
	fmt.Println(n128.MustFromString("2.5").Neg())
	// Output: -2.5
}

func ExampleNumeric_Abs() {
	fmt.Println(n128.MustFromString("-2.5").Abs())
	// Output: 2.5
}

func ExampleNumeric_Round() {
	n := n128.MustFromString("2.345")
	fmt.Println(n.Round(2, n128.RoundHalfUp), n.Round(2, n128.RoundHalfEven), n.Round(0, n128.RoundCeiling))
	fmt.Println(n128.FromInt(1250).Round(-2, n128.RoundHalfEven))
	// Output:
	// 2.35 2.34 3
	// 1200
}

func ExampleNumeric_RoundSignificant() {
	n := n128.MustFromString("123456.789")
	fmt.Println(n.RoundSignificant(3, n128.RoundHalfEven), n.RoundSignificant(8, n128.RoundHalfEven))
	// Output: 123000 123456.79
}

func ExampleNumeric_Precision() {
	fmt.Println(n128.MustFromString("123.4500").Precision(), n128.MustFromString("0.0012").Precision(), n128.FromInt(1200).Precision())
	// Output: 5 2 4
}

func ExampleNumeric_Scale() {
	fmt.Println(n128.MustFromString("123.4500").Scale(), n128.FromInt(1200).Scale())
	// Output: 2 0
}

func ExampleNumeric_Truncate() {
	fmt.Println(n128.MustFromString("-2.789").Truncate(1))
	// Output: -2.7
}

func ExampleNumeric_Floor() {
	fmt.Println(n128.MustFromString("2.5").Floor(), n128.MustFromString("-2.5").Floor())
	// Output: 2 -3
}

func ExampleNumeric_Ceil() {
	fmt.Println(n128.MustFromString("2.5").Ceil(), n128.MustFromString("-2.5").Ceil())
	// Output: 3 -2
}

// Quantize rounds to a multiple of any step, such as a tick size.
func ExampleNumeric_Quantize() {
	tick := n128.MustFromString("0.25")
	fmt.Println(n128.MustFromString("101.37").Quantize(tick, n128.RoundFloor))
	// Output: 101.25
}

func ExampleNumeric_Cmp() {
	a, b := n128.FromInt(1), n128.FromInt(2)
	fmt.Println(a.Cmp(b), b.Cmp(a), a.Cmp(n128.FromInt(1)))
	// Output: -1 1 0
}

func ExampleNumeric_IsEqual() {
	fmt.Println(n128.MustFromString("1.50").IsEqual(n128.MustFromString("1.5")))
	// Output: true
}

func ExampleNumeric_IsLessThan() {
	fmt.Println(n128.FromInt(1).IsLessThan(n128.FromInt(2)))
	// Output: true
}

func ExampleNumeric_IsLessThanEqual() {
	fmt.Println(n128.FromInt(2).IsLessThanEqual(n128.FromInt(2)))
	// Output: true
}

func ExampleNumeric_IsGreaterThan() {
	fmt.Println(n128.FromInt(1).IsGreaterThan(n128.FromInt(2)))
	// Output: false
}

func ExampleNumeric_IsGreaterEqual() {
	fmt.Println(n128.FromInt(2).IsGreaterEqual(n128.FromInt(2)))
	// Output: true
}

func ExampleNumeric_Min() {
	fmt.Println(n128.FromInt(1).Min(n128.FromInt(-2)))
	// Output: -2
}

func ExampleNumeric_Max() {
	fmt.Println(n128.FromInt(1).Max(n128.FromInt(-2)))
	// Output: 1
}

func ExampleNumeric_Sign() {
	fmt.Println(n128.FromInt(-5).Sign(), n128.Zero().Sign(), n128.FromInt(5).Sign())
	// Output: -1 0 1
}

func ExampleNumeric_IsZero() {
	fmt.Println(n128.Zero().IsZero(), n128.MustFromString("0.01").IsZero())
	// Output: true false
}

func ExampleNumeric_IsNegative() {
	fmt.Println(n128.FromInt(-1).IsNegative(), n128.Zero().IsNegative())
	// Output: true false
}

func ExampleNumeric_IsPositive() {
	fmt.Println(n128.FromInt(1).IsPositive(), n128.Zero().IsPositive())
	// Output: true false
}

func ExampleNumeric_IsInteger() {
	fmt.Println(n128.MustFromString("3.00").IsInteger(), n128.MustFromString("3.01").IsInteger())
	// Output: true false
}

func ExampleNumeric_IsNaN() {
	fmt.Println(n128.FromInt(1).Div(n128.Zero()).IsNaN())
	// Output: true
}

func ExampleNumeric_HasOverflow() {
	big := n128.MustFromString("1e17")
	fmt.Println(big.HasOverflow(), big.Pow(3).HasOverflow())
	// Output: false true
}

func ExampleNumeric_HasUnderflow() {
	fmt.Println(n128.FromInt(1).Div(n128.FromInt(3)).HasUnderflow(), n128.FromInt(1).Div(n128.FromInt(4)).HasUnderflow())
	// Output: true false
}

func ExampleNumeric_IsTruncated() {
	third := n128.FromInt(1).Div(n128.FromInt(3))
	fmt.Println(third.IsTruncated(), third.Mul(n128.FromInt(3)).IsTruncated())
	// Output: true false
}

func ExampleNumeric_IsApproximate() {
	third := n128.FromInt(1).Div(n128.FromInt(3))
	fmt.Println(third.IsApproximate(), third.Mul(n128.FromInt(3)).IsApproximate())
	// Output: false true
}

func ExampleNumeric_IsExact() {
	fmt.Println(n128.FromInt(1).Div(n128.FromInt(4)).IsExact(), n128.FromInt(1).Div(n128.FromInt(3)).IsExact())
	// Output: true false
}

// IsUnderOverNaN is the usual check before storing a result.
func ExampleNumeric_IsUnderOverNaN() {
	fmt.Println(n128.FromInt(1).IsUnderOverNaN(), n128.NaN().IsUnderOverNaN(), n128.FromInt(1).Div(n128.FromInt(3)).IsUnderOverNaN())
	// Output: false true true
}

// AsExact takes the mark off a value whose digits are good enough.
func ExampleNumeric_AsExact() {
	n := n128.FromInt(1).Div(n128.FromInt(3)).Mul(n128.FromInt(3)).Round(6, n128.RoundHalfEven)
	fmt.Println(n, n.AsExact(), n.AsExact().IsExact())
	// Output: ~~1 1 true
}

func ExampleNumeric_Int() {
	fmt.Println(n128.MustFromString("-7.9").Int())
	// Output: -7
}

func ExampleNumeric_Int64() {
	v, ok := n128.MustFromString("7.9").Int64()
	fmt.Println(v, ok)
	// Output: 7 true
}

func ExampleNumeric_Float64() {
	fmt.Println(n128.MustFromString("0.1").Float64())
	// Output: 0.1
}

func ExampleNumeric_String() {
	fmt.Println(n128.MustFromString("1234.50").String())
	// Output: 1234.5
}

func ExampleNumeric_StringFixed() {
	fmt.Println(n128.MustFromString("1234.5").StringFixed(2), n128.MustFromString("0.005").StringFixed(2))
	// Output: 1234.50 0.01
}

// AppendFixed and AppendText write into a buffer of the caller's, and do
// not allocate when it has room.
func ExampleNumeric_AppendFixed() {
	buf := make([]byte, 0, 32)
	buf = n128.MustFromString("1234.5").AppendFixed(buf, 2)
	fmt.Println(string(buf))
	// Output: 1234.50
}

func ExampleNumeric_AppendText() {
	buf := []byte("px=")
	buf, _ = n128.MustFromString("101.25").AppendText(buf)
	fmt.Println(string(buf))
	// Output: px=101.25
}

func ExampleNumeric_MarshalText() {
	b, err := n128.MustFromString("-0.5").MarshalText()
	fmt.Println(string(b), err)
	// Output: -0.5 <nil>
}

func ExampleNumeric_UnmarshalText() {
	var n n128.Numeric
	err := n.UnmarshalText([]byte("2.5e1"))
	fmt.Println(n, err)
	// Output: 25 <nil>
}

// JSON carries a value as a string, so no reader can lose digits by taking
// it for a float.
func ExampleNumeric_MarshalJSON() {
	type order struct {
		Price n128.Numeric `json:"price"`
	}
	b, err := json.Marshal(order{n128.MustFromString("42.42")})
	fmt.Println(string(b), err)
	// Output: {"price":"42.42"} <nil>
}

func ExampleNumeric_UnmarshalJSON() {
	var o struct {
		Price, Qty n128.Numeric
	}
	err := json.Unmarshal([]byte(`{"Price":"42.42","Qty":3}`), &o)
	fmt.Println(o.Price, o.Qty, err)
	// Output: 42.42 3 <nil>
}

// MarshalJSONTo writes straight into an encoder, allocating nothing.
func ExampleNumeric_MarshalJSONTo() {
	enc := jsontext.NewEncoder(os.Stdout)
	_ = n128.MustFromString("42.42").MarshalJSONTo(enc)
	// Output: "42.42"
}

func ExampleNumeric_MarshalBinary() {
	b, _ := n128.MustFromString("1.5").MarshalBinary()
	fmt.Println(len(b))
	// Output: 16
}

func ExampleNumeric_AppendBinary() {
	b, _ := n128.MustFromString("1.5").AppendBinary(make([]byte, 0, 32))
	var back n128.Numeric
	fmt.Println(back.UnmarshalBinary(b), back)
	// Output: <nil> 1.5
}

func ExampleNumeric_UnmarshalBinary() {
	var n n128.Numeric
	err := n.UnmarshalBinary([]byte{1, 2, 3})
	fmt.Println(errors.Is(err, n128.ErrInvalidBinary), n)
	// Output: true 0
}

func ExampleNumeric_Format() {
	n := n128.MustFromString("1234.5")
	fmt.Printf("%v|%.2f|%10.1f|%d|%q\n", n, n, n, n, n)
	// Output: 1234.5|1234.50|    1234.5|1234|"1234.5"
}

// The whole part of a decimal as a wide integer, cut toward zero.
func ExampleNumeric_I128() {
	v, ok := n128.MustFromString("-1234.99").I128()
	fmt.Println(v, ok)
	// Output: -1234 true
}

func ExampleNumeric_U128() {
	v, ok := n128.MustFromString("1234.99").U128()
	_, neg := n128.MustFromString("-1").U128()
	fmt.Println(v, ok, neg)
	// Output: 1234 true false
}

func ExampleNumeric_I256() {
	v, ok := n128.MustFromString("1e17").I256()
	fmt.Println(v, ok)
	// Output: 100000000000000000 true
}

func ExampleNumeric_U256() {
	v, ok := n128.NaN().U256()
	fmt.Println(v, ok)
	// Output: 0 false
}

func ExampleFromI128() {
	fmt.Println(n128.FromI128(i128.MustFromString("-1234")))
	// Output: -1234
}

func ExampleFromU128() {
	fmt.Println(n128.FromU128(u128.FromUint64(1234)))
	// Output: 1234
}

func ExampleFromI256() {
	fmt.Println(n128.FromI256(i256.MustFromString("1000000")))
	// Output: 1000000
}

// An integer with more digits than the type has is an overflow.
func ExampleFromU256() {
	fmt.Println(n128.FromU256(u256.MaxValue()).HasOverflow())
	// Output: true
}

// Band gathers records into price bands of a fixed width, adding together
// the ones that share a band.
func ExampleBand() {
	type level struct{ Price, Qty n128.Numeric }
	book := []level{
		{n128.MustFromString("100.01"), n128.FromInt(5)},
		{n128.MustFromString("100.04"), n128.FromInt(7)},
		{n128.MustFromString("100.12"), n128.FromInt(1)},
	}
	bands := n128.Band(nil, book, n128.MustFromString("0.1"), n128.RoundCeiling,
		func(l *level) *n128.Numeric { return &l.Price },
		func(band, l *level) { band.Qty = band.Qty.Add(l.Qty) })
	for _, b := range bands {
		fmt.Println(b.Price, b.Qty)
	}
	// Output:
	// 100.1 12
	// 100.2 1
}

// BandFunc takes a function in place of the step, for bands that are not
// all the same width.
func ExampleBandFunc() {
	type level struct{ Price, Qty n128.Numeric }
	book := []level{
		{n128.MustFromString("9.4"), n128.FromInt(1)},
		{n128.MustFromString("9.6"), n128.FromInt(2)},
		{n128.MustFromString("120"), n128.FromInt(4)},
	}
	whole := func(p n128.Numeric) n128.Numeric { return p.Round(0, n128.RoundFloor) }
	bands := n128.BandFunc(nil, book, whole,
		func(l *level) *n128.Numeric { return &l.Price },
		func(band, l *level) { band.Qty = band.Qty.Add(l.Qty) })
	for _, b := range bands {
		fmt.Println(b.Price, b.Qty)
	}
	// Output:
	// 9 3
	// 120 4
}
