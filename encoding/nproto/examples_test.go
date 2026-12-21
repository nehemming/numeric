package nproto_test

import (
	"errors"
	"fmt"

	"github.com/nehemming/numeric"
	"github.com/nehemming/numeric/encoding/nproto"
	"google.golang.org/genproto/googleapis/type/decimal"
	"google.golang.org/protobuf/proto"
)

// A value goes into a binary message, over the wire and back, with nothing
// lost.
func ExampleNew() {
	price, _ := numeric.Parse("101.25")

	wire, _ := proto.Marshal(nproto.New(price))

	var msg nproto.Numeric
	_ = proto.Unmarshal(wire, &msg)
	back, err := msg.AsNumeric()

	fmt.Println(len(wire), "bytes on the wire")
	fmt.Println(back, err)
	// Output:
	// 34 bytes on the wire
	// 101.25 <nil>
}

// The binary form keeps the marks of a value that is not an ordinary number,
// so a nil error from AsNumeric does not mean the value is one.
func ExampleNumeric_AsNumeric() {
	third := numeric.FromInt(1).Div(numeric.FromInt(3))

	back, err := nproto.New(third).AsNumeric()

	fmt.Println(back, err)
	fmt.Println("exact:", back.IsExact())
	// Output:
	// ~0.333333333333333333333333333333333333 <nil>
	// exact: false
}

// A message field that was never set is nil, and reads as zero.
func ExampleNumeric_AsNumeric_absent() {
	var absent *nproto.Numeric

	n, err := absent.AsNumeric()

	fmt.Println(n, err)
	// Output:
	// 0 <nil>
}

// Set refills a message that is sent again and again, without allocating.
func ExampleNumeric_Set() {
	var msg nproto.Numeric
	for _, price := range []int64{100, 101, 102} {
		msg.Set(numeric.FromInt(price))
		n, _ := msg.AsNumeric()
		fmt.Println(n)
	}
	// Output:
	// 100
	// 101
	// 102
}

// Numeric24 is the 24-byte type. A field can later be widened to Numeric:
// the wider reader accepts what the narrower writer sent.
func ExampleNew24() {
	wire, _ := proto.Marshal(nproto.New24(numeric.Numeric24FromInt(42)))

	var wide nproto.Numeric
	_ = proto.Unmarshal(wire, &wide)
	n, err := wide.AsNumeric()

	fmt.Println(len(wire), "bytes on the wire")
	fmt.Println(n, err)
	// Output:
	// 26 bytes on the wire
	// 42 <nil>
}

// google.type.Decimal holds the number as text any language can read.
func ExampleNewDecimal() {
	price, _ := numeric.Parse("-1234.50")

	d, err := nproto.NewDecimal(price)

	fmt.Printf("%q %v\n", d.GetValue(), err)
	// Output:
	// "-1234.5" <nil>
}

// A Decimal can only say a plain number, so a value that is not one is
// refused.
func ExampleNewDecimal_notExact() {
	third := numeric.FromInt(1).Div(numeric.FromInt(3))

	d, err := nproto.NewDecimal(third)

	fmt.Println(d == nil, errors.Is(err, numeric.ErrNotExact))
	// Output:
	// true true
}

// FromDecimal accepts every form of text a Decimal allows, and only a value
// the type holds exactly.
func ExampleFromDecimal() {
	for _, text := range []string{"2.5", "+2.5E+8", ".5", "", "1e-40", "12,5"} {
		n, err := nproto.FromDecimal(&decimal.Decimal{Value: text})
		switch {
		case errors.Is(err, numeric.ErrNotExact):
			fmt.Printf("%-10q not held exactly\n", text)
		case err != nil:
			fmt.Printf("%-10q not a number\n", text)
		default:
			fmt.Printf("%-10q %s\n", text, n)
		}
	}
	// Output:
	// "2.5"      2.5
	// "+2.5E+8"  250000000
	// ".5"       0.5
	// ""         0
	// "1e-40"    not held exactly
	// "12,5"     not a number
}

// FromDecimal24 reads into the narrower type, whose whole part has 18 digits.
func ExampleFromDecimal24() {
	_, err := nproto.FromDecimal24(&decimal.Decimal{Value: "1e18"})
	fmt.Println(errors.Is(err, numeric.ErrNotExact))

	n, err := nproto.FromDecimal24(&decimal.Decimal{Value: "1e17"})
	fmt.Println(n, err)
	// Output:
	// true
	// 100000000000000000 <nil>
}
