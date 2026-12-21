package checks

import (
	"encoding/json"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/nehemming/numeric"
)

// The comparisons in this file cover what a calculation does around its
// arithmetic: comparing, converting, totalling, printing and encoding. They
// use the default numeric type only.

var (
	sinkInt   int
	sinkFloat float64
	sinkBytes []byte
	errSink   error
)

func BenchmarkCmp(b *testing.B) {
	da, db := decimal.RequireFromString("12345.6789"), decimal.RequireFromString("987.654")
	na, nb := numeric.MustFromString("12345.6789"), numeric.MustFromString("987.654")
	b.Run("Decimal", func(b *testing.B) {
		for b.Loop() {
			sinkInt = da.Cmp(db)
		}
	})
	b.Run("Numeric", func(b *testing.B) {
		for b.Loop() {
			sinkInt = na.Cmp(nb)
		}
	})
}

func BenchmarkFloat64(b *testing.B) {
	for _, in := range []string{"12345.6789", "0.333333333333333333333333333333333333"} {
		d, n := decimal.RequireFromString(in), numeric.MustFromString(in)
		b.Run("Decimal/"+in, func(b *testing.B) {
			for b.Loop() {
				sinkFloat = d.InexactFloat64()
			}
		})
		b.Run("Numeric/"+in, func(b *testing.B) {
			for b.Loop() {
				sinkFloat = n.Float64()
			}
		})
	}
}

func BenchmarkFromFloat64(b *testing.B) {
	f := 12345.6789
	b.Run("Decimal", func(b *testing.B) {
		for b.Loop() {
			sinkDecimal = decimal.NewFromFloat(f)
		}
	})
	b.Run("Numeric", func(b *testing.B) {
		for b.Loop() {
			sinkWide = numeric.FromFloat64(f)
		}
	})
}

func BenchmarkFromInt(b *testing.B) {
	v := int64(1234567890123)
	b.Run("Decimal", func(b *testing.B) {
		for b.Loop() {
			sinkDecimal = decimal.NewFromInt(v)
		}
	})
	b.Run("Numeric", func(b *testing.B) {
		for b.Loop() {
			sinkWide = numeric.FromInt(v)
		}
	})
}

func BenchmarkSum(b *testing.B) {
	texts := []string{"123.456", "-654.321", "9999999.9999999999", "0.0000000001", "12345.6789", "987.654", "1.2", "42"}
	ds := make([]decimal.Decimal, len(texts))
	ns := make([]numeric.Numeric, len(texts))
	for i, s := range texts {
		ds[i], ns[i] = decimal.RequireFromString(s), numeric.MustFromString(s)
	}
	b.Run("Decimal", func(b *testing.B) {
		for b.Loop() {
			sinkDecimal = decimal.Sum(ds[0], ds[1:]...)
		}
	})
	b.Run("Numeric", func(b *testing.B) {
		for b.Loop() {
			sinkWide = numeric.Sum(ns...)
		}
	})
}

func BenchmarkMod(b *testing.B) {
	da, db := decimal.RequireFromString("12345.6789"), decimal.RequireFromString("987.654")
	na, nb := numeric.MustFromString("12345.6789"), numeric.MustFromString("987.654")
	b.Run("Decimal", func(b *testing.B) {
		for b.Loop() {
			sinkDecimal = da.Mod(db)
		}
	})
	b.Run("Numeric", func(b *testing.B) {
		for b.Loop() {
			sinkWide = na.Mod(nb)
		}
	})
}

func BenchmarkStringFixed(b *testing.B) {
	d, n := decimal.RequireFromString("12345.6789"), numeric.MustFromString("12345.6789")
	b.Run("Decimal", func(b *testing.B) {
		for b.Loop() {
			sinkString = d.StringFixed(2)
		}
	})
	b.Run("Numeric", func(b *testing.B) {
		for b.Loop() {
			sinkString = n.StringFixed(2)
		}
	})
}

// BenchmarkSquare squares a value whose square is exact and one whose square
// has to be cut at the 36th place.
func BenchmarkSquare(b *testing.B) {
	for _, in := range []string{"123.456", "1.123456789012345678901234567"} {
		d, n := decimal.RequireFromString(in), numeric.MustFromString(in)
		b.Run("Decimal/"+in, func(b *testing.B) {
			for b.Loop() {
				sinkDecimal, _ = d.PowInt32(2)
			}
		})
		b.Run("Numeric/"+in, func(b *testing.B) {
			for b.Loop() {
				sinkWide = n.Pow(2)
			}
		})
	}
}

// BenchmarkMulChain multiplies a running value, which is how a product is
// used in practice: each result feeds the next operation, so the cost is the
// latency of a multiplication and not its throughput. A shopspring product
// keeps every digit and so grows at each step; it is cut back to 36 places
// here to keep the two doing the same work.
func BenchmarkMulChain(b *testing.B) {
	df, nf := decimal.RequireFromString("1.000001"), numeric.MustFromString("1.000001")
	b.Run("Decimal", func(b *testing.B) {
		acc := decimal.RequireFromString("1")
		i := 0
		for b.Loop() {
			acc = acc.Mul(df).Truncate(36)
			if i++; i&0xfffff == 0 {
				acc = decimal.RequireFromString("1")
			}
		}
		sinkDecimal = acc
	})
	b.Run("Numeric", func(b *testing.B) {
		acc := numeric.FromInt(1)
		i := 0
		for b.Loop() {
			acc = acc.Mul(nf)
			if i++; i&0xfffff == 0 {
				acc = numeric.FromInt(1)
			}
		}
		sinkWide = acc
	})
}

func BenchmarkJSON(b *testing.B) {
	type recD struct{ A, B decimal.Decimal }
	type recN struct{ A, B numeric.Numeric }
	d := recD{decimal.RequireFromString("12345.6789"), decimal.RequireFromString("987.654")}
	n := recN{numeric.MustFromString("12345.6789"), numeric.MustFromString("987.654")}
	in := []byte(`{"A":"12345.6789","B":"987.654"}`)
	b.Run("Decimal/marshal", func(b *testing.B) {
		for b.Loop() {
			sinkBytes, errSink = json.Marshal(&d)
		}
	})
	b.Run("Numeric/marshal", func(b *testing.B) {
		for b.Loop() {
			sinkBytes, errSink = json.Marshal(&n)
		}
	})
	b.Run("Decimal/unmarshal", func(b *testing.B) {
		var v recD
		for b.Loop() {
			errSink = json.Unmarshal(in, &v)
		}
	})
	b.Run("Numeric/unmarshal", func(b *testing.B) {
		var v recN
		for b.Loop() {
			errSink = json.Unmarshal(in, &v)
		}
	})
}
