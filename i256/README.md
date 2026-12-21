# i256

Package `i256` is a signed integer of 256 bits, in 32 bytes with no pointers.

```go
import "github.com/nehemming/numeric/i256"

unit := i256.MustFromString("1000000000000000000") // 10^18
total, ok := unit.Mul(i256.FromUint64(250))         // 250000000000000000000, true
```

| | |
|---|---|
| Type | `i256.Int` |
| Size | 32 bytes |
| Smallest value | −2<sup>255</sup> |
| Largest value | 2<sup>255</sup> − 1 (about 5.8 × 10<sup>76</sup>) |
| Allocations | none, except the methods that return a new string, byte slice or `big.Int`; `AppendText` and `AppendBinary` allocate nothing |

It is the signed reading of an EVM word, and room for any product of two 128-bit values.

This package stands on its own. The four integer types of the module, [`i128`](../i128), [`u128`](../u128), [`i256`](../i256) and [`u256`](../u256), have the same names in each, and the parent package [`numeric`](..) gathers them with the decimal types.

## Arithmetic is checked

An integer has no spare bit to record that a result went out of range, so each operation returns the result and whether it is the true one:

```go
sum, ok := a.Add(b)      // ok is false if the true sum is out of range
q, ok := a.Div(b)        // ok is false if b is zero; q is then zero, and nothing panics
total, ok := i256.Sum(xs...)
```

- When `ok` is false, the result of `Add`, `Sub`, `Mul`, `Neg` and `Pow` is the true result wrapped to 256 bits, as Go's own integers wrap.
- `WrappingAdd`, `WrappingSub`, `WrappingMul` and `WrappingNeg` return that wrapped result alone, for code that wants modular arithmetic.
- `Div`, `Mod` and `DivRem` by zero return zero and `false`. Division truncates toward zero and the remainder has the sign of the dividend, as Go's `/` and `%` do. The one quotient that is out of range, the smallest value divided by -1, returns `false`.
- `Neg` returns the result and `false` for the smallest value, which has no negation in range.
- `And`, `Or`, `Xor`, `Not`, `Lsh`, `Rsh`, `Bit`, `BitLen` and `TrailingZeros` work on the bits. `Rsh` keeps the sign.
- Values are plain comparable structs: `==` works, and so does use as a map key. `Cmp`, `IsLessThan` and the rest order them.

## Using it under your own name

The signed integer packages call their type `Int`, the unsigned ones `UInt`, and all four have the same functions. Import the one you want under a name of your own and the choice of type is one line of your program:

```go
import wide "github.com/nehemming/numeric/i256"

type Balance = wide.Int
```

To move to another type later, such as [`i128`](../i128), change the import path.

## Memory layout

An `Int` is four 64-bit words, 32 bytes, with no pointers: exactly the memory of a [`u256.UInt`](../u256), which it wraps.

```
word 0  | sign bit | bits 254 … 192 of the number |
word 1  |            bits 191 … 128               |
word 2  |            bits 127 …  64               |
word 3  |            bits  63 …   0               |
```

The number is in two's complement across the 256 bits, the most significant word first, as an `int64` is across its 64. Bit 63 of word 0 is the sign: `-1` is every bit set.

Each word is stored in the byte order of the machine, so on a little-endian machine the bytes in memory are not in the order of the binary encoding below.

## Binary and text encoding

- `AppendBinary` and `MarshalBinary` write 32 bytes: the number in two's complement, most significant byte first. It is the same on every platform. `UnmarshalBinary` accepts exactly 32 bytes.
- `String`, `AppendText` and `MarshalText` write decimal digits, after a minus sign for a negative number. `FromString` and `Parse` read digits after an optional sign and refuse anything else: no spaces, no decimal point, no exponent, no `0x`.
- JSON carries the value as a string, so that no reader loses digits by taking it for a float. A bare JSON number is accepted on input.
- `fmt` verbs `%v`, `%s`, `%d`, `%x`, `%X` and `%q` work with width and the usual flags; `%#v` prints `i256.Int(…)`.

## Conversions

- `FromU256` and `U256()` convert to and from the unsigned type of the same size, [`u256`](../u256), and report whether the value fitted.
- `FromI128` and `I128()` convert to and from the narrower [`i128`](../i128). Widening always fits; narrowing reports whether it did.
- `FromInt64`, `FromUint64`, `FromFloat64`, `FromBig` and their reverses `Int64()`, `Uint64()`, `Float64()` and `Big()` convert to and from the built-in types and `math/big`.
- Every decimal type converts to and from this one: `n256.FromI256(x)` makes a decimal, and the `I256()` method of [`n128`](../n128), [`n192`](../n192) and [`n256`](../n256) gives a decimal's whole part, cut toward zero.
- Text, JSON and `fmt` are built in. [`encoding/nsql/sqli256`](../encoding/nsql) adapts the type to `database/sql`, and [`encoding/nproto`](../encoding/nproto) to protocol buffers.

## Examples and reference

Every function and method has a runnable example in the `example_*_test.go` files of this directory, which `go test` checks. The reference is at [pkg.go.dev](https://pkg.go.dev/github.com/nehemming/numeric/i256).
