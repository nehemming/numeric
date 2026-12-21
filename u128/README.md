# u128

Package `u128` is an unsigned integer of 128 bits, in 16 bytes with no pointers.

```go
import "github.com/nehemming/numeric/u128"

unit := u128.MustFromString("1000000000000000000") // 10^18
total, ok := unit.Mul(u128.FromUint64(250))         // 250000000000000000000, true
```

| | |
|---|---|
| Type | `u128.UInt` |
| Size | 16 bytes |
| Smallest value | 0 |
| Largest value | 2<sup>128</sup> − 1 (340,282,366,920,938,463,463,374,607,431,768,211,455, 39 digits) |
| Allocations | none, except the methods that return a new string, byte slice or `big.Int`; `AppendText` and `AppendBinary` allocate nothing |

It holds token balances and supplies counted in their smallest unit, identifiers such as UUIDs and IPv6 addresses, and any count a `uint64` is too small for.

This package stands on its own. The four integer types of the module, [`i128`](../i128), [`u128`](../u128), [`i256`](../i256) and [`u256`](../u256), have the same names in each, and the parent package [`numeric`](..) gathers them with the decimal types.

## Arithmetic is checked

An integer has no spare bit to record that a result went out of range, so each operation returns the result and whether it is the true one:

```go
sum, ok := a.Add(b)      // ok is false if the true sum is out of range
q, ok := a.Div(b)        // ok is false if b is zero; q is then zero, and nothing panics
total, ok := u128.Sum(xs...)
```

- When `ok` is false, the result of `Add`, `Sub`, `Mul`, `Neg` and `Pow` is the true result wrapped to 128 bits, as Go's own integers wrap.
- `WrappingAdd`, `WrappingSub`, `WrappingMul` and `WrappingNeg` return that wrapped result alone, for code that wants modular arithmetic.
- `Div`, `Mod` and `DivRem` by zero return zero and `false`.
- `Neg` returns `false` for anything but zero.
- `And`, `Or`, `Xor`, `Not`, `Lsh`, `Rsh`, `Bit`, `BitLen` and `TrailingZeros` work on the bits.
- Values are plain comparable structs: `==` works, and so does use as a map key. `Cmp`, `IsLessThan` and the rest order them.

## Using it under your own name

The unsigned integer packages call their type `UInt`, the signed ones `Int`, and all four have the same functions. Import the one you want under a name of your own and the choice of type is one line of your program:

```go
import wide "github.com/nehemming/numeric/u128"

type Balance = wide.Int
```

To move to another type later, such as [`u256`](../u256), change the import path.

## Memory layout

A `UInt` is two 64-bit words, 16 bytes, with no pointers.

```
word 0 (hi)  | bits 127 … 64 of the number |
word 1 (lo)  | bits  63 …  0 of the number |
```

The number is `hi × 2^64 + lo`: plain binary, the more significant word first. `Words()` and `FromWords(hi, lo)` give and take the two words.

Each word is stored in the byte order of the machine, so on a little-endian machine the bytes in memory are not in the order of the binary encoding below.

## Binary and text encoding

- `AppendBinary` and `MarshalBinary` write 16 bytes: the number, most significant byte first. It is the same on every platform, and the encodings sort as the numbers do. `UnmarshalBinary` accepts exactly 16 bytes.
- `String`, `AppendText` and `MarshalText` write decimal digits. `FromString` and `Parse` read digits after an optional sign and refuse anything else: no spaces, no decimal point, no exponent, no `0x`.
- JSON carries the value as a string, so that no reader loses digits by taking it for a float. A bare JSON number is accepted on input.
- `fmt` verbs `%v`, `%s`, `%d`, `%x`, `%X` and `%q` work with width and the usual flags; `%#v` prints `u128.UInt(…)`.

## Conversions

- `u256.FromU128` and the `U128()` method of [`u256`](../u256) convert to and from the wider type.
- `FromInt64`, `FromUint64`, `FromFloat64`, `FromBig` and their reverses `Int64()`, `Uint64()`, `Float64()` and `Big()` convert to and from the built-in types and `math/big`.
- Every decimal type converts to and from this one: `n256.FromU128(x)` makes a decimal, and the `U128()` method of [`n128`](../n128), [`n192`](../n192) and [`n256`](../n256) gives a decimal's whole part, cut toward zero.
- Text, JSON and `fmt` are built in. [`encoding/nsql/sqlu128`](../encoding/nsql) adapts the type to `database/sql`, and [`encoding/nproto`](../encoding/nproto) to protocol buffers.

## Examples and reference

Every function and method has a runnable example in the `example_*_test.go` files of this directory, which `go test` checks. The reference is at [pkg.go.dev](https://pkg.go.dev/github.com/nehemming/numeric/u128).
