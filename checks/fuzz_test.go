package checks

import (
	"testing"

	"github.com/shopspring/decimal"
)

// FuzzAgainstShopspring feeds arbitrary text to both libraries. Whenever both
// accept a pair of inputs, every operation must agree.
//
//	go test -run '^$' -fuzz FuzzAgainstShopspring -fuzztime 1m
func FuzzAgainstShopspring(f *testing.F) {
	seeds := []string{
		"0", "1", "-1", "0.0000000001", "-0.0000000001", "9999999.9999999999", "-9999999.9999999999",
		"999999999999999999", "0.000000000000000000000000000000000001", "1e17", "1e-36", "5e-37",
		"-93758924720332047.05", "0.3", "123456789.123456789", "1000000000", "0.5", "2.5", "-2.5",
		"99999999999999999999999999999999999.999999999999999999999999999999999999",
	}
	for i, a := range seeds {
		f.Add(a, seeds[(i*7+3)%len(seeds)], i-4)
	}

	f.Fuzz(func(t *testing.T, as, bs string, places int) {
		// Keep shopspring's arbitrary precision within reason: a huge
		// exponent makes it build numbers with millions of digits.
		for _, s := range []string{as, bs} {
			d, err := decimal.NewFromString(s)
			if err != nil || len(s) > 120 || d.Exponent() > 60 || d.Exponent() < -120 {
				t.Skip()
			}
		}
		if places < -40 || places > 40 {
			t.Skip()
		}
		compare(t, narrow, as, bs, places)
		compare(t, wide, as, bs, places)
	})
}
