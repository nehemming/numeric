package nsql_test

import (
	"bytes"
	"database/sql/driver"
	"encoding"
	"encoding/gob"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/nehemming/numeric"
)

// The two sets of adapters are one source: the Numeric24 ones are generated
// from the Numeric ones. sql24_test.go works through every method on the
// compact type. These tests concentrate on what differs, the wider range and
// that every adapter is wired to the right type, and on rules that hold for
// both.

const wide = "123456789012345678901234567890.123456789012345678901234567890123456"

func TestNumericVal(t *testing.T) {
	var nv NumericVal
	for _, in := range []any{wide, []byte(wide), int64(1e18), int64(-9223372036854775808), float64(1e30)} {
		if err := nv.Scan(in); err != nil {
			t.Errorf("Scan(%v): %v", in, err)
		}
	}
	if err := nv.Scan(wide); err != nil {
		t.Fatal(err)
	}
	if v, err := nv.Value(); err != nil || v != wide {
		t.Errorf("Value() = %v, %v", v, err)
	}

	// Errors leave the previous value in place.
	for _, tc := range []struct {
		in   any
		want error
	}{
		{nil, ErrCannotCoerceScannedType},
		{true, ErrCannotCoerceScannedType},
		{float64(1e36), numeric.ErrFloatOutOfRange},
		{"12!3", numeric.ErrInvalidCharacter},
		{[]byte("1.2.3"), numeric.ErrInvalidDecimalPoint},
	} {
		if err := nv.Scan(tc.in); !errors.Is(err, tc.want) {
			t.Errorf("Scan(%v) error = %v, want %v", tc.in, err, tc.want)
		}
		if nv.String() != wide {
			t.Errorf("Scan(%v) changed the value to %s", tc.in, nv)
		}
	}

	// Values the column cannot hold are refused on the way out.
	for _, in := range []string{"NaN", "~1.5", "<1"} {
		nv.Numeric = numeric.MustFromString(in)
		if v, err := nv.Value(); !errors.Is(err, ErrIsUnderOverNaN) || v != nil {
			t.Errorf("Value() of %s = %v, %v", in, v, err)
		}
	}
}

func TestNumericStr(t *testing.T) {
	var ns NumericStr
	for _, in := range []string{wide, "NaN", "~1.5", "-<1"} {
		if err := ns.Scan(in); err != nil {
			t.Fatalf("Scan(%q): %v", in, err)
		}
		v, err := ns.Value()
		if err != nil || v != ns.String() {
			t.Errorf("Value() after Scan(%q) = %v, %v", in, v, err)
		}
		var back NumericStr
		if err := back.Scan(v); err != nil || back != ns {
			t.Errorf("%q did not round-trip: %v, %v", in, back, err)
		}
	}
	if err := ns.Scan(nil); err != nil || !ns.IsNaN() {
		t.Errorf("Scan(nil) = %v, %v", ns, err)
	}
	if err := ns.Scan(3.5i); !errors.Is(err, ErrCannotCoerceScannedType) {
		t.Errorf("Scan(complex) error = %v", err)
	}
}

func TestNullNumericVal(t *testing.T) {
	var nv NullNumericVal
	if err := nv.Scan(wide); err != nil || !nv.Valid || nv.String() != wide {
		t.Fatalf("Scan = %v, %v", nv, err)
	}
	if v, err := nv.Value(); err != nil || v != wide {
		t.Errorf("Value() = %v, %v", v, err)
	}
	if got := fmt.Sprintf("%v %.2f %d", nv, nv, nv); got != wide+" 123456789012345678901234567890.12 123456789012345678901234567890" {
		t.Errorf("formatted as %q", got)
	}
	if err := nv.Scan(struct{}{}); !errors.Is(err, ErrCannotCoerceScannedType) || !nv.Valid {
		t.Errorf("Scan(struct) = %v, valid %v", err, nv.Valid)
	}

	// A value the column cannot hold is an error and leaves the receiver alone.
	for _, in := range []any{"NaN", "~1", "<1", "", "1e36", []byte("0.1234567890123456789012345678901234567")} {
		if err := nv.Scan(in); !errors.Is(err, ErrIsUnderOverNaN) || !nv.Valid || nv.String() != wide {
			t.Errorf("Scan(%v) = %v, valid %v, %v", in, nv.Numeric, nv.Valid, err)
		}
	}

	if err := nv.Scan(nil); err != nil || nv.Valid || !nv.IsNaN() {
		t.Errorf("Scan(nil) = %v, valid %v, %v", nv.Numeric, nv.Valid, err)
	}
	if v, err := nv.Value(); err != nil || v != nil {
		t.Errorf("Value() after Scan(nil) = %v, %v", v, err)
	}
	if nv.String() != "null" || fmt.Sprintf("%v|%d|%.2f", nv, nv, nv) != "null|null|null" {
		t.Errorf("invalid value prints as %q", nv.String())
	}

	// A valid wrapper around an unstorable number is refused, never written
	// as NULL: one unrounded division must not erase an amount.
	for _, in := range []string{"~2", "<1", "NaN"} {
		nv = NullNumericVal{Numeric: numeric.MustFromString(in), Valid: true}
		if v, err := nv.Value(); !errors.Is(err, ErrIsUnderOverNaN) || v != nil {
			t.Errorf("Value() of %s = %v, %v", in, v, err)
		}
	}
}

// TestNullableEncodingsKeepValid covers the encodings other than JSON and
// Scan. The methods of the embedded number know nothing of Valid, so each
// nullable type has to carry it through itself.
func TestNullableEncodingsKeepValid(t *testing.T) {
	type textual interface {
		encoding.TextMarshaler
		encoding.BinaryMarshaler
		driver.Valuer
	}
	round := func(name string, in textual, text, bin interface {
		encoding.TextUnmarshaler
		encoding.BinaryUnmarshaler
		driver.Valuer
	}) {
		t.Helper()
		want, _ := in.Value()
		tb, err := in.MarshalText()
		if err != nil {
			t.Fatalf("%s MarshalText: %v", name, err)
		}
		if err := text.UnmarshalText(tb); err != nil {
			t.Fatalf("%s UnmarshalText(%q): %v", name, tb, err)
		}
		if got, _ := text.Value(); got != want {
			t.Errorf("%s through text %q: Value %v, want %v", name, tb, got, want)
		}
		bb, err := in.MarshalBinary()
		if err != nil {
			t.Fatalf("%s MarshalBinary: %v", name, err)
		}
		if err := bin.UnmarshalBinary(bb); err != nil {
			t.Fatalf("%s UnmarshalBinary: %v", name, err)
		}
		if got, _ := bin.Value(); got != want {
			t.Errorf("%s through binary: Value %v, want %v", name, got, want)
		}
	}
	n, w := numeric.N192MustFromString("1.5"), numeric.MustFromString("1.5")
	for _, valid := range []bool{true, false} {
		// Each destination starts in the opposite state, holding another number.
		round("NullNumeric24Val", NullNumeric24Val{Numeric: n, Valid: valid}, &NullNumeric24Val{Numeric: numeric.N192FromInt(9), Valid: !valid}, &NullNumeric24Val{Numeric: numeric.N192FromInt(9), Valid: !valid})
		round("NullNumeric24Str", NullNumeric24Str{Numeric: n, Valid: valid}, &NullNumeric24Str{Numeric: numeric.N192FromInt(9), Valid: !valid}, &NullNumeric24Str{Numeric: numeric.N192FromInt(9), Valid: !valid})
		round("NullNumericVal", NullNumericVal{Numeric: w, Valid: valid}, &NullNumericVal{Numeric: numeric.FromInt(9), Valid: !valid}, &NullNumericVal{Numeric: numeric.FromInt(9), Valid: !valid})
		round("NullNumericStr", NullNumericStr{Numeric: w, Valid: valid}, &NullNumericStr{Numeric: numeric.FromInt(9), Valid: !valid}, &NullNumericStr{Numeric: numeric.FromInt(9), Valid: !valid})
	}

	// The case that used to lose the amount: text into a zero value.
	var nv NullNumeric24Val
	if err := nv.UnmarshalText([]byte("1.5")); err != nil || !nv.Valid {
		t.Errorf("UnmarshalText left Valid %v, %v", nv.Valid, err)
	}
	if v, err := nv.Value(); err != nil || v != "1.5" {
		t.Errorf("Value() after UnmarshalText = %v, %v", v, err)
	}
	if err := nv.UnmarshalText([]byte("x")); err == nil || !nv.Valid || nv.String() != "1.5" {
		t.Errorf("a failed UnmarshalText changed the receiver: %v, %v", nv, err)
	}
	if err := nv.UnmarshalBinary([]byte{1, 2}); err == nil || !nv.Valid || nv.String() != "1.5" {
		t.Errorf("a failed UnmarshalBinary changed the receiver: %v, %v", nv, err)
	}

	// gob uses the binary form.
	// gob uses the binary form. It does not send a field that is the zero
	// value, so B checks the form of an invalid value that is not zero.
	type row struct{ A, B NullNumeric24Val }
	var buf bytes.Buffer
	in := row{A: NullNumeric24Val{Numeric: n, Valid: true}, B: NullNumeric24Val{Numeric: n, Valid: false}}
	if err := gob.NewEncoder(&buf).Encode(in); err != nil {
		t.Fatal(err)
	}
	var out row
	if err := gob.NewDecoder(&buf).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if !out.A.Valid || out.A.String() != "1.5" || out.B.Valid || out.B.String() != "null" {
		t.Errorf("gob round trip gave %+v", out)
	}
}

func TestNullNumericStr(t *testing.T) {
	var ns NullNumericStr
	for _, in := range []string{wide, "NaN", "~1.5", "<1"} {
		if err := ns.Scan(in); err != nil || !ns.Valid {
			t.Fatalf("Scan(%q) = valid %v, %v", in, ns.Valid, err)
		}
		if v, err := ns.Value(); err != nil || v != ns.Numeric.String() {
			t.Errorf("Value() after Scan(%q) = %v, %v", in, v, err)
		}
	}
	if fmt.Sprintf("%v", ns) != ns.Numeric.String() {
		t.Errorf("valid value prints as %v", ns)
	}
	if err := ns.Scan(nil); err != nil || ns.Valid {
		t.Fatalf("Scan(nil) = valid %v, %v", ns.Valid, err)
	}
	if v, err := ns.Value(); err != nil || v != nil {
		t.Errorf("Value() of NULL = %v, %v", v, err)
	}
	if ns.String() != "null" || fmt.Sprintf("%s", ns) != "null" {
		t.Errorf("NULL prints as %q", ns.String())
	}
	if err := ns.Scan(uint8(1)); !errors.Is(err, ErrCannotCoerceScannedType) {
		t.Errorf("Scan(uint8) error = %v", err)
	}
}

func TestNullNumericJSON(t *testing.T) {
	type row struct {
		A NullNumericVal `json:"a"`
		B NullNumericVal `json:"b"`
		C NullNumericStr `json:"c"`
		D NullNumericStr `json:"d"`
		E NullNumericVal `json:"e"`
		F NullNumericStr `json:"f"`
	}
	var r row
	in := `{"a":"` + wide + `","b":null,"c":"~1.5","d":null,"e":"~1.5","f":"1"}`
	if err := json.Unmarshal([]byte(in), &r); err != nil {
		t.Fatal(err)
	}
	if !r.A.Valid || r.A.String() != wide || r.B.Valid || !r.C.Valid || r.C.String() != "~1.5" || r.D.Valid {
		t.Errorf("decoded %+v", r)
	}
	// An inexact number is read as it is. It stays valid, so that storing it
	// fails instead of writing NULL.
	if !r.E.Valid || r.E.String() != "~1.5" {
		t.Errorf("inexact value decoded as %v, valid %v", r.E, r.E.Valid)
	}
	if v, err := r.E.Value(); !errors.Is(err, ErrIsUnderOverNaN) || v != nil {
		t.Errorf("Value() of a decoded inexact number = %v, %v", v, err)
	}
	out, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"a":"` + wide + `","b":null,"c":"~1.5","d":null,"e":"~1.5","f":"1"}`
	if string(out) != want {
		t.Errorf("encoded %s, want %s", out, want)
	}

	var bad NullNumericVal
	if err := json.Unmarshal([]byte(`"x"`), &bad); err == nil {
		t.Error("expected an error for invalid JSON content")
	}
	var badStr NullNumericStr
	if err := json.Unmarshal([]byte(`"x"`), &badStr); err == nil {
		t.Error("expected an error for invalid JSON content")
	}
}

// TestScanDoesNotRetainBytes checks the sql.Scanner rule that a []byte passed
// to Scan belongs to the driver and may be overwritten afterwards.
func TestScanDoesNotRetainBytes(t *testing.T) {
	buf := []byte("123.456")
	var a Numeric24Val
	var b NumericVal
	var c NullNumeric24Str
	var d NullNumericStr
	for _, s := range []interface{ Scan(any) error }{&a, &b, &c, &d} {
		if err := s.Scan(buf); err != nil {
			t.Fatal(err)
		}
	}
	copy(buf, "999.999")
	for _, v := range []driver.Valuer{a, b, c, d} {
		if got, _ := v.Value(); got != "123.456" {
			t.Errorf("%T changed to %v after the driver reused its buffer", v, got)
		}
	}
}

func TestScanErrorsLeaveReceiverUnchanged(t *testing.T) {
	a := Numeric24Val{Numeric: numeric.N192FromInt(7)}
	b := Numeric24Str{Numeric: numeric.N192FromInt(7)}
	c := NullNumeric24Val{Numeric: numeric.N192FromInt(7), Valid: true}
	d := NullNumeric24Str{Numeric: numeric.N192FromInt(7), Valid: true}
	for _, s := range []interface{ Scan(any) error }{&a, &b, &c, &d} {
		for _, in := range []any{"bad", []byte("1e"), int64(1e18), float64(1e19), 3 + 4i} {
			if err := s.Scan(in); err == nil {
				t.Errorf("%T.Scan(%v) should fail", s, in)
			}
		}
	}
	if a.String() != "7" || b.String() != "7" || c.String() != "7" || !c.Valid || d.String() != "7" || !d.Valid {
		t.Errorf("a failed Scan changed a receiver: %v %v %v %v", a, b, c, d)
	}
}

// A nullable value that fails to decode keeps what it held, Valid included.
func TestNullableDecodeErrorsLeaveReceiverUnchanged(t *testing.T) {
	type decoder interface {
		UnmarshalText([]byte) error
		UnmarshalBinary([]byte) error
		UnmarshalJSON([]byte) error
		fmt.Stringer
	}
	fresh := func() []decoder {
		return []decoder{
			&NullNumericVal{Numeric: numeric.FromInt(7), Valid: true},
			&NullNumericStr{Numeric: numeric.FromInt(7), Valid: true},
			&NullNumeric24Val{Numeric: numeric.N192FromInt(7), Valid: true},
			&NullNumeric24Str{Numeric: numeric.N192FromInt(7), Valid: true},
		}
	}
	for i, d := range fresh() {
		if err := d.UnmarshalText([]byte("1e")); !errors.Is(err, numeric.ErrParseFormatNumeric) {
			t.Errorf("%T.UnmarshalText of bad text: %v", d, err)
		}
		if err := d.UnmarshalBinary([]byte{1, 2, 3}); !errors.Is(err, numeric.ErrInvalidBinary) {
			t.Errorf("%T.UnmarshalBinary of bad data: %v", d, err)
		}
		if err := d.UnmarshalJSON([]byte(`"1e"`)); !errors.Is(err, numeric.ErrParseFormatNumeric) {
			t.Errorf("%T.UnmarshalJSON of bad text: %v", d, err)
		}
		if err := d.UnmarshalJSON([]byte(`{}`)); err == nil {
			t.Errorf("%T.UnmarshalJSON of an object should fail", d)
		}
		if want := fresh()[i]; !reflect.DeepEqual(d, want) {
			t.Errorf("%T changed by failed decodes: %v", d, d)
		}
	}
}

// A valid number that a numeric column cannot hold is an error from Value,
// for both types, and never a silent NULL.
func TestValueRefusesUnstorableNumbers(t *testing.T) {
	for _, in := range []string{"NaN", "<1", "-<1", "~1.5", "~0"} {
		for _, v := range []driver.Valuer{
			NumericVal{Numeric: numeric.MustFromString(in)},
			NullNumericVal{Numeric: numeric.MustFromString(in), Valid: true},
			Numeric24Val{Numeric: numeric.N192MustFromString(in)},
			NullNumeric24Val{Numeric: numeric.N192MustFromString(in), Valid: true},
		} {
			if got, err := v.Value(); !errors.Is(err, ErrIsUnderOverNaN) || got != nil {
				t.Errorf("%T(%s).Value() = %v, %v; want ErrIsUnderOverNaN", v, in, got, err)
			}
		}
	}
}

// NULL read over a value that was valid makes it invalid: the earlier value
// must not survive. NULL arrives as a nil from the database, as null in JSON,
// as empty text and as a single zero byte.
func TestNullOverValidValueResets(t *testing.T) {
	type nullable interface {
		Scan(any) error
		UnmarshalJSON([]byte) error
		UnmarshalText([]byte) error
		UnmarshalBinary([]byte) error
	}
	fresh := func() []nullable {
		return []nullable{
			&NullNumericVal{Numeric: numeric.FromInt(5), Valid: true},
			&NullNumericStr{Numeric: numeric.FromInt(5), Valid: true},
			&NullNumeric24Val{Numeric: numeric.N192FromInt(5), Valid: true},
			&NullNumeric24Str{Numeric: numeric.N192FromInt(5), Valid: true},
		}
	}
	valid := func(n nullable) (bool, string) {
		switch v := n.(type) {
		case *NullNumericVal:
			return v.Valid, v.Numeric.String()
		case *NullNumericStr:
			return v.Valid, v.Numeric.String()
		case *NullNumeric24Val:
			return v.Valid, v.Numeric.String()
		case *NullNumeric24Str:
			return v.Valid, v.Numeric.String()
		}
		return true, "?"
	}
	for name, null := range map[string]func(nullable) error{
		"Scan(nil)":           func(n nullable) error { return n.Scan(nil) },
		"UnmarshalJSON(null)": func(n nullable) error { return n.UnmarshalJSON([]byte("null")) },
		"UnmarshalText(\"\")": func(n nullable) error { return n.UnmarshalText(nil) },
		"UnmarshalBinary(0)":  func(n nullable) error { return n.UnmarshalBinary([]byte{0}) },
	} {
		for _, n := range fresh() {
			err := null(n)
			if ok, held := valid(n); err != nil || ok || held == "5" {
				t.Errorf("%T.%s over a valid 5: valid %v, holds %s, error %v; want invalid and the 5 gone", n, name, ok, held, err)
			}
		}
	}
}

// A text column written from a Numeric24 that overflowed, read into a
// Numeric: the value went beyond the narrow range and may well be inside the
// wide one, so it is NaN there and not an overflow of the wide range.
func TestOverflowTextAcrossWidths(t *testing.T) {
	a := numeric.N192FromInt(600_000_000_000_000_000)
	for _, narrow := range []numeric.N192{a.Add(a), a.Add(a).Neg(), numeric.N192MustFromString("~<1")} {
		col, err := Numeric24Str{Numeric: narrow}.Value()
		if err != nil {
			t.Fatalf("Numeric24Str(%s).Value(): %v", narrow, err)
		}
		var wide NumericStr
		if err := wide.Scan(col); err != nil || !wide.IsNaN() {
			t.Errorf("NumericStr.Scan(%v) = %s, %v; want NaN", col, wide.Numeric, err)
		}
		var null NullNumericStr
		if err := null.Scan(col); err != nil || !null.Valid || !null.IsNaN() {
			t.Errorf("NullNumericStr.Scan(%v) = %s, %v, %v; want NaN", col, null.Numeric, null.Valid, err)
		}
		var back Numeric24Str
		if err := back.Scan(col); err != nil || back.Numeric != narrow {
			t.Errorf("Numeric24Str.Scan(%v) = %s, %v; want %s", col, back.Numeric, err, narrow)
		}
	}
}
