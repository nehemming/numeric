package checks

import (
	"testing"

	"github.com/shopspring/decimal"

	"github.com/nehemming/numeric"
)

// The benchmarks run the same operation on the same inputs through shopspring
// and both numeric types:
//
//	go test -run '^$' -bench . -benchmem

var benchInputs = []struct{ a, b string }{
	{"1", "2"},
	{"123.456", "-654.321"},
	{"9999999.9999999999", "-9999999.9999999999"},
	{"0.0000000001", "0.0000000002"},
	{"123456789012345.123456789012345678", "0.000000987654321987654321"},
}

var (
	sinkDecimal   decimal.Decimal
	sinkNumeric24 numeric.N192
	sinkWide      numeric.Numeric
	sinkString    string
)

func BenchmarkArithmeticOps(b *testing.B) {
	type ops struct {
		name string
		dec  func(a, b decimal.Decimal) decimal.Decimal
		num  func(a, b numeric.N192) numeric.N192
		wide func(a, b numeric.Numeric) numeric.Numeric
	}
	all := []ops{
		{"add", decimal.Decimal.Add, numeric.N192.Add, numeric.Numeric.Add},
		{"sub", decimal.Decimal.Sub, numeric.N192.Sub, numeric.Numeric.Sub},
		{"mul", decimal.Decimal.Mul, numeric.N192.Mul, numeric.Numeric.Mul},
		// Shopspring's Div rounds to 16 places by default; numeric gives 36.
		{"div", decimal.Decimal.Div, numeric.N192.Div, numeric.Numeric.Div},
		{"div36", func(a, b decimal.Decimal) decimal.Decimal { return a.DivRound(b, 36) }, numeric.N192.Div, numeric.Numeric.Div},
	}
	for _, op := range all {
		for _, in := range benchInputs {
			da, db := decimal.RequireFromString(in.a), decimal.RequireFromString(in.b)
			na, nb := numeric.N192MustFromString(in.a), numeric.N192MustFromString(in.b)
			wa, wb := numeric.FromN192(na), numeric.FromN192(nb)
			name := "/" + op.name + "/" + in.a + "_" + in.b
			b.Run("Decimal"+name, func(b *testing.B) {
				for b.Loop() {
					sinkDecimal = op.dec(da, db)
				}
			})
			if op.name != "div36" {
				b.Run("Numeric24"+name, func(b *testing.B) {
					for b.Loop() {
						sinkNumeric24 = op.num(na, nb)
					}
				})
				b.Run("Numeric"+name, func(b *testing.B) {
					for b.Loop() {
						sinkWide = op.wide(wa, wb)
					}
				})
			}
		}
	}
}

func BenchmarkParse(b *testing.B) {
	for _, in := range []string{"123.456", "123456789012345.123456789012345678"} {
		b.Run("Decimal/"+in, func(b *testing.B) {
			for b.Loop() {
				sinkDecimal, _ = decimal.NewFromString(in)
			}
		})
		b.Run("Numeric24/"+in, func(b *testing.B) {
			for b.Loop() {
				sinkNumeric24, _ = numeric.N192FromString(in)
			}
		})
		b.Run("Numeric/"+in, func(b *testing.B) {
			for b.Loop() {
				sinkWide, _ = numeric.FromString(in)
			}
		})
	}
}

func BenchmarkString(b *testing.B) {
	for _, in := range []string{"123.456", "123456789012345.123456789012345678"} {
		d, n := decimal.RequireFromString(in), numeric.N192MustFromString(in)
		w := numeric.FromN192(n)
		b.Run("Decimal/"+in, func(b *testing.B) {
			for b.Loop() {
				sinkString = d.String()
			}
		})
		b.Run("Numeric24/"+in, func(b *testing.B) {
			for b.Loop() {
				sinkString = n.String()
			}
		})
		b.Run("Numeric/"+in, func(b *testing.B) {
			for b.Loop() {
				sinkString = w.String()
			}
		})
	}
}

func BenchmarkRound(b *testing.B) {
	const in = "123456789012345.123456789012345678"
	d, n := decimal.RequireFromString(in), numeric.N192MustFromString(in)
	w := numeric.FromN192(n)
	b.Run("Decimal", func(b *testing.B) {
		for b.Loop() {
			sinkDecimal = d.RoundBank(2)
		}
	})
	b.Run("Numeric24", func(b *testing.B) {
		for b.Loop() {
			sinkNumeric24 = n.Round(2, numeric.RoundHalfEven)
		}
	})
	b.Run("Numeric", func(b *testing.B) {
		for b.Loop() {
			sinkWide = w.Round(2, numeric.RoundHalfEven)
		}
	})
}

// BenchmarkPow compares integer powers. Shopspring's PowInt32 is exact for a
// positive exponent, so its result grows with the exponent; numeric returns
// the same value truncated at 36 places.
func BenchmarkPow(b *testing.B) {
	for _, tc := range []struct {
		name string
		base string
		exp  int
	}{
		{"1.05^10", "1.05", 10},
		{"1.0001^365", "1.0001", 365},
		{"1.000137^3650", "1.000137", 3650},
		{"1.05^-10", "1.05", -10},
	} {
		d, n := decimal.RequireFromString(tc.base), numeric.N192MustFromString(tc.base)
		w := numeric.FromN192(n)
		b.Run("Decimal/"+tc.name, func(b *testing.B) {
			for b.Loop() {
				sinkDecimal, _ = d.PowInt32(int32(tc.exp))
			}
		})
		b.Run("Numeric24/"+tc.name, func(b *testing.B) {
			for b.Loop() {
				sinkNumeric24 = n.Pow(tc.exp)
			}
		})
		b.Run("Numeric/"+tc.name, func(b *testing.B) {
			for b.Loop() {
				sinkWide = w.Pow(tc.exp)
			}
		})
	}
}

func BenchmarkAvg(b *testing.B) {
	texts := []string{"123.456", "-654.321", "9999999.9999999999", "0.0000000001"}
	ds := make([]decimal.Decimal, len(texts))
	ns := make([]numeric.N192, len(texts))
	ws := make([]numeric.Numeric, len(texts))
	for i, s := range texts {
		ds[i], ns[i] = decimal.RequireFromString(s), numeric.N192MustFromString(s)
		ws[i] = numeric.FromN192(ns[i])
	}
	b.Run("Decimal", func(b *testing.B) {
		for b.Loop() {
			sinkDecimal = decimal.Avg(ds[0], ds[1:]...)
		}
	})
	b.Run("Numeric24", func(b *testing.B) {
		for b.Loop() {
			sinkNumeric24 = numeric.N192Avg(ns...)
		}
	})
	b.Run("Numeric", func(b *testing.B) {
		for b.Loop() {
			sinkWide = numeric.Avg(ws...)
		}
	})
}
