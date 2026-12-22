# numeric

[![Build](https://github.com/nehemming/numeric/actions/workflows/ci.yml/badge.svg)](https://github.com/nehemming/numeric/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/nehemming/numeric.svg)](https://pkg.go.dev/github.com/nehemming/numeric)
[![codecov](https://codecov.io/gh/nehemming/numeric/branch/main/graph/badge.svg?token=5QUT0XZIUS)](https://codecov.io/gh/nehemming/numeric)
[![License](https://img.shields.io/github/license/nehemming/numeric)](https://github.com/nehemming/numeric/blob/main/LICENSE)

Numeric brings **fixed-point decimals and checked integers** to Go. Use it to calculate fees, total a ledger or price an order book when you know the range and precision your calculations need.

## Features

- **Pure Go with no external dependencies.** The core module uses only the Go standard library.
- **Zero heap allocations** for core arithmetic, comparisons and rounding. [Allocation tests](alloc_external_test.go) check this across the public API.
- **Fast decimal arithmetic.** Numeric includes optimised paths for amd64 and arm64. In [our benchmarks](#performance) on an Apple M4 Pro, N256 addition took 2.11 ns and multiplication took 4.22 ns per operation.
- **Predictable memory use.** [Five decimals and four integers](#choosing-a-type) occupy 16 to 64 bytes per value, with no pointers.
- **Visible precision loss.** Decimals flag discarded digits and overflow. Checked integers return an `ok` flag.
- **Precise rounding.** Choose from [seven rounding modes](#rounding), round to significant digits or use `Quantize` for tick sizes.
- **Exact intermediate products.** [Widen two exact N256 inputs to N512](#using-a-wider-intermediate) to keep every digit of their product.

[Quick start](#quick-start) · [Choosing a type](#choosing-a-type) · [Performance](#performance) · [Rounding](#rounding) · [Result flags](#inexact-results-overflow-and-nan) · [Proof and limits](#proof-and-limits) · [API reference](https://pkg.go.dev/github.com/nehemming/numeric)

## Quick start

Install with Go 1.27 or later.

```sh
go get github.com/nehemming/numeric
```

For three items at 19.99 each, calculate 7.25% tax on the subtotal. Round the tax once to the nearest cent using half-even rounding.

```go
package main

import (
    "fmt"

    "github.com/nehemming/numeric"
)

func main() {
    price := numeric.MustFromString("19.99")
    qty := numeric.FromInt(3)
    rate := numeric.MustFromString("0.0725")

    net := price.Mul(qty)                                // 59.97
    tax := net.Mul(rate).Round(2, numeric.RoundHalfEven) // 4.35
    total := net.Add(tax)
    if !total.IsExact() {
        fmt.Println("Cannot invoice", total)
        return
    }
    fmt.Println(total.StringFixed(2)) // 64.32
}
```

Use `MustFromString` for known constants. For user input, [use `Parse`](#reading-decimals) and handle the error. `StringFixed` formats a value for display and can hide an inexact result.

## Choosing a type

Each type has its own Go package. Import that package directly for one type, or import `github.com/nehemming/numeric` to use all nine together through type aliases.

**The default is N256.** `numeric.Numeric`, `numeric.N256` and `n256.Numeric` are the same Go type.

### Decimal and integer representations

The letter identifies the representation. The number gives the size in bits. All three families can represent the same amount exactly when you choose the right unit.

| Family | Representation | Example for a credit of $12.34 |
|---|---|---|
| **N** | Signed decimal with a fixed number of fractional places | `12.34` dollars |
| **I** | Signed binary integer in two's complement | `1234` cents, or `-1234` for a debit |
| **U** | Unsigned binary integer | `1234` cents as a non-negative count |

**N uses a fixed decimal scale.** Each 64-bit word holds 18 decimal digits (base 10<sup>18</sup>). The 32-bit layout groups nine digits per limb (base 10<sup>9</sup>). For example, N128 stores `12.34` as a whole part of `12` and a fractional part of `340000000000000000` × 10<sup>−18</sup>. The decimal point stays fixed, so prices and rates share a predictable step.

**I and U use base 2<sup>64</sup>**, with each word holding 64 binary digits. The application chooses the unit. With cents as the unit, one integer step is exactly `0.01` dollars. Use I when the sign carries meaning and U for non-negative quantities.

### Decimals

All five decimals are signed. Minimum and maximum are inclusive. The step is the spacing between consecutive values.

| Package and type | Top-level name | Bytes | Whole digits | Decimal places | Minimum | Maximum | Step |
|---|---|---:|---:|---:|---|---|---|
| [`n128.Numeric`](n128/README.md) | `numeric.N128` | 16 | 18 | 18 | −10<sup>18</sup> + 10<sup>−18</sup> | 10<sup>18</sup> − 10<sup>−18</sup> | 10<sup>−18</sup> |
| [`n192.Numeric`](n192/README.md) | `numeric.N192` | 24 | 18 | 36 | −10<sup>18</sup> + 10<sup>−36</sup> | 10<sup>18</sup> − 10<sup>−36</sup> | 10<sup>−36</sup> |
| [`n256.Numeric`](n256/README.md) | `numeric.Numeric` or `numeric.N256` | 32 | 36 | 36 | −10<sup>36</sup> + 10<sup>−36</sup> | 10<sup>36</sup> − 10<sup>−36</sup> | 10<sup>−36</sup> |
| [`n384.Numeric`](n384/README.md) | `numeric.N384` | 48 | 36 | 72 | −10<sup>36</sup> + 10<sup>−72</sup> | 10<sup>36</sup> − 10<sup>−72</sup> | 10<sup>−72</sup> |
| [`n512.Numeric`](n512/README.md) | `numeric.N512` | 64 | 72 | 72 | −10<sup>72</sup> + 10<sup>−72</sup> | 10<sup>72</sup> − 10<sup>−72</sup> | 10<sup>−72</sup> |

- **N128** suits balances and invoices. It holds every cent amount from `-999999999999999999.99` to `999999999999999999.99`.
- **N192** keeps N128's whole-number range and doubles the fractional places for prices and rates.
- **N256** holds larger products and totals. [Any two exact N128 values multiply exactly in N256](#when-is-arithmetic-exact).
- **N384** keeps all the digits of an N192 product. It has the same whole range as N256 and twice the fractional precision.
- **N512** holds the full product of any two exact N256 inputs, with 72 digits on each side of the decimal point.

### Using a wider intermediate

Keep balances at the width you need for storage. Widen the inputs to the calculation that needs more digits, round once at the required scale and check the result after narrowing.

For example, the product below is 10<sup>40</sup>. It overflows N256 even though the final answer fits.

```go
a := numeric.MustFromString("1e25")
b := numeric.MustFromString("1e15")
divisor := numeric.MustFromString("1e30")

product := numeric.N512FromN256(a).Mul(numeric.N512FromN256(b))
result := product.Div(numeric.N512FromN256(divisor)).Round(2, numeric.RoundHalfEven).N256()
fmt.Println(result, result.IsExact()) // 10000000000 true
```

For N192 inputs, use `numeric.N384FromN192` and narrow with `N192()`. If you keep a million intermediate values in a slice, N384 saves 16 MB compared with N512. [The product guarantee](#when-is-arithmetic-exact) covers one multiplication of exact inputs. Sums of products, further multiplications and division still need range and precision checks.

### Integers

Use an integer for a count, identifier or balance in indivisible units. Both endpoints are included.

| Package and type | Top-level name | Bytes | Minimum | Maximum | Example |
|---|---|---:|---:|---:|---|
| [`i128.Int`](i128/README.md) | `numeric.I128` | 16 | −2<sup>127</sup> | 2<sup>127</sup> − 1 | Signed ledger entries |
| [`u128.UInt`](u128/README.md) | `numeric.U128` | 16 | 0 | 2<sup>128</sup> − 1 | Non-negative counters |
| [`i256.Int`](i256/README.md) | `numeric.I256` | 32 | −2<sup>255</sup> | 2<sup>255</sup> − 1 | Products of two signed 128-bit integers |
| [`u256.UInt`](u256/README.md) | `numeric.U256` | 32 | 0 | 2<sup>256</sup> − 1 | Raw `uint256` balances |

### Imports and names

With a direct import, use the package's short names.

```go
import "github.com/nehemming/numeric/n128"

func subtotal(price n128.Numeric, qty int64) n128.Numeric {
    return price.Mul(n128.FromInt(qty))
}
```

With the top-level import, use a type prefix to select a width. Unprefixed decimal functions use N256. Either version of `subtotal` accepts the same arguments and returns the same type.

```go
import "github.com/nehemming/numeric"

func subtotal(price numeric.N128, qty int64) numeric.N128 {
    return price.Mul(numeric.N128FromInt(qty))
}
```

For example, `numeric.Parse` and `numeric.N256Parse` both call `n256.Parse`. `numeric.N128Parse` calls `n128.Parse` and `numeric.U256Parse` calls `u256.Parse`.

### Can fixed precision replace arbitrary precision?

Yes, when the inputs and intermediate results fit and the rounding rules match your application. Check the unit of account, the largest product or running total, and the number of fractional digits needed before rounding.

[shopspring/decimal](https://github.com/shopspring/decimal) is a good fit when precision needs to grow with the calculation or the scale varies by value. We use its arbitrary-precision arithmetic as an [independent reference](checks/README.md) for testing Numeric. When the range and scale are known in advance, Numeric offers fixed-size storage and allocation-free core arithmetic.

**Fiat amounts.** N128 stores amounts in [JPY (0 decimal places), USD (2) and KWD (3)](https://docs.adyen.com/development-resources/currency-codes) exactly when expressed in major units with magnitude below 10<sup>18</sup>. For example, calculate a fee in dollars with N128, round it to cents under your settlement policy and record the signed cent count with I128.

**Tokens and DeFi.** [ERC-20](https://eips.ethereum.org/EIPS/eip-20) uses `uint256` for balances. The token's `decimals()` metadata is optional. For a token with 18 decimal places, one token is 10<sup>18</sup> raw units.

The same transfer of **1.25 tokens** can appear as a token amount in a price calculation, a signed entry in a ledger and an unsigned count on the network.

| Type | Representation | Value for a credit of 1.25 tokens | Range in that unit |
|---|---|---:|---|
| N128 and N192 | Token balance | `1.25` | 0 to under 10<sup>18</sup> tokens |
| N256 and N384 | Token balance | `1.25` | 0 to under 10<sup>36</sup> tokens |
| N512 | Token balance | `1.25` | 0 to (2<sup>256</sup> − 1) / 10<sup>18</sup> tokens, the full ERC-20 range |
| I256 | Signed change in raw units | `1250000000000000000` | −2<sup>255</sup> to 2<sup>255</sup> − 1 raw units |
| U256 | Balance in raw units | `1250000000000000000` | 0 to 2<sup>256</sup> − 1 raw units |

**U256 and N512 both cover every balance at this scale.** U256 stores the raw count directly. Dividing that count by 10<sup>18</sup> gives an amount below 10<sup>60</sup> tokens with at most 18 fractional places. N512 represents every such amount exactly.

Apply the token's scale while parsing to convert even the largest raw balance in one step.

```go
raw := numeric.U256MustFromString("1250000000000000000")
tokens, err := numeric.N512Parse(raw.String() + "e-18")
if err != nil {
    return err
}
fmt.Println(tokens) // 1.25
```

Choose the arithmetic that matches the calculation. N256 gives the exact product of an 18-place price and an 18-place quantity when the magnitude is below 10<sup>36</sup>. To reproduce a protocol calculation, follow its integer widths and rounding rules. For example, [Uniswap v3's `FullMath.mulDiv`](https://github.com/Uniswap/v3-core/blob/main/contracts/libraries/FullMath.sol) uses a 512-bit unsigned integer product before division.

## Performance

The following operations measured **0 B/op and 0 allocs/op**. Times are median nanoseconds per operation across three 250 ms runs with Go 1.27.2 on an Apple M4 Pro (`darwin/arm64`).

| Operation | N128 | N192 | N256 | I128 | U128 | I256 | U256 |
|---|---:|---:|---:|---:|---:|---:|---:|
| Add | 2.40 | 1.75 | 2.11 | 1.67 | 1.64 | 1.62 | 1.59 |
| Subtract | 2.83 | 2.15 | 2.63 | 1.61 | 1.61 | 1.62 | 1.59 |
| Multiply | 3.58 | 4.40 | 4.22 | 2.34 | 1.60 | 3.89 | 1.64 |
| Divide | 22.54 | 21.63 | 21.59 | 6.00 | 3.98 | 19.08 | 15.70 |
| Compare | 1.89 | 1.62 | 1.65 | 1.60 | 1.60 | 1.68 | 1.62 |
| `FromString` | 29.84 | 26.90 | 27.39 | 24.67 | 23.04 | 27.28 | 26.14 |
| `AppendText` with a reusable buffer | 18.55 | 17.51 | 17.41 | 30.57 | 29.95 | 36.20 | 34.43 |

The decimal inputs are `19456.123456` and `3.75` for [N128](n128/benchmark_test.go), and `12345.6789` and `987.654` for [N192 and N256](internal/dec36/benchmark_test.go). The [integer benchmarks](u128/benchmark_test.go) multiply two single-word operands, divide a 97-bit value by a single-word divisor and use 30 digits for text.

On arm64 and amd64, N128 multiplies exact values directly. N256 can use the same four partial products when both magnitudes are below 10<sup>18</sup> and have at most 18 fractional places. The `numeric_portable` tag selects the reference implementation.

N384 and N512 use separate code with 72 fractional places. [Widening both inputs and multiplying](wide_benchmark_test.go) took **64.22 ns** for N192 → N384 and **76.39 ns** for N256 → N512. Both used the same inputs as N256 above and allocated zero bytes.

The table measures repeated operations on fixed inputs. Other N256 workloads illustrate how the cost changes.

- Updating a running balance with mixed credits and debits took **7.63 ns per entry**.
- Dividing a full-width value by `7.000000001000000002000000003` took **156 ns**.
- [Banding](#banding) 1,000 price levels into ticks of 0.25 took **10.7 µs sorted** and **72.2 µs shuffled** with a reusable output slice.
- `String` took **24.78 ns** and allocated once. Use `AppendText`, `AppendFixed` or `AppendBinary` with enough spare capacity to reuse storage.

Run the benchmarks from the repository root.

```sh
go test -p 1 -run '^$' -bench . -benchmem -benchtime 250ms -count 3 \
    . ./internal/dec36 ./n128 ./i128 ./u128 ./i256 ./u256
```

### Benchmarks with shopspring/decimal

The [side-by-side tables](checks/README.md#individual-operations) show time and heap allocations for shopspring/decimal, N192 and N256 on the same inputs. The [complete calculations](checks/README.md#complete-calculations) also include `float64` and show how precision and rounding affect the results.

## Reading decimals

```go
amount, err := numeric.Parse("1234.50")
if err != nil {
    return err
}
fmt.Println(amount, amount.Scale(), amount.Precision()) // 1234.5 1 5
```

| Function | Use it for | Behaviour |
|---|---|---|
| `Parse`, `ParseBytes` | Request fields, imported amounts | Require an exact value in range. Malformed input wraps `ErrParseFormatNumeric`. Empty text, NaN, marks, overflow and lost digits wrap `ErrNotExact`. |
| `FromString`, `FromBytes` | Reading Numeric's own text | Accept special values and marks. Empty text gives NaN. Out-of-range or inexact numbers carry a mark. Malformed input returns NaN and an error. |
| `MustFromString` | Known literals | Follows `FromString` and panics on a parsing error. A mark alone does not cause a panic. |
| `FromInt` | An `int64` | Converts directly and marks overflow if necessary. |
| `FromFloat64` | Existing floating-point data | Starts from the shortest decimal that round-trips to the float. Earlier floating-point rounding cannot be undone. |

Both parsers accept a sign, surrounding ASCII whitespace and decimal exponents such as `1.5e3`. Trailing fractional zeros do not affect the value. `Scale` counts the fractional places in use and `Precision` counts digits from the first significant digit through the last place in use. The zero value of every type is zero.

## Arithmetic

Arithmetic returns new values. With exact decimal inputs, `Add` and `Sub` give exact results whenever they fit. `Mul` and `Div` truncate toward zero at the type's last decimal place and mark any loss.

```go
a, b := numeric.FromInt(17), numeric.FromInt(5)
q, r := a.DivRem(b)
fmt.Println(q, r, a.Div(b))             // 3 2 3.4
fmt.Println(numeric.FromInt(2).Pow(-2)) // 0.25
fmt.Println(numeric.Sum(a, b))          // 22
fmt.Println(numeric.Avg(a, b))          // 11
```

- `DivRem` gives the whole quotient and remainder. `Mod` returns just the remainder. For exact inputs and a nonzero divisor, the remainder stays exact even if the quotient overflows.
- `Sum` and `Avg` accumulate exact inputs in a wider accumulator. `Avg` divides once, so the average can fit even if the total exceeds the type's range. An empty sum is zero and an empty average is NaN.
- `Pow` takes an integer exponent. For exact inputs it uses wider internal bounds to determine the power truncated once. If it cannot resolve the last digit at its working precision limit, it returns NaN. See [the implementation](internal/dec36/pow.go).

## Rounding

Use `Round` for decimal places, `Quantize` for a multiple of a step and `RoundSignificant` for significant digits.

```go
x := numeric.MustFromString("2.345")
fmt.Println(x.Round(2, numeric.RoundHalfUp))                        // 2.35
fmt.Println(x.Round(2, numeric.RoundHalfEven))                      // 2.34
fmt.Println(numeric.FromInt(1250).Round(-2, numeric.RoundHalfEven)) // 1200

price := numeric.MustFromString("101.37")
tick := numeric.MustFromString("0.25")
fmt.Println(price.Quantize(tick, numeric.RoundFloor))         // 101.25
fmt.Println(price.RoundSignificant(3, numeric.RoundHalfEven)) // 101
```

| Mode | Rule | 2.5 | −2.5 | 2.4 |
|---|---|---:|---:|---:|
| `RoundTowards` | Toward zero | 2 | −2 | 2 |
| `RoundAway` | Away from zero | 3 | −3 | 3 |
| `RoundHalfDown` | Nearest, ties toward zero | 2 | −2 | 2 |
| `RoundHalfUp` | Nearest, ties away from zero | 3 | −3 | 2 |
| `RoundHalfEven` | Nearest, ties to even | 2 | −2 | 2 |
| `RoundCeiling` | Toward positive infinity | 3 | −2 | 3 |
| `RoundFloor` | Toward negative infinity | 2 | −3 | 2 |

`Truncate` rounds toward zero. `Floor` and `Ceil` round to integers. Round at the point your application requires. With half-up rounding, `1.249` rounds directly to `1.2` at one place. Rounding first to `1.25` and then to one place gives `1.3`.

## Inexact results, overflow and NaN

`String` includes a prefix when a calculation loses information. Check `IsExact()` before accepting a result that must be exact. For a rounded result, exactness refers to the **rounded amount**.

| Example text | Test | Meaning |
|---|---|---|
| `1.23` | `IsExact()` | The value has no marks. |
| `~1.23` | `IsTruncated()` | Nonzero digits were discarded toward zero. The [error bound](#proof-and-limits) depends on the scale at which the loss occurred. |
| `~~1.23` | `IsApproximate()` | The stored digits carry no guaranteed error bound or direction. |
| `<999…` or `-<999…` | `HasOverflow()` | The magnitude reached the type's limit. The printed digits are a placeholder. A leading `~` means the overflow itself is uncertain. |
| `NaN` | `IsNaN()` | The result is undefined or unknown, for example after division by zero. |

```go
one, three := numeric.FromInt(1), numeric.FromInt(3)
third := one.Div(three)
fmt.Println(third.IsTruncated())                          // true
fmt.Println(third.Round(4, numeric.RoundHalfUp))          // 0.3333
fmt.Println(one.Sub(third).Round(2, numeric.RoundHalfUp)) // 0.67

whole := third.Mul(three)
fmt.Println(whole.Round(2, numeric.RoundHalfUp)) // ~~1
```

A single truncation can leave enough information to round with certainty. Further arithmetic can lose that certainty. Rounding an approximate value keeps it approximate. `AsExact()` explicitly accepts the stored digits and clears a finite value's inexact mark. It cannot restore lost digits or repair an overflow or NaN.

`HasUnderflow()` reports either inexact mark, including an uncertain overflow. `IsUnderOverNaN()` is the inverse of `IsExact()`. A positive overflow plus one is still an overflow. Subtracting one could bring it back into range, so the result is NaN. See the [package documentation](https://pkg.go.dev/github.com/nehemming/numeric) for propagation rules.

### Comparison

`Cmp` orders stored values for sorting, with NaN first and signed overflows outside the finite range. `IsEqual` and the ordering predicates return false if either operand is NaN. They ignore inexact marks, so `1`, `~1` and `~~1` compare equal. Go's `==` and map keys compare the entire representation, including marks.

### Conversions

```go
price := numeric.N192MustFromString("101.37")
wide := numeric.FromN192(price)
fmt.Println(wide.N128()) // 101.37

fine := numeric.MustFromString("0.1234567890123456789")
fmt.Println(fine.N128()) // ~0.123456789012345678

units, ok := numeric.MustFromString("1234.99").U256()
fmt.Println(units, ok) // 1234 true
```

- Widening preserves exact inputs. Narrowing truncates excess fractional digits toward zero and marks any loss. An out-of-range result is an overflow.
- **Widen before losing digits.** If a conversion adds decimal places, a truncated value (`~`) becomes approximate (`~~`). For example, N128 stores one third as `~0.333333333333333333`. Converting it to N256 gives `~~0.333333333333333333`. Rounding that value cannot restore the missing digits. If the scale stays the same, as in N192 → N256, the truncation bound still applies.
- An overflow becomes NaN if the destination has more whole digits, because its actual magnitude is unknown. With the same or fewer whole digits it stays an overflow.
- Text and JSON carry the digits and marks without a source width. Read marked text at its original width, then use a typed conversion.
- `Int64`, `I128`, `U128`, `I256` and `U256` take the whole part toward zero. Check `IsExact()` and `IsInteger()` first if you require a lossless conversion, then check `ok` for range. In the other direction, `numeric.FromU256` and its counterparts can overflow the decimal type.

## Checked integers

```go
unit := numeric.U256MustFromString("1000000000000000000")
balance, ok := unit.Mul(numeric.U256FromUint64(250))
fmt.Println(balance, ok) // 250000000000000000000 true

sum, ok := numeric.U256MaxValue().Add(numeric.U256One())
fmt.Println(sum, ok) // 0 false
```

Check `ok` before using the result. `Add`, `Sub`, `Mul`, `Neg` and `Pow` return the low bits on overflow and set `ok` to false. `Sum` reports any overflow in the running total. Use `WrappingAdd`, `WrappingSub`, `WrappingMul` or `WrappingNeg` for deliberate modular arithmetic.

`Div` truncates toward zero. `Div`, `Mod` and `DivRem` return zero results and `false` on division by zero. For signed integers, dividing the minimum value by −1 also overflows the quotient.

## Banding

`Band` groups records by price and calls your merge function for each additional record in a group. For an order book, round asks up and bids down to avoid narrowing the displayed spread.

```go
type Level struct{ Price, Qty numeric.Numeric }

levels := []Level{
    {numeric.MustFromString("100.01"), numeric.FromInt(5)},
    {numeric.MustFromString("100.04"), numeric.FromInt(7)},
    {numeric.MustFromString("100.10"), numeric.FromInt(2)},
}
tick := numeric.MustFromString("0.10")
asks := numeric.Band(levels[:0], levels, tick, numeric.RoundCeiling,
    func(l *Level) *numeric.Numeric { return &l.Price },
    func(band, l *Level) { band.Qty = band.Qty.Add(l.Qty) })
fmt.Println(asks[0].Price.StringFixed(2), asks[0].Qty) // 100.10 14
```

`levels[:0]` reuses and overwrites the input. Use a separate destination to keep it. Sorted input takes one pass. Unsorted input requires searches and may move records. NaN prices share a NaN band, as do all prices for a zero step. Use [`BandFunc`](n256/band.go) for custom thresholds.

## Formatting and storage

| Need | API and behaviour |
|---|---|
| Round-trip text | `String`, `AppendText` and `MarshalText` preserve decimal marks. Use `%v` or `%s` to see them. |
| Decimal display | `StringFixed(2)`, `AppendFixed(buf, 2)` and `%.2f` round ties away from zero and omit inexact marks. `%d` truncates to the whole part. `%e` and `%g` use `float64`. |
| JSON | All nine types write strings such as `{"price":"42.42","qty":"3"}` and accept bare numbers. Decimal decoding accepts marks. JSON `null` leaves an existing decimal unchanged. |
| Binary storage | `MarshalBinary` and `AppendBinary` write a portable, fixed-size encoding. `UnmarshalBinary` validates the input. The package READMEs describe each memory layout and wire format. |
| SQL | [`encoding/nsql`](encoding/nsql/README.md) provides `database/sql` adapters for numeric and text columns, including nullable values. |
| Protocol buffers | [`encoding/nproto`](encoding/nproto/README.md) supports every type: N128, N192, N256, N384, N512 and the four integers, in a separate module. Its binary messages preserve marks at the same width. Its `google.type.Decimal` adapters require exact values. |

## Proof and limits

### Which values fit?

Let `w` be the number of whole digits and `p` the number of fractional places. Set `S = 10^p` and `h = 1/S`. The `w + p` digits form an integer coefficient. With the sign included, call it `k`. The representable values are precisely

```text
x = k / S,    k an integer,    |k| ≤ 10^(w+p) − 1.
```

Dividing the largest coefficient by `S` gives `10^w − h`. The sign is stored separately, so the negative endpoint is its opposite. One step beyond either endpoint has magnitude `10^w` and overflows.

Suppose a currency or token has `d` decimal places, with `0 ≤ d ≤ p`. A count of `m` minor units represents `m / 10^d` major units. Its coefficient `m × 10^(p−d)` is an integer. Applying the coefficient limit above gives `|m| × 10^(p−d) < 10^(w+p)`. Dividing both sides by `10^(p−d)` proves the amount fits exactly **if and only if** `|m| < 10^(w+d)`.

### When is arithmetic exact?

For exact inputs `a/S` and `b/S` of the same type, multiply the mathematical result by `S` to obtain its coefficient. An in-range result is exact if and only if the coefficient is an integer.

| Operation | Coefficient before truncation | When the coefficient is integral |
|---|---|---|
| Addition or subtraction | `a + b` or `a − b` | Always |
| Multiplication | `ab / S` | `S` divides `ab` |
| Division, `b ≠ 0` | `aS / b` | `b` divides `aS` |

**Exact products in a wider type.** If the input coefficients are `a` and `b`, the product is `ab / 10^(2p)`. Since both magnitudes are below `10^w`, their product has magnitude below `10^(2w)`. A type with at least `2w` whole digits and `2p` fractional places therefore represents every such product exactly.

| Two exact inputs | Whole digits sufficient | Fractional places sufficient | Smallest guaranteed product type |
|---|---:|---:|---|
| N128 | 36 | 36 | N256 |
| N192 | 36 | 72 | N384 |
| N256 | 72 | 72 | N512 |

Widen both inputs before multiplying. The same argument works for negative values and zero.

```go
x := numeric.N128MustFromString("1e-18")
y := numeric.FromN128(x)
fmt.Println(x.Mul(x)) // ~0
fmt.Println(y.Mul(y)) // 0.000000000000000000000000000000000001
```

Division has a different constraint. No power of ten is divisible by three, so every decimal type here must truncate `1/3`.

### How much can truncation lose?

Let `z` be the product or quotient of two exact operands, with a nonzero divisor for division. Assume `|z| < 10^w`. Truncation toward zero stores `t = sign(z) × floor(|z|S) / S`. The first line follows from the definition of the floor function. Dividing by `S` gives the second because truncation preserves the sign or gives zero.

```text
0 ≤ |z|S − floor(|z|S) < 1
0 ≤ |z − t| < h.
```

The lower bound is strict when digits were lost. Then `z` lies strictly between `t` and the next step away from zero. The sign survives even for `~0` and `~-0`.

Rounding to `r < p` decimal places uses a step of `10^(p−r) × h`, an even multiple of `h`. Both the step boundaries and their midpoints are multiples of `h`, so no rounding boundary falls inside that open interval. All possible values round the same way. The rounded result can still overflow.

At the last place, the midpoint can lie inside the interval. A nearest rounding mode then returns an approximate result. The same ambiguity can arise with `Quantize` when the step is an odd multiple of `h`. The bound applies to the step at which the loss occurred. A missing tail smaller than 10<sup>−18</sup> can span nearly 10<sup>18</sup> steps of size 10<sup>−36</sup>. This is why [widening a truncated value to more decimal places](#conversions) gives `~~`, which carries no one-step guarantee.

## How it is tested

The argument above establishes properties of the fixed-point model. The tests check the Go implementation on generated inputs and specific boundary cases.

- [Decimal arithmetic](internal/dec36/oracle_test.go) for N192 and N256, [N128](n128/oracle_test.go) and [N384 and N512](wide_test.go) use `math/big` references. [Mark tests](internal/dec36/marks_test.go) sample possible true values inside truncation intervals and check chains of operations.
- [Multiplication tests](internal/dec36/mul18_test.go) compare the stored digits and flags of N128 and N256 products with independent calculations.
- The [integer tests](i128/int_test.go) check results, wrapping and range flags against `big.Int`. [Conversion tests](convert_test.go) cover changes of width and representation.
- We [cross-check N192 and N256 against shopspring/decimal](checks/README.md#what-the-tests-verify) on 150,000 generated input pairs per type in a full run. The tests cover arithmetic, six rounding modes, comparisons, formatting and conversions. They apply each type's range and precision to the reference results to check the stored digits and flags.
- The [allocation tests](alloc_external_test.go) exercise the public API.

```sh
go test ./...
go test -tags numeric_portable ./...
(cd checks && go test ./...)
(cd encoding/nproto && go test ./...)
```

For longer runs, use `NUMERIC_SOAK=25 NUMERIC_SEED=7 go test ./...`, [fuzzing](scripts/fuzz.sh), [platform tests](scripts/platforms.sh) or [mutation testing](scripts/mutate.py).

## Contributing

Keep arithmetic allocation-free, preserve decimal marks and integer range checks, and include tests for new behaviour. Avoid package-level variables in public packages. Edit the source templates or [generator](internal/gen) for generated files, run `go generate ./...` and check `golangci-lint run ./...`. Regenerate protocol buffers in [`encoding/nproto`](encoding/nproto/README.md).

## License

[MIT](LICENSE)

## Third-party material

The core module is the project's own work under the MIT licence and uses only the Go standard library. The project also draws on the following, each credited here.

### Dependencies

No dependency's code is copied into this repository. Go fetches each one under the licence its authors chose, shown here as each module's own licence file gives it at the version in the `go.mod` that names it.

| Needed for | Module | Licence |
|---|---|---|
| The core module | none | |
| [`encoding/nproto`](encoding/nproto/README.md) | `google.golang.org/protobuf` | BSD 3-Clause, with the patent grant in its `PATENTS` file |
| [`encoding/nproto`](encoding/nproto/README.md) | `google.golang.org/genproto` | Apache-2.0 |
| The [`checks`](checks/README.md) module | `github.com/shopspring/decimal` | MIT |

`encoding/nproto` reads and writes Google's `google.type.Decimal` message through `genproto`, which holds the Go code generated from Google's schema. A program built with `encoding/nproto` includes those two modules, and their licences then apply to that program alongside this one.

### Published algorithms

The division code is written from two published descriptions.

- D. E. Knuth, *The Art of Computer Programming, Volume 2: Seminumerical Algorithms*, 3rd edition, Addison-Wesley, section 4.3.1, Algorithm D.
- P. Barrett, "Implementing the Rivest Shamir and Adleman Public Key Encryption Algorithm on a Standard Digital Signal Processor", *Advances in Cryptology: CRYPTO '86*, Lecture Notes in Computer Science, Springer, pp. 311-323, [doi:10.1007/3-540-47721-7_24](https://doi.org/10.1007/3-540-47721-7_24). Division by 10<sup>18</sup> uses its reduction.

### Names

Google, Apple, Go and the other product and company names in this documentation belong to their owners and are used only to identify them. This project is independent and is not endorsed by any of them.
