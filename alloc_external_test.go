package numeric_test

import (
	"fmt"
	"io"
	"testing"

	"github.com/nehemming/numeric"
)

// The allocation tests inside the package cannot see everything. When an
// exported function is inlined into a caller in another package, the compiler
// decides afresh whether its locals escape, and can reach a different answer
// from the one it reached inside the package. These tests call the public API
// the way a user does, from outside.

var (
	extText  = "-123456789012345678.123456789012345678901234567890123456"
	extBytes = []byte(extText)
	extJSON  = []byte(`"42.5"`)
	extFloat = 1234.5678
	extInt   = int64(-1234567890123)
	extBuf   = make([]byte, 0, 256)
	extBool  bool
	extI     int
	extI64   int64
	extF     float64
	errSink  error
)

type extCase struct {
	name string
	max  float64
	fn   func()
}

func extRun(t *testing.T, cases []extCase) {
	t.Helper()
	if numeric.SkipAllocationTests() {
		t.Skip("allocation counts are not meaningful under coverage or the race detector")
	}
	for _, c := range cases {
		if got := testing.AllocsPerRun(200, c.fn); got > c.max {
			t.Errorf("%s: %v allocations per run, want at most %v", c.name, got, c.max)
		}
	}
}

func TestZeroAllocationsFromOutsideN192(t *testing.T) {
	var (
		a    = numeric.N192MustFromString("123456789.123456789")
		b    = numeric.N192MustFromString("-0.000000000987654321")
		step = numeric.N192MustFromString("0.25")
		n    numeric.N192
		bin  = make([]byte, 0, 32)
	)
	bin, _ = a.AppendBinary(bin)
	vals := []numeric.N192{a, b, step}

	extRun(t, []extCase{
		{"N192FromString", 0, func() { n, errSink = numeric.N192FromString(extText) }},
		{"N192FromBytes", 0, func() { n, errSink = numeric.N192FromBytes(extBytes) }},
		{"N192MustFromString", 0, func() { n = numeric.N192MustFromString(extText) }},
		{"N192FromInt", 0, func() { n = numeric.N192FromInt(extInt) }},
		{"N192FromFloat64", 0, func() { n = numeric.N192FromFloat64(extFloat) }},
		{"One", 0, func() { n = numeric.N192One(true) }},
		{"NaN", 0, func() { n = numeric.N192NaN() }},
		{"Parse", 0, func() { n, errSink = numeric.N192Parse(extText) }},
		{"ParseBytes", 0, func() { n, errSink = numeric.N192ParseBytes(extBytes) }},
		{"Sum", 0, func() { n = numeric.N192Sum(vals...) }},
		{"Avg", 0, func() { n = numeric.N192Avg(vals...) }},
		{"N192ValidateIntRange", 0, func() { errSink = numeric.N192ValidateIntRange(extInt) }},
		{"N192ValidateFloatRange", 0, func() { errSink = numeric.N192ValidateFloatRange(extFloat) }},
		{"Add", 0, func() { n = a.Add(b) }},
		{"Sub", 0, func() { n = a.Sub(b) }},
		{"Mul", 0, func() { n = a.Mul(b) }},
		{"Div", 0, func() { n = a.Div(b) }},
		{"DivRem", 0, func() { n, _ = a.DivRem(b) }},
		{"Mod", 0, func() { n = a.Mod(step) }},
		{"Neg", 0, func() { n = a.Neg() }},
		{"Abs", 0, func() { n = b.Abs() }},
		{"Round", 0, func() { n = a.Round(3, numeric.RoundHalfEven) }},
		{"Truncate", 0, func() { n = a.Truncate(3) }},
		{"Floor", 0, func() { n = a.Floor() }},
		{"Ceil", 0, func() { n = a.Ceil() }},
		{"Quantize", 0, func() { n = a.Quantize(step, numeric.RoundHalfUp) }},
		{"Pow", 0, func() { n = a.Pow(7) }},
		{"Pow negative", 0, func() { n = b.Pow(-2) }},
		{"Cmp", 0, func() { extI = a.Cmp(b) }},
		{"IsEqual", 0, func() { extBool = a.IsEqual(b) }},
		{"ordering", 0, func() {
			extBool = a.IsLessThan(b) || a.IsLessThanEqual(b) || a.IsGreaterThan(b) || a.IsGreaterEqual(b)
		}},
		{"Min", 0, func() { n = a.Min(b) }},
		{"Max", 0, func() { n = a.Max(b) }},
		{"Sign", 0, func() { extI = a.Sign() }},
		{"predicates", 0, func() {
			extBool = a.IsZero() || a.IsNegative() || a.IsPositive() || a.IsInteger() || a.IsNaN() ||
				a.HasOverflow() || a.HasUnderflow() || a.IsUnderOverNaN() || a.IsExact()
		}},
		{"Int", 0, func() { extI64 = a.Int() }},
		{"Int64", 0, func() { extI64, extBool = a.Int64() }},
		{"Float64", 0, func() { extF = a.Float64() }},
		{"Numeric", 0, func() { extBool = numeric.FromN192(a).IsZero() }},
		{"AppendText", 0, func() { extBuf, errSink = a.AppendText(extBuf[:0]) }},
		{"AppendFixed", 0, func() { extBuf = a.AppendFixed(extBuf[:0], 2) }},
		{"AppendBinary", 0, func() { extBuf, errSink = a.AppendBinary(extBuf[:0]) }},
		{"UnmarshalText", 0, func() { errSink = n.UnmarshalText(extBytes) }},
		{"UnmarshalJSON", 0, func() { errSink = n.UnmarshalJSON(extJSON) }},
		{"UnmarshalBinary", 0, func() { errSink = n.UnmarshalBinary(bin) }},
		{"Fprintf", 0, func() { _, _ = fmt.Fprintf(io.Discard, "%v %.2f %d", &a, &a, &a) }},

		// Each of these returns a new string or slice: one allocation.
		{"String", 1, func() { extI = len(a.String()) }},
		{"StringFixed", 1, func() { extI = len(a.StringFixed(2)) }},
		{"MarshalText", 1, func() { extBuf2, _ := a.MarshalText(); extI = len(extBuf2) }},
		{"MarshalJSON", 1, func() { extBuf2, _ := a.MarshalJSON(); extI = len(extBuf2) }},
		{"MarshalBinary", 1, func() { extBuf2, _ := a.MarshalBinary(); extI = len(extBuf2) }},
	})
	_ = n
}

func TestZeroAllocationsFromOutside(t *testing.T) {
	var (
		a    = numeric.MustFromString("123456789012345678901234567.123456789")
		b    = numeric.MustFromString("-0.000000000987654321")
		step = numeric.MustFromString("0.25")
		n    numeric.Numeric
		bin  = make([]byte, 0, 32)
	)
	bin, _ = a.AppendBinary(bin)
	vals := []numeric.Numeric{a, b, step}

	extRun(t, []extCase{
		{"FromString", 0, func() { n, errSink = numeric.FromString(extText) }},
		{"FromBytes", 0, func() { n, errSink = numeric.FromBytes(extBytes) }},
		{"MustFromString", 0, func() { n = numeric.MustFromString(extText) }},
		{"FromInt", 0, func() { n = numeric.FromInt(extInt) }},
		{"FromFloat64", 0, func() { n = numeric.FromFloat64(extFloat) }},
		{"One", 0, func() { n = numeric.One(true) }},
		{"NaN", 0, func() { n = numeric.NaN() }},
		{"Parse", 0, func() { n, errSink = numeric.Parse(extText) }},
		{"ParseBytes", 0, func() { n, errSink = numeric.ParseBytes(extBytes) }},
		{"Sum", 0, func() { n = numeric.Sum(vals...) }},
		{"Avg", 0, func() { n = numeric.Avg(vals...) }},
		{"ValidateIntRange", 0, func() { errSink = numeric.ValidateIntRange(extInt) }},
		{"ValidateFloatRange", 0, func() { errSink = numeric.ValidateFloatRange(extFloat) }},
		{"Add", 0, func() { n = a.Add(b) }},
		{"Sub", 0, func() { n = a.Sub(b) }},
		{"Mul", 0, func() { n = a.Mul(b) }},
		{"Div", 0, func() { n = a.Div(b) }},
		{"DivRem", 0, func() { n, _ = a.DivRem(b) }},
		{"Mod", 0, func() { n = a.Mod(step) }},
		{"Neg", 0, func() { n = a.Neg() }},
		{"Abs", 0, func() { n = b.Abs() }},
		{"Round", 0, func() { n = a.Round(3, numeric.RoundHalfEven) }},
		{"Truncate", 0, func() { n = a.Truncate(3) }},
		{"Floor", 0, func() { n = a.Floor() }},
		{"Ceil", 0, func() { n = a.Ceil() }},
		{"Quantize", 0, func() { n = a.Quantize(step, numeric.RoundHalfUp) }},
		{"Pow", 0, func() { n = a.Pow(7) }},
		{"Pow negative", 0, func() { n = b.Pow(-2) }},
		{"Cmp", 0, func() { extI = a.Cmp(b) }},
		{"IsEqual", 0, func() { extBool = a.IsEqual(b) }},
		{"ordering", 0, func() {
			extBool = a.IsLessThan(b) || a.IsLessThanEqual(b) || a.IsGreaterThan(b) || a.IsGreaterEqual(b)
		}},
		{"Min", 0, func() { n = a.Min(b) }},
		{"Max", 0, func() { n = a.Max(b) }},
		{"Sign", 0, func() { extI = a.Sign() }},
		{"predicates", 0, func() {
			extBool = a.IsZero() || a.IsNegative() || a.IsPositive() || a.IsInteger() || a.IsNaN() ||
				a.HasOverflow() || a.HasUnderflow() || a.IsUnderOverNaN() || a.IsExact()
		}},
		{"Int", 0, func() { extI64 = a.Int() }},
		{"Int64", 0, func() { extI64, extBool = a.Int64() }},
		{"Float64", 0, func() { extF = a.Float64() }},
		{"N192", 0, func() { extBool = a.N192().IsZero() }},
		{"AppendText", 0, func() { extBuf, errSink = a.AppendText(extBuf[:0]) }},
		{"AppendFixed", 0, func() { extBuf = a.AppendFixed(extBuf[:0], 2) }},
		{"AppendBinary", 0, func() { extBuf, errSink = a.AppendBinary(extBuf[:0]) }},
		{"UnmarshalText", 0, func() { errSink = n.UnmarshalText(extBytes) }},
		{"UnmarshalJSON", 0, func() { errSink = n.UnmarshalJSON(extJSON) }},
		{"UnmarshalBinary", 0, func() { errSink = n.UnmarshalBinary(bin) }},
		{"Fprintf", 0, func() { _, _ = fmt.Fprintf(io.Discard, "%v %.2f %d", &a, &a, &a) }},

		{"String", 1, func() { extI = len(a.String()) }},
		{"StringFixed", 1, func() { extI = len(a.StringFixed(2)) }},
		{"MarshalText", 1, func() { extBuf2, _ := a.MarshalText(); extI = len(extBuf2) }},
		{"MarshalJSON", 1, func() { extBuf2, _ := a.MarshalJSON(); extI = len(extBuf2) }},
		{"MarshalBinary", 1, func() { extBuf2, _ := a.MarshalBinary(); extI = len(extBuf2) }},
	})
	_ = n
}

// Banding into a slice that has room allocates nothing, for either type and
// whatever order the items are in.
func TestBandDoesNotAllocate(t *testing.T) {
	type level struct{ Price, Qty numeric.Numeric }
	type level192 struct{ Price, Qty numeric.N192 }
	var (
		sorted, shuffled       [512]level
		sorted192, shuffled192 [512]level192
		out                    = make([]level, 0, 512)
		out192                 = make([]level192, 0, 512)
		tick                   = numeric.MustFromString("0.25")
		tick192                = tick.N192()
	)
	for i := range sorted {
		p := numeric.FromInt(int64(10_000 + i)).Div(numeric.FromInt(100))
		j := (i * 197) % len(sorted) // 197 and 512 share no factor: a fixed shuffle
		sorted[i] = level{p, numeric.FromInt(int64(i + 1))}
		shuffled[j] = sorted[i]
		sorted192[i] = level192{p.N192(), sorted[i].Qty.N192()}
		shuffled192[j] = sorted192[i]
	}
	price := func(l *level) *numeric.Numeric { return &l.Price }
	add := func(band, l *level) { band.Qty = band.Qty.Add(l.Qty) }
	price192 := func(l *level192) *numeric.N192 { return &l.Price }
	add192 := func(band, l *level192) { band.Qty = band.Qty.Add(l.Qty) }
	floor := func(p numeric.Numeric) numeric.Numeric { return p.Floor() }

	extRun(t, []extCase{
		{"Band sorted", 0, func() { out = numeric.Band(out[:0], sorted[:], tick, numeric.RoundFloor, price, add) }},
		{"Band shuffled", 0, func() { out = numeric.Band(out[:0], shuffled[:], tick, numeric.RoundCeiling, price, add) }},
		{"BandFunc", 0, func() { out = numeric.BandFunc(out[:0], shuffled[:], floor, price, add) }},
		{"Band N192 sorted", 0, func() {
			out192 = numeric.N192Band(out192[:0], sorted192[:], tick192, numeric.RoundFloor, price192, add192)
		}},
		{"Band N192 shuffled", 0, func() {
			out192 = numeric.N192Band(out192[:0], shuffled192[:], tick192, numeric.RoundFloor, price192, add192)
		}},
	})
	if len(out) == 0 || len(out192) != 21 {
		t.Errorf("%d and %d bands", len(out), len(out192))
	}
}
