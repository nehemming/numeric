# n384

Use `n384.Numeric` to keep all 72 fractional places when multiplying two N192 values. Convert both exact inputs **before multiplying**. N384 holds [every such product exactly](../README.md#when-is-arithmetic-exact).

| Property | N384 |
|---|---|
| Minimum | −10<sup>36</sup> + 10<sup>−72</sup> |
| Maximum | 10<sup>36</sup> − 10<sup>−72</sup> |
| Smallest step | 10<sup>−72</sup> |
| Whole / fractional digits | 36 / 72 |
| Storage | 48 bytes, no pointers |

The endpoints are inclusive. Both `1e36` and `-1e36` overflow. The zero value is exact zero.

## Keep a small product

The product is 10<sup>−42</sup>. In N192 this would truncate to `~0`. In N384 the product survives and dividing by the second factor recovers the first.

```go
package main

import (
    "fmt"

    "github.com/nehemming/numeric/n192"
    "github.com/nehemming/numeric/n384"
)

func main() {
    x := n192.MustFromString("1e-30")
    y := n192.MustFromString("1e-12")
    product := n384.FromN192(x).Mul(n384.FromN192(y))
    fmt.Println(product, product.IsExact()) // 0.000000000000000000000000000000000000000001 true

    result := product.Div(n384.FromN192(y)).N192()
    fmt.Println(result == x) // true
}
```

You can also use [the top-level package](../README.md#imports-and-names). `numeric.N384` aliases `n384.Numeric` and `numeric.N384FromN192` calls `n384.FromN192`. The default `numeric.Numeric` remains N256.

## Choosing the width

N384 has the same whole range as [N256](../n256/README.md) and twice the decimal places. It saves 16 bytes per value compared with [N512](../n512/README.md). Choose N512 if a product can reach 10<sup>36</sup>.

The product guarantee covers one multiplication of two exact N192 inputs. A sum of products can exceed the range. A quotient such as `1/3` still requires truncation.

## Reading, rounding and narrowing

- Use `Parse` for external input that must fit exactly. `FromString` also accepts marked text and returns marked values for overflow or discarded digits.
- `IsTruncated()` means the result lost digits toward zero. `IsApproximate()` means there is no guaranteed error bound. Widening a truncated N192 to N384 changes `~` to `~~`.
- `N192()` drops digits beyond 36 decimal places and overflows at magnitude 10<sup>18</sup>. Apply `Round` at the required scale before narrowing and check `IsExact()` afterwards. [Read about rounding and result flags](../README.md#rounding).

## Storage and performance

N384 uses 12 32-bit limbs on every platform. Each limb holds nine digits in base 10<sup>9</sup>, most significant first. The first 4 limbs hold the whole part and the last eight hold the fraction. Bit 31 of limbs 0 through 4 holds the sign, NaN, overflow, inexact and approximate flags respectively. `MarshalBinary` writes the limbs in big-endian order, 48 bytes in total.

The [72-place implementation](../internal/dec72) is separate from the common widths. [Widening and multiplying](../README.md#performance) uses no heap allocations. For repeated formatting use `AppendText` with a reusable buffer.

[Example](example_test.go) · [SQL](../encoding/nsql/README.md) · [All types](../README.md#choosing-a-type)
