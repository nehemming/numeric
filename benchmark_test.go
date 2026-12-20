package numeric

import (
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"fmt"
	"io"
	"testing"
)

// Run with:
//
//	go test -run '^$' -bench . -benchmem
//
// BenchmarkNumeric holds the core operations on the default type, and
// BenchmarkPow covers both types. The BenchmarkNumeric24 functions are the
// full set on the compact type, which is the layout the package began with
// and so the one its earlier timings can be compared against.
//
// Every benchmark stores its result in a package-level sink so the compiler
// cannot discard the work being measured.

var (
	sinkN   Numeric24
	sinkW   Numeric
	sinkB   bool
	sinkI   int
	sinkI64 int64
	sinkF   float64
	sinkS   string
	sinkBuf []byte
	errSink error
)

var (
	a    = Numeric24MustFromString("12345.6789")
	b    = Numeric24MustFromString("987.654")
	c    = Numeric24MustFromString("12345.6")
	d    = Numeric24MustFromString("1.2")
	wide = Numeric24MustFromString("123456789012345678.123456789012345678901234567890123456")
	tiny = Numeric24MustFromString("0.000000000000000000000000000987654321")

	aw   = a.Numeric()
	bw   = b.Numeric()
	bigw = MustFromString("123456789012345678901234567890123456.123456789012345678901234567890123456")
	smlw = tiny.Numeric()
)

func BenchmarkNumeric24FromString(bm *testing.B) {
	for bm.Loop() {
		sinkN, errSink = Numeric24FromString("12345.6789")
	}
}

func BenchmarkNumeric24FromStringLong(bm *testing.B) {
	for bm.Loop() {
		sinkN, errSink = Numeric24FromString("123456789012345678.123456789012345678901234567890123456")
	}
}

func BenchmarkNumeric24FromBytes(bm *testing.B) {
	in := []byte("12345.6789")
	for bm.Loop() {
		sinkN, errSink = Numeric24FromBytes(in)
	}
}

func BenchmarkNumeric24FromInt(bm *testing.B) {
	for bm.Loop() {
		sinkN = Numeric24FromInt(1234567890123)
	}
}

func BenchmarkNumeric24FromFloat64(bm *testing.B) {
	for bm.Loop() {
		sinkN = Numeric24FromFloat64(12345.6789)
	}
}

func BenchmarkNumeric24Add(bm *testing.B) {
	for bm.Loop() {
		sinkN = a.Add(b)
	}
}

func BenchmarkNumeric24Sub(bm *testing.B) {
	for bm.Loop() {
		sinkN = a.Sub(b)
	}
}

func BenchmarkNumeric24Mul(bm *testing.B) {
	for bm.Loop() {
		sinkN = a.Mul(b)
	}
}

func BenchmarkNumeric24MulFull(bm *testing.B) {
	for bm.Loop() {
		sinkN = tiny.Mul(wide)
	}
}

func BenchmarkNumeric24DivSimpler(bm *testing.B) {
	for bm.Loop() {
		sinkN = c.Div(d)
	}
}

func BenchmarkNumeric24Div(bm *testing.B) {
	for bm.Loop() {
		sinkN = a.Div(b)
	}
}

func BenchmarkNumeric24DivFull(bm *testing.B) {
	for bm.Loop() {
		sinkN = wide.Div(a)
	}
}

func BenchmarkNumeric24DivRem(bm *testing.B) {
	for bm.Loop() {
		sinkN, _ = a.DivRem(b)
	}
}

func BenchmarkNumeric24Mod(bm *testing.B) {
	for bm.Loop() {
		sinkN = a.Mod(b)
	}
}

func BenchmarkNumeric24Round(bm *testing.B) {
	for bm.Loop() {
		sinkN = a.Round(2, RoundHalfUp)
	}
}

func BenchmarkNumeric24Quantize(bm *testing.B) {
	tick := Numeric24MustFromString("0.25")
	for bm.Loop() {
		sinkN = a.Quantize(tick, RoundHalfEven)
	}
}

func BenchmarkNumeric24Abs(bm *testing.B) {
	for bm.Loop() {
		sinkN = a.Abs()
	}
}

func BenchmarkNumeric24Neg(bm *testing.B) {
	for bm.Loop() {
		sinkN = a.Neg()
	}
}

func BenchmarkNumeric24IsZero(bm *testing.B) {
	for bm.Loop() {
		sinkB = a.IsZero()
	}
}

func BenchmarkNumeric24IsEqual(bm *testing.B) {
	for bm.Loop() {
		sinkB = a.IsEqual(b)
	}
}

func BenchmarkNumeric24Cmp(bm *testing.B) {
	for bm.Loop() {
		sinkI = a.Cmp(b)
	}
}

func BenchmarkNumeric24Sum(bm *testing.B) {
	for bm.Loop() {
		sinkN = Numeric24Sum(a, b, c, d)
	}
}

func BenchmarkNumeric24Avg(bm *testing.B) {
	for bm.Loop() {
		sinkN = Numeric24Avg(a, b, c, d)
	}
}

// BenchmarkPow covers the cases a caller meets: a small exact power, compound
// growth over many periods (never exact), a reciprocal, and a wide value.
func BenchmarkPow(bm *testing.B) {
	for _, tc := range []struct {
		name string
		base string
		exp  int
	}{
		{"square", "123.456", 2},
		{"exact10", "1.05", 10},
		{"growth365", "1.0001", 365},
		{"growth3650", "1.000137", 3650},
		{"reciprocal", "1.05", -10},
		{"wide", "123456789.123456789", 2},
		// The powers above with a small exponent are all exact. These two
		// are not: the last product has to be truncated.
		{"squareInexact", "1.234567890123456789012345678", 2},
		{"cubeInexact", "1.234567890123456789012345678", 3},
	} {
		x := Numeric24MustFromString(tc.base)
		x32 := x.Numeric()
		bm.Run("Numeric24/"+tc.name, func(bm *testing.B) {
			for bm.Loop() {
				sinkN = x.Pow(tc.exp)
			}
		})
		bm.Run("Numeric/"+tc.name, func(bm *testing.B) {
			for bm.Loop() {
				sinkW = x32.Pow(tc.exp)
			}
		})
	}
}

func BenchmarkNumeric24Float64(bm *testing.B) {
	for bm.Loop() {
		sinkF = a.Float64()
	}
}

func BenchmarkNumeric24Float64Integer(bm *testing.B) {
	n := Numeric24FromInt(1234567890123)
	for bm.Loop() {
		sinkF = n.Float64()
	}
}

func BenchmarkNumeric24Int(bm *testing.B) {
	for bm.Loop() {
		sinkI64 = a.Int()
	}
}

func BenchmarkNumeric24String(bm *testing.B) {
	for bm.Loop() {
		sinkS = a.String()
	}
}

func BenchmarkNumeric24StringLong(bm *testing.B) {
	for bm.Loop() {
		sinkS = wide.String()
	}
}

func BenchmarkNumeric24AppendText(bm *testing.B) {
	buf := make([]byte, 0, 128)
	for bm.Loop() {
		sinkBuf, _ = a.AppendText(buf[:0])
	}
}

func BenchmarkNumeric24AppendFixed(bm *testing.B) {
	buf := make([]byte, 0, 128)
	for bm.Loop() {
		sinkBuf = a.AppendFixed(buf[:0], 2)
	}
}

func BenchmarkNumeric24MarshalText(bm *testing.B) {
	for bm.Loop() {
		sinkBuf, _ = a.MarshalText()
	}
}

func BenchmarkNumeric24UnmarshalText(bm *testing.B) {
	text, _ := a.MarshalText()
	var x Numeric24
	for bm.Loop() {
		errSink = x.UnmarshalText(text)
	}
}

func BenchmarkNumeric24MarshalJSON(bm *testing.B) {
	for bm.Loop() {
		sinkBuf, _ = a.MarshalJSON()
	}
}

func BenchmarkNumeric24UnmarshalJSON(bm *testing.B) {
	data, _ := a.MarshalJSON()
	var x Numeric24
	for bm.Loop() {
		errSink = x.UnmarshalJSON(data)
	}
}

func BenchmarkNumeric24AppendBinary(bm *testing.B) {
	buf := make([]byte, 0, 64)
	for bm.Loop() {
		sinkBuf, _ = a.AppendBinary(buf[:0])
	}
}

func BenchmarkNumeric24UnmarshalBinary(bm *testing.B) {
	data, _ := a.MarshalBinary()
	var x Numeric24
	for bm.Loop() {
		errSink = x.UnmarshalBinary(data)
	}
}

// BenchmarkFormat measures the Formatter itself. The value is boxed once,
// outside the loop: boxing is a cost of fmt's variadic interface that no
// implementation of Format can avoid.
func BenchmarkNumeric24Format(bm *testing.B) {
	for _, format := range []string{"%v", "%d", "%.2f", "%10.2f", "%g"} {
		bm.Run(format, func(bm *testing.B) {
			var boxed any = a
			for bm.Loop() {
				_, _ = fmt.Fprintf(io.Discard, format, boxed)
			}
		})
	}
}

func BenchmarkNumeric(bm *testing.B) {
	bm.Run("FromString", func(bm *testing.B) {
		for bm.Loop() {
			sinkW, errSink = FromString("12345.6789")
		}
	})
	bm.Run("Add", func(bm *testing.B) {
		for bm.Loop() {
			sinkW = aw.Add(bw)
		}
	})
	bm.Run("Sub", func(bm *testing.B) {
		for bm.Loop() {
			sinkW = aw.Sub(bw)
		}
	})
	bm.Run("Mul", func(bm *testing.B) {
		for bm.Loop() {
			sinkW = aw.Mul(bw)
		}
	})
	bm.Run("MulFull", func(bm *testing.B) {
		for bm.Loop() {
			sinkW = smlw.Mul(bigw)
		}
	})
	bm.Run("Div", func(bm *testing.B) {
		for bm.Loop() {
			sinkW = aw.Div(bw)
		}
	})
	bm.Run("DivFull", func(bm *testing.B) {
		for bm.Loop() {
			sinkW = bigw.Div(aw)
		}
	})
	bm.Run("Round", func(bm *testing.B) {
		for bm.Loop() {
			sinkW = aw.Round(2, RoundHalfUp)
		}
	})
	bm.Run("Cmp", func(bm *testing.B) {
		for bm.Loop() {
			sinkI = aw.Cmp(bw)
		}
	})
	bm.Run("String", func(bm *testing.B) {
		for bm.Loop() {
			sinkS = aw.String()
		}
	})
	bm.Run("AppendText", func(bm *testing.B) {
		buf := make([]byte, 0, 128)
		for bm.Loop() {
			sinkBuf, _ = aw.AppendText(buf[:0])
		}
	})
	bm.Run("Float64", func(bm *testing.B) {
		for bm.Loop() {
			sinkF = aw.Float64()
		}
	})
	bm.Run("DivRem", func(bm *testing.B) {
		for bm.Loop() {
			sinkW, _ = aw.DivRem(bw)
		}
	})
	bm.Run("Quantize", func(bm *testing.B) {
		tick := MustFromString("0.25")
		for bm.Loop() {
			sinkW = aw.Quantize(tick, RoundHalfEven)
		}
	})
	bm.Run("Sum", func(bm *testing.B) {
		for bm.Loop() {
			sinkW = Sum(aw, bw, smlw, aw)
		}
	})
	bm.Run("Avg", func(bm *testing.B) {
		for bm.Loop() {
			sinkW = Avg(aw, bw, smlw, aw)
		}
	})
	bm.Run("StringLong", func(bm *testing.B) {
		for bm.Loop() {
			sinkS = bigw.String()
		}
	})
	bm.Run("MarshalJSON", func(bm *testing.B) {
		for bm.Loop() {
			sinkBuf, errSink = aw.MarshalJSON()
		}
	})
	bm.Run("Format", func(bm *testing.B) {
		for bm.Loop() {
			_, _ = fmt.Fprintf(io.Discard, "%.2f", &aw)
		}
	})
	bm.Run("Widen", func(bm *testing.B) {
		for bm.Loop() {
			sinkW = a.Numeric()
		}
	})
	bm.Run("Narrow", func(bm *testing.B) {
		for bm.Loop() {
			sinkN = aw.Numeric24()
		}
	})
}

// BenchmarkArithmeticOps keeps the names used by the README table and by the
// side-by-side comparison in the checks module.
func BenchmarkArithmeticOps(bm *testing.B) {
	inputs := []struct{ a, b string }{
		{"1", "2"},
		{"123.456", "-654.321"},
		{"9999999.9999999999", "-9999999.9999999999"},
		{"0.0000000001", "0.0000000002"},
		{"100", "0"},
	}
	ops := []struct {
		name string
		op   func(a, b Numeric24) Numeric24
	}{
		{"add", Numeric24.Add},
		{"sub", Numeric24.Sub},
		{"mul", Numeric24.Mul},
		{"div", Numeric24.Div},
	}
	for _, in := range inputs {
		x, y := Numeric24MustFromString(in.a), Numeric24MustFromString(in.b)
		for _, op := range ops {
			if op.name == "div" && y.IsZero() {
				continue
			}
			bm.Run("Numeric24/"+op.name+"/"+in.a+"_"+in.b, func(bm *testing.B) {
				for bm.Loop() {
					sinkN = op.op(x, y)
				}
			})
		}
	}
}

// BenchmarkWorstCase holds the operands the headline benchmarks flatter. Their
// MulFull has one operand of a single limb and every Div a divisor of two
// limbs, both of which have short paths; a fixed pair of operands also lets
// the branch predictor learn the whole operation, and independent iterations
// measure throughput where a real calculation waits for each result.
func BenchmarkWorstCase(bm *testing.B) {
	// Every limb non-zero in both operands, with the product in range.
	mx := Numeric24MustFromString("123456789.123456789123456789123456789123456789")
	my := Numeric24MustFromString("987654321.987654321987654321987654321987654321")
	// A divisor of four limbs, and one of a single limb.
	long := Numeric24MustFromString("7.000000001000000002000000003")
	three := Numeric24MustFromString("3")
	// A factor so close to one that a chain of products stays in range.
	step := Numeric24MustFromString("1.000000000100000000020000000003")

	// Pairs of varied size and sign, taken in an order that does not repeat
	// within a run: a processor learns a short repeating sequence of
	// branches by heart, and would then show none of the cost of guessing
	// wrong. The tables fit the first-level cache.
	const varied = 2048
	var px, py [varied]Numeric24
	next := func(i uint32) uint32 { return i*1664525 + 1013904223 } // a full-period generator
	pick := func(i uint32) int { return int(i >> 16 % varied) }
	r := seeded(1)
	for i := range px {
		px[i] = Numeric24FromInt(r.Int63n(2_000_000_000) - 1_000_000_000).Div(Numeric24FromInt(1 + r.Int63n(1_000_000)))
		py[i] = Numeric24FromInt(r.Int63n(2_000_000) - 1_000_000).Div(Numeric24FromInt(1 + r.Int63n(1_000)))
		if py[i].IsZero() {
			py[i] = Numeric24One(false)
		}
	}

	bm.Run("Numeric24/MulEveryLimb", func(bm *testing.B) {
		for bm.Loop() {
			sinkN = mx.Mul(my)
		}
	})
	bm.Run("Numeric/MulEveryLimb", func(bm *testing.B) {
		x, y := mx.Numeric(), my.Numeric()
		for bm.Loop() {
			sinkW = x.Mul(y)
		}
	})
	bm.Run("Numeric24/DivFourLimbDivisor", func(bm *testing.B) {
		for bm.Loop() {
			sinkN = wide.Div(long)
		}
	})
	bm.Run("Numeric/DivFourLimbDivisor", func(bm *testing.B) {
		y := long.Numeric()
		for bm.Loop() {
			sinkW = bigw.Div(y)
		}
	})
	bm.Run("Numeric24/DivByInteger", func(bm *testing.B) {
		for bm.Loop() {
			sinkN = a.Div(three)
		}
	})
	bm.Run("Numeric/DivByInteger", func(bm *testing.B) {
		y := three.Numeric()
		for bm.Loop() {
			sinkW = aw.Div(y)
		}
	})
	bm.Run("Numeric24/MulChain", func(bm *testing.B) {
		acc := Numeric24One(false)
		for bm.Loop() {
			acc = acc.Mul(step)
			if acc.HasOverflow() {
				acc = Numeric24One(false)
			}
		}
		sinkN = acc
	})
	bm.Run("Numeric/MulChain", func(bm *testing.B) {
		y, acc := step.Numeric(), One(false)
		for bm.Loop() {
			acc = acc.Mul(y)
			if acc.HasOverflow() {
				acc = One(false)
			}
		}
		sinkW = acc
	})
	// A running balance: exact amounts in cents, credits and debits mixed,
	// each added to the total before it. Every step waits for the last, and
	// neither the sign of an amount nor which of the two is larger can be
	// predicted.
	var cents [varied]Numeric24
	for i := range cents {
		cents[i] = Numeric24FromInt(r.Int63n(2_000_000) - 1_000_000).Div(Numeric24FromInt(100))
	}
	bm.Run("Numeric24/AddChain", func(bm *testing.B) {
		var acc Numeric24
		for bm.Loop() {
			acc = acc.Add(d)
		}
		sinkN = acc
	})
	bm.Run("Numeric/AddChain", func(bm *testing.B) {
		y := d.Numeric()
		var acc Numeric
		for bm.Loop() {
			acc = acc.Add(y)
		}
		sinkW = acc
	})
	bm.Run("Numeric24/Balance", func(bm *testing.B) {
		var acc Numeric24
		var i uint32
		for bm.Loop() {
			acc = acc.Add(cents[pick(i)])
			i = next(i)
		}
		sinkN = acc
	})
	bm.Run("Numeric/Balance", func(bm *testing.B) {
		var wide [varied]Numeric
		for i := range wide {
			wide[i] = cents[i].Numeric()
		}
		var acc Numeric
		var i uint32
		for bm.Loop() {
			acc = acc.Add(wide[pick(i)])
			i = next(i)
		}
		sinkW = acc
	})
	bm.Run("Numeric24/MixedSub", func(bm *testing.B) {
		var i uint32
		for bm.Loop() {
			sinkN = cents[pick(i)].Sub(cents[pick(i+1<<16)])
			i = next(i)
		}
	})
	for _, op := range []struct {
		name string
		op   func(a, b Numeric24) Numeric24
	}{
		{"Add", Numeric24.Add},
		{"Mul", Numeric24.Mul},
		{"Div", Numeric24.Div},
	} {
		bm.Run("Numeric24/Varied"+op.name, func(bm *testing.B) {
			var i uint32
			for bm.Loop() {
				sinkN = op.op(px[pick(i)], py[pick(i)])
				i = next(i)
			}
		})
	}
}

// BenchmarkBand bands 1,000 price levels a cent apart into ticks of 0.25, as
// a level-2 feed would: once with the levels in price order, which is a
// single pass, and once shuffled. The time is for the whole slice.
func BenchmarkBand(bm *testing.B) {
	type level struct{ Price, Qty Numeric }
	sorted := make([]level, 1000)
	for i := range sorted {
		sorted[i] = level{FromInt(int64(10_000 + i)).Div(FromInt(100)), FromInt(int64(i + 1))}
	}
	shuffled := append([]level(nil), sorted...)
	seeded(1).Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
	price := func(l *level) *Numeric { return &l.Price }
	add := func(band, l *level) { band.Qty = band.Qty.Add(l.Qty) }
	tick := MustFromString("0.25")
	out := make([]level, 0, len(sorted))

	bm.Run("sorted", func(bm *testing.B) {
		for bm.Loop() {
			out = Band(out[:0], sorted, tick, RoundFloor, price, add)
		}
	})
	bm.Run("shuffled", func(bm *testing.B) {
		for bm.Loop() {
			out = Band(out[:0], shuffled, tick, RoundFloor, price, add)
		}
	})
	sinkI = len(out)
}

// BenchmarkMarked times arithmetic on values that carry an inexact mark,
// which is what a quotient usually is and so what a calculation that has
// divided goes on to add and multiply. These take the general path, where
// the exact operands of the other benchmarks take the short one.
func BenchmarkMarked(bm *testing.B) {
	third := Numeric24FromInt(1).Div(Numeric24FromInt(3))    // ~0.333...
	seventh := Numeric24FromInt(22).Div(Numeric24FromInt(7)) // ~3.142857...
	rough := third.Mul(seventh)                              // ~~1.047...
	price := Numeric24MustFromString("101.25")
	for _, tc := range []struct {
		name string
		x, y Numeric24
		op   func(a, b Numeric24) Numeric24
		wide func(a, b Numeric) Numeric
	}{
		{"AddTruncatedExact", third, price, Numeric24.Add, Numeric.Add},
		{"SubTruncatedExact", price, third, Numeric24.Sub, Numeric.Sub},
		{"AddTruncatedTruncated", third, seventh, Numeric24.Add, Numeric.Add},
		{"AddApproximate", rough, price, Numeric24.Add, Numeric.Add},
		{"MulTruncatedExact", third, price, Numeric24.Mul, Numeric.Mul},
		{"MulApproximate", rough, seventh, Numeric24.Mul, Numeric.Mul},
		{"DivTruncatedExact", seventh, price, Numeric24.Div, Numeric.Div},
	} {
		bm.Run("Numeric24/"+tc.name, func(bm *testing.B) {
			x, y := tc.x, tc.y
			for bm.Loop() {
				sinkN = tc.op(x, y)
			}
		})
		bm.Run("Numeric/"+tc.name, func(bm *testing.B) {
			x, y := tc.x.Numeric(), tc.y.Numeric()
			for bm.Loop() {
				sinkW = tc.wide(x, y)
			}
		})
	}
}

// BenchmarkJSON measures a record of two values through encoding/json and
// encoding/json/v2, and the streaming method on its own. Marshal has to
// allocate the document it returns; MarshalEncode writes to an encoder and
// allocates nothing.
func BenchmarkJSON(bm *testing.B) {
	type record struct {
		Price Numeric `json:"price"`
		Qty   Numeric `json:"qty"`
	}
	rec := record{MustFromString("12345.6789"), MustFromString("987.654")}
	text := []byte(`{"price":"12345.6789","qty":"987.654"}`)

	bm.Run("Marshal/encoding-json", func(bm *testing.B) {
		for bm.Loop() {
			sinkBuf, errSink = json.Marshal(&rec)
		}
	})
	bm.Run("Marshal/json-v2", func(bm *testing.B) {
		for bm.Loop() {
			sinkBuf, errSink = jsonv2.Marshal(&rec)
		}
	})
	bm.Run("MarshalEncode/json-v2", func(bm *testing.B) {
		enc := jsontext.NewEncoder(io.Discard)
		for bm.Loop() {
			errSink = jsonv2.MarshalEncode(enc, &rec)
		}
	})
	bm.Run("MarshalJSONTo/Numeric", func(bm *testing.B) {
		enc := jsontext.NewEncoder(io.Discard)
		for bm.Loop() {
			errSink = rec.Price.MarshalJSONTo(enc)
		}
	})
	bm.Run("MarshalJSONTo/Numeric24", func(bm *testing.B) {
		enc := jsontext.NewEncoder(io.Discard)
		price := rec.Price.Numeric24()
		for bm.Loop() {
			errSink = price.MarshalJSONTo(enc)
		}
	})
	bm.Run("Unmarshal/encoding-json", func(bm *testing.B) {
		var v record
		for bm.Loop() {
			errSink = json.Unmarshal(text, &v)
		}
	})
	bm.Run("Unmarshal/json-v2", func(bm *testing.B) {
		var v record
		for bm.Loop() {
			errSink = jsonv2.Unmarshal(text, &v)
		}
	})
	bm.Run("UnmarshalDecode/json-v2", func(bm *testing.B) {
		dec := jsontext.NewDecoder(&repeated{text: string(text) + "\n"})
		var v record
		for bm.Loop() {
			errSink = jsonv2.UnmarshalDecode(dec, &v)
		}
	})
}
