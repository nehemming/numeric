package nsql_test

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"io"
	"testing"

	"github.com/nehemming/numeric"
)

// MarshalJSONTo of the nullable types is held to MarshalJSON, and both
// encoding/json and encoding/json/v2 to UnmarshalJSON on what they read.

type nullJSONValue interface {
	comparable
	MarshalJSON() ([]byte, error)
	MarshalJSONTo(enc *jsontext.Encoder) error
}

type nullJSONPointer[T any] interface {
	*T
	UnmarshalJSON(data []byte) error
}

func TestNullableStreamingJSON(t *testing.T) {
	wide := numeric.MustFromString
	narrow := func(s string) numeric.N192 {
		v, err := numeric.N192FromString(s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	texts := []string{"0", "42", "-3.14", "NaN", "~0.333333333333333333333333333333333333", "~~1.5"}

	t.Run("NullNumericVal", func(t *testing.T) {
		cases := make([]NullNumericVal, 0, len(texts)+2)
		for _, s := range texts {
			cases = append(cases, NullNumericVal{Numeric: wide(s), Valid: true})
		}
		big := wide("999999999999999999999999999999999999")
		cases = append(cases, NullNumericVal{Numeric: big.Mul(big), Valid: true}, NullNumericVal{Numeric: numeric.NaN(), Valid: false})
		testNullableStreamingJSON(t, cases)
	})
	t.Run("NullNumericStr", func(t *testing.T) {
		cases := make([]NullNumericStr, 0, len(texts)+2)
		for _, s := range texts {
			cases = append(cases, NullNumericStr{Numeric: wide(s), Valid: true})
		}
		big := wide("999999999999999999999999999999999999")
		cases = append(cases, NullNumericStr{Numeric: big.Mul(big).Neg(), Valid: true}, NullNumericStr{Numeric: numeric.NaN(), Valid: false})
		testNullableStreamingJSON(t, cases)
	})
	t.Run("NullNumeric24Val", func(t *testing.T) {
		cases := make([]NullNumeric24Val, 0, len(texts)+2)
		for _, s := range texts {
			cases = append(cases, NullNumeric24Val{Numeric: narrow(s), Valid: true})
		}
		big := narrow("999999999999999999")
		cases = append(cases, NullNumeric24Val{Numeric: big.Mul(big), Valid: true}, NullNumeric24Val{Numeric: numeric.N192NaN(), Valid: false})
		testNullableStreamingJSON(t, cases)
	})
	t.Run("NullNumeric24Str", func(t *testing.T) {
		cases := make([]NullNumeric24Str, 0, len(texts)+2)
		for _, s := range texts {
			cases = append(cases, NullNumeric24Str{Numeric: narrow(s), Valid: true})
		}
		big := narrow("999999999999999999")
		cases = append(cases, NullNumeric24Str{Numeric: big.Mul(big).Neg(), Valid: true}, NullNumeric24Str{Numeric: numeric.N192NaN(), Valid: false})
		testNullableStreamingJSON(t, cases)
	})
}

func testNullableStreamingJSON[T nullJSONValue, P nullJSONPointer[T]](t *testing.T, cases []T) {
	t.Helper()
	inputs := make([]string, 0, 10+2*len(cases))
	inputs = append(inputs, `null`, ` null `, `1.5`, `"2.5"`, `"NaN"`, `true`, `{}`, `[null]`, `""`, `"1e"`)
	var out bytes.Buffer
	enc := jsontext.NewEncoder(&out)
	sawNull := false
	for _, v := range cases {
		want, err := v.MarshalJSON()
		if err != nil {
			t.Fatalf("%v: MarshalJSON: %v", v, err)
		}
		sawNull = sawNull || string(want) == "null"

		got, err := jsonv2.Marshal(v)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%v: encoding/json/v2 writes %s (%v), MarshalJSON %s", v, got, err, want)
		}
		escaped := bytes.ReplaceAll(want, []byte("<"), []byte(`\u003c`))
		got, err = json.Marshal(v)
		if err != nil || !bytes.Equal(got, escaped) {
			t.Fatalf("%v: encoding/json writes %s (%v), want %s", v, got, err, escaped)
		}
		out.Reset()
		if err := v.MarshalJSONTo(enc); err != nil || out.String() != string(want)+"\n" {
			t.Fatalf("%v: MarshalJSONTo writes %q (%v), MarshalJSON %s", v, out.String(), err, want)
		}
		inputs = append(inputs, string(want), string(escaped))
	}
	if !sawNull {
		t.Fatal("no case is written as null")
	}

	// Every input is read into every starting value, so that a null is seen
	// to replace a valid number and a number to replace a null.
	for _, in := range inputs {
		for _, start := range cases {
			direct := start
			directErr := P(&direct).UnmarshalJSON(bytes.TrimSpace([]byte(in)))
			for name, unmarshal := range map[string]func([]byte, any) error{
				"encoding/json":    json.Unmarshal,
				"encoding/json/v2": func(b []byte, v any) error { return jsonv2.Unmarshal(b, v) },
			} {
				got := start
				err := unmarshal([]byte(in), &got)
				if (err == nil) != (directErr == nil) || got != direct {
					t.Fatalf("%s reading %s into %v: gives %v, %v; UnmarshalJSON gives %v, %v", name, in, start, got, err, direct, directErr)
				}

				doc := struct{ V []T }{[]T{start, start}}
				err = unmarshal([]byte(`{"V":[`+in+`,`+in+`]}`), &doc)
				if (err == nil) != (directErr == nil) {
					t.Fatalf("%s reading %s in a document: %v; UnmarshalJSON gives %v", name, in, err, directErr)
				}
				if err == nil && (len(doc.V) != 2 || doc.V[0] != direct || doc.V[1] != direct) {
					t.Fatalf("%s reading %s in a document: gives %v, want %v", name, in, doc.V, direct)
				}
			}
		}
	}
}

// The types for columns that cannot be NULL get the streaming method from the
// number they hold.
func TestNotNullStreamingJSON(t *testing.T) {
	type row struct {
		A NumericVal
		B NumericStr
		C Numeric24Val
		D Numeric24Str
	}
	n24, _ := numeric.N192FromString("-0.5")
	want := row{
		NumericVal{Numeric: numeric.MustFromString("101.25")}, NumericStr{Numeric: numeric.NaN()},
		Numeric24Val{Numeric: n24}, Numeric24Str{Numeric: numeric.N192FromInt(3)},
	}
	const text = `{"A":"101.25","B":"NaN","C":"-0.5","D":"3"}`
	for name, pkg := range map[string]struct {
		marshal   func(any) ([]byte, error)
		unmarshal func([]byte, any) error
	}{
		"encoding/json":    {json.Marshal, json.Unmarshal},
		"encoding/json/v2": {func(v any) ([]byte, error) { return jsonv2.Marshal(v) }, func(b []byte, v any) error { return jsonv2.Unmarshal(b, v) }},
	} {
		got, err := pkg.marshal(want)
		if err != nil || string(got) != text {
			t.Errorf("%s writes %s (%v), want %s", name, got, err, text)
		}
		var back row
		if err := pkg.unmarshal([]byte(text), &back); err != nil || back != want {
			t.Errorf("%s reads %+v (%v), want %+v", name, back, err, want)
		}
	}
}

func TestNullableStreamingJSONAllocations(t *testing.T) {
	if raceEnabled || testing.CoverMode() != "" {
		t.Skip("allocation counts mean nothing under coverage or the race detector")
	}
	type row struct {
		A NullNumericVal
		B NullNumeric24Str
		C NullNumericStr
	}
	n24, _ := numeric.N192FromString("~-123456789012345678.123456789012345678901234567890123456")
	rec := row{NullNumericVal{Numeric: numeric.MustFromString("12345.6789"), Valid: true}, NullNumeric24Str{Numeric: n24, Valid: true}, NullNumericStr{}}

	enc := jsontext.NewEncoder(io.Discard)
	var err error
	write := func() { err = jsonv2.MarshalEncode(enc, &rec) }
	write()
	if n := testing.AllocsPerRun(200, write); n != 0 || err != nil {
		t.Errorf("writing a row: %v allocations, error %v", n, err)
	}

	text, _ := jsonv2.Marshal(&rec)
	dec := jsontext.NewDecoder(&repeated{text: string(text) + "\n"})
	var back row
	read := func() { err = jsonv2.UnmarshalDecode(dec, &back) }
	read()
	if n := testing.AllocsPerRun(200, read); n != 0 || err != nil {
		t.Errorf("reading a row: %v allocations, error %v", n, err)
	}
	if want := (row{rec.A, rec.B, NullNumericStr{Numeric: numeric.NaN(), Valid: false}}); back != want {
		t.Errorf("the row read back as %+v, want %+v", back, want)
	}
}

// repeated is a reader that gives the same text for ever.
type repeated struct {
	text string
	at   int
}

func (r *repeated) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) {
		c := copy(p[n:], r.text[r.at:])
		n += c
		r.at = (r.at + c) % len(r.text)
	}
	return n, nil
}
