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

[These benchmarks](benchmark_test.go) use `123.456` and `-654.321`, parsed before timing starts. Each cell shows **ns/op and heap allocations/op**, using the median of three 250 ms runs.

| Operation | shopspring/decimal | N192 | N256 |
|---|---:|---:|---:|
| Add | 18.01 / 2 | 2.59 / 0 | 2.97 / 0 |
| Subtract | 20.56 / 2 | 2.43 / 0 | 2.35 / 0 |
| Multiply | 20.76 / 2 | 4.93 / 0 | 4.59 / 0 |
| Divide, default settings | 132.90 / 12 | 24.26 / 0 | 22.67 / 0 |
| `DivRound(b, 36)` | 150.20 / 12 | — | — |

The division rows measure different policies. For a repeating quotient, [shopspring/decimal's `Div`](https://pkg.go.dev/github.com/shopspring/decimal@v1.4.0#Decimal.Div) rounds to 16 places by default. `DivRound(b, 36)` requests 36 places. Numeric truncates toward zero at 36 places and records the loss. The tests above use the remainder to check truncation independently of either rounding policy.

```sh
go test -run '^$' -bench '^BenchmarkArithmeticOps$/.*/.*/^123[.]456_' -benchmem -benchtime 250ms -count 3
go test -run '^$' -bench . -benchmem
```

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
