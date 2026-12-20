package numeric

import (
	"encoding"
	"fmt"
	"io"
	"testing"
)

// These tests pin the allocation behaviour the package promises: everything
// except the methods that must return a new string or slice runs without
// touching the heap.

// Sinks stop the compiler from discarding the work under test.
var (
	allocBool  bool
	allocInt   int
	allocInt64 int64
	allocFloat float64
	allocBytes = make([]byte, 0, 256)
)

type allocCase struct {
	name string
	max  float64
	fn   func()
}

func runAllocs(t *testing.T, cases []allocCase) {
	t.Helper()
	for _, c := range cases {
		if got := testing.AllocsPerRun(200, c.fn); got > c.max {
			t.Errorf("%s: %v allocations per run, want at most %v", c.name, got, c.max)
		}
	}
}

type appender interface {
	encoding.TextAppender
	encoding.BinaryAppender
	AppendFixed([]byte, int) []byte
	IsInteger() bool
	IsNegative() bool
	IsPositive() bool
	IsUnderOverNaN() bool
	Int() int64
}

func testAllocs[T interface {
	num[T]
	appender
	fmt.Formatter
	comparable
}, P numPtr[T]](t *testing.T, k kind[T], parseBytes func([]byte) (T, error), sum func(...T) T) {
	if SkipAllocationTests() {
		t.Skip("allocation counts are not meaningful under coverage or the race detector")
	}
	var (
		a     = k.must(t, "123456789.123456789")
		b     = k.must(t, "-0.000000000987654321")
		wide  = k.must(t, k.sub("MAX"))
		tiny  = k.must(t, "0.000000000000000000000000000000000001")
		third = k.fromInt(1).Div(k.fromInt(3))
		step  = k.must(t, "0.25")
		text  = "-123456789012345678.123456789012345678901234567890123456"
		raw   = []byte(text)
		short = []byte("42.5")
		quote = []byte(`"42.5"`)
		bin   = make([]byte, 0, 64)
		vals  = []T{a, b, wide, tiny}
		sink  T
		ptr   = P(&sink)
		err   error

		// Formatting takes its operand as an interface. A pointer is boxed
		// without copying the value to the heap.
		boxed = []any{&wide, &a}
	)
	bin, _ = a.AppendBinary(bin)

	runAllocs(t, []allocCase{
		{"Add", 0, func() { sink = a.Add(b) }},
		{"Add overflow", 0, func() { sink = wide.Add(wide) }},
		{"Sub", 0, func() { sink = a.Sub(b) }},
		{"Mul", 0, func() { sink = a.Mul(b) }},
		{"Mul wide", 0, func() { sink = wide.Mul(tiny) }},
		{"Mul overflow", 0, func() { sink = wide.Mul(wide) }},
		{"Div", 0, func() { sink = a.Div(b) }},
		{"Div wide", 0, func() { sink = wide.Div(third) }},
		{"Div by zero", 0, func() { sink = a.Div(k.fromInt(0)) }},
		{"DivRem", 0, func() { sink, _ = a.DivRem(b) }},
		{"Mod", 0, func() { sink = wide.Mod(a) }},
		{"Neg", 0, func() { sink = a.Neg() }},
		{"Abs", 0, func() { sink = b.Abs() }},
		{"Round", 0, func() { sink = third.Round(7, RoundHalfEven) }},
		{"Round negative places", 0, func() { sink = a.Round(-3, RoundAway) }},
		{"Quantize", 0, func() { sink = a.Quantize(step, RoundHalfUp) }},
		{"Sum", 0, func() { sink = sum(vals...) }},
		{"Avg", 0, func() { sink = k.avg(vals...) }},
		{"Pow exact", 0, func() { sink = step.Pow(5) }},
		{"Pow inexact", 0, func() { sink = a.Pow(7) }},
		{"Pow reciprocal", 0, func() { sink = a.Pow(-3) }},
		{"Pow tiny", 0, func() { sink = tiny.Pow(-1) }},
		{"Cmp", 0, func() { allocInt = a.Cmp(b) }},
		{"IsEqual", 0, func() { allocBool = a.IsEqual(b) }},
		{"Sign", 0, func() { allocInt = a.Sign() }},
		{"IsZero", 0, func() { allocBool = a.IsZero() }},
		{"IsInteger", 0, func() { allocBool = a.IsInteger() }},
		{"predicates", 0, func() { allocBool = a.IsNegative() || a.IsPositive() || a.IsNaN() || a.IsUnderOverNaN() || a.IsExact() }},
		{"Int", 0, func() { allocInt64 = a.Int() }},
		{"Int64", 0, func() { allocInt64, _ = a.Int64() }},
		{"Float64", 0, func() { allocFloat = a.Float64() }},
		{"Float64 wide", 0, func() { allocFloat = wide.Float64() }},
		{"fromInt", 0, func() { sink = k.fromInt(-1234567890123) }},
		{"fromFloat", 0, func() { sink = k.fromFloat(1234.5678) }},
		{"parse string", 0, func() { sink, err = k.parse(text) }},
		{"parse bytes", 0, func() { sink, err = parseBytes(raw) }},
		{"AppendText", 0, func() { allocBytes, err = wide.AppendText(allocBytes[:0]) }},
		{"AppendFixed", 0, func() { allocBytes = third.AppendFixed(allocBytes[:0], 8) }},
		{"AppendBinary", 0, func() { allocBytes, err = a.AppendBinary(allocBytes[:0]) }},
		{"UnmarshalText", 0, func() { err = ptr.UnmarshalText(short) }},
		{"UnmarshalJSON", 0, func() { err = ptr.UnmarshalJSON(quote) }},
		{"UnmarshalBinary", 0, func() { err = ptr.UnmarshalBinary(bin) }},
		{"Fprintf %v", 0, func() { _, _ = fmt.Fprintf(io.Discard, "%v", boxed[0]) }},
		{"Fprintf %.2f", 0, func() { _, _ = fmt.Fprintf(io.Discard, "%12.2f", boxed[1]) }},
		{"Fprintf %d", 0, func() { _, _ = fmt.Fprintf(io.Discard, "%d", boxed[1]) }},

		// These return a new string or slice, which is their one allocation.
		{"String", 1, func() { allocInt = len(wide.String()) }},
		{"StringFixed", 1, func() { allocInt = len(a.StringFixed(2)) }},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestZeroAllocations(t *testing.T) {
	t.Run("Numeric24", func(t *testing.T) { testAllocs(t, kind24, Numeric24FromBytes, Numeric24Sum) })
	t.Run("Numeric", func(t *testing.T) { testAllocs(t, kind32, FromBytes, Sum) })
}

// TestSmallStringsDoNotAllocate covers the common small results the runtime
// or the package can return without building a string.
func TestSmallStringsDoNotAllocate(t *testing.T) {
	if SkipAllocationTests() {
		t.Skip("allocation counts are not meaningful under coverage or the race detector")
	}
	zero, nan := Numeric24Zero, Numeric24NaN()
	runAllocs(t, []allocCase{
		{"zero", 0, func() { allocInt = len(zero.String()) }},
		{"NaN", 0, func() { allocInt = len(nan.String()) }},
	})
}
