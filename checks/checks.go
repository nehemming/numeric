// Package checks holds differential tests and benchmarks that compare
// [github.com/nehemming/numeric] with [github.com/shopspring/decimal].
//
// It is a separate module so that the numeric package itself has no
// dependencies. Shopspring's arbitrary-precision arithmetic is the reference:
// every numeric result must equal the reference result truncated toward zero
// at 36 decimal places, be marked inexact exactly when that truncation lost
// digits, and be an overflow exactly when the reference is out of range.
package checks
