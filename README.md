# numeric

[![Build](https://github.com/nehemming/numeric/actions/workflows/ci.yml/badge.svg)](https://github.com/nehemming/numeric/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/nehemming/numeric.svg)](https://pkg.go.dev/github.com/nehemming/numeric)
[![Go Report Card](https://goreportcard.com/badge/github.com/nehemming/numeric)](https://goreportcard.com/report/github.com/nehemming/numeric)
[![codecov](https://codecov.io/gh/nehemming/numeric/branch/main/graph/badge.svg?token=5QUT0XZIUS)](https://codecov.io/gh/nehemming/numeric)
[![License](https://img.shields.io/github/license/nehemming/numeric)](https://github.com/nehemming/numeric/blob/main/LICENSE)
![status](https://img.shields.io/badge/status-beta-orange)

> ⚠️ **Beta Release**: This library is under active development and its API may still change. [CHANGELOG.md](CHANGELOG.md) lists every breaking change. Feedback and issues are welcome.

`numeric` is a Go package for exact decimal fixed-point arithmetic that never allocates. It is meant for work where **precision**, **determinism** and **performance** all matter: money, prices, quantities, ledgers, on-chain amounts.

## ✨ Features

- ✅ Two fixed-size value types with 36 decimal places:

  | Type | Size | Digits before the point | Digits after | Largest value |
  |---|---|---|---|---|
  | `Numeric` | 32 bytes | 36 | 36 | just under 10<sup>36</sup> |
  | `Numeric24` | 24 bytes | 18 | 36 | just under 10<sup>18</sup> |

- ✅ **Zero allocations** for arithmetic, comparison, rounding and parsing, enforced by tests
- ✅ **Exact**: addition, subtraction and rounding are exact; multiplication, division and powers give the true result truncated at 36 places
- ✅ **Nothing is lost silently**: a result that dropped digits or left the range says so, and what is computed from it says so too
- ✅ Seven rounding modes, including banker's rounding, plus `Quantize` for tick sizes
- ✅ `Band`: gather a slice of records into price bands and total the rest, as a level-2 feed needs, without allocating
- ✅ Text, JSON, binary and `database/sql` support
- ✅ No dependencies, pure Go, the same results on every platform; on amd64 and arm64 values travel in registers as 64-bit words
- ✅ Checked against `math/big` and [shopspring/decimal](https://github.com/shopspring/decimal) on millions of generated cases, and fuzzed

---

## 📦 Installation

```bash
go get github.com/nehemming/numeric
```

```go
import "github.com/nehemming/numeric"
```

Requires Go 1.27 or later.

---

## 🚀 Basic Usage

```go
price := numeric.MustFromString("19.99")
qty := numeric.FromInt(3)
rate := numeric.MustFromString("0.0725")

net := price.Mul(qty)                                 // 59.97
tax := net.Mul(rate).Round(2, numeric.RoundHalfEven)  // 4.35
total := net.Add(tax)                                 // 64.32
```

### Creating numbers

```go
a := numeric.FromInt(42)
b, err := numeric.FromString("1.2345")   // or FromBytes
c := numeric.MustFromString("1.5e3")     // panics on bad input; for constants
d := numeric.FromFloat64(0.1)            // 0.1: the shortest decimal for the float
var zero numeric.Numeric                 // the zero value is 0
```

`FromString` returns `NaN` together with the error when the text is malformed, so a forgotten error check cannot turn bad input into a valid zero.

`FromString` reads everything `String` writes, which includes `NaN`, empty text and the overflow and inexact marks, and none of those is an error. For input that has to be an ordinary number, such as a request field or an on-chain amount, use `Parse`:

```go
amount, err := numeric.Parse(input)   // error for NaN, "", out of range, or more than 36 decimals
if errors.Is(err, numeric.ErrNotExact) { ... }
```

### Arithmetic

```go
a.Add(b)    a.Sub(b)    a.Mul(b)    a.Div(b)
a.Neg()     a.Abs()     a.Mod(b)
q, r := a.DivRem(b)             // whole quotient and exact remainder
a.Pow(3)    a.Pow(-2)           // integer powers, the true value truncated once
numeric.Sum(a, b, c)
numeric.Avg(a, b, c)
```

Each operation on exact values returns the true result, truncated toward zero at the 36th decimal place and marked `~` if anything was dropped. A result with no mark is exactly right.

`Pow` does not multiply repeatedly and let the truncation errors add up. It returns the true power truncated once, which is the same guarantee a single `Mul` gives. `Sum` and `Avg` accumulate the exact total first, so the result does not depend on the order of the values, and an average of values near the top of the range is right even though their sum is out of range.

### Rounding

```go
n := numeric.MustFromString("2.345")

n.Round(2, numeric.RoundHalfUp)     // 2.35
n.Round(2, numeric.RoundHalfEven)   // 2.34
n.Truncate(1)                       // 2.3
n.Floor()                           // 2
n.Ceil()                            // 3
numeric.FromInt(1250).Round(-2, numeric.RoundHalfEven)   // 1200

// Round to a multiple of any step, such as a tick size.
numeric.MustFromString("101.37").Quantize(numeric.MustFromString("0.25"), numeric.RoundFloor)   // 101.25
```

| Mode | Rule | 2.5 | -2.5 | 2.4 |
|---|---|---|---|---|
| `RoundTowards` | toward zero (truncate) | 2 | -2 | 2 |
| `RoundAway` | away from zero | 3 | -3 | 3 |
| `RoundHalfDown` | nearest; ties toward zero | 2 | -2 | 2 |
| `RoundHalfUp` | nearest; ties away from zero | 3 | -3 | 2 |
| `RoundHalfEven` | nearest; ties to the even neighbour (banker's) | 2 | -2 | 2 |
| `RoundCeiling` | toward +∞ | 3 | -2 | 3 |
| `RoundFloor` | toward -∞ | 2 | -3 | 2 |

### Comparison

```go
a.Cmp(b)             // -1, 0 or +1; a total order, safe for sorting
a.IsEqual(b)         a.IsLessThan(b)        a.IsLessThanEqual(b)
a.IsGreaterThan(b)   a.IsGreaterEqual(b)
a.Min(b)             a.Max(b)
a.Sign()             // -1, 0 or +1
a.IsZero()   a.IsNegative()   a.IsPositive()   a.IsInteger()
```

Values are plain comparable structs, so `==` and use as a map key also work. Among exact values `==` and `IsEqual` always agree. They differ for marked values: `1`, `~1` and `~~1` are equal under `IsEqual` and distinct under `==`, and NaN is `==` to itself while `IsEqual` is false.

### Conversion

```go
n.String()             // "1234.5"
n.StringFixed(2)       // "1234.50"
n.Float64()            // nearest float64
n.Int()                // whole part, saturating
v, ok := n.Int64()     // whole part and whether it fitted
```

### The compact type

`Numeric24` has the same methods and the same 36 decimal places as `Numeric`, with half the whole digits, in 24 bytes instead of 32. It suits large slices of values known to stay below 10<sup>18</sup>. Its package-level functions carry the type name as a prefix.

```go
px := numeric.Numeric24MustFromString("101.37")
total := numeric.Numeric24Sum(px, px)

n := px.Numeric()     // widen: always exact
c := n.Numeric24()    // narrow: an overflow if the value does not fit
```

Amounts in the smallest unit of an 18-decimal token do not fit it: one whole token is 10<sup>18</sup> units, which is already past its range. Use `Numeric` for those.

### Banding

`Band` gathers a slice of records into bands of a fixed width and merges the records that share a band. It is what a level-2 price feed needs: many price levels in, one level per band out, with the quantities added together.

```go
type Level struct{ Price, Qty numeric.Numeric }

tick := numeric.MustFromString("0.1")

// 100.01, 100.04 and 100.10 become one level at 100.10 holding all three quantities.
asks = numeric.Band(asks[:0], levels, tick, numeric.RoundCeiling,
    func(l *Level) *numeric.Numeric { return &l.Price },            // which field is the price
    func(band, l *Level) { band.Qty = band.Qty.Add(l.Qty) })       // how to add a level to its band
```

- **The band** of a record is its price rounded to a multiple of the step, in the direction the rounding mode gives. Round asks up (`RoundCeiling`) and bids down (`RoundFloor`) and the banded book never shows a tighter spread than the real one.
- **The result has the same type as the input.** The first record met in a band is copied with its price replaced by the band; your merge function is called for each later record in that band. It can total, count or keep a maximum, over as many fields as the record has.
- **No allocation** when the destination has room, and `items[:0]` may be the destination, which bands in place.
- **Any input order works** and each band appears once. A side of an order book, sorted either way, comes out sorted the same way in a single pass; unsorted input costs a search per record.
- **Nothing is dropped.** Records whose price is NaN, and all of them if the step is zero, are gathered in one NaN band. A price that has overflowed is banded as `Quantize` bands it: with the other overflows of its sign, or in the NaN band where rounding to the step could bring it back into range.

`BandFunc` takes a function in place of the step, for bands that are not all the same width: a table of thresholds, or a percentage of a reference price. Both work with `Numeric` and `Numeric24`.

---

## 🔎 Inexact results, overflow and NaN

Fixed precision means some results cannot be held. Instead of rounding or wrapping quietly, a value carries a mark that says what happened. **A result with no mark is exactly right**, and a mark says how much less than that is known.

| State | Written | Meaning | Test |
|---|---|---|---|
| Exact | `1.23` | the true result | `IsExact()` |
| Truncated | `~1.23` | the true result, cut short at the 36th decimal place: the true value lies strictly between this one and the next one further from zero | `IsTruncated()` |
| Approximate | `~~1.23` | computed from a value that was itself not exact; close to the true result, with no bound on how close or on which side | `IsApproximate()` |
| Overflow | `<999…` | the magnitude is at or beyond the limit of the range; the digits say nothing more | `HasOverflow()` |
| NaN | `NaN` | nothing is known about the result, as for `x / 0` | `IsNaN()` |

`HasUnderflow()` is true for both kinds of inexact value. `IsUnderOverNaN()` tests for every mark at once, which is the usual check before storing a result.

```go
one, three := numeric.FromInt(1), numeric.FromInt(3)
third := one.Div(three)
third                                   // ~0.333333333333333333333333333333333333
third.IsTruncated()                     // true
third.Round(4, numeric.RoundHalfUp)     // 0.3333, exact: a third rounds to that whatever was cut off

one.Sub(third)                          // ~0.666666666666666666666666666666666666, still the true value cut short
one.Sub(third).Round(2, numeric.RoundHalfUp) // 0.67, exact

whole := third.Mul(three)
whole                                   // ~~0.999999999999999999999999999999999999, only close to 1
whole.Round(2, numeric.RoundHalfUp)     // ~~1: rounded, and still not certain
whole.Round(2, numeric.RoundHalfUp).AsExact() // 1, on your say-so

big := numeric.MustFromString("1e20")
big.Mul(big)                            // <999999999999999999999999999999999999.999999999999999999999999999999999999
big.Mul(big).HasOverflow()              // true
```

A value that is not exact makes what is computed from it approximate, because errors add up along a chain like any rounding error. The exceptions are the cases where more can be shown:

- The result does not depend on what was lost, and is exact: an exact zero times a truncated value, an exact zero divided by a truncated value whose digits are not zero, and a truncated value to the power zero.
- Nothing certain comes of a value that claims nothing. An approximate value, or an overflow written `~<`, may truly be any number or, where it came of dividing by such a value, no number at all. So `0 * ~~x` is `~~0` and `(~~x).Pow(0)` is `~~1`. Only `AsExact` takes the mark off.
- A truncated value stays truncated when it is negated, has an exact value added to or taken from it, is multiplied by exactly `1` or `-1`, or is divided by an exact whole number; and in a `Sum` or `Avg` where every other value is exact. The result is then still the true value cut short. Where an exact value outweighs it from the other side of zero, that is one unit in the last place less than subtracting the digits would give, as `1 - 1/3` shows above.
- Rounding a truncated value gives an exact result, below.

`AsExact()` removes the mark: it is how you say that the digits of an approximate value are good enough. The strict readers and writers (`Parse`, the database adapters and the protocol buffer `Decimal`) refuse marked values until you do.

Rules for special values:

- NaN is contagious. Any operation with a NaN operand gives NaN.
- An overflow stands for some unknown value at or beyond the limit of the range. An operation on one gives an overflow when every value the result could have is still out of range (`overflow + 1`, `overflow * 2`, `overflow / 0.5`, `overflow.Round(2, mode)`) and NaN when some are not (`overflow - 1`, `overflow - overflow`, `1 / overflow`, `overflow * 0.5`, `overflow / 2`).
- Rounding gives an exact result wherever the answer is certain, and rounding twice is the same as rounding once. It is certain for an exact value and for a truncated one, which is rounded as its stored digits and a little more, away from zero: `Ceil` of `~2` is `3`, and `~2.5` rounds to `3` in every half mode. The one case that cannot be settled is a half mode when the lost digits decide whether the value reaches a half-way point: `Round` at 36 places, and `Quantize` by a step that is an odd number of units in the last place when the value sits just below the middle. The answer is then one of two; the stored digits are rounded and the result is marked approximate. So rounding never returns a truncated value: the result is exact, or it is `~~`. More than 36 places are taken as 36.
- Rounding an approximate value is never certain, because its true value may be on either side of its digits. The digits are rounded as they stand and the result is still approximate: `~~2.567` rounds to `~~2.57`. A multiple of a step that is not exact is approximate too.
- An overflow written `~<` was reached through a value that was not exact, and is a judgement on that value's digits. One without the `~` is certain.
- `Min` and `Max` choose on the digits. Against a value that claims nothing (`~~x` or `~<`) the other may truly lie on either side, so the result is the one the digits give, marked approximate. `DivRem` and `Mod` by such a value are approximate for the same reason.
- Comparisons use the stored value and ignore the inexact marks, so `~1` and `~~1` equal `1`. A positive overflow is above every finite value, a negative one below.
- `Cmp` is a total order: NaN sorts first and equals itself. The `Is…` predicates are all false when either side is NaN.
- An exact zero has no sign. An inexact zero keeps the sign of what was lost (`~-0`) where that is known, and is still equal to zero.

### Text form

| Input | Reads as | Notes |
|---|---|---|
| `"1.50"` | `1.5` | trailing zeros are not kept |
| `"+1.23"`, `" 1.23 "` | `1.23` | a plus sign and surrounding spaces are accepted |
| `"1.5e3"`, `".5"`, `"5."` | `1500`, `0.5`, `5` | |
| `"1e-37"` | `~0` | too small: inexact |
| `"-1e-37"` | `~-0` | |
| `"1e36"` | `<999999999999999999999999999999999999.999999999999999999999999999999999999` | too large: an overflow. `"1e18"` is the first such for a `Numeric24` |
| `"~1.23"`, `"~~1.23"` | `~1.23`, `~~1.23` | the markers round-trip |
| `"~~~1.23"` | error | at most two `~` |
| `"<1"`, `"-<1"`, `"~-<1"` | overflow | the digits after `<` are not read as a value |
| the text of a `Numeric24` overflow, read as a `Numeric` | `NaN` | beyond the range of a `Numeric24` is not known to be beyond that of a `Numeric` |
| `"NaN"`, `""`, `"  "` | `NaN` | no error from `FromString`; an error from `Parse` |
| `"1,000"`, `"1_000"`, `"0x10"`, `"1-2"`, `"+"`, `"Inf"` | error | returns `NaN` and an error wrapping `ErrParseFormatNumeric` |

Text written by `String`, `AppendText` and the marshalers always reads back as the identical value. `StringFixed` and the `fmt` verbs are for display and leave the `~` marks out.

---

## 🖨️ Formatting

Both types implement `fmt.Formatter`.

| Verb | Output | Example for `123.45` |
|---|---|---|
| `%v`, `%s` | canonical text, as `String` | `123.45` |
| `%#v` | Go-style | `Numeric(123.45)` |
| `%q` | quoted text | `"123.45"` |
| `%d` | whole part, truncated, exact | `123` |
| `%f`, `%.2f` | exact decimal with the given precision (default 6), ties away from zero | `123.450000`, `123.45` |
| `%e`, `%g` | the nearest `float64`, formatted as `fmt` would | `1.234500e+02`, `123.45` |
| other | the usual notice | `%!x(Numeric=123.45)` |

Under `%d`, `%f`, `%e` and `%g`, width and the `-`, `+`, space and `0` flags work as they do for the built-in numbers; `%v`, `%s` and `%q` honour width and `-`. `%d` and `%f` never go through a float, so `fmt.Sprintf("%.2f", n)` is safe for money. Under the numeric verbs NaN prints as `NaN`, an overflow as `+Inf` or `-Inf`, and the `~` mark is not shown. Three details differ from `float64`: NaN never takes a sign or a space, an overflow always shows its sign, and a negative value that rounds to zero prints as zero with no minus (`%.2f` of `-0.004` is `0.00`).

To format without allocating, use `AppendText` or `AppendFixed` with your own buffer, or pass a pointer to `fmt`:

```go
buf = n.AppendFixed(buf[:0], 2)
fmt.Fprintf(w, "%.2f", &n)
```

---

## 📤 JSON, text, binary, SQL and protocol buffers

```go
type Order struct {
    Price numeric.Numeric `json:"price"`
    Qty   numeric.Numeric `json:"qty"`
}
// {"price":"42.42","qty":"3"}
```

- **JSON**: values are written as strings so that no consumer can lose digits by reading them as floats. A bare JSON number is also accepted on input, and `null` leaves the field unchanged. Both `encoding/json` and `encoding/json/v2` write through `MarshalJSONTo`, straight into the encoder's buffer: writing to a `jsontext.Encoder` with `json.MarshalEncode` allocates nothing, and `json.Marshal` allocates only the document it returns. Reading allocates nothing in either package. Input is read as `FromString` reads it, so check `IsUnderOverNaN()` on a decoded value that must be an ordinary number.
- **Text**: `MarshalText`, `UnmarshalText` and `AppendText`.
- **Binary**: `MarshalBinary`, `UnmarshalBinary` and `AppendBinary` give a fixed form of 32 bytes, or 24 for `Numeric24`. Decoding checks the length and every field, and never panics on corrupt input.
- **SQL**: the [`encoding/nsql`](encoding/nsql) package provides `database/sql` wrappers for `NUMERIC`, `DECIMAL` and text columns, with and without `NULL`, for both types. The wrappers for numeric columns refuse to write a value that is NaN, overflowed or inexact, and refuse to read one that does not fit, with `ErrIsUnderOverNaN`.
- **Protocol buffers**: the [`encoding/nproto`](encoding/nproto) module, described next.

### Protocol buffers

[`encoding/nproto`](encoding/nproto) is a module of its own, so the core stays free of dependencies:

```bash
go get github.com/nehemming/numeric/encoding/nproto
```

It gives two ways to put a number in a message.

| | Binary messages | `google.type.Decimal` |
|---|---|---|
| For | closed systems, where every reader knows the form | public interfaces, and readers in any language |
| On the wire | `numeric.v1.Numeric`, 32 bytes, or `numeric.v1.Numeric24`, 24 bytes | Google's standard type: the number as decimal text |
| What survives | everything, including NaN, overflow and both inexact marks | plain numbers only; anything else is refused in both directions |
| Size of a message | 34 bytes (26 for `Numeric24`) | 2 bytes plus the text |

```proto
import "numeric/v1/numeric.proto";
import "google/type/decimal.proto";

message Level {
  numeric.v1.Numeric price = 1;    // internal: fixed size, nothing lost
  google.type.Decimal quote = 2;   // public: readable by anyone
}
```

```go
level := &pb.Level{Price: nproto.New(price)}
level.Quote, err = nproto.NewDecimal(quote) // error if quote is not an exact number

price, err := level.GetPrice().AsNumeric()
quote, err := nproto.FromDecimal(level.GetQuote())
```

- The byte layout of the binary messages is written out in [`numeric.proto`](encoding/nproto/proto/numeric/v1/numeric.proto) for readers in other languages, and a test builds the bytes from that description alone and compares them with what the library writes.
- A field that was never set reads as zero, as the protocol buffer well-known types do. Test the field against `nil` first where absent and zero must differ.
- A field can be widened from `Numeric24` to `Numeric` without breaking older writers: each reader accepts the other's bytes.
- `(*Numeric).Set` refills a message in place with no allocation. Reading a value from either kind of message allocates nothing.

---

## ⏱️ Performance

Measured with Go 1.27 on an Apple M4 Pro (`darwin/arm64`); medians of six runs. A blank cell was not measured for that type. On arm64 and amd64 a value is held in 64-bit words and passed in registers, and these figures are for that storage, timed on arm64 (amd64 was run under emulation for correctness, not timed). On other platforms, or with the build tag `numeric_portable`, the same operations run on 32-bit limbs: about twice the time for add, subtract and `Sum`, 1.2 to 1.7 times for multiply, divide and compare, and the same for parsing and text.

| Operation | `Numeric` ns | `Numeric24` ns | Allocations |
|---|--:|--:|--:|
| `Add` | 2.18 | 1.85 | 0 |
| `Sub` | 2.78 | 2.29 | 0 |
| `Mul` | 6.97 | 4.74 | 0 |
| `Mul`, every limb of both operands non-zero | 10.6 | 8.02 | 0 |
| `Div` | 23.3 | 22.9 | 0 |
| `Div` by a whole number | 14.4 | 14.5 | 0 |
| `Div` by a divisor of more than 18 significant digits | 159 | 128 | 0 |
| `DivRem` | 20.4 | 20.7 | 0 |
| `Mod` |  | 20.4 | 0 |
| `Round` | 5.45 | 5.55 | 0 |
| `Quantize` | 30.9 | 31.2 | 0 |
| `Pow(2)` | 7.78 | 5.33 | 0 |
| `Pow`, 1.05 to the 10th | 60.9 | 51.6 | 0 |
| `Pow`, 1.0001 to the 365th | 983 | 1,019 | 0 |
| `Cmp` | 1.73 | 1.72 | 0 |
| `IsEqual` |  | 1.69 | 0 |
| `Neg` |  | 1.59 | 0 |
| `Sum` of four | 11.5 | 10.4 | 0 |
| `Avg` of four | 46.9 | 42.3 | 0 |
| `FromString` | 27.6 | 27.2 | 0 |
| `FromInt` |  | 1.68 | 0 |
| `FromFloat64` |  | 47.4 | 0 |
| `Float64` | 2.70 | 2.68 | 0 |
| `Int` |  | 1.69 | 0 |
| `Numeric24()` (narrow), `Numeric()` (widen) | 1.71 | 1.71 | 0 |
| `AppendText` | 18.2 | 18.0 | 0 |
| `AppendFixed` |  | 25.5 | 0 |
| `String` | 25.4 | 25.5 | 1 |
| `MarshalJSON` | 27.0 | 26.9 | 1 |
| `MarshalJSONTo`, to a `jsontext.Encoder` | 32.0 | 32.5 | 0 |
| `UnmarshalJSON` |  | 31.6 | 0 |
| `AppendBinary` |  | 4.33 | 0 |
| `UnmarshalBinary` |  | 8.59 | 0 |
| `fmt` with `%.2f` | 73.7 | 71.4 | 0 |

`Band` takes 11 ns per record on a sorted book of 1,000 levels and 75 ns per record when the same levels arrive in random order, with no allocations.

### Compared with shopspring/decimal

The same operation on the same inputs. Shopspring's default division gives 16 decimal places; `div36` asks it for the 36 that `numeric` always produces. `numeric` allocates nothing in these rows except where stated.

| Operation | Inputs | shopspring ns | shopspring allocs | `Numeric` ns | `Numeric24` ns | `Numeric` speed-up |
|---|---|--:|--:|--:|--:|--:|
| add | `123.456`, `-654.321` | 18.2 | 2 | 2.97 | 2.57 | 6.1x |
| add | `123456789012345.123456789012345678`, `0.000000987654321987654321` | 87.5 | 7 | 2.35 | 2.23 | 37.2x |
| sub | `123.456`, `-654.321` | 20.2 | 2 | 2.37 | 2.23 | 8.6x |
| sub | `123456789012345.123456789012345678`, `0.000000987654321987654321` | 86.4 | 7 | 2.97 | 3.39 | 29.1x |
| mul | `123.456`, `-654.321` | 20.3 | 2 | 7.33 | 4.97 | 2.8x |
| mul | `123456789012345.123456789012345678`, `0.000000987654321987654321` | 21.5 | 2 | 10.9 | 8.40 | 2.0x |
| div | `123.456`, `-654.321` | 131 | 12 | 22.4 | 24.5 | 5.8x |
| div | `123456789012345.123456789012345678`, `0.000000987654321987654321` | 176 | 13 | 134 | 130 | 1.3x |
| div36 | `123.456`, `-654.321` | 155 | 12 | 22.4 | 24.5 | 6.9x |
| div36 | `123456789012345.123456789012345678`, `0.000000987654321987654321` | 196 | 13 | 134 | 130 | 1.5x |
| parse | `123.456` | 52.0 | 3 | 19.5 | 20.4 | 2.7x |
| parse | `123456789012345.123456789012345678` | 232 | 5 | 68.8 | 69.3 | 3.4x |
| String | `123.456` | 58.1 | 4 | 26.8 (1 alloc) | 26.4 (1 alloc) | 2.2x |
| String | `123456789012345.123456789012345678` | 103 | 5 | 28.2 (1 alloc) | 28.4 (1 alloc) | 3.7x |
| StringFixed(2) | `12345.6789` | 117 | 10 | 32.4 (1 alloc) |  | 3.6x |
| round, banker's, 2 places | `123456789012345.123456789012345678` | 297 | 21 | 5.27 | 5.68 | 56.4x |
| compare | `12345.6789`, `987.654` | 38.5 | 4 | 1.73 |  | 22.2x |
| mod | `12345.6789`, `987.654` | 57.0 | 7 | 20.1 |  | 2.8x |
| square | `123.456` | 47.1 | 6 | 7.83 |  | 6.0x |
| multiply, chain of 8 | `1.000001` | 101 | 7 | 11.6 |  | 8.7x |
| sum of 8 | mixed | 494 | 44 | 23.2 |  | 21.2x |
| mean of 4 | mixed | 238 | 20 | 47.3 | 44.3 | 5.0x |
| power | `1.05` to the 10th | 105 | 12 | 61.4 | 52.5 | 1.7x |
| power | `1.05` to the -10th | 320 | 26 | 147 | 131 | 2.2x |
| power | `1.0001` to the 365th | 1,320 | 30 | 955 | 1000 | 1.4x |
| power | `1.000137` to the 3650th | 83,037 | 34 | 1,247 | 1,288 | 66.6x |
| to float64 | `12345.6789` | 133 | 11 | 2.56 |  | 51.8x |
| to float64 | 36 decimal places | 321 | 19 | 87.9 |  | 3.7x |
| from float64 | `12345.6789` | 263 | 2 | 46.7 |  | 5.6x |
| from int64 |  | 9.32 | 2 | 1.60 |  | 5.8x |
| JSON marshal, struct of two |  | 294 | 11 | 158 (1 alloc) |  | 1.9x |
| JSON unmarshal, struct of two |  | 273 | 10 | 201 |  | 1.4x |

`float64` is faster still, and wrong: [`checks`](checks) has a three-way comparison (`go run ./cmd/compare`) that measures the error of each answer as well as its time. On the same machine `float64` adds in under a nanosecond and rounds 1.005 to 1.00; `numeric` is exact and 1.4 to 15 times faster than shopspring across the twelve calculations it runs.

Run them yourself:

```bash
go test -run '^$' -bench . -benchmem
```

```bash
cd checks && go test -run '^$' -bench . -benchmem
```

---

## 🧪 How it is tested

- Every arithmetic and rounding operation, `Pow`, `Sum` and `Avg` included, is compared with `math/big` on generated values biased toward the cases that break multi-limb arithmetic.
- The rules for overflow and NaN are checked against what they mean: every operand is given the set of true values it could stand for, the operation is carried out on the sets, and the answer must be an overflow exactly when every possible result is out of range.
- The [`checks`](checks) module compares the operations shopspring/decimal also has with its results, exactly.
- The laws of arithmetic are checked between the operations themselves, with no oracle to be wrong: a product divided by one factor gives the other, a quotient and remainder rebuild the dividend, and so on. `Numeric` and `Numeric24`, whose multiply and divide are separate code, must agree on every operation.
- Fuzz targets cover parsing, arithmetic, rounding, powers, binary decoding and JSON.
- Allocation tests fail the build if any operation starts to allocate.
- Mutation testing of every source file checked that the tests notice a deliberate bug. The changes the tests did not notice were given to independent reviewers to break; those that could change a result are now caught, and for the rest no input was found that tells them from the original. The review in [pull request 1](https://github.com/nehemming/numeric/pull/1) has the figures.
- What the marks claim is checked against exact rational arithmetic. Each operand is given the true values its mark allows, every operation is carried out on them with `math/big`, and a result must be unmarked only if all of them give exactly that value, and marked `~` only if all of them lie in the interval that mark means. A second test carries those true values through chains of several operations. Twelve deliberate weakenings of the rules each fail one or both.
- A value is stored in one of two ways: as 64-bit words on amd64 and arm64, with the common operations done on the words in registers, and as 32-bit limbs everywhere else. The word paths are held bit for bit to the general routines on every kind of operand, and the whole suite runs on both forms: `go test -tags numeric_portable ./...` selects the limbs on any machine.
- The suite passes on 32-bit and big-endian processors under emulation, on x86-64 under emulation, and CI runs it on Go 1.27.0, the oldest version supported.
- Every code sample on this page is run by a test that checks the value shown.
- `golangci-lint run ./...` reports nothing under the 60 linters in [`.golangci.yml`](.golangci.yml), which cover correctness, Go idiom, security, comments and test hygiene. Every exported name is documented and the main entry points have runnable examples.

```bash
go test ./...
```

```bash
go test -run '^$' -fuzz FuzzParse -fuzztime 1m
```

For a longer look before a release, each of these repeats one of the checks described in the review in [pull request 1](https://github.com/nehemming/numeric/pull/1): every generated test at 25 times its size on new values, every fuzz target for ten minutes each, the tests on 32-bit and big-endian processors under Docker, and mutation testing.

```bash
NUMERIC_SOAK=25 NUMERIC_SEED=7 go test ./...
```

```bash
scripts/fuzz.sh 10
```

```bash
scripts/platforms.sh
```

```bash
scripts/mutate.py
```

`encoding/nproto/numeric.pb.go` is generated from the `.proto` file with [buf](https://buf.build) and `protoc-gen-go`. After changing the `.proto` file, run `go generate ./...` in `encoding/nproto`.

`numeric24.go` and `encoding/nsql/sql24.go` are generated from their `Numeric` counterparts, and `store_words.go`, `store_limbs.go` and `fast.go` from `internal/gen`. After changing `numeric.go`, `encoding/nsql/sql.go` or the generator, run:

```bash
go generate ./...
```

---

## 📜 License

This project is licensed under the [MIT License](LICENSE).

---

## 🙋 Contributing

Contributions are welcome. Please make sure changes:

- keep every operation **allocation-free** (`TestZeroAllocations` will tell you)
- keep the **fixed-precision model**: results are exact or marked
- come with tests, and pass the `math/big` and shopspring comparisons
- regenerate `Numeric24` with `go generate ./...`
- pass `golangci-lint run ./...` with no findings
