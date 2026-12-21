package nsql_test

import (
	"bytes"
	"database/sql/driver"
	"encoding/gob"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/nehemming/numeric/encoding/nsql"
	"github.com/nehemming/numeric/encoding/nsql/sqli128"
	"github.com/nehemming/numeric/encoding/nsql/sqli256"
	"github.com/nehemming/numeric/encoding/nsql/sqlu128"
	"github.com/nehemming/numeric/encoding/nsql/sqlu256"
	"github.com/nehemming/numeric/i128"
	"github.com/nehemming/numeric/u128"
)

// The integer adapters are one file, generated for each type. It is tested
// here through the signed and unsigned 128-bit ones, and the two 256-bit
// ones are checked to behave as their 128-bit partners do.
func TestIntegerColumns(t *testing.T) {
	var v sqli128.IntVal
	for src, want := range map[any]string{
		"-170141183460469231731687303715884105728": "-170141183460469231731687303715884105728",
		"42": "42", int64(-7): "-7", uint64(1 << 63): "9223372036854775808",
	} {
		if err := v.Scan(src); err != nil || v.String() != want {
			t.Errorf("Scan(%v) = %s, %v; want %s", src, v, err, want)
		}
	}
	if err := v.Scan([]byte("123")); err != nil || v.String() != "123" {
		t.Errorf("Scan of bytes = %s, %v", v, err)
	}
	for src, want := range map[any]error{
		nil: nsql.ErrCannotCoerceScannedType, 2.5: nsql.ErrCannotCoerceScannedType, true: nsql.ErrCannotCoerceScannedType,
		"1.5": i128.ErrInvalidCharacter, "": i128.ErrNoDigitsInInput,
		"170141183460469231731687303715884105728": i128.ErrIntegerOutOfRange,
	} {
		if err := v.Scan(src); !errors.Is(err, want) || v.String() != "123" {
			t.Errorf("Scan(%v) = %v, value now %s; want %v and the value unchanged", src, err, v, want)
		}
	}
	if got, err := v.Value(); err != nil || got != driver.Value("123") {
		t.Errorf("Value = %v, %v", got, err)
	}
	if n := v.OrNull(); !n.Valid || n.Int != v.Int || n.OrNull() != n {
		t.Errorf("OrNull = %v", n)
	}

	var u sqlu128.UIntVal
	if err := u.Scan(int64(-1)); !errors.Is(err, u128.ErrIntegerOutOfRange) {
		t.Errorf("a negative number into an unsigned column: %v", err)
	}
	if err := u.Scan("340282366920938463463374607431768211455"); err != nil || u.UInt != u128.MaxValue() {
		t.Errorf("the largest unsigned value: %s, %v", u, err)
	}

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
		t.Errorf("Scan(nil) = %s, valid %v, %v", n, n.Valid, err)
	}
	if got, err := n.Value(); err != nil || got != nil {
		t.Errorf("Value of NULL = %v, %v", got, err)
	}

	type row struct {
		A sqli128.NullIntVal `json:"a"`
		B sqli128.NullIntVal `json:"b"`
		C sqli128.IntVal     `json:"c"`
	}
	in := row{A: sqli128.NullIntVal{Int: i128.MustFromString("-5"), Valid: true}, C: sqli128.IntVal{Int: i128.One()}}
	out, err := json.Marshal(in)
	if err != nil || string(out) != `{"a":"-5","b":null,"c":"1"}` {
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
	if string(text) != "-5" || len(empty) != 0 || fromText.UnmarshalText(text) != nil || fromText != in.A ||
		fromText.UnmarshalText(empty) != nil || fromText.Valid || fromText.UnmarshalText([]byte("x")) == nil {
		t.Errorf("text: %q and %q, read back as %v", text, empty, fromText)
	}

	// Text, binary and gob keep Valid, and an invalid value prints as null.
	if got, _ := in.B.AppendText([]byte("x")); string(got) != "x" {
		t.Errorf("AppendText of an invalid value appended %q", got)
	}
	if got := fmt.Sprintf("%v|%d|%s", in.B, in.B, in.B.String()); got != "null|null|null" {
		t.Errorf("an invalid value prints as %q", got)
	}
	bin, _ := in.A.MarshalBinary()
	nul, _ := in.B.MarshalBinary()
	var fromBin sqli128.NullIntVal
	if len(bin) != i128.Size || len(nul) != 1 || fromBin.UnmarshalBinary(bin) != nil || fromBin != in.A ||
		fromBin.UnmarshalBinary(nul) != nil || fromBin.Valid || !fromBin.IsZero() ||
		fromBin.UnmarshalBinary([]byte{1, 2}) == nil || fromBin.Valid {
		t.Errorf("binary: %x and %x, read back as %v", bin, nul, fromBin)
	}
	var wire bytes.Buffer
	var fromGob row
	if err := gob.NewEncoder(&wire).Encode(in); err != nil {
		t.Fatal(err)
	}
	if err := gob.NewDecoder(&wire).Decode(&fromGob); err != nil || fromGob != in {
		t.Errorf("gob read back as %+v (%v)", fromGob, err)
	}
	for _, v := range []interface {
		MarshalBinary() ([]byte, error)
		Value() (driver.Value, error)
	}{
		sqlu128.NullUIntVal{}, sqli256.NullIntVal{}, sqlu256.NullUIntVal{},
	} {
		b, _ := v.MarshalBinary()
		if val, _ := v.Value(); len(b) != 1 || val != nil {
			t.Errorf("%T: invalid value is %x in binary and %v in SQL", v, b, val)
		}
	}

	// The wider pair.
	var w sqli256.NullIntVal
	var x sqlu256.UIntVal
	const big = "57896044618658097711785492504343953926634992332820282019728792003956564819967"
	if err := w.Scan("-" + big); err != nil || !w.Valid || w.String() != "-"+big {
		t.Errorf("i256: %s, %v", w, err)
	}
	if err := x.Scan(big); err != nil || x.String() != big || x.Scan(int64(-1)) == nil {
		t.Errorf("u256: %s, %v", x, err)
	}
	if got, err := x.OrNull().Value(); err != nil || got != driver.Value(big) {
		t.Errorf("u256 Value = %v, %v", got, err)
	}
}
