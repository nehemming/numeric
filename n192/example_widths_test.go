package n192_test

import (
	"fmt"

	"github.com/nehemming/numeric/n128"
	"github.com/nehemming/numeric/n192"
)

// Widening is always exact.
func ExampleFromN128() {
	fmt.Println(n192.FromN128(n128.MustFromString("101.37")))
	// Output: 101.37
}

// The 16-byte type has fewer decimal places. Those past the 18th are cut
// off, and the result is marked.
func ExampleNumeric_N128() {
	fmt.Println(n192.MustFromString("101.37").N128())
	fmt.Println(n192.MustFromString("0.1234567890123456789").N128())
	// Output:
	// 101.37
	// ~0.123456789012345678
}
