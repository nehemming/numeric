package u256_test

import (
	"fmt"

	"github.com/nehemming/numeric/u128"
	"github.com/nehemming/numeric/u256"
)

func ExampleFromWords() {
	fmt.Println(u256.FromWords([4]uint64{0, 0, 1, 0})) // 2^64
	// Output: 18446744073709551616
}

func ExampleUInt_Words() {
	fmt.Println(u256.MustFromString("18446744073709551617").Words())
	// Output: [0 0 1 1]
}

// Widening is always exact.
func ExampleFromU128() {
	fmt.Println(u256.FromU128(u128.MaxValue()))
	// Output: 340282366920938463463374607431768211455
}

// Narrowing says whether the value fitted.
func ExampleUInt_U128() {
	v, ok := u256.FromUint64(42).U128()
	_, fits := u256.MaxValue().U128()
	fmt.Println(v, ok, fits)
	// Output: 42 true false
}
