package n256_test

import (
	"fmt"

	"github.com/nehemming/numeric/n128"
	"github.com/nehemming/numeric/n192"
	"github.com/nehemming/numeric/n256"
)

// Widening is always exact.
func ExampleFromN192() {
	fmt.Println(n256.FromN192(n192.MustFromString("101.37")))
	// Output: 101.37
}

func ExampleFromN128() {
	fmt.Println(n256.FromN128(n128.MustFromString("101.37")))
	// Output: 101.37
}

// Narrowing says when the value does not fit: a whole part of more than 18
// digits is an overflow.
func ExampleNumeric_N192() {
	fmt.Println(n256.MustFromString("101.37").N192())
	fmt.Println(n256.MustFromString("1e18").N192().HasOverflow())
	// Output:
	// 101.37
	// true
}

// The 16-byte type also has fewer decimal places. Those past the 18th are
// cut off, and the result is marked.
func ExampleNumeric_N128() {
	fmt.Println(n256.MustFromString("101.37").N128())
	fmt.Println(n256.MustFromString("0.1234567890123456789").N128())
	// Output:
	// 101.37
	// ~0.123456789012345678
}
