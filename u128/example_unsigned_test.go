package u128_test

import (
	"fmt"

	"github.com/nehemming/numeric/u128"
)

// What is particular to an unsigned type: there is nothing below zero.

func ExampleMaxValue() {
	_, ok := u128.MaxValue().Add(u128.One())
	fmt.Println(ok, u128.MaxValue().WrappingAdd(u128.One()))
	// Output: false 0
}

func ExampleMinValue() {
	fmt.Println(u128.MinValue())
	// Output: 0
}

// Only zero has a negation that is in range.
func ExampleUInt_Neg() {
	_, ok := u128.FromUint64(5).Neg()
	zero, fits := u128.Zero().Neg()
	fmt.Println(ok, zero, fits)
	// Output: false 0 true
}

func ExampleUInt_WrappingNeg() {
	fmt.Println(u128.One().WrappingNeg() == u128.MaxValue())
	// Output: true
}

func ExampleUInt_Abs() {
	x, ok := u128.FromUint64(5).Abs()
	fmt.Println(x, ok)
	// Output: 5 true
}

func ExampleUInt_IsNegative() {
	fmt.Println(u128.MaxValue().IsNegative())
	// Output: false
}

func ExampleUInt_Not() {
	fmt.Println(u128.Zero().Not() == u128.MaxValue())
	// Output: true
}

// FormatSigned is Format for a magnitude with a sign held elsewhere, and a
// type name for %#v. The signed types print through it.
func ExampleUInt_FormatSigned() {
	fmt.Printf("%6d|\n", negative{u128.FromUint64(42)})
	// Output: -42|
}

type negative struct{ magnitude u128.UInt }

func (n negative) Format(f fmt.State, verb rune) {
	n.magnitude.FormatSigned(f, verb, true, "negative")
}
