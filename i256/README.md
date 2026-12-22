# i256

Use `i256.Int` for large signed amounts and products of signed 128-bit values. It also represents the full range of a two's-complement `int256`.

| Property | I256 |
|---|---|
| Minimum | −2<sup>255</sup> |
| Maximum | 2<sup>255</sup> − 1 |
| Step | 1 |
| Storage | 32 bytes, no pointers |

`MinValue()` and `MaxValue()` return the inclusive limits. A zero-initialised value represents 0.

## Quick start

```go
package main

import (
    "fmt"

    "github.com/nehemming/numeric/i256"
)

func main() {
    qty := i256.MustFromString("-100000000000000000000")
    price := i256.MustFromString("10000000000000000000")
    value, ok := qty.Mul(price)
    if !ok {
        fmt.Println("Product out of range")
        return
    }
    fmt.Println(value) // -1000000000000000000000000000000000000000
}
```

Import `github.com/nehemming/numeric/i256` for this type alone. The [top-level package](../README.md#imports-and-names) exposes `i256.Int` as `numeric.I256`. `numeric.I256Parse` calls `i256.Parse`. No conversion is needed between those names.

For [I128](../i128/README.md) inputs, widen both with `i256.FromI128` before multiplying. Each magnitude is at most 2<sup>127</sup>, so the product has magnitude at most 2<sup>254</sup> and fits. Two **unsigned** 128-bit operands can require all 256 bits of [U256](../u256/README.md).

## Checked arithmetic

Check `ok` before using a result. `Add`, `Sub`, `Mul`, `Neg` and `Pow` return the low 256 bits and `false` on overflow. `Sum` reports `false` if any running total overflows.

Division truncates toward zero. A nonzero remainder has the dividend's sign. Dividing `MinValue()` by −1 overflows the quotient, so `Div` and `DivRem` report `false`. `Neg` and `Abs` also report `false` for `MinValue()`. `Div`, `Mod` and `DivRem` return zero results and `false` on division by zero.

```go
sum, ok := i256.MaxValue().Add(i256.One())
fmt.Println(sum == i256.MinValue(), ok) // true false
```

Use `WrappingAdd`, `WrappingSub`, `WrappingMul` and `WrappingNeg` for arithmetic modulo 2<sup>256</sup>. Use `Cmp` for ordering and `==` for equality. Values work as map keys.

## Parsing and conversions

- `Parse` and `FromString` accept an optional `+` or `-` followed by decimal digits. Whitespace, fractions, exponents, hexadecimal prefixes and out-of-range values produce errors. `MustFromString` panics on error.
- `FromUint64` accepts every `uint64`. `FromInt64`, `FromBig`, `Int64()` and `Uint64()` return a range flag. `Big()` returns a `*big.Int`.
- `i256.FromI128` widens every I128 exactly. `x.I128()` on I256 returns the low 128 bits and a range flag.
- `FromU256` and `x.U256()` convert between [U256](../u256/README.md) and I256. Check `ok` when changing signedness.
- `n256.FromI256(x)` preserves the integer exactly for magnitudes below 10<sup>36</sup>. The [decimal scale](../README.md#decimal-and-integer-representations) gives you 36 fractional places for subsequent calculations. The reverse method `x.I256()` takes the whole part toward zero. Check `IsExact()`, `IsInteger()` and the range flag for a lossless conversion.

## Memory layout

The representation uses four 64-bit words in base 2<sup>64</sup>, most significant first. Values use two's complement. The high bit of the first word is the sign bit. All bits are set for −1. `Rsh` preserves the sign.

```
word 0  | sign bit | bits 254 … 192 of the number |
word 1  |            bits 191 … 128               |
word 2  |            bits 127 …  64               |
word 3  |            bits  63 …   0               |
```

## Binary and text encoding

`AppendBinary` and `MarshalBinary` write exactly 32 bytes, most significant byte first. `UnmarshalBinary` requires that length. Each in-memory word uses the machine's byte order.

`String`, `AppendText` and `MarshalText` write base-10 text. JSON output is a quoted decimal string. Input also accepts a bare JSON integer. Use `%d` for decimal display or `%x` and `%X` for hexadecimal.

## Performance and reference

[Core arithmetic benchmarks](../README.md#performance) report zero heap allocations. Pass a buffer with enough capacity to `AppendText` or `AppendBinary` to reuse storage.

[Examples](example_test.go) · [Go reference](https://pkg.go.dev/github.com/nehemming/numeric/i256) · [SQL](../encoding/nsql/README.md) · [Protocol buffers](../encoding/nproto/README.md) · [All types](../README.md#choosing-a-type)
