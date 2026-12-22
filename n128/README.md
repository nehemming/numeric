# n128

Use `n128.Numeric` for balances, invoices and fees when 18 whole digits and 18 decimal places cover the calculation. At 16 bytes per value, N128 uses half the space of [N256](../n256/README.md) in a slice.

| Property | N128 |
|---|---|
| Minimum | −10<sup>18</sup> + 10<sup>−18</sup> |
| Maximum | 10<sup>18</sup> − 10<sup>−18</sup> |
| Smallest step | 10<sup>−18</sup> |
| Whole / fractional digits | 18 / 18 |
| Storage | 16 bytes, no pointers |

The endpoints are inclusive. The largest positive value is `999999999999999999.999999999999999999`. Both `1e18` and `-1e18` overflow. The zero value is exact zero.

## Quick start

```go
package main

import (
    "fmt"

    "github.com/nehemming/numeric/n128"
)

func main() {
    price := n128.MustFromString("19.99")
    total := price.Mul(n128.FromInt(3))
    if !total.IsExact() {
        fmt.Println("Cannot invoice", total)
        return
    }
    fmt.Println(total.StringFixed(2)) // 59.97
}
```

Import `github.com/nehemming/numeric/n128` for this type alone. The [top-level package](../README.md#imports-and-names) exposes `n128.Numeric` as `numeric.N128`. `numeric.N128Parse` calls `n128.Parse`. No conversion is needed between those names.

## Choosing the width

N128 represents amounts in dollars down to a fraction of a cent, with room for balances up to `999999999999999999.99` at cent precision. For a token with 18 decimal places, one raw unit is exactly one N128 step. The [representation guide](../README.md#decimal-and-integer-representations) shows how to choose between decimal amounts and integer counts.

Two 18-place inputs can produce 36 fractional digits. If the product must retain them, convert the **exact inputs** with `n192.FromN128` or `n256.FromN128` before multiplying. [N192](../n192/README.md) has the same whole-part limit. [N256 can hold the exact product of any two exact N128 inputs](../README.md#when-is-arithmetic-exact).

## Reading and rounding

Use `n128.Parse` for external input. It returns an error for malformed text, NaN, marked values and numbers the type cannot represent exactly. `FromString` accepts special values and returns marked results for overflow and lost digits. `MustFromString` panics on a parsing error.

| Result | Test | What it means |
|---|---|---|
| `1.23` | `IsExact()` | Exact value or exact result of the requested rounding |
| `~1.23` | `IsTruncated()` | Digits were discarded toward zero |
| `~~1.23` | `IsApproximate()` | No guaranteed error bound |
| `<999…` or `-<999…` | `HasOverflow()` | Overflow, uncertain if prefixed by `~` |
| `NaN` | `IsNaN()` | Undefined or unknown result, including division by zero |

```go
third := n128.FromInt(1).Div(n128.FromInt(3))
fmt.Println(third.IsTruncated())                                     // true
fmt.Println(third.Round(4, n128.RoundHalfEven))                      // 0.3333
fmt.Println(third.Mul(n128.FromInt(3)).Round(2, n128.RoundHalfEven)) // ~~1
```

Use `Round` for decimal places, `Quantize` for a multiple of a step and `RoundSignificant` for significant digits. Check `IsExact()` on the result. See [rounding modes](../README.md#rounding) and [the truncation bound](../README.md#proof-and-limits).

## Conversions

`n192.FromN128(x)` and `n256.FromN128(x)` preserve exact values. Both wider types have an `N128()` method that marks lost digits or overflow.

[Widen before losing precision](../README.md#conversions). When the destination has more decimal places, a truncated value (`~`) becomes approximate (`~~`). The digits stay the same, but the missing tail can span many steps at the new scale.

`Int64()`, `I128()`, `U128()`, `I256()` and `U256()` truncate toward zero and return a range flag. Check `IsExact()` and `IsInteger()` as well for a lossless conversion. The reverse conversions, such as `FromU256`, can overflow.

## Memory layout

N128 uses two base-10<sup>18</sup> digits on every platform, one per 64-bit word. Most arithmetic uses the [N192 implementation](../internal/dec36/n128.go) internally and truncates the result to 18 places. Rounding and quantisation account for the 18-place step.

```
          bit 63     bit 62    bit 61       bit 60   bits 59 … 0
word 0  | negative | NaN     | 0          | 0      | whole part, 0 … 999,999,999,999,999,999 |
word 1  | overflow | inexact | approximate| 0      | decimals,   0 … 999,999,999,999,999,999 |
```

With the flags masked out, the magnitude is `word0 + word1 / 10^18`. For example, `0.5` stores `500000000000000000` in the fractional field.

The sign is separate from the magnitude. Exact zero has no sign. NaN sets only the NaN bit. Overflow fills all digit blocks with nines. For finite values, the inexact flag alone means truncated. Both inexact and approximate flags together mean approximate. On an overflow, the inexact flag means the overflow is uncertain.

## Binary encoding

`AppendBinary` and `MarshalBinary` write 16 bytes in the word order shown above, most significant byte first in each word. `UnmarshalBinary` validates the length and fields. In-memory byte order depends on the machine.

## Performance and reference

[Core arithmetic benchmarks](../README.md#performance) report zero heap allocations. Use `AppendText`, `AppendFixed` or `AppendBinary` with a reusable buffer to avoid allocating a new string or slice.

[Examples](example_test.go) · [Go reference](https://pkg.go.dev/github.com/nehemming/numeric/n128) · [SQL](../encoding/nsql/README.md) · [Protocol buffers](../encoding/nproto/README.md) · [All types](../README.md#choosing-a-type)
