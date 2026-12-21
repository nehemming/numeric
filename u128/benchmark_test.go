package u128_test

import (
	"testing"

	xint "github.com/nehemming/numeric/u128"
)

// The benchmarks keep their operands and results in package variables, so
// that the compiler can neither fold an operation away nor drop its result.
var (
	benchA   = xint.MustFromString("123456789012345678901234567890")
	benchB   = xint.MustFromString("987654321098765432")
	benchC   = xint.MustFromString("12345678901234567890123")
	benchInt xint.UInt
	benchOK  bool
	benchBuf = make([]byte, 0, 128)
	benchTxt = "123456789012345678901234567890"
)

func BenchmarkAdd(b *testing.B) {
	for b.Loop() {
		benchInt, benchOK = benchA.Add(benchB)
	}
}

func BenchmarkSub(b *testing.B) {
	for b.Loop() {
		benchInt, benchOK = benchA.Sub(benchB)
	}
}

func BenchmarkMul(b *testing.B) {
	for b.Loop() {
		benchInt, benchOK = benchB.Mul(benchB)
	}
}

func BenchmarkDivByOneWord(b *testing.B) {
	for b.Loop() {
		benchInt, benchOK = benchA.Div(benchB)
	}
}

func BenchmarkDivByTwoWords(b *testing.B) {
	for b.Loop() {
		benchInt, benchOK = benchA.Div(benchC)
	}
}

func BenchmarkCmp(b *testing.B) {
	var c int
	for b.Loop() {
		c += benchA.Cmp(benchB)
	}
	benchOK = c > 0
}

func BenchmarkAppendText(b *testing.B) {
	for b.Loop() {
		benchBuf, _ = benchA.AppendText(benchBuf[:0])
	}
}

func BenchmarkFromString(b *testing.B) {
	for b.Loop() {
		benchInt, _ = xint.FromString(benchTxt)
	}
}

func BenchmarkAppendBinary(b *testing.B) {
	for b.Loop() {
		benchBuf, _ = benchA.AppendBinary(benchBuf[:0])
	}
}
