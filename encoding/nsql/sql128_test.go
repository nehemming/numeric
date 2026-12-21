package nsql_test

import (
	"database/sql/driver"
	"errors"
	"testing"

	"github.com/nehemming/numeric/encoding/nsql"
	"github.com/nehemming/numeric/encoding/nsql/sqln128"
	"github.com/nehemming/numeric/n128"
)

// The adapters of every type are one file, generated for each. The tests of
// the two wider types cover that file; this checks what is particular to the
// 16-byte type, that a column value with more decimal places than it holds
// is cut short and marked, and so not stored again unremarked.
func TestN128Columns(t *testing.T) {
	var v sqln128.NumericVal
	for _, src := range []any{"19.99", []byte("19.99"), int64(7), 2.5} {
		if err := v.Scan(src); err != nil || !v.IsExact() {
			t.Errorf("Scan(%v) = %s, %v", src, v, err)
		}
	}
	// A numeric column holds plain numbers. One with more places than the
	// type has would be cut short on the way in, and is refused.
	if err := v.Scan("0.1234567890123456789"); !errors.Is(err, nsql.ErrIsUnderOverNaN) || v.String() != "2.5" {
		t.Fatalf("Scan of nineteen places = %s, %v; want an error and the value unchanged", v, err)
	}
	// The same on the way out: a third is cut short, and Value will not
	// store it as though it were the number. OrNull stores NULL in its place.
	v.Numeric = n128.FromInt(1).Div(n128.FromInt(3))
	if _, err := v.Value(); !errors.Is(err, nsql.ErrIsUnderOverNaN) {
		t.Errorf("Value of a value cut short: %v, want ErrIsUnderOverNaN", err)
	}
	if got, err := v.OrNull().Value(); got != nil || err != nil {
		t.Errorf("OrNull of a value cut short stores %v, %v; want NULL", got, err)
	}
	// Rounded, it is a plain number again and is stored.
	v.Numeric = v.Round(2, n128.RoundHalfEven)
	if got, err := v.OrNull().Value(); err != nil || got != driver.Value("0.33") {
		t.Errorf("OrNull of 0.33 stores %v, %v", got, err)
	}
	for _, bad := range []n128.Numeric{n128.NaN(), n128.MustFromString("<1"), n128.MustFromString("~~1")} {
		if got, err := (sqln128.NumericVal{Numeric: bad}).OrNull().Value(); got != nil || err != nil {
			t.Errorf("OrNull of %s stores %v, %v; want NULL", bad, got, err)
		}
		if got, err := (sqln128.NullNumericVal{Numeric: bad, Valid: true}).OrNull().Value(); got != nil || err != nil {
			t.Errorf("a nullable %s, OrNull, stores %v, %v; want NULL", bad, got, err)
		}
		if _, err := (sqln128.NullNumericVal{Numeric: bad, Valid: true}).Value(); !errors.Is(err, nsql.ErrIsUnderOverNaN) {
			t.Errorf("a nullable %s stores with %v, want ErrIsUnderOverNaN", bad, err)
		}
	}
	if got, err := (sqln128.NullNumericVal{}).OrNull().Value(); got != nil || err != nil {
		t.Errorf("a null, OrNull, stores %v, %v", got, err)
	}

	exact := sqln128.NumericVal{Numeric: n128.MustFromString("-0.000000000000000001")}
	if got, err := exact.Value(); err != nil || got != driver.Value("-0.000000000000000001") {
		t.Errorf("Value = %v, %v", got, err)
	}
	if got, err := exact.OrNull().Value(); err != nil || got != driver.Value("-0.000000000000000001") {
		t.Errorf("OrNull().Value = %v, %v", got, err)
	}

	var null sqln128.NullNumericVal
	if err := null.Scan(nil); err != nil || null.Valid {
		t.Errorf("Scan(nil) = %v, valid %v", err, null.Valid)
	}
	if err := null.Scan("3.5"); err != nil || !null.Valid || null.String() != "3.5" {
		t.Errorf("Scan(3.5) = %s, %v", null, err)
	}
	var str sqln128.NullNumericStr
	if err := str.Scan("~0.5"); err != nil || !str.Valid || !str.IsTruncated() {
		t.Errorf("a text column keeps the mark: %s, %v", str, err)
	}
}
