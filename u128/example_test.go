package u128_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"

	"github.com/nehemming/numeric/u128"
)

// A token balance in its smallest unit: more than a uint64 holds.
func Example() {
	wei := u128.MustFromString("1000000000000000000") // one token of 18 decimals
	balance, ok := wei.Mul(u128.FromUint64(250))
	fmt.Println(balance, ok)

	_, ok = u128.MaxValue().Add(u128.One()) // out of range, and says so
	_, _, divided := balance.DivRem(u128.Zero())
	fmt.Println(ok, divided)
	// Output:
	// 250000000000000000000 true
	// false false
}

// Importing the package under a name of the program's own keeps the choice
// of type in one line: change the import and nothing else.
func Example_alias() {
	// import wide "github.com/nehemming/numeric/u128"
	type Amount = u128.UInt

	var total Amount
	total, _ = total.Add(u128.FromUint64(12))
	fmt.Println(total)
	// Output: 12
}

func ExampleZero() {
	var x u128.UInt
	fmt.Println(u128.Zero(), x == u128.Zero())
	// Output: 0 true
}

func ExampleOne() {
	fmt.Println(u128.One())
	// Output: 1
}

func ExampleFromUint64() {
	fmt.Println(u128.FromUint64(18446744073709551615))
	// Output: 18446744073709551615
}

func ExampleFromInt64() {
	x, ok := u128.FromInt64(42)
	fmt.Println(x, ok)
	// Output: 42 true
}

func ExampleFromBig() {
	x, ok := u128.FromBig(new(big.Int).Lsh(big.NewInt(1), 100))
	_, fits := u128.FromBig(new(big.Int).Lsh(big.NewInt(1), 300))
	fmt.Println(x, ok, fits)
	// Output: 1267650600228229401496703205376 true false
}

func ExampleFromFloat64() {
	x, ok := u128.FromFloat64(1e20)
	_, nan := u128.FromFloat64(1e300)
	fmt.Println(x, ok, nan)
	// Output: 100000000000000000000 true false
}

func ExampleFromString() {
	for _, s := range []string{"12345678901234567890123", "+7", "1.5", ""} {
		x, err := u128.FromString(s)
		fmt.Println(x, err != nil)
	}
	// Output:
	// 12345678901234567890123 false
	// 7 false
	// 0 true
	// 0 true
}

func ExampleFromBytes() {
	x, err := u128.FromBytes([]byte("42"))
	fmt.Println(x, err)
	// Output: 42 <nil>
}

func ExampleParse() {
	_, err := u128.Parse("12x")
	fmt.Println(errors.Is(err, u128.ErrInvalidCharacter))
	// Output: true
}

func ExampleParseBytes() {
	x, err := u128.ParseBytes([]byte("7"))
	fmt.Println(x, err)
	// Output: 7 <nil>
}

func ExampleMustFromString() {
	supply := u128.MustFromString("21000000000000000000000000") // panics on bad text: for constants
	fmt.Println(supply)
	// Output: 21000000000000000000000000
}

func ExampleSum() {
	total, ok := u128.Sum(u128.FromUint64(1), u128.FromUint64(2), u128.FromUint64(3))
	fmt.Println(total, ok)
	// Output: 6 true
}

func ExampleUInt_Big() {
	fmt.Println(u128.MustFromString("123456789012345678901234567890").Big())
	// Output: 123456789012345678901234567890
}

// Arithmetic returns the result and whether it is the true one.
func ExampleUInt_Add() {
	sum, ok := u128.FromUint64(2).Add(u128.FromUint64(3))
	fmt.Println(sum, ok)
	// Output: 5 true
}

func ExampleUInt_WrappingAdd() {
	fmt.Println(u128.FromUint64(2).WrappingAdd(u128.FromUint64(3)))
	// Output: 5
}

func ExampleUInt_Sub() {
	diff, ok := u128.FromUint64(5).Sub(u128.FromUint64(3))
	fmt.Println(diff, ok)
	// Output: 2 true
}

func ExampleUInt_WrappingSub() {
	fmt.Println(u128.FromUint64(5).WrappingSub(u128.FromUint64(3)))
	// Output: 2
}

func ExampleUInt_Mul() {
	product, ok := u128.FromUint64(1 << 40).Mul(u128.FromUint64(1 << 40))
	_, fits := u128.MaxValue().Mul(u128.FromUint64(2))
	fmt.Println(product, ok, fits)
	// Output: 1208925819614629174706176 true false
}

func ExampleUInt_WrappingMul() {
	fmt.Println(u128.FromUint64(6).WrappingMul(u128.FromUint64(7)))
	// Output: 42
}

func ExampleUInt_DivRem() {
	q, r, ok := u128.FromUint64(17).DivRem(u128.FromUint64(5))
	fmt.Println(q, r, ok)
	// Output: 3 2 true
}

// Division by zero does not panic. It gives zero, and false.
func ExampleUInt_Div() {
	q, ok := u128.FromUint64(17).Div(u128.FromUint64(5))
	z, divided := u128.FromUint64(17).Div(u128.Zero())
	fmt.Println(q, ok, z, divided)
	// Output: 3 true 0 false
}

func ExampleUInt_Mod() {
	r, ok := u128.FromUint64(17).Mod(u128.FromUint64(5))
	fmt.Println(r, ok)
	// Output: 2 true
}

func ExampleUInt_Pow() {
	p, ok := u128.FromUint64(10).Pow(30)
	_, fits := u128.FromUint64(10).Pow(100)
	fmt.Println(p, ok, fits)
	// Output: 1000000000000000000000000000000 true false
}

func ExampleUInt_And() {
	fmt.Println(u128.FromUint64(0b1100).And(u128.FromUint64(0b1010)))
	// Output: 8
}

func ExampleUInt_Or() {
	fmt.Println(u128.FromUint64(0b1100).Or(u128.FromUint64(0b1010)))
	// Output: 14
}

func ExampleUInt_Xor() {
	fmt.Println(u128.FromUint64(0b1100).Xor(u128.FromUint64(0b1010)))
	// Output: 6
}

func ExampleUInt_Lsh() {
	fmt.Println(u128.One().Lsh(100))
	// Output: 1267650600228229401496703205376
}

func ExampleUInt_Rsh() {
	fmt.Println(u128.One().Lsh(100).Rsh(98))
	// Output: 4
}

func ExampleUInt_Bit() {
	x := u128.FromUint64(0b101)
	fmt.Println(x.Bit(0), x.Bit(1), x.Bit(2))
	// Output: 1 0 1
}

func ExampleUInt_BitLen() {
	fmt.Println(u128.Zero().BitLen(), u128.FromUint64(255).BitLen(), u128.One().Lsh(100).BitLen())
	// Output: 0 8 101
}

func ExampleUInt_TrailingZeros() {
	fmt.Println(u128.FromUint64(8).TrailingZeros(), u128.One().Lsh(100).TrailingZeros())
	// Output: 3 100
}

func ExampleUInt_Cmp() {
	a, b := u128.FromUint64(1), u128.FromUint64(2)
	fmt.Println(a.Cmp(b), b.Cmp(a), a.Cmp(u128.One()))
	// Output: -1 1 0
}

func ExampleUInt_IsEqual() {
	fmt.Println(u128.FromUint64(2).IsEqual(u128.MustFromString("2")))
	// Output: true
}

func ExampleUInt_IsLessThan() {
	fmt.Println(u128.FromUint64(1).IsLessThan(u128.FromUint64(2)))
	// Output: true
}

func ExampleUInt_IsLessThanEqual() {
	fmt.Println(u128.FromUint64(2).IsLessThanEqual(u128.FromUint64(2)))
	// Output: true
}

func ExampleUInt_IsGreaterThan() {
	fmt.Println(u128.FromUint64(1).IsGreaterThan(u128.FromUint64(2)))
	// Output: false
}

func ExampleUInt_IsGreaterEqual() {
	fmt.Println(u128.FromUint64(2).IsGreaterEqual(u128.FromUint64(2)))
	// Output: true
}

func ExampleUInt_Min() {
	fmt.Println(u128.FromUint64(1).Min(u128.FromUint64(2)))
	// Output: 1
}

func ExampleUInt_Max() {
	fmt.Println(u128.FromUint64(1).Max(u128.FromUint64(2)))
	// Output: 2
}

func ExampleUInt_IsZero() {
	fmt.Println(u128.Zero().IsZero(), u128.One().IsZero())
	// Output: true false
}

func ExampleUInt_Sign() {
	fmt.Println(u128.Zero().Sign(), u128.One().Sign())
	// Output: 0 1
}

func ExampleUInt_IsPositive() {
	fmt.Println(u128.Zero().IsPositive(), u128.One().IsPositive())
	// Output: false true
}

func ExampleUInt_Int64() {
	v, ok := u128.FromUint64(42).Int64()
	_, fits := u128.One().Lsh(100).Int64()
	fmt.Println(v, ok, fits)
	// Output: 42 true false
}

func ExampleUInt_Uint64() {
	v, ok := u128.FromUint64(42).Uint64()
	_, fits := u128.One().Lsh(100).Uint64()
	fmt.Println(v, ok, fits)
	// Output: 42 true false
}

func ExampleUInt_Float64() {
	fmt.Println(u128.One().Lsh(100).Float64())
	// Output: 1.2676506002282294e+30
}

func ExampleUInt_String() {
	fmt.Println(u128.One().Lsh(100).String())
	// Output: 1267650600228229401496703205376
}

// AppendText writes into a buffer of the caller's, and does not allocate
// when it has room.
func ExampleUInt_AppendText() {
	buf := []byte("supply=")
	buf, _ = u128.FromUint64(21_000_000).AppendText(buf)
	fmt.Println(string(buf))
	// Output: supply=21000000
}

func ExampleUInt_MarshalText() {
	b, err := u128.FromUint64(42).MarshalText()
	fmt.Println(string(b), err)
	// Output: 42 <nil>
}

func ExampleUInt_UnmarshalText() {
	var x u128.UInt
	err := x.UnmarshalText([]byte("42"))
	fmt.Println(x, err)
	// Output: 42 <nil>
}

// JSON carries a value as a string, so no reader can lose digits by taking
// it for a float.
func ExampleUInt_MarshalJSON() {
	type account struct {
		Balance u128.UInt `json:"balance"`
	}
	b, err := json.Marshal(account{u128.One().Lsh(100)})
	fmt.Println(string(b), err)
	// Output: {"balance":"1267650600228229401496703205376"} <nil>
}

func ExampleUInt_UnmarshalJSON() {
	var a struct{ Balance, Nonce u128.UInt }
	err := json.Unmarshal([]byte(`{"Balance":"1267650600228229401496703205376","Nonce":7}`), &a)
	fmt.Println(a.Balance, a.Nonce, err)
	// Output: 1267650600228229401496703205376 7 <nil>
}

// The binary form is the number itself, most significant byte first.
func ExampleUInt_MarshalBinary() {
	b, _ := u128.FromUint64(258).MarshalBinary()
	fmt.Println(len(b) == u128.Size, b[len(b)-1])
	// Output: true 2
}

func ExampleUInt_AppendBinary() {
	b, _ := u128.FromUint64(258).AppendBinary(make([]byte, 0, 32))
	var back u128.UInt
	fmt.Println(back.UnmarshalBinary(b), back)
	// Output: <nil> 258
}

func ExampleUInt_UnmarshalBinary() {
	var x u128.UInt
	err := x.UnmarshalBinary([]byte{1, 2, 3})
	fmt.Println(errors.Is(err, u128.ErrInvalidBinary), x)
	// Output: true 0
}

func ExampleUInt_Format() {
	x := u128.FromUint64(255)
	fmt.Printf("%v|%d|%x|%#X|%8d|%-8d|%08d|%q\n", x, x, x, x, x, x, x, x)
	// Output: 255|255|ff|0XFF|     255|255     |00000255|"255"
}
