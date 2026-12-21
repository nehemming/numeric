package i128_test

import (
	"fmt"

	"github.com/nehemming/numeric/i128"
	"github.com/nehemming/numeric/u128"
)

// What is particular to a signed type.

// One past the largest value is out of range, and wraps to the smallest.
func ExampleMaxValue() {
	sum, ok := i128.MaxValue().Add(i128.One())
	fmt.Println(ok, sum == i128.MinValue())
	// Output: false true
}

// The smallest value has no negation in range.
func ExampleMinValue() {
	_, ok := i128.MinValue().Neg()
	_, fits := i128.MinValue().Abs()
	fmt.Println(i128.MinValue().IsNegative(), ok, fits)
	// Output: true false false
}

func ExampleInt_Neg() {
	x, ok := i128.MustFromString("5").Neg()
	fmt.Println(x, ok)
	// Output: -5 true
}

func ExampleInt_WrappingNeg() {
	fmt.Println(i128.MustFromString("-5").WrappingNeg(), i128.MinValue().WrappingNeg() == i128.MinValue())
	// Output: 5 true
}

func ExampleInt_Abs() {
	x, ok := i128.MustFromString("-5").Abs()
	fmt.Println(x, ok)
	// Output: 5 true
}

func ExampleInt_IsNegative() {
	fmt.Println(i128.MustFromString("-5").IsNegative(), i128.Zero().IsNegative())
	// Output: true false
}

func ExampleInt_Not() {
	fmt.Println(i128.Zero().Not(), i128.MustFromString("5").Not())
	// Output: -1 -6
}

// Division truncates toward zero and the remainder has the sign of the
// dividend, as Go's own integers divide.
func ExampleInt_DivRem_negative() {
	q, r, ok := i128.MustFromString("-17").DivRem(i128.MustFromString("5"))
	fmt.Println(q, r, ok)
	// Output: -3 -2 true
}

// A right shift keeps the sign.
func ExampleInt_Rsh_negative() {
	fmt.Println(i128.MustFromString("-17").Rsh(2))
	// Output: -5
}

func ExampleInt_Sign_negative() {
	fmt.Println(i128.MustFromString("-17").Sign())
	// Output: -1
}

// To and from the unsigned type of the same size.
func ExampleFromU128() {
	x, ok := i128.FromU128(u128.FromUint64(42))
	_, fits := i128.FromU128(u128.MaxValue())
	fmt.Println(x, ok, fits)
	// Output: 42 true false
}

func ExampleInt_U128() {
	v, ok := i128.MustFromString("42").U128()
	_, fits := i128.MustFromString("-1").U128()
	fmt.Println(v, ok, fits)
	// Output: 42 true false
}
