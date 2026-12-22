package numeric_test

import (
	"bytes"
	"encoding/json/jsontext"
	"strings"
	"testing"

	"github.com/nehemming/numeric/i128"
	"github.com/nehemming/numeric/i256"
	"github.com/nehemming/numeric/u128"
	"github.com/nehemming/numeric/u256"
)

// jsonTo is the pair of methods every value that writes JSON has.
type jsonTo interface {
	MarshalJSON() ([]byte, error)
	MarshalJSONTo(*jsontext.Encoder) error
}

// The integer types write JSON in both forms, MarshalJSON and MarshalJSONTo,
// and the two must agree byte for byte, as they do for the decimal types.
func TestIntegerMarshalJSONToMatchesMarshalJSON(t *testing.T) {
	check := func(name string, v jsonTo) {
		t.Helper()
		want, err := v.MarshalJSON()
		if err != nil {
			t.Fatalf("%s MarshalJSON: %v", name, err)
		}
		var buf bytes.Buffer
		enc := jsontext.NewEncoder(&buf)
		if err := v.MarshalJSONTo(enc); err != nil {
			t.Fatalf("%s MarshalJSONTo: %v", name, err)
		}
		// The encoder ends each top-level value with a newline, as it does
		// for the decimal types, so that is not part of the JSON.
		if got := strings.TrimSuffix(buf.String(), "\n"); got != string(want) {
			t.Errorf("%s: MarshalJSONTo wrote %s, MarshalJSON wrote %s", name, got, want)
		}
	}

	for _, s := range []string{"0", "1", "-1", "12345678901234567890123456789012345678"} {
		i, err := i128.FromString(s)
		if err != nil {
			t.Fatal(err)
		}
		check("i128 "+s, i)
		i2, err := i256.FromString(s)
		if err != nil {
			t.Fatal(err)
		}
		check("i256 "+s, i2)
	}
	for _, s := range []string{"0", "1", "12345678901234567890123456789012345678"} {
		u, err := u128.FromString(s)
		if err != nil {
			t.Fatal(err)
		}
		check("u128 "+s, u)
		u2, err := u256.FromString(s)
		if err != nil {
			t.Fatal(err)
		}
		check("u256 "+s, u2)
	}
	check("i128 max", i128.MaxValue())
	check("i128 min", i128.MinValue())
	check("i256 max", i256.MaxValue())
	check("i256 min", i256.MinValue())
	check("u128 max", u128.MaxValue())
	check("u256 max", u256.MaxValue())
}
