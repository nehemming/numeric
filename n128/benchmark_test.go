package n128_test

import (
	"testing"

	"github.com/nehemming/numeric/n128"
)

// The benchmarks use ordinary amounts: a price, a quantity and a rate.
var (
	benchA, _ = n128.FromString("19456.123456")
	benchB, _ = n128.FromString("3.75")
	benchSink n128.Numeric
	benchText []byte
)

func BenchmarkAdd(b *testing.B) {
	for b.Loop() {
		benchSink = benchA.Add(benchB)
	}
}

func BenchmarkSub(b *testing.B) {
	for b.Loop() {
		benchSink = benchA.Sub(benchB)
	}
}

func BenchmarkMul(b *testing.B) {
	for b.Loop() {
		benchSink = benchA.Mul(benchB)
	}
}

func BenchmarkDiv(b *testing.B) {
	for b.Loop() {
		benchSink = benchA.Div(benchB)
	}
}

func BenchmarkCmp(b *testing.B) {
	n := 0
	for b.Loop() {
		n += benchA.Cmp(benchB)
	}
	_ = n
}

func BenchmarkRound(b *testing.B) {
	for b.Loop() {
		benchSink = benchA.Round(2, n128.RoundHalfEven)
	}
}

func BenchmarkFromString(b *testing.B) {
	for b.Loop() {
		benchSink, _ = n128.FromString("19456.123456")
	}
}

func BenchmarkAppendText(b *testing.B) {
	buf := make([]byte, 0, 64)
	for b.Loop() {
		benchText, _ = benchA.AppendText(buf[:0])
	}
}

func BenchmarkSum(b *testing.B) {
	vals := []n128.Numeric{benchA, benchB, benchA, benchB, benchA, benchB, benchA, benchB}
	for b.Loop() {
		benchSink = n128.Sum(vals...)
	}
}
