# u256

Use `u256.UInt` for raw [ERC-20](https://eips.ethereum.org/EIPS/eip-20) balances, supplies and other non-negative integers that can occupy all 256 bits. Keep the token's decimal scale separately.

| Property | U256 |
|---|---|
| Minimum | 0 |
| Maximum | 2<sup>256</sup> − 1 |
| Step | 1 |
| Storage | 32 bytes, no pointers |

`MinValue()` and `MaxValue()` return the inclusive limits. A zero-initialised value represents 0.

## Quick start

```go
package main

import (
    "fmt"

    "github.com/nehemming/numeric/u256"
)

func main() {
    perToken := u256.MustFromString("1000000000000000000")
    balance, ok := perToken.Mul(u256.FromUint64(250))
    if !ok {
        fmt.Println("Balance out of range")
        return
    }
    fmt.Println(balance) // 250000000000000000000
}
```

Import `github.com/nehemming/numeric/u256` for this type alone. The [top-level package](../README.md#imports-and-names) exposes `u256.UInt` as `numeric.U256`. `numeric.U256Parse` calls `u256.Parse`. No conversion is needed between those names.

U256 represents every ERC-20 balance in raw units. At the example’s scale of 18 decimal places, [N512](../n512/README.md) represents the same range in tokens. For example, `1250000000000000000` raw units and `1.25` tokens are the same amount.

Multiplying two U256 values can require 512 bits. If `a.Mul(b)` reports overflow, dividing its wrapped result cannot in general recover the correct quotient. See the [DeFi example](../README.md#can-fixed-precision-replace-arbitrary-precision).

## Checked arithmetic

Check `ok` before using a result. `Add`, `Sub`, `Mul`, `Neg` and `Pow` return the low 256 bits and `false` on overflow. `Sum` reports `false` if any running total overflows.

`Sub` reports `false` when the result would be negative. `Neg` reports `true` only for zero. `Div` rounds down to a whole quotient. `Div`, `Mod` and `DivRem` return zero results and `false` on division by zero.

```go
sum, ok := u256.MaxValue().Add(u256.One())
fmt.Println(sum == u256.MinValue(), ok) // true false
```

Use `WrappingAdd`, `WrappingSub`, `WrappingMul` and `WrappingNeg` for arithmetic modulo 2<sup>256</sup>. Use `Cmp` for ordering and `==` for equality. Values work as map keys.

## Parsing and conversions

- `Parse` and `FromString` accept decimal digits with an optional `+`. A minus sign is accepted only for zero. Whitespace, fractions, exponents, hexadecimal prefixes and out-of-range values produce errors. `MustFromString` panics on error.
- `FromUint64` accepts every `uint64`. `FromInt64`, `FromBig`, `Int64()` and `Uint64()` return a range flag. `Big()` returns a `*big.Int`.
- `u256.FromU128` widens every U128 exactly. `x.U128()` on U256 returns the low 128 bits and a range flag.
- `i256.FromU256` and `x.U256()` on a signed value convert between [I256](../i256/README.md) and U256. Check `ok` when changing signedness.
- `n256.FromU256(x)` preserves the integer exactly for magnitudes below 10<sup>36</sup>. The [decimal scale](../README.md#decimal-and-integer-representations) gives you 36 fractional places for subsequent calculations. The reverse method `x.U256()` takes the whole part toward zero. Check `IsExact()`, `IsInteger()` and the range flag for a lossless conversion.

## Memory layout

The representation uses four 64-bit words in base 2<sup>64</sup>, most significant first. The value is unsigned binary. `Words()` and `FromWords` use a `[4]uint64` array in the order shown. `Rsh` shifts in zeros.

```
word 0  | bits 255 … 192 of the number |
word 1  | bits 191 … 128               |
word 2  | bits 127 …  64               |
word 3  | bits  63 …   0               |
```

## Binary and text encoding

`AppendBinary` and `MarshalBinary` write exactly 32 bytes, most significant byte first. `UnmarshalBinary` requires that length. Each in-memory word uses the machine's byte order.

`String`, `AppendText` and `MarshalText` write base-10 text. JSON output is a quoted decimal string. Input also accepts a bare JSON integer. Use `%d` for decimal display or `%x` and `%X` for hexadecimal.

## Performance and reference

[Core arithmetic benchmarks](../README.md#performance) report zero heap allocations. Pass a buffer with enough capacity to `AppendText` or `AppendBinary` to reuse storage.

[Examples](example_test.go) · [Go reference](https://pkg.go.dev/github.com/nehemming/numeric/u256) · [SQL](../encoding/nsql/README.md) · [Protocol buffers](../encoding/nproto/README.md) · [All types](../README.md#choosing-a-type)
