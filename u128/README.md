# u128

Use `u128.UInt` for non-negative balances, counters and identifiers that exceed `uint64`. Each value takes 16 bytes. Subtraction reports when a debit exceeds the balance.

| Property | U128 |
|---|---|
| Minimum | 0 |
| Maximum | 2<sup>128</sup> − 1 |
| Step | 1 |
| Storage | 16 bytes, no pointers |

`MinValue()` and `MaxValue()` return the inclusive limits. A zero-initialised value represents 0.

## Quick start

```go
package main

import (
    "fmt"

    "github.com/nehemming/numeric/u128"
)

func main() {
    balance := u128.MustFromString("250000000000000000000")
    debit := u128.MustFromString("1000000000000000000")
    next, ok := balance.Sub(debit)
    if !ok {
        fmt.Println("Insufficient balance")
        return
    }
    fmt.Println(next) // 249000000000000000000
}
```

Import `github.com/nehemming/numeric/u128` for this type alone. The [top-level package](../README.md#imports-and-names) exposes `u128.UInt` as `numeric.U128`. `numeric.U128Parse` calls `u128.Parse`. No conversion is needed between those names.

This example stores raw units. With 18 decimals per token, the balance starts at 250 tokens and the debit is one token. Use [U256](../u256/README.md) when counts can reach 2<sup>128</sup>.

## Checked arithmetic

Check `ok` before using a result. `Add`, `Sub`, `Mul`, `Neg` and `Pow` return the low 128 bits and `false` on overflow. `Sum` reports `false` if any running total overflows.

`Sub` reports `false` when the result would be negative. `Neg` reports `true` only for zero. `Div` rounds down to a whole quotient. `Div`, `Mod` and `DivRem` return zero results and `false` on division by zero.

```go
sum, ok := u128.MaxValue().Add(u128.One())
fmt.Println(sum == u128.MinValue(), ok) // true false
```

Use `WrappingAdd`, `WrappingSub`, `WrappingMul` and `WrappingNeg` for arithmetic modulo 2<sup>128</sup>. Use `Cmp` for ordering and `==` for equality. Values work as map keys.

## Parsing and conversions

- `Parse` and `FromString` accept decimal digits with an optional `+`. A minus sign is accepted only for zero. Whitespace, fractions, exponents, hexadecimal prefixes and out-of-range values produce errors. `MustFromString` panics on error.
- `FromUint64` accepts every `uint64`. `FromInt64`, `FromBig`, `Int64()` and `Uint64()` return a range flag. `Big()` returns a `*big.Int`.
- `u256.FromU128` widens every U128 exactly. `x.U128()` on U256 returns the low 128 bits and a range flag.
- `i128.FromU128` and `x.U128()` on a signed value convert between [I128](../i128/README.md) and U128. Check `ok` when changing signedness.
- `n256.FromU128(x)` preserves the integer exactly for magnitudes below 10<sup>36</sup>. The [decimal scale](../README.md#decimal-and-integer-representations) gives you 36 fractional places for subsequent calculations. The reverse method `x.U128()` takes the whole part toward zero. Check `IsExact()`, `IsInteger()` and the range flag for a lossless conversion.

## Memory layout

The representation uses two 64-bit words in base 2<sup>64</sup>, most significant first. The value is unsigned binary. `Words()` and `FromWords` use `hi` and `lo` in that order. The value is `hi × 2^64 + lo`. `Rsh` shifts in zeros.

```
word 0 (hi)  | bits 127 … 64 of the number |
word 1 (lo)  | bits  63 …  0 of the number |
```

## Binary and text encoding

`AppendBinary` and `MarshalBinary` write exactly 16 bytes, most significant byte first. `UnmarshalBinary` requires that length. Each in-memory word uses the machine's byte order.

`String`, `AppendText` and `MarshalText` write base-10 text. JSON output is a quoted decimal string. Input also accepts a bare JSON integer. Use `%d` for decimal display or `%x` and `%X` for hexadecimal.

## Performance and reference

[Core arithmetic benchmarks](../README.md#performance) report zero heap allocations. Pass a buffer with enough capacity to `AppendText` or `AppendBinary` to reuse storage.

[Examples](example_test.go) · [Go reference](https://pkg.go.dev/github.com/nehemming/numeric/u128) · [SQL](../encoding/nsql/README.md) · [Protocol buffers](../encoding/nproto/README.md) · [All types](../README.md#choosing-a-type)
