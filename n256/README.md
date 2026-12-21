# n256

Package `n256` is a signed decimal fixed-point number of 256 bits: **36 digits before the decimal point and 36 after it**, in 32 bytes with no pointers.

```go
import "github.com/nehemming/numeric/n256"

price := n256.MustFromString("19.99")
total := price.Mul(n256.FromInt(3)) // 59.97
```

| | |
|---|---|
| Type | `n256.Numeric` |
| Size | 32 bytes |
| Largest value | 999999999999999999999999999999999999.999999999999999999999999999999999999 |
| Smallest step | 10<sup>-36</sup> |
| Allocations | none, except the methods that return a new string or byte slice; each has an `Append` form that allocates nothing |

The widest type and the default of the parent package. It holds an amount in the smallest unit of an 18-decimal token (one token is 10<sup>18</sup> units) with 18 digits to spare, and prices with 36 decimal places.

This package stands on its own. Every numeric type of the module has a package like it, with the same names in each, and the parent package [`numeric`](..) gathers them in one place. See [Choosing a type](../README.md#choosing-a-type) for the others.

## Using it under your own name

Every package of the module calls its type `Numeric` and has the same functions: `FromString`, `Parse`, `FromInt`, `Sum`, `Zero` and the rest. Import the one you want under a name of your own and the choice of type is one line of your program:

```go
import dec "github.com/nehemming/numeric/n256"

type Amount = dec.Numeric

func total(lines []Amount) Amount { return dec.Sum(lines...) }
```

To move to another type later, such as [`n192`](../n192), change the import path. Nothing else in the program has to change unless it relied on the range or the number of decimal places.

## What a result tells you

Arithmetic is exact wherever the result fits. Where it does not, the value carries a mark, which `String` writes in front of the digits.

| Written | Meaning | Test |
|---|---|---|
| `1.23` | the true result | `IsExact()` |
| `~1.23` | the true result cut short at the 36th decimal place | `IsTruncated()` |
| `~~1.23` | close to the true result, with no bound on how close | `IsApproximate()` |
| `<999…` | beyond the range | `HasOverflow()` |
| `NaN` | not a number, as for `x / 0` | `IsNaN()` |

```go
third := n256.FromInt(1).Div(n256.FromInt(3)) // ~0.333…, truncated
third.Round(4, n256.RoundHalfEven)            // 0.3333, exact: certain whatever was cut off

back := third.Mul(n256.FromInt(3))            // ~~0.999…, only close to 1
back.Round(8, n256.RoundHalfEven)             // ~~1
back.Round(8, n256.RoundHalfEven).AsExact()   // 1: AsExact takes the mark off
```

- `Round(places, mode)` brings a value to a number of decimal places, `Quantize(step, mode)` to a multiple of any step, and `RoundSignificant(digits, mode)` to a number of significant digits.
- `Precision()` is the number of significant digits a value has and `Scale()` the number of decimal places it uses.
- `IsUnderOverNaN()` tests for every mark at once, which is the usual check before storing a result.

The [parent README](../README.md#inexact-results-overflow-and-nan) has the full rules.

## Memory layout

A `Numeric` is 32 bytes with no pointers. It is stored in one of two ways, chosen when the program is built. Both hold the same digits and the same flags, give the same results, and write the same text and binary.

### On amd64 and arm64: 4 words of 64 bits

```
          bit 63       bit 62    bits 61 … 0
word 0  | negative    | NaN     | whole part, digits 1–18  (0 … 999,999,999,999,999,999) |
word 1  | overflow    | inexact | whole part, digits 19–36                                |
word 2  | approximate | 0       | decimals 1–18                                           |
word 3  | 0           | 0       | decimals 19–36                                          |
```

- Each word holds 18 decimal digits as one binary number below 10<sup>18</sup>, most significant word first.
- The value is `(word0 × 10^18 + word1) + (word2 × 10^18 + word3) / 10^36`, negative if the sign bit is set. Sign and magnitude are separate; this is not two's complement.
- Go passes a struct of this shape in registers, so a value travels between functions without touching memory.

### Everywhere else: 8 limbs of 32 bits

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

- Each limb holds nine decimal digits as one binary number below 10<sup>9</sup>, most significant limb first. A word of the other storage is two of these limbs.
- This storage is used on every other platform, and on any platform when the program is built with the tag `numeric_portable`.

### In both

- **NaN** is the NaN flag alone, every other bit zero.
- **Overflow** has every digit at 9. The digits of an overflow carry no information beyond which side of the range it left.
- **Inexact** alone means truncated (`~`): the true value cut short at the 36th decimal place. With **approximate** as well it is `~~`. Approximate is never set without inexact.
- The zero value of the struct is the number zero. An exact zero never has the sign flag.

Words and limbs are stored in the byte order of the machine, so the bytes in memory are not portable. The binary encoding below is.

## Binary encoding

`AppendBinary` and `MarshalBinary` write 32 bytes: the 8 limbs of the second layout above, each most significant byte first, whichever storage the program was built with. It is the same on every platform. `UnmarshalBinary` checks the length and every field, and never panics on corrupt input.

## Conversions

- `FromN192`, `FromN128`, `N192()` and `N128()` convert to and from the narrower decimal types.
- `I128()`, `U128()`, `I256()` and `U256()` give the whole part as a wide integer of package [`i128`](../i128), [`u128`](../u128), [`i256`](../i256) or [`u256`](../u256), cut toward zero, and whether it fitted. `FromI128` and the rest go the other way.
- `Int64()`, `Int()` and `Float64()` convert to the built-in types.
- Text, JSON and `fmt` are built in. [`encoding/nsql/sqln256`](../encoding/nsql) adapts the type to `database/sql`, and [`encoding/nproto`](../encoding/nproto) to protocol buffers.

## Examples and reference

Every function and method has a runnable example in [`example_test.go`](example_test.go), which `go test` checks. The reference is at [pkg.go.dev](https://pkg.go.dev/github.com/nehemming/numeric/n256).
