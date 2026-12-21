# n128

Package `n128` is a signed decimal fixed-point number of 128 bits: **18 digits before the decimal point and 18 after it**, in 16 bytes with no pointers.

```go
import "github.com/nehemming/numeric/n128"

price := n128.MustFromString("19.99")
total := price.Mul(n128.FromInt(3)) // 59.97
```

| | |
|---|---|
| Type | `n128.Numeric` |
| Size | 16 bytes |
| Largest value | 999999999999999999.999999999999999999 |
| Smallest step | 10<sup>-18</sup> |
| Allocations | none, except the methods that return a new string or byte slice; each has an `Append` form that allocates nothing |

Half the size of `n256`: two machine words. Eighteen decimal places are more than any fiat currency settles in, and as many as an 18-decimal token has, so it suits currency amounts and balances held in whole tokens. It does not hold an 18-decimal token's balance counted in its smallest unit once that passes 10<sup>18</sup> units, which is one token; use `n256` or an integer type for those.

This package stands on its own. Every numeric type of the module has a package like it, with the same names in each, and the parent package [`numeric`](..) gathers them in one place. See [Choosing a type](../README.md#choosing-a-type) for the others.

## Using it under your own name

Every package of the module calls its type `Numeric` and has the same functions: `FromString`, `Parse`, `FromInt`, `Sum`, `Zero` and the rest. Import the one you want under a name of your own and the choice of type is one line of your program:

```go
import dec "github.com/nehemming/numeric/n128"

type Amount = dec.Numeric

func total(lines []Amount) Amount { return dec.Sum(lines...) }
```

To move to another type later, such as [`n192`](../n192), change the import path. Nothing else in the program has to change unless it relied on the range or the number of decimal places.

## What a result tells you

Arithmetic is exact wherever the result fits. Where it does not, the value carries a mark, which `String` writes in front of the digits.

| Written | Meaning | Test |
|---|---|---|
| `1.23` | the true result | `IsExact()` |
| `~1.23` | the true result cut short at the 18th decimal place | `IsTruncated()` |
| `~~1.23` | close to the true result, with no bound on how close | `IsApproximate()` |
| `<999…` | beyond the range | `HasOverflow()` |
| `NaN` | not a number, as for `x / 0` | `IsNaN()` |

```go
third := n128.FromInt(1).Div(n128.FromInt(3)) // ~0.333…, truncated
third.Round(4, n128.RoundHalfEven)            // 0.3333, exact: certain whatever was cut off

back := third.Mul(n128.FromInt(3))            // ~~0.999…, only close to 1
back.Round(8, n128.RoundHalfEven)             // ~~1
back.Round(8, n128.RoundHalfEven).AsExact()   // 1: AsExact takes the mark off
```

- `Round(places, mode)` brings a value to a number of decimal places, `Quantize(step, mode)` to a multiple of any step, and `RoundSignificant(digits, mode)` to a number of significant digits.
- `Precision()` is the number of significant digits a value has and `Scale()` the number of decimal places it uses.
- `IsUnderOverNaN()` tests for every mark at once, which is the usual check before storing a result.

The [parent README](../README.md#inexact-results-overflow-and-nan) has the full rules.

## Memory layout

A `Numeric` is two 64-bit words, 16 bytes, with no pointers. The layout is the same on every platform.

```
          bit 63     bit 62    bit 61       bit 60   bits 59 … 0
word 0  | negative | NaN     | 0          | 0      | whole part, 0 … 999,999,999,999,999,999 |
word 1  | overflow | inexact | approximate| 0      | decimals,   0 … 999,999,999,999,999,999 |
```

- **Word 0** holds the 18 digits before the decimal point as one binary number below 10<sup>18</sup>.
- **Word 1** holds the 18 digits after it, the same way: `0.5` is 500,000,000,000,000,000.
- The value is `word0 + word1 / 10^18`, negative if the sign bit is set. Sign and magnitude are separate; this is not two's complement.
- **NaN** is the NaN bit alone, every other bit zero.
- **Overflow** has both numbers at 999,999,999,999,999,999. The digits of an overflow carry no information beyond which side of the range it left.
- **Inexact** alone means truncated (`~`): the true value cut short at the 18th decimal place. With **approximate** as well it is `~~`. Approximate is never set without inexact.
- The zero value of the struct is the number zero. An exact zero never has the sign bit.

Each word is stored in the byte order of the machine, so the bytes in memory are not portable. The binary encoding below is.

Arithmetic is done by widening to the 36-decimal layout of [`n192`](../n192), running the operation there, and cutting the result at the 18th place. That gives exactly the result and the marks that arithmetic at 18 places would give, at a cost of between half a nanosecond and two nanoseconds per operation over `n192`.

## Binary encoding

`AppendBinary` and `MarshalBinary` write 16 bytes: word 0 then word 1 of the layout above, each most significant byte first. It is the same on every platform. `UnmarshalBinary` checks the length and every field, and never panics on corrupt input.

## Conversions

- `n192.FromN128`, `n256.FromN128` and the `N128()` method of each wider type convert to and from them.
- `I128()`, `U128()`, `I256()` and `U256()` give the whole part as a wide integer of package [`i128`](../i128), [`u128`](../u128), [`i256`](../i256) or [`u256`](../u256), cut toward zero, and whether it fitted. `FromI128` and the rest go the other way.
- `Int64()`, `Int()` and `Float64()` convert to the built-in types.
- Text, JSON and `fmt` are built in. [`encoding/nsql/sqln128`](../encoding/nsql) adapts the type to `database/sql`, and [`encoding/nproto`](../encoding/nproto) to protocol buffers.

## Examples and reference

Every function and method has a runnable example in [`example_test.go`](example_test.go), which `go test` checks. The reference is at [pkg.go.dev](https://pkg.go.dev/github.com/nehemming/numeric/n128).
