# n512

Use `n512.Numeric` to keep the full decimal product of two N256 values before dividing or rounding. Convert both exact inputs **before multiplying**. N512 holds [every such product exactly](../README.md#when-is-arithmetic-exact).

| Property | N512 |
|---|---|
| Minimum | −10<sup>72</sup> + 10<sup>−72</sup> |
| Maximum | 10<sup>72</sup> − 10<sup>−72</sup> |
| Smallest step | 10<sup>−72</sup> |
| Whole / fractional digits | 72 / 72 |
| Storage | 64 bytes, no pointers |

The endpoints are inclusive. Both `1e72` and `-1e72` overflow. The zero value is exact zero.

## Multiply before dividing

The product is 10<sup>40</sup>, beyond the N256 limit. After division, the result fits back into N256.

```go
package main

import (
    "fmt"

    "github.com/nehemming/numeric/n256"
    "github.com/nehemming/numeric/n512"
)

func main() {
    x := n256.MustFromString("1e25")
    y := n256.MustFromString("1e15")
    divisor := n256.MustFromString("1e30")

    product := n512.FromN256(x).Mul(n512.FromN256(y))
    result := product.Div(n512.FromN256(divisor)).Round(2, n512.RoundHalfEven).N256()
    fmt.Println(result, result.IsExact()) // 10000000000 true
}
```

You can also use [the top-level package](../README.md#imports-and-names). `numeric.N512` aliases `n512.Numeric` and `numeric.N512FromN256` calls `n512.FromN256`. The default `numeric.Numeric` remains N256.

## Choosing the width

Choose [N384](../n384/README.md) when every intermediate has magnitude below 10<sup>36</sup>. It offers the same 72 fractional places.

For an [ERC-20 token with 18 decimal places](../README.md#can-fixed-precision-replace-arbitrary-precision), N512 represents every balance exactly in tokens. [U256](../u256/README.md) represents the same balances as counts of raw units. One raw unit equals 10<sup>−18</sup> tokens.

The product guarantee covers one multiplication of two exact N256 inputs. A sum of products can exceed the range. A quotient such as `1/3` still requires truncation.

## Reading, rounding and narrowing

- Use `Parse` for external input that must fit exactly. `FromString` also accepts marked text and returns marked values for overflow or discarded digits.
- `IsTruncated()` means the result lost digits toward zero. `IsApproximate()` means there is no guaranteed error bound. Widening a truncated N256 to N512 changes `~` to `~~`.
- `N256()` drops digits beyond 36 decimal places and overflows at magnitude 10<sup>36</sup>. Apply `Round` at the required scale before narrowing and check `IsExact()` afterwards. [Read about rounding and result flags](../README.md#rounding).

## Storage and performance

N512 uses 16 32-bit limbs on every platform. Each limb holds nine digits in base 10<sup>9</sup>, most significant first. The first 8 limbs hold the whole part and the last eight hold the fraction. Bit 31 of limbs 0 through 4 holds the sign, NaN, overflow, inexact and approximate flags respectively. `MarshalBinary` writes the limbs in big-endian order, 64 bytes in total.

The [72-place implementation](../internal/dec72) is separate from the common widths. [Widening and multiplying](../README.md#performance) uses no heap allocations. For repeated formatting use `AppendText` with a reusable buffer.

[Example](example_test.go) · [SQL](../encoding/nsql/README.md) · [All types](../README.md#choosing-a-type)
