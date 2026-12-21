package i256_test

import (
	"fmt"

	"github.com/nehemming/numeric/i128"
	"github.com/nehemming/numeric/i256"
)

// Widening is always exact.
func ExampleFromI128() {
	fmt.Println(i256.FromI128(i128.MinValue()))
	// Output: -170141183460469231731687303715884105728
}

// Narrowing says whether the value fitted.
func ExampleInt_I128() {
	v, ok := i256.MustFromString("-42").I128()
	_, fits := i256.MaxValue().I128()
	fmt.Println(v, ok, fits)
	// Output: -42 true false
}
