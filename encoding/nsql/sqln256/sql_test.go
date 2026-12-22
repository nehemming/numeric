package sqln256_test

import (
	"bytes"
	"database/sql"
	"database/sql/driver"
	"encoding"
	"encoding/gob"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"testing"

	"github.com/nehemming/numeric/encoding/nsql/sqln256"
	"github.com/nehemming/numeric/n256"
)

// This file is the test of every decimal adapter: it is written for values
// that each decimal type holds, and generated for the others.

// column is what the four adapter types have in common.
type column interface {
	sql.Scanner
	driver.Valuer
	fmt.Stringer
}

// The four types, each new for every use. plain is true of the two for a
// numeric column, and null of the two that can be NULL.
var columns = []struct {
	name        string
	make        func() column
	plain, null bool
}{
	{"NumericVal", func() column { return &sqln256.NumericVal{} }, true, false},
	{"NumericStr", func() column { return &sqln256.NumericStr{} }, false, false},
	{"NullNumericVal", func() column { return &sqln256.NullNumericVal{} }, true, true},
	{"NullNumericStr", func() column { return &sqln256.NullNumericStr{} }, false, true},
}

// tooPrecise is smaller than a single step of any decimal type.
const tooPrecise = "1e-73"

func TestScanAndValue(t *testing.T) {
	for _, c := range columns {
		v := c.make()
		for src, want := range map[any]string{"19.99": "19.99", "-0.5": "-0.5", int64(7): "7", 2.5: "2.5"} {
			if err := v.Scan(src); err != nil || v.String() != want {
				t.Errorf("%s: Scan(%v) = %s, %v; want %s", c.name, src, v, err, want)
			}
			if text, isText := src.(string); isText {
				if err := v.Scan([]byte(text)); err != nil || v.String() != want {
					t.Errorf("%s: Scan(bytes %q) = %s, %v; want %s", c.name, text, v, err, want)
				}
			}
			if got, err := v.Value(); err != nil || got != driver.Value(want) {
				t.Errorf("%s: Value of %s = %v, %v", c.name, want, got, err)
			}
		}

		// What cannot be a number at all, and what is out of range, is
		// refused by every type and leaves the value as it was.
		if err := v.Scan("19.99"); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			src  any
			want error
		}{
			{true, sqln256.ErrCannotCoerceScannedType}, {"x", n256.ErrInvalidCharacter},
			{1e300, n256.ErrFloatOutOfRange}, {math.NaN(), n256.ErrFloatOutOfRange},
		} {
			if err := v.Scan(tc.src); !errors.Is(err, tc.want) || v.String() != "19.99" {
				t.Errorf("%s: Scan(%v) = %v, value now %s; want %v and the value unchanged", c.name, tc.src, err, v, tc.want)
			}
		}
		// The signed endpoints have 19 digits. The two types with 18
		// whole digits must reject both and preserve the previous value.
		for _, endpoint := range []int64{math.MinInt64, math.MaxInt64} {
			err := v.Scan(endpoint)
			if n256.FromInt(endpoint).HasOverflow() {
				if !errors.Is(err, n256.ErrIntegerOutOfRange) || v.String() != "19.99" {
					t.Errorf("%s: Scan(%d) = %v, value now %s", c.name, endpoint, err, v)
				}
			} else if want := strconv.FormatInt(endpoint, 10); err != nil || v.String() != want {
				t.Errorf("%s: Scan(%d) = %s, %v, want %s", c.name, endpoint, v, err, want)
			}
		}

		// A numeric column holds plain numbers; a text column holds anything
		// the type can write.
		for _, src := range []string{"NaN", "~1", "~~1", "<1", tooPrecise} {
			w := c.make()
			if err := w.Scan("19.99"); err != nil {
				t.Fatal(err)
			}
			err := w.Scan(src)
			switch {
			case c.plain && (!errors.Is(err, sqln256.ErrIsUnderOverNaN) || w.String() != "19.99"):
				t.Errorf("%s: Scan(%q) = %v, value now %s; want it refused", c.name, src, err, w)
			case !c.plain && (err != nil || w.String() == "19.99"):
				t.Errorf("%s: Scan(%q) = %s, %v; want it read", c.name, src, w, err)
			case !c.plain:
				want, _ := n256.FromString(src)
				if got, err := w.Value(); err != nil || got != driver.Value(want.String()) {
					t.Errorf("%s: Value of %q = %v, %v; want %s", c.name, src, got, err, want)
				}
			}
		}

		// NULL.
		w := c.make()
		err := w.Scan(nil)
		got, valErr := w.Value()
		switch {
		case c.null && (err != nil || got != nil || valErr != nil || w.String() != "null"):
			t.Errorf("%s: NULL read as %s (%v) and written as %v (%v)", c.name, w, err, got, valErr)
		case !c.null && c.plain && !errors.Is(err, sqln256.ErrCannotCoerceScannedType):
			t.Errorf("%s: Scan(nil) = %v; want it refused", c.name, err)
		case !c.null && !c.plain && (err != nil || got != driver.Value("NaN")):
			t.Errorf("%s: NULL read as %s (%v) and written as %v", c.name, w, err, got)
		}
	}
}

func TestInexactValues(t *testing.T) {
	third := n256.One(false).Div(n256.FromInt(3))
	for _, n := range []n256.Numeric{third, n256.NaN(), n256.MustFromString("<1"), third.Mul(n256.FromInt(3))} {
		if _, err := (sqln256.NumericVal{Numeric: n}).Value(); !errors.Is(err, sqln256.ErrIsUnderOverNaN) {
			t.Errorf("NumericVal wrote %s: %v", n, err)
		}
		if _, err := (sqln256.NullNumericVal{Numeric: n, Valid: true}).Value(); !errors.Is(err, sqln256.ErrIsUnderOverNaN) {
			t.Errorf("NullNumericVal wrote %s: %v", n, err)
		}
		if got, err := (sqln256.NumericStr{Numeric: n}).Value(); err != nil || got != driver.Value(n.String()) {
			t.Errorf("NumericStr wrote %s as %v, %v", n, got, err)
		}
		if got, err := (sqln256.NullNumericStr{Numeric: n, Valid: true}).Value(); err != nil || got != driver.Value(n.String()) {
			t.Errorf("NullNumericStr wrote %s as %v, %v", n, got, err)
		}
		// OrNull stores NULL in place of what Value refuses.
		for _, null := range []sqln256.NullNumericVal{
			sqln256.NumericVal{Numeric: n}.OrNull(), sqln256.NullNumericVal{Numeric: n, Valid: true}.OrNull(),
		} {
			if got, err := null.Value(); null.Valid || got != nil || err != nil {
				t.Errorf("OrNull of %s is %v, written as %v (%v)", n, null, got, err)
			}
		}
	}
	two := n256.FromInt(2)
	if got := (sqln256.NumericVal{Numeric: two}).OrNull(); !got.Valid || got.Numeric != two || got.OrNull() != got {
		t.Errorf("OrNull of 2 = %v", got)
	}
	if got := (sqln256.NullNumericVal{Numeric: two}).OrNull(); got.Valid {
		t.Errorf("OrNull of NULL = %v", got)
	}
}

// nullable is what the two types that can be NULL share.
type nullable interface {
	fmt.Formatter
	fmt.Stringer
	json.Marshaler
	encoding.TextMarshaler
	encoding.TextAppender
	encoding.BinaryMarshaler
	encoding.BinaryAppender
}

type nullableIn interface {
	json.Unmarshaler
	encoding.TextUnmarshaler
	encoding.BinaryUnmarshaler
	nullable
}

func TestNullableEncodings(t *testing.T) {
	five := n256.MustFromString("5.25")
	for name, pair := range map[string]struct {
		valid, null nullable
		fresh       func() nullableIn
		isValid     func(nullableIn) bool
	}{
		"NullNumericVal": {
			sqln256.NullNumericVal{Numeric: five, Valid: true}, sqln256.NullNumericVal{},
			func() nullableIn { return &sqln256.NullNumericVal{} },
			func(v nullableIn) bool { return v.(*sqln256.NullNumericVal).Valid },
		},
		"NullNumericStr": {
			sqln256.NullNumericStr{Numeric: five, Valid: true}, sqln256.NullNumericStr{},
			func() nullableIn { return &sqln256.NullNumericStr{} },
			func(v nullableIn) bool { return v.(*sqln256.NullNumericStr).Valid },
		},
	} {
		if got := fmt.Sprintf("%v|%s|%.1f|%s", pair.null, pair.null, pair.null, pair.null.String()); got != "null|null|null|null" {
			t.Errorf("%s: an invalid value prints as %q", name, got)
		}
		if got := fmt.Sprintf("%v|%s|%.1f|%s", pair.valid, pair.valid, pair.valid, pair.valid.String()); got != fmt.Sprintf("5.25|5.25|%.1f|5.25", five) {
			t.Errorf("%s: a valid value prints as %q", name, got)
		}

		type encoder struct {
			what       string
			out        func(nullable) ([]byte, error)
			in         func(nullableIn, []byte) error
			null, junk string
		}
		for _, e := range []encoder{
			{"JSON", nullable.MarshalJSON, nullableIn.UnmarshalJSON, "null", `"x"`},
			{"text", nullable.MarshalText, nullableIn.UnmarshalText, "", "x"},
			{"binary", nullable.MarshalBinary, nullableIn.UnmarshalBinary, "\x00", "xy"},
		} {
			wire, err := e.out(pair.valid)
			back := pair.fresh()
			if err != nil || e.in(back, wire) != nil || !pair.isValid(back) || back.String() != "5.25" {
				t.Errorf("%s %s: %q read back as %s (%v)", name, e.what, wire, back, err)
			}
			// On an error the value is left as it was.
			if e.in(back, []byte(e.junk)) == nil || !pair.isValid(back) || back.String() != "5.25" {
				t.Errorf("%s %s: junk left %s", name, e.what, back)
			}
			wire, err = e.out(pair.null)
			if err != nil || string(wire) != e.null || e.in(back, wire) != nil || pair.isValid(back) || back.String() != "null" {
				t.Errorf("%s %s: an invalid value is %q, read back as %s (%v)", name, e.what, wire, back, err)
			}
		}
		if got, _ := pair.valid.AppendText([]byte("x")); string(got) != "x5.25" {
			t.Errorf("%s: AppendText appended %q", name, got)
		}
		if got, _ := pair.null.AppendText([]byte("x")); string(got) != "x" {
			t.Errorf("%s: AppendText of an invalid value appended %q", name, got)
		}
		if got, _ := pair.null.AppendBinary([]byte("x")); string(got) != "x\x00" {
			t.Errorf("%s: AppendBinary of an invalid value appended %q", name, got)
		}
	}
}

type row struct {
	A sqln256.NullNumericVal `json:"a"`
	B sqln256.NullNumericVal `json:"b"`
	C sqln256.NullNumericStr `json:"c"`
	D sqln256.NullNumericStr `json:"d"`
	E sqln256.NumericVal     `json:"e"`
	F sqln256.NumericStr     `json:"f"`
}

func TestRows(t *testing.T) {
	five, third := n256.MustFromString("5.25"), n256.One(false).Div(n256.FromInt(3))
	in := row{
		A: sqln256.NullNumericVal{Numeric: five, Valid: true}, B: sqln256.NullNumericVal{Numeric: n256.NaN()},
		C: sqln256.NullNumericStr{Numeric: third, Valid: true}, D: sqln256.NullNumericStr{Numeric: n256.NaN()},
		E: sqln256.NumericVal{Numeric: five}, F: sqln256.NumericStr{Numeric: third},
	}
	out, err := json.Marshal(in)
	want := fmt.Sprintf(`{"a":"5.25","b":null,"c":%q,"d":null,"e":"5.25","f":%q}`, third, third)
	if err != nil || string(out) != want {
		t.Fatalf("JSON = %s, %v; want %s", out, err, want)
	}
	back := row{B: in.A, D: in.C}
	if err := json.Unmarshal(out, &back); err != nil || fmt.Sprint(back) != fmt.Sprint(in) || back.B.Valid || back.D.Valid {
		t.Errorf("JSON read back as %v (%v), want %v", back, err, in)
	}
	var wire bytes.Buffer
	var fromGob row
	if err := gob.NewEncoder(&wire).Encode(in); err != nil {
		t.Fatal(err)
	}
	if err := gob.NewDecoder(&wire).Decode(&fromGob); err != nil || fmt.Sprint(fromGob) != fmt.Sprint(in) || !fromGob.A.Valid || fromGob.B.Valid {
		t.Errorf("gob read back as %v (%v), want %v", fromGob, err, in)
	}
}
