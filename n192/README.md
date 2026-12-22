# n192

Use `n192.Numeric` for prices, rates and quantities that need 36 decimal places and stay below 10<sup>18</sup> in magnitude. A million N192 values occupy 24 MB, saving 8 MB compared with [N256](../n256/README.md).

| Property | N192 |
|---|---|
| Minimum | −10<sup>18</sup> + 10<sup>−36</sup> |
| Maximum | 10<sup>18</sup> − 10<sup>−36</sup> |
| Smallest step | 10<sup>−36</sup> |
| Whole / fractional digits | 18 / 36 |
| Storage | 24 bytes, no pointers |

The endpoints are inclusive. The largest positive value is `999999999999999999.999999999999999999999999999999999999`. Both `1e18` and `-1e18` overflow. The zero value is exact zero.

## Quick start

```go
package main

import (
    "fmt"

    "github.com/nehemming/numeric/n192"
)

func main() {
    price := n192.MustFromString("101.37")
    tick := n192.MustFromString("0.25")
    bid := price.Quantize(tick, n192.RoundFloor)
    ask := price.Quantize(tick, n192.RoundCeiling)
    fmt.Println(bid, ask) // 101.25 101.5
}
```

Import `github.com/nehemming/numeric/n192` for this type alone. The [top-level package](../README.md#imports-and-names) exposes `n192.Numeric` as `numeric.N192`. `numeric.N192Parse` calls `n192.Parse`. No conversion is needed between those names.

## Choosing the width

N192 keeps all 36 fractional places when you multiply two 18-place amounts, provided the product has magnitude below 10<sup>18</sup>. For example, it represents `10^−18 × 10^−18 = 10^−36` exactly. [N256](../n256/README.md) keeps the same decimal precision and adds 18 whole digits for larger products.

## Reading and rounding

Use `n192.Parse` for external input. It returns an error for malformed text, NaN, marked values and numbers the type cannot represent exactly. `FromString` accepts special values and returns marked results for overflow and lost digits. `MustFromString` panics on a parsing error.

| Result | Test | What it means |
|---|---|---|
| `1.23` | `IsExact()` | Exact value or exact result of the requested rounding |
| `~1.23` | `IsTruncated()` | Digits were discarded toward zero |
| `~~1.23` | `IsApproximate()` | No guaranteed error bound |
| `<999…` or `-<999…` | `HasOverflow()` | Overflow, uncertain if prefixed by `~` |
| `NaN` | `IsNaN()` | Undefined or unknown result, including division by zero |

```go
third := n192.FromInt(1).Div(n192.FromInt(3))
fmt.Println(third.IsTruncated())                                     // true
fmt.Println(third.Round(4, n192.RoundHalfEven))                      // 0.3333
fmt.Println(third.Mul(n192.FromInt(3)).Round(2, n192.RoundHalfEven)) // ~~1
```

Use `Round` for decimal places, `Quantize` for a multiple of a step and `RoundSignificant` for significant digits. Check `IsExact()` on the result. See [rounding modes](../README.md#rounding) and [the truncation bound](../README.md#proof-and-limits).

## Conversions

`FromN128(x)` widens an exact N128. `x.N128()` drops digits beyond place 18 and marks any loss. `n256.FromN192(x)` preserves finite values and converts an overflow to NaN. `x.N192()` on N256 marks overflow at magnitude 10<sup>18</sup>.

[Widen before losing precision](../README.md#conversions). When the destination has more decimal places, a truncated value (`~`) becomes approximate (`~~`). The digits stay the same, but the missing tail can span many steps at the new scale.

For an exact product of two exact N192 values, convert both inputs with [`n384.FromN192`](../n384/README.md) before calling `Mul`. Round at the required scale, then call `N192()` and check `IsExact()`.

`Int64()`, `I128()`, `U128()`, `I256()` and `U256()` truncate toward zero and return a range flag. Check `IsExact()` and `IsInteger()` as well for a lossless conversion. The reverse conversions, such as `FromU256`, can overflow.

## Memory layout

On amd64 and arm64, the default layout uses three 64-bit words. Each word holds 18 decimal digits (base 10<sup>18</sup>).

```
          bit 63       bit 62    bits 61 … 0
word 0  | negative    | NaN     | whole part, 18 digits  (0 … 999,999,999,999,999,999) |
word 1  | overflow    | inexact | decimals 1–18                                         |
word 2  | approximate | 0       | decimals 19–36                                        |
```

Other architectures and builds with the `numeric_portable` tag use 6 limbs of 32 bits. Each limb holds nine decimal digits (base 10<sup>9</sup>).

```
          bit 31        bits 30 … 0
limb 0  | negative    | whole part, digits 1–9   (0 … 999,999,999) |
limb 1  | NaN         | whole part, digits 10–18                    |
limb 2  | overflow    | decimals 1–9                                |
limb 3  | inexact     | decimals 10–18                              |
limb 4  | approximate | decimals 19–27                              |
limb 5  | 0           | decimals 28–36                              |
```

To recover a finite magnitude, mask out the flags, concatenate the digit blocks in order with leading zeros in each block, then divide the resulting integer by 10<sup>36</sup>.

The sign is separate from the magnitude. Exact zero has no sign. NaN sets only the NaN bit. Overflow fills all digit blocks with nines. For finite values, the inexact flag alone means truncated. Both inexact and approximate flags together mean approximate. On an overflow, the inexact flag means the overflow is uncertain.

## Binary encoding

`AppendBinary` and `MarshalBinary` write 24 bytes in the 32-bit limb layout on every platform, most significant byte first in each limb. `UnmarshalBinary` validates the length and fields. In-memory byte order depends on the machine.

## Performance and reference

[Core arithmetic benchmarks](../README.md#performance) report zero heap allocations. Use `AppendText`, `AppendFixed` or `AppendBinary` with a reusable buffer to avoid allocating a new string or slice.

[Examples](example_test.go) · [Go reference](https://pkg.go.dev/github.com/nehemming/numeric/n192) · [SQL](../encoding/nsql/README.md) · [Protocol buffers](../encoding/nproto/README.md) · [All types](../README.md#choosing-a-type)
