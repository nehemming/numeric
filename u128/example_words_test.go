package u128_test

import (
	"fmt"

	"github.com/nehemming/numeric/u128"
)

func ExampleFromWords() {
	fmt.Println(u128.FromWords(1, 0)) // 2^64
	// Output: 18446744073709551616
}

func ExampleUInt_Words() {
	hi, lo := u128.MustFromString("18446744073709551617").Words()
	fmt.Println(hi, lo)
	// Output: 1 1
}
