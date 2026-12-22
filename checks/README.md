# Decimal accuracy and performance checks

This module uses [shopspring/decimal v1.4.0](https://pkg.go.dev/github.com/shopspring/decimal@v1.4.0) as an independent reference for [Numeric](../README.md). Its arbitrary-precision arithmetic lets us check which digits Numeric should retain and when it should report a loss. This separate Go module keeps the core library free of external dependencies.

Run these commands from the `checks` directory.

```sh
go test ./...
go test -run '^$' -fuzz '^FuzzAgainstShopspring$' -fuzztime 1m
```

## What the tests verify

[`TestAgainstShopspring`](checks_test.go) generates 150,000 pairs for each of `numeric.N192` and `numeric.Numeric` (N256) in a default full run. The generator favours zeros, nines and values near digit boundaries. Both types have 36 fractional places. N192 has 18 whole digits and N256 has 36.

The tests compare arithmetic on exact inputs, including integer powers, sums, averages, quotients and remainders. They also compare six rounding modes, ordering, formatting and conversions. `TestKnownValues` covers regressions and `TestFloatConversion` checks selected finite `float64` inputs. [The fuzz target](fuzz_test.go) checks additional text inputs within its size and exponent limits.

### How results are compared

1. Compute the reference result using shopspring/decimal. For division, use `QuoRem` with 36 fractional places so the remainder records any loss. Averages use the exact total divided by the count.
2. Apply the target type's range. A magnitude of at least 10<sup>18</sup> for N192 or 10<sup>36</sup> for N256 requires a signed overflow.
3. For a result below the overflow threshold, truncate toward zero at 36 places. A nonzero discarded part requires `~`, including `~0` or `~-0` if the stored magnitude is zero.
4. Compare the expected decimal text, including the mark, with `String()`. Division by zero is checked separately for NaN.

For instance, `1/8` is exactly `0.125`. For `1/3`, dividing 10<sup>36</sup> by 3 leaves remainder 1, so Numeric must return 36 threes after the point and a truncation mark.

The main module uses `math/big` to check [N128](../n128/oracle_test.go), [N384 and N512](../wide_test.go), [rounding including half-down](../internal/dec36/oracle_test.go) and [operations on marked inputs](../internal/dec36/marks_test.go). See [the mathematical model](../README.md#proof-and-limits) for the scope of the error bound.

## Benchmarks

Choose a benchmark that matches your calculation. The numbers below come from Go 1.27.2 on an Apple M4 Pro (`darwin/arm64`). Inputs, rounding policy, processor and compiler all affect the results.

### Individual operations

The next three benchmark tables show **nanoseconds per operation / heap allocations per operation**. Each figure is the median of three 250 ms runs. A dash means there is no separate measurement for that method. To reproduce the measurements, run this command in the `checks` directory.

```sh
go test -run '^$' -bench . -benchmem -benchtime 250ms -count 3
```

The [arithmetic benchmarks](benchmark_test.go) parse both inputs before timing starts. The parsing and formatting rows use the first value of each pair.

| Pair | First value | Second value |
|---|---:|---:|
| A | `123.456` | `-654.321` |
| B | `123456789012345.123456789012345678` | `0.000000987654321987654321` |

| Operation | shopspring/decimal | N192 | N256 |
|---|---:|---:|---:|
| Add, pair A | 18.57 / 2 | 2.66 / 0 | 2.95 / 0 |
| Subtract, pair A | 20.47 / 2 | 2.27 / 0 | 2.34 / 0 |
| Multiply, pair A | 20.94 / 2 | 4.91 / 0 | 4.47 / 0 |
| Divide (defaults), pair A | 132.20 / 12 | 24.02 / 0 | 22.40 / 0 |
| `DivRound(b, 36)`, pair A | 147.10 / 12 | — | — |
| Parse, first value of A | 54.46 / 3 | 21.64 / 0 | 21.06 / 0 |
| Format with `String`, first value of A | 58.44 / 4 | 27.76 / 1 | 27.80 / 1 |
| Add, pair B | 87.26 / 7 | 2.20 / 0 | 2.33 / 0 |
| Subtract, pair B | 93.19 / 7 | 2.66 / 0 | 2.98 / 0 |
| Multiply, pair B | 21.70 / 2 | 8.35 / 0 | 10.68 / 0 |
| Divide (defaults), pair B | 178.70 / 13 | 129.60 / 0 (overflow) | 133.60 / 0 |
| `DivRound(b, 36)`, pair B | 195.60 / 13 | — | — |
| Parse, first value of B | 237.70 / 5 | 74.96 / 0 | 74.87 / 0 |
| Format with `String`, first value of B | 103.40 / 5 | 29.28 / 1 | 29.86 / 1 |

**Division.** In shopspring/decimal, [`Div`](https://pkg.go.dev/github.com/shopspring/decimal@v1.4.0#Decimal.Div) rounds to 16 fractional places by default. `DivRound(b, 36)` requests 36. N192 and N256 truncate toward zero at 36 places and flag any discarded digits.

**Range and precision.** Pair B gives a quotient of about 1.25 × 10<sup>20</sup>, so the N192 timing measures how long it takes to report overflow. The product has 42 fractional places. For that calculation, shopspring/decimal keeps all 42 and Numeric retains 36 and marks the result as truncated.

### Rounding, averages and powers

| Operation | shopspring/decimal | N192 | N256 |
|---|---:|---:|---:|
| Round half-even to two places, first value of B | 296.10 / 21 | 6.29 / 0 | 6.07 / 0 |
| Average of four values | 242.00 / 20 | 43.03 / 0 | 46.07 / 0 |
| `1.05^10` | 104.20 / 12 | 51.49 / 0 | 57.98 / 0 |
| `1.05^-10` | 320.20 / 26 | 136.70 / 0 | 149.50 / 0 |
| `1.0001^365` | 1,337.00 / 30 | 958.80 / 0 | 963.50 / 0 |
| `1.000137^3650` | 86,843.00 / 34 | 1,206.00 / 0 | 1,206.00 / 0 |

For positive integer powers, shopspring/decimal keeps the full result. For negative powers, `PowInt32` rounds to 16 fractional places by default. N192 and N256 retain up to 36 fractional places in both cases. The average of the four [test values](benchmark_test.go) is exactly `2499867.28375` in all three types.

### Conversions, formatting and other operations

These [additional benchmarks](benchmark_more_test.go) use N256, the default Numeric type. Unless specified, single-value operations use `12345.6789` and two-value operations also use `987.654`. The running product measures one multiplication per step, with both results truncated to 36 fractional places at each step.

| Operation | shopspring/decimal | N256 |
|---|---:|---:|
| Compare | 38.71 / 4 | 1.87 / 0 |
| Remainder | 57.47 / 7 | 20.20 / 0 |
| Format with `StringFixed(2)` | 116.40 / 10 | 33.30 / 1 |
| Square `123.456` | 49.81 / 6 | 5.14 / 0 |
| Square `1.123456789012345678901234567` | 65.47 / 6 | 11.46 / 0 |
| Multiply a running product by `1.000001` | 101.00 / 7 | 11.49 / 0 |
| Sum eight values | 499.20 / 44 | 22.72 / 0 |
| Convert to `float64` | 133.60 / 11 | 3.00 / 0 |
| Convert `0.` followed by 36 threes to `float64` | 319.10 / 19 | 86.75 / 0 |
| Convert from `float64` | 258.70 / 2 | 45.87 / 0 |
| Convert from `int64` (`1234567890123`) | 9.61 / 2 | 1.60 / 0 |
| Encode two fields as JSON | 306.90 / 11 | 161.50 / 1 |
| Decode two fields from JSON | 296.90 / 10 | 208.50 / 0 |

### Complete calculations

[`cmd/compare`](cmd/compare) measures twelve calculations using `float64`, shopspring/decimal and `numeric.Numeric`. For numeric results it computes the absolute error against a separate `big.Rat` calculation. Formatting and comparison have no numeric error metric.

```sh
go run ./cmd/compare -benchtime 250ms -md
```

Selected results show **time per calculation**. [The measurement code](compare.go) calibrates the iteration count, uses the fastest of three runs and subtracts the measured call overhead. The command also reports allocation counts and errors. Omit `-md` for terminal output.

| Calculation | `float64` | shopspring/decimal | N256 |
|---|---:|---:|---:|
| Add 0.1 to a running total 1,000 times | 553 ns | 23.3 µs | 2.23 µs |
| Raise 1.0001 to the 365th power | 10.9 ns | 1.43 µs | 1.05 µs |
| Sum price × quantity over 1,000 levels | 803 ns | 81.8 µs | 7.23 µs |
| Volume-weighted average price over 1,000 levels | 865 ns | 140.7 µs | 9.89 µs |

Both decimal implementations give the exact running total and sum of products in these examples. For the power, shopspring/decimal retains the full result. N256 truncates it to 36 places, with an absolute error of about 2 × 10<sup>−37</sup>. The average price involves division, so the two decimal results reflect their respective division policies.

To add a regression case, include the input pair in `TestKnownValues` and run `go test ./...` in this directory.
