package sqli128_test

import (
	"bytes"
	"database/sql/driver"
	"encoding/gob"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/nehemming/numeric/encoding/nsql/sqli128"
	"github.com/nehemming/numeric/i128"
)

// This file is the test of every integer adapter: it is written for values
// that every one of the four types holds, and generated for the others.

func TestScanAndValue(t *testing.T) {
	limit := i128.MaxValue().String()
	var v sqli128.IntVal
	for src, want := range map[any]string{
		"123": "123", "0": "0", int64(42): "42", limit: limit,
	} {
		if b, isText := src.(string); isText {
			if err := v.Scan([]byte(b)); err != nil || v.String() != want {
				t.Errorf("Scan(bytes %q) = %s, %v; want %s", b, v, err, want)
			}
		}
		if err := v.Scan(src); err != nil || v.String() != want {
			t.Errorf("Scan(%v) = %s, %v; want %s", src, v, err, want)
		}
	}
	if err := v.Scan(uint64(9)); err != nil || v.String() != "9" {
		t.Errorf("Scan(uint64 9) = %s, %v", v, err)
	}
	// A negative number is in range of a signed type only.
	_, fits := i128.FromInt64(-1)
	if err := v.Scan(int64(-1)); fits != (err == nil) || (!fits && !errors.Is(err, i128.ErrIntegerOutOfRange)) {
		t.Errorf("Scan(-1) = %v, and it fits: %v", err, fits)
	}
	if err := v.Scan("123"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		src  any
		want error
	}{
		{nil, sqli128.ErrCannotCoerceScannedType}, {true, sqli128.ErrCannotCoerceScannedType},
		{"1.5", i128.ErrInvalidCharacter}, {"", i128.ErrNoDigitsInInput}, {limit + "0", i128.ErrIntegerOutOfRange},
		{" 7 ", i128.ErrInvalidCharacter}, {2.5, sqli128.ErrCannotCoerceScannedType},
	} {
		if err := v.Scan(tc.src); !errors.Is(err, tc.want) || v.String() != "123" {
			t.Errorf("Scan(%v) = %v, value now %s; want %v and the value unchanged", tc.src, err, v, tc.want)
		}
	}
	if got, err := v.Value(); err != nil || got != driver.Value("123") {
		t.Errorf("Value = %v, %v", got, err)
	}
	if n := v.OrNull(); !n.Valid || n.Int != v.Int || n.OrNull() != n {
		t.Errorf("OrNull = %v", n)
	}
}

func TestNullable(t *testing.T) {
	var n sqli128.NullIntVal
	if err := n.Scan("9"); err != nil || !n.Valid || n.String() != "9" {
		t.Errorf("Scan(9) = %s, %v", n, err)
	}
	if err := n.Scan("x"); err == nil || !n.Valid || n.String() != "9" {
		t.Errorf("a bad value left %s, valid %v (%v)", n, n.Valid, err)
	}
	if got, err := n.Value(); err != nil || got != driver.Value("9") {
		t.Errorf("Value = %v, %v", got, err)
	}
	if err := n.Scan(nil); err != nil || n.Valid || !n.IsZero() {
		t.Errorf("Scan(nil) left valid %v, %v", n.Valid, err)
	}
	if got, err := n.Value(); err != nil || got != nil {
		t.Errorf("Value of NULL = %v, %v", got, err)
	}
	if got := fmt.Sprintf("%v|%d|%s", n, n, n.String()); got != "null|null|null" {
		t.Errorf("an invalid value prints as %q", got)
	}
	five := sqli128.NullIntVal{Int: i128.MustFromString("5"), Valid: true}
	if got := fmt.Sprintf("%v|%d|%s", five, five, five.String()); got != "5|5|5" {
		t.Errorf("a valid value prints as %q", got)
	}
}

type row struct {
	A sqli128.NullIntVal `json:"a"`
	B sqli128.NullIntVal `json:"b"`
	C sqli128.IntVal     `json:"c"`
}

func TestEncodings(t *testing.T) {
	in := row{A: sqli128.NullIntVal{Int: i128.MustFromString("5"), Valid: true}, C: sqli128.IntVal{Int: i128.One()}}
	out, err := json.Marshal(in)
	if err != nil || string(out) != `{"a":"5","b":null,"c":"1"}` {
		t.Fatalf("JSON = %s, %v", out, err)
	}
	back := row{B: in.A}
	if err := json.Unmarshal(out, &back); err != nil || back != in {
		t.Errorf("read back as %+v (%v)", back, err)
	}
	if err := json.Unmarshal([]byte(`{"a":"x"}`), &back); err == nil {
		t.Error("bad JSON was accepted")
	}

	text, _ := in.A.MarshalText()
	empty, _ := in.B.MarshalText()
	var fromText sqli128.NullIntVal
	if string(text) != "5" || len(empty) != 0 || fromText.UnmarshalText(text) != nil || fromText != in.A ||
		fromText.UnmarshalText(empty) != nil || fromText.Valid || fromText.UnmarshalText([]byte("x")) == nil {
		t.Errorf("text: %q and %q, read back as %v", text, empty, fromText)
	}
	if got, _ := in.A.AppendText([]byte("x")); string(got) != "x5" {
		t.Errorf("AppendText appended %q", got)
	}
	if got, _ := in.B.AppendText([]byte("x")); string(got) != "x" {
		t.Errorf("AppendText of an invalid value appended %q", got)
	}

	bin, _ := in.A.MarshalBinary()
	null, _ := in.B.MarshalBinary()
	var fromBin sqli128.NullIntVal
	if len(bin) != i128.Size || len(null) != 1 || fromBin.UnmarshalBinary(bin) != nil || fromBin != in.A ||
		fromBin.UnmarshalBinary(null) != nil || fromBin.Valid || !fromBin.IsZero() {
		t.Errorf("binary: %x and %x, read back as %v", bin, null, fromBin)
	}
	fromBin = in.A
	if fromBin.UnmarshalBinary([]byte{1, 2}) == nil || fromBin != in.A {
		t.Errorf("bad binary left %v", fromBin)
	}

	var wire bytes.Buffer
	var fromGob row
	if err := gob.NewEncoder(&wire).Encode(in); err != nil {
		t.Fatal(err)
	}
	if err := gob.NewDecoder(&wire).Decode(&fromGob); err != nil || fromGob != in {
		t.Errorf("gob read back as %+v (%v)", fromGob, err)
	}
}

// MarshalJSON writes JSON null for an invalid value, and the number as a JSON
// string otherwise. encoding/json/v2 calls MarshalJSONTo instead, so this
// checks the method on its own.
func TestNullIntValMarshalJSON(t *testing.T) {
	for _, tc := range []struct {
		in   sqli128.NullIntVal
		want string
	}{
		{sqli128.NullIntVal{}, "null"},
		{sqli128.NullIntVal{Int: i128.MustFromString("42"), Valid: true}, `"42"`},
	} {
		got, err := tc.in.MarshalJSON()
		if err != nil || string(got) != tc.want {
			t.Errorf("MarshalJSON(%+v) = %s, %v; want %s", tc.in, got, err, tc.want)
		}
	}
}
