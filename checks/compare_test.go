package checks

import (
	"bytes"
	"math"
	"strings"
	"testing"
	"time"
)

// Compare is a measurement, so there is little to assert about its timings.
// What can be checked is that every calculation runs, that the answers are as
// accurate as each representation can make them, and that both forms of the
// table are written.
func TestCompare(t *testing.T) {
	rows := Measure(200 * time.Microsecond)
	if len(rows) != len(compareCases()) {
		t.Fatalf("%d rows for %d calculations", len(rows), len(compareCases()))
	}
	judged := 0
	for _, r := range rows {
		for _, tm := range []Timing{r.Float, r.Decimal, r.Numeric} {
			if tm.Ns < 0 || math.IsNaN(tm.Ns) || tm.Allocs < 0 {
				t.Errorf("%s: bad timing %+v", r.Name, tm)
			}
		}
		if math.IsNaN(r.Numeric.Err) {
			if !math.IsNaN(r.Float.Err) || !math.IsNaN(r.Decimal.Err) {
				t.Errorf("%s: only some answers were judged", r.Name)
			}
			continue
		}
		judged++
		// numeric is either exact or the true value cut at 36 places.
		if r.Numeric.Err >= 1e-36 {
			t.Errorf("%s: numeric is off by %g", r.Name, r.Numeric.Err)
		}
		if math.IsNaN(r.Float.Err) || math.IsNaN(r.Decimal.Err) {
			t.Errorf("%s: float64 or decimal gave no answer", r.Name)
		}
	}
	if judged < 8 {
		t.Errorf("only %d calculations were judged for accuracy", judged)
	}

	// The cases that show what float64 costs must keep showing it.
	byName := map[string]Row{}
	for _, r := range rows {
		byName[r.Name] = r
	}
	if r := byName["round 1.005 to cents, half up"]; math.Abs(r.Float.Err-0.01) > 1e-9 || r.Decimal.Err != 0 || r.Numeric.Err != 0 {
		t.Errorf("rounding 1.005: errors %g, %g, %g", r.Float.Err, r.Decimal.Err, r.Numeric.Err)
	}
	if r := byName["band 1,000 levels to a tick of 0.1"]; r.Float.Err < 1 || r.Decimal.Err != 0 || r.Numeric.Err != 0 {
		t.Errorf("banding: errors %g, %g, %g", r.Float.Err, r.Decimal.Err, r.Numeric.Err)
	}

	for _, markdown := range []bool{false, true} {
		var out bytes.Buffer
		if err := Compare(&out, 100*time.Microsecond, markdown); err != nil {
			t.Fatal(err)
		}
		text := out.String()
		for _, r := range rows {
			if !strings.Contains(text, r.Name) {
				t.Errorf("markdown %v: no row for %q", markdown, r.Name)
			}
		}
		if !strings.Contains(text, "numeric is faster than decimal in") {
			t.Errorf("markdown %v: no summary:\n%s", markdown, text)
		}
		if markdown != strings.HasPrefix(text, "| calculation |") {
			t.Errorf("markdown %v: wrong form:\n%s", markdown, text)
		}
	}
}

func TestCompareFormatting(t *testing.T) {
	for _, tc := range []struct{ got, want string }{
		{formatNs(0.01), "<0.3 ns"},
		{formatNs(4.84), "4.8 ns"},
		{formatNs(1474), "1474 ns"},
		{formatNs(86_276), "86.3 µs"},
		{formatCost(Timing{Ns: 23.6, Allocs: 2}), "23.6 ns, 2 allocs"},
		{formatCost(Timing{Ns: 23.6}), "23.6 ns"},
		{formatErr(math.NaN()), "-"},
		{formatErr(0), "exact"},
		{formatErr(3.3e-37), "3e-37"},
		{formatRatio(5, 50), "10.0x faster"},
		{formatRatio(50, 5), "10.0x slower"},
		{formatRatio(5, 5.1), "level"},
		{formatRatio(6, 0.01), "over 20.0x slower"},
	} {
		if tc.got != tc.want {
			t.Errorf("got %q, want %q", tc.got, tc.want)
		}
	}
}
