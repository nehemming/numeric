# n256

Use `n256.Numeric` for large totals, prices and token amounts that need up to 36 whole digits and 36 decimal places. This is the default decimal in [Numeric](../README.md).

| Property | N256 |
|---|---|
| Minimum | −10<sup>36</sup> + 10<sup>−36</sup> |
| Maximum | 10<sup>36</sup> − 10<sup>−36</sup> |
| Smallest step | 10<sup>−36</sup> |
| Whole / fractional digits | 36 / 36 |
| Storage | 32 bytes, no pointers |

The endpoints are inclusive. The largest positive value is `999999999999999999999999999999999999.999999999999999999999999999999999999`. Both `1e36` and `-1e36` overflow. The zero value is exact zero.

## Quick start

```go
package main

import (
    "fmt"

    "github.com/nehemming/numeric/n256"
)

func main() {
    amount := n256.MustFromString("1.000000000000000001")
    unitsPerToken := n256.MustFromString("1e18")
    raw := amount.Mul(unitsPerToken)
    if !raw.IsExact() || !raw.IsInteger() {
        fmt.Println("Invalid unit count", raw)
        return
    }
    units, ok := raw.U256()
    fmt.Println(units, ok) // 1000000000000000001 true
}
```

Import `github.com/nehemming/numeric/n256` for this type alone. The [top-level package](../README.md#imports-and-names) exposes it as both `numeric.Numeric` and `numeric.N256`. `numeric.Parse` and `numeric.N256Parse` both call `n256.Parse`. No conversion is needed between those names.

## Choosing the width

The example uses two exact representations of the same balance. N256 holds `1.000000000000000001` tokens. [U256](../u256/README.md) holds `1000000000000000001` raw units. The token’s scale of 18 decimal places determines the conversion factor.

N256 holds balances below 10<sup>36</sup> tokens at this scale. The example also stores the raw count in N256 during multiplication, so it works for balances below 10<sup>18</sup> tokens. See [how to choose a representation](../README.md#can-fixed-precision-replace-arbitrary-precision) for the full ERC-20 balance range.

## Reading and rounding

Use `n256.Parse` for external input. It returns an error for malformed text, NaN, marked values and numbers the type cannot represent exactly. `FromString` accepts special values and returns marked results for overflow and lost digits. `MustFromString` panics on a parsing error.

| Result | Test | What it means |
|---|---|---|
| `1.23` | `IsExact()` | Exact value or exact result of the requested rounding |
| `~1.23` | `IsTruncated()` | Digits were discarded toward zero |
| `~~1.23` | `IsApproximate()` | No guaranteed error bound |
| `<999…` or `-<999…` | `HasOverflow()` | Overflow, uncertain if prefixed by `~` |
| `NaN` | `IsNaN()` | Undefined or unknown result, including division by zero |

```go
third := n256.FromInt(1).Div(n256.FromInt(3))
fmt.Println(third.IsTruncated())                                     // true
fmt.Println(third.Round(4, n256.RoundHalfEven))                      // 0.3333
fmt.Println(third.Mul(n256.FromInt(3)).Round(2, n256.RoundHalfEven)) // ~~1
```

Use `Round` for decimal places, `Quantize` for a multiple of a step and `RoundSignificant` for significant digits. Check `IsExact()` on the result. See [rounding modes](../README.md#rounding) and [the truncation bound](../README.md#proof-and-limits).

## Conversions

`FromN128(x)` and `FromN192(x)` widen exact inputs. An overflow in either smaller type becomes NaN. `x.N192()` and `x.N128()` overflow at magnitude 10<sup>18</sup>. `x.N128()` also truncates beyond place 18 and marks any loss.

[Widen before losing precision](../README.md#conversions). When the destination has more decimal places, a truncated value (`~`) becomes approximate (`~~`). The digits stay the same, but the missing tail can span many steps at the new scale.

For an exact product of two exact N256 values, convert both inputs with [`n512.FromN256`](../n512/README.md) before calling `Mul`. Round at the required scale, then call `N256()` and check `IsExact()`.

`Int64()`, `I128()`, `U128()`, `I256()` and `U256()` truncate toward zero and return a range flag. Check `IsExact()` and `IsInteger()` as well for a lossless conversion. The reverse conversions, such as `FromU256`, can overflow.

## Memory layout

On amd64 and arm64, the default layout uses four 64-bit words. Each word holds 18 decimal digits (base 10<sup>18</sup>).

```
          bit 63       bit 62    bits 61 … 0
word 0  | negative    | NaN     | whole part, digits 1–18  (0 … 999,999,999,999,999,999) |
word 1  | overflow    | inexact | whole part, digits 19–36                                |
word 2  | approximate | 0       | decimals 1–18                                           |
word 3  | 0           | 0       | decimals 19–36                                          |
```

Other architectures and builds with the `numeric_portable` tag use 8 limbs of 32 bits. Each limb holds nine decimal digits (base 10<sup>9</sup>).

```
          bit 31        bits 30 … 0
limb 0  | negative    | whole part, digits 1–9   (0 … 999,999,999) |
limb 1  | NaN         | whole part, digits 10–18                    |
limb 2  | overflow    | whole part, digits 19–27                    |
limb 3  | inexact     | whole part, digits 28–36                    |
limb 4  | approximate | decimals 1–9                                |
limb 5  | 0           | decimals 10–18                              |
limb 6  | 0           | decimals 19–27                              |
limb 7  | 0           | decimals 28–36                              |
```

To recover a finite magnitude, mask out the flags, concatenate the digit blocks in order with leading zeros in each block, then divide the resulting integer by 10<sup>36</sup>.

The sign is separate from the magnitude. Exact zero has no sign. NaN sets only the NaN bit. Overflow fills all digit blocks with nines. For finite values, the inexact flag alone means truncated. Both inexact and approximate flags together mean approximate. On an overflow, the inexact flag means the overflow is uncertain.

## Binary encoding

`AppendBinary` and `MarshalBinary` write 32 bytes in the 32-bit limb layout on every platform, most significant byte first in each limb. `UnmarshalBinary` validates the length and fields. In-memory byte order depends on the machine.

## Performance and reference

[Core arithmetic benchmarks](../README.md#performance) report zero heap allocations. Use `AppendText`, `AppendFixed` or `AppendBinary` with a reusable buffer to avoid allocating a new string or slice.

[Examples](example_test.go) · [Go reference](https://pkg.go.dev/github.com/nehemming/numeric/n256) · [SQL](../encoding/nsql/README.md) · [Protocol buffers](../encoding/nproto/README.md) · [All types](../README.md#choosing-a-type)
