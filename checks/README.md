# Comparison with shopspring/decimal

This module checks [numeric](https://github.com/nehemming/numeric) against
[shopspring/decimal](https://github.com/shopspring/decimal) and benchmarks the
two side by side. It is a separate module so that `numeric` itself has no
dependencies.

Shopspring's decimal is widely used, mature and arbitrary-precision, which
makes it a good reference. `numeric` trades the unbounded range for fixed-size
values that never allocate. If you need more than 36 digits either side of the
decimal point (18 before it for `N192` and `N128`), use shopspring.

## What is checked

Every `numeric` result must equal the shopspring result truncated toward zero
at 36 decimal places, be marked inexact (`~`) exactly when that truncation
lost digits, and be an overflow (`<`) exactly when the shopspring result is
out of range. The comparison is exact, not approximate.

| Test | Covers |
|---|---|
| `TestAgainstShopspring` | 150,000 generated pairs per type: add, subtract, multiply, divide, `DivRem`, `Mod`, negate, absolute value, floor, ceiling, compare, sign, six rounding modes at a random precision, truncate, `StringFixed`, `Int64`, `Float64`, `Sum`, `Avg` and `Pow` |
| `TestKnownValues` | the inputs that exposed bugs in earlier versions |
| `TestFloatConversion` | both libraries choose the same decimal for a `float64` |
| `FuzzAgainstShopspring` | the same comparison on arbitrary text |

Both `Numeric` and `N192` are tested. Shopspring has no half-down
rounding mode, and nothing like the overflow and inexact marks; half-down
rounding, and every rule about marked values, is covered by the `math/big`
tests in the main module.

```bash
go test ./...
```

```bash
go test -run '^$' -fuzz FuzzAgainstShopspring -fuzztime 1m
```

## Side by side with float64

```bash
go run ./cmd/compare
```

prints the same calculations done three ways, with `float64`, with
shopspring's `Decimal` and with `numeric.Numeric`: the time each takes, what
it allocates, and how far its answer is from the true one, which is worked
out separately with exact rationals. It is a measurement and not a test.
`float64` is there because nothing is faster, and the table shows what that
speed costs: a rounding that goes the wrong way, a price level put in the
wrong band.

`-benchtime 1s` runs each measurement for longer and gives steadier figures;
`-md` writes a Markdown table. The same figures are available to a program
from `checks.Measure`.

Go 1.27, Apple M4 Pro, one second per measurement:

| calculation | float64 | decimal | numeric | numeric vs decimal | numeric vs float64 | error: float64 | decimal | numeric |
|---|--:|--:|--:|--:|--:|--:|--:|--:|
| add: 0.1 + 0.2 | <0.3 ns | 20.7 ns, 2 allocs | 1.5 ns | 14.2x faster | over 4.8x slower | 4e-17 | exact | exact |
| running total: 0.1 added 1,000 times | 487 ns | 20.5 µs, 2003 allocs | 1698 ns | 12.1x faster | 3.5x slower | 1e-12 | exact | exact |
| multiply: 1234.5678 x 0.000123 | <0.3 ns | 20.8 ns, 2 allocs | 6.6 ns | 3.1x faster | over 22.1x slower | 2e-17 | exact | exact |
| divide: 1 / 3 | <0.3 ns | 108 ns, 10 allocs | 15.0 ns | 7.2x faster | over 50.1x slower | 2e-17 | 3e-17 | 3e-37 |
| round 1.005 to cents, half up | <0.3 ns | 35.3 ns, 3 allocs | 5.0 ns | 7.0x faster | over 16.7x slower | 1e-02 | exact | exact |
| compound: 1.0001 ^ 365 | 10.3 ns | 1331 ns, 30 allocs | 980 ns | 1.4x faster | 94.9x slower | 1e-14 | exact | 2e-37 |
| notional of 1,000 levels: sum of price x qty | 721 ns | 76.9 µs, 7896 allocs | 9103 ns | 8.4x faster | 12.6x slower | 1e-10 | exact | exact |
| VWAP of 1,000 levels | 785 ns | 133.0 µs, 13804 allocs | 11.3 µs | 11.8x faster | 14.4x slower | 3e-14 | 2e-18 | 8e-37 |
| band 1,000 levels to a tick of 0.1 | 853 ns | 227.4 µs, 18508 allocs | 14.6 µs | 15.5x faster | 17.1x slower | 1e+01 | exact | exact |
| parse "12345.6789" | 17.7 ns | 46.3 ns, 3 allocs | 25.6 ns | 1.8x faster | 1.4x slower | 8e-13 | exact | exact |
| format 12345.6789 as text | 32.3 ns, 1 allocs | 62.7 ns, 4 allocs | 24.4 ns, 1 allocs | 2.6x faster | 1.3x faster | - | - | - |
| compare: a < b | <0.3 ns | 2.4 ns | 1.2 ns | 1.9x faster | over 4.1x slower | - | - | - |

numeric is faster than decimal in 12 of 12 calculations. Of the 10 with a numeric answer, float64 is exact in 0, decimal in 8 and numeric in 7; numeric's inexact answers are the true value cut at 36 decimal places and are marked as such.

Times are for one calculation; allocations are heap allocations for one calculation. error is the distance of the answer from the true one, worked out with exact rationals. decimal is github.com/shopspring/decimal, which divides to 16 decimal places by default. Measured with go1.27.2 darwin/arm64, 12 CPUs.

## Benchmarks

```bash
go test -run '^$' -bench . -benchmem
```

Go 1.27, Apple M4 Pro, `darwin/arm64`. Times are nanoseconds per operation.
`numeric` makes no allocations in any of these except where the table gives a count
so: `String` and `StringFixed` return a new string, and `json.Marshal`
allocates the document it returns.

| Operation | Inputs | shopspring ns | shopspring allocs | `Numeric` ns | `N192` ns | `Numeric` speed-up |
|---|---|--:|--:|--:|--:|--:|
| add | `1`, `2` | 20.5 | 2 | 2.35 | 2.23 | 8.7x |
| add | `123.456`, `-654.321` | 18.2 | 2 | 2.97 | 2.57 | 6.1x |
| add | `9999999.9999999999`, `-9999999.9999999999` | 17.7 | 2 | 1.98 | 1.98 | 9.0x |
| add | `0.0000000001`, `0.0000000002` | 20.3 | 2 | 2.34 | 2.23 | 8.7x |
| add | `123456789012345.123456789012345678`, `0.000000987654321987654321` | 87.5 | 7 | 2.35 | 2.23 | 37.2x |
| sub | `1`, `2` | 17.8 | 2 | 2.96 | 3.39 | 6.0x |
| sub | `123.456`, `-654.321` | 20.2 | 2 | 2.37 | 2.23 | 8.6x |
| sub | `9999999.9999999999`, `-9999999.9999999999` | 20.4 | 2 | 2.37 | 2.23 | 8.6x |
| sub | `0.0000000001`, `0.0000000002` | 17.6 | 2 | 2.97 | 3.30 | 5.9x |
| sub | `123456789012345.123456789012345678`, `0.000000987654321987654321` | 86.4 | 7 | 2.97 | 3.39 | 29.1x |
| mul | `1`, `2` | 20.1 | 2 | 7.33 | 4.96 | 2.7x |
| mul | `123.456`, `-654.321` | 20.3 | 2 | 7.33 | 4.97 | 2.8x |
| mul | `9999999.9999999999`, `-9999999.9999999999` | 20.0 | 2 | 7.34 | 4.97 | 2.7x |
| mul | `0.0000000001`, `0.0000000002` | 20.1 | 2 | 7.33 | 4.96 | 2.7x |
| mul | `123456789012345.123456789012345678`, `0.000000987654321987654321` | 21.5 | 2 | 10.9 | 8.40 | 2.0x |
| div | `1`, `2` | 89.3 | 7 | 14.8 | 15.2 | 6.0x |
| div | `123.456`, `-654.321` | 131 | 12 | 22.4 | 24.5 | 5.8x |
| div | `9999999.9999999999`, `-9999999.9999999999` | 111 | 9 | 55.6 | 52.1 | 2.0x |
| div | `0.0000000001`, `0.0000000002` | 89.2 | 7 | 16.8 | 17.7 | 5.3x |
| div | `123456789012345.123456789012345678`, `0.000000987654321987654321` | 176 | 13 | 134 | 130 | 1.3x |
| div36 | `1`, `2` | 117 | 7 | 14.8 | 15.2 | 7.9x |
| div36 | `123.456`, `-654.321` | 155 | 12 | 22.4 | 24.5 | 6.9x |
| div36 | `9999999.9999999999`, `-9999999.9999999999` | 128 | 9 | 55.6 | 52.1 | 2.3x |
| div36 | `0.0000000001`, `0.0000000002` | 110 | 7 | 16.8 | 17.7 | 6.5x |
| div36 | `123456789012345.123456789012345678`, `0.000000987654321987654321` | 196 | 13 | 134 | 130 | 1.5x |
| parse | `123.456` | 52.0 | 3 | 19.5 | 20.4 | 2.7x |
| parse | `123456789012345.123456789012345678` | 232 | 5 | 68.8 | 69.3 | 3.4x |
| String | `123.456` | 58.1 | 4 | 26.8 (1 alloc) | 26.4 (1 alloc) | 2.2x |
| String | `123456789012345.123456789012345678` | 103 | 5 | 28.2 (1 alloc) | 28.4 (1 alloc) | 3.7x |
| StringFixed(2) | `12345.6789` | 117 | 10 | 32.4 (1 alloc) |  | 3.6x |
| round, banker's, 2 places | `123456789012345.123456789012345678` | 297 | 21 | 5.27 | 5.68 | 56.4x |
| compare | `12345.6789`, `987.654` | 38.5 | 4 | 1.73 |  | 22.2x |
| mod | `12345.6789`, `987.654` | 57.0 | 7 | 20.1 |  | 2.8x |
| square | `123.456` | 47.1 | 6 | 7.83 |  | 6.0x |
| square | `1.123456789012345678901234567` | 60.3 | 6 | 11.4 |  | 5.3x |
| multiply, chain of 8 | `1.000001` | 101 | 7 | 11.6 |  | 8.7x |
| sum of 8 | mixed | 494 | 44 | 23.2 |  | 21.2x |
| mean of 4 | mixed | 238 | 20 | 47.3 | 44.3 | 5.0x |
| power | `1.05` to the 10th | 105 | 12 | 61.4 | 52.5 | 1.7x |
| power | `1.05` to the -10th | 320 | 26 | 147 | 131 | 2.2x |
| power | `1.0001` to the 365th | 1,320 | 30 | 955 | 1000 | 1.4x |
| power | `1.000137` to the 3650th | 83,037 | 34 | 1,247 | 1,288 | 66.6x |
| to float64 | `12345.6789` | 133 | 11 | 2.56 |  | 51.8x |
| to float64 | 36 decimal places | 321 | 19 | 87.9 |  | 3.7x |
| from float64 | `12345.6789` | 263 | 2 | 46.7 |  | 5.6x |
| from int64 |  | 9.32 | 2 | 1.60 |  | 5.8x |
| JSON marshal, struct of two |  | 294 | 11 | 158 (1 alloc) |  | 1.9x |
| JSON unmarshal, struct of two |  | 273 | 10 | 201 |  | 1.4x |

Shopspring's `Div` produces 16 decimal places by default. `div36` asks it for
the 36 places that `numeric` always produces, which is the like-for-like
comparison.

`prompts.txt` holds prompts for turning raw `go test -bench` output into
tables like the ones above.

## Contributing

More cases are welcome, especially inputs that a real system has got wrong.
Add them to `TestKnownValues`.
