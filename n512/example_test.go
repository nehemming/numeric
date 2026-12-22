package n512_test

import (
	"fmt"

	"github.com/nehemming/numeric/n256"
	"github.com/nehemming/numeric/n512"
)

func ExampleFromN256() {
	x := n256.MustFromString("1e25")
	y := n256.MustFromString("1e15")
	divisor := n256.MustFromString("1e30")

	product := n512.FromN256(x).Mul(n512.FromN256(y))
	result := product.Div(n512.FromN256(divisor)).Round(2, n512.RoundHalfEven).N256()
	fmt.Println(result, result.IsExact())
	// Output:
	// 10000000000 true
}
