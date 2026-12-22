package n384_test

import (
	"fmt"

	"github.com/nehemming/numeric/n192"
	"github.com/nehemming/numeric/n384"
)

func ExampleFromN192() {
	x := n192.MustFromString("1e-30")
	y := n192.MustFromString("1e-12")
	product := n384.FromN192(x).Mul(n384.FromN192(y))
	fmt.Println(product, product.IsExact())

	result := product.Div(n384.FromN192(y)).N192()
	fmt.Println(result == x)
	// Output:
	// 0.000000000000000000000000000000000000000001 true
	// true
}
