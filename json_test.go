package numeric

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"io"
	"strings"
	"testing"
)

// MarshalJSONTo, the streaming method, is held to MarshalJSON: whatever that
// writes, it writes, through encoding/json and through encoding/json/v2. And
// both packages are held to UnmarshalJSON on what they read.

// jsonValue is what the tests need of a value, and jsonPointer of its
// pointer.
type jsonValue[T any] interface {
	num[T]
	comparable
	MarshalJSON() ([]byte, error)
	MarshalJSONTo(enc *jsontext.Encoder) error
}

type jsonPointer[T any] interface {
	*T
	UnmarshalJSON(data []byte) error
}

// jsonSpecials are the values with something other than digits to write.
var jsonSpecials = []string{
	"0", "-0", "~0", "~-0", "~~0", "1", "-1", "0.1", "-0.000000000000000000000000000000000001",
	"12345.6789", "~0.333333333333333333333333333333333333", "~~1.5", "~-2", "~~-2",
	"NaN", "999999999999999999", "-999999999999999999.999999999999999999999999999999999999",
}

func jsonCases[T jsonValue[T]](t *testing.T, k kind[T], count int) []T {
	t.Helper()
	texts := append([]string(nil), jsonSpecials...)
	texts = append(texts, fastOperands(t, k, seeded(131), count)...)
	vals := make([]T, 0, len(texts))
	for _, s := range texts {
		v, err := k.parse(s)
		if err != nil {
			t.Fatalf("%s: cannot read %q: %v", k.name, s, err)
		}
		vals = append(vals, v)
	}

	// Overflows, certain and not, of either sign. Their text is a '<' and
	// the largest value of the type, so it is made here and not spelled out.
	big, err := k.parse(strings.Repeat("9", k.wholeDigits))
	if err != nil {
		t.Fatal(err)
	}
	third := k.fromInt(1).Div(k.fromInt(3))
	over, doubtful := big.Mul(big), big.Add(third).Mul(big)
	if !strings.HasPrefix(over.String(), "<") || !strings.HasPrefix(doubtful.String(), "~<") {
		t.Fatalf("%s: the overflows are %s and %s", k.name, over, doubtful)
	}
	return append(vals, over, over.Neg(), doubtful, doubtful.Neg())
}

func TestJSONStreamingMarshal(t *testing.T) {
	t.Run("Numeric24", func(t *testing.T) { testJSONStreamingMarshal(t, kind24) })
	t.Run("Numeric", func(t *testing.T) { testJSONStreamingMarshal(t, kind32) })
}

func testJSONStreamingMarshal[T jsonValue[T]](t *testing.T, k kind[T]) {
	count := 600
	if quick() {
		count = 150
	}
	var out bytes.Buffer
	enc := jsontext.NewEncoder(&out)
	for _, v := range jsonCases(t, k, count) {
		want, err := v.MarshalJSON()
		if err != nil {
			t.Fatalf("%s: MarshalJSON: %v", v, err)
		}

		got, err := jsonv2.Marshal(v)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%s: encoding/json/v2 writes %s (%v), MarshalJSON %s", v, got, err, want)
		}

		// encoding/json escapes '<', and nothing else these values hold.
		escaped := bytes.ReplaceAll(want, []byte("<"), []byte(`\u003c`))
		got, err = json.Marshal(v)
		if err != nil || !bytes.Equal(got, escaped) {
			t.Fatalf("%s: encoding/json writes %s (%v), want %s", v, got, err, escaped)
		}

		// Straight to an encoder, which ends each top-level value with a
		// new line.
		out.Reset()
		if err := v.MarshalJSONTo(enc); err != nil {
			t.Fatalf("%s: MarshalJSONTo: %v", v, err)
		}
		if got := strings.TrimSuffix(out.String(), "\n"); got != string(want) {
			t.Fatalf("%s: MarshalJSONTo writes %s, MarshalJSON %s", v, got, want)
		}
	}
}

func TestJSONStreamingUnmarshal(t *testing.T) {
	t.Run("Numeric24", func(t *testing.T) { testJSONStreamingUnmarshal[Numeric24](t, kind24) })
	t.Run("Numeric", func(t *testing.T) { testJSONStreamingUnmarshal[Numeric](t, kind32) })
}

func testJSONStreamingUnmarshal[T jsonValue[T], P jsonPointer[T]](t *testing.T, k kind[T]) {
	count := 600
	if quick() {
		count = 150
	}
	cases := jsonCases(t, k, count)
	inputs := make([]string, 0, 40+2*len(cases))
	inputs = append(inputs,
		// Bare numbers, and strings with what a string may hold.
		`0`, `-0`, `1.5`, `-12345.6789`, `1e3`, `1E-2`, `0.1234567890123456789012345678901234567890`,
		`"1.5"`, `"NaN"`, `"<"`, `"\u003c"`, `"~\u003C"`, `"-<"`, `"~~1.5"`, `"\u0031\u002e5"`, `"1\/2"`,
		// Padded, as a document may be.
		" \t\r\n\"2.5\" \n", ` 7 `,
		// Not numbers.
		`true`, `false`, `{}`, `{"a":1}`, `[]`, `[1,2]`, `""`, `"abc"`, `"1.5x"`, `"\ud800"`, `"~~~1"`, `"1 "`,
	)
	for _, v := range cases {
		data, _ := v.MarshalJSON()
		inputs = append(inputs, string(data), strings.ReplaceAll(string(data), "<", `\u003c`))
	}

	sentinel := k.fromInt(7)
	for _, in := range inputs {
		direct := sentinel
		directErr := P(&direct).UnmarshalJSON(bytes.TrimSpace([]byte(in)))

		for name, unmarshal := range map[string]func([]byte, any) error{
			"encoding/json":    json.Unmarshal,
			"encoding/json/v2": func(b []byte, v any) error { return jsonv2.Unmarshal(b, v) },
		} {
			got := sentinel
			err := unmarshal([]byte(in), &got)
			if (err == nil) != (directErr == nil) {
				t.Fatalf("%s reading %s: error %v, UnmarshalJSON gives %v", name, in, err, directErr)
			}
			if got != direct {
				t.Fatalf("%s reading %s: gives %s, UnmarshalJSON %s", name, in, got, direct)
			}
			if err != nil && got != sentinel {
				t.Fatalf("%s reading %s: failed and changed the value to %s", name, in, got)
			}
			// The package's error survives the wrapping, where the JSON
			// itself is sound: a lone surrogate is refused by the newer
			// decoder before the value is asked to read it.
			sound := jsontext.Value(in).IsValid()
			if err != nil && sound && errors.Is(directErr, ErrParseFormatNumeric) && !errors.Is(err, ErrParseFormatNumeric) {
				t.Fatalf("%s reading %s: the error %v has lost ErrParseFormatNumeric", name, in, err)
			}

			// The same value inside a document.
			var doc struct {
				Before int
				V      T
				After  []T
			}
			doc.V = sentinel
			err = unmarshal([]byte(`{"Before":1,"V":`+in+`,"After":[`+in+`,`+in+`]}`), &doc)
			if (err == nil) != (directErr == nil) {
				t.Fatalf("%s reading %s in a document: error %v, UnmarshalJSON gives %v", name, in, err, directErr)
			}
			if err == nil && (doc.V != direct || len(doc.After) != 2 || doc.After[0] != direct || doc.After[1] != direct) {
				t.Fatalf("%s reading %s in a document: gives %s and %v, want %s", name, in, doc.V, doc.After, direct)
			}
		}
	}
}

// JSON null leaves a value unchanged, whichever package is reading, as it
// does for a big.Int. The newer package sets its own numbers to zero.
func TestJSONStreamingNull(t *testing.T) {
	type doc struct {
		I int
		N Numeric
		S Numeric24
		P *Numeric
		L []Numeric
	}
	seven := FromInt(7)
	fresh := func() doc {
		return doc{7, seven, Numeric24FromInt(7), &seven, []Numeric{seven}}
	}
	in := []byte(`{"I":null,"N":null,"S":null,"P":null,"L":[null]}`)

	old := fresh()
	if err := json.Unmarshal(in, &old); err != nil {
		t.Fatal(err)
	}
	if old.I != 7 || old.N != seven || old.S != Numeric24FromInt(7) || old.P != nil || len(old.L) != 1 || old.L[0] != seven {
		t.Fatalf("encoding/json reading nulls: %+v, want the int and the numbers left at 7", old)
	}

	v2 := fresh()
	if err := jsonv2.Unmarshal(in, &v2); err != nil {
		t.Fatal(err)
	}
	// The newer package does not merge into the elements of a slice: it
	// clears each before reading into it, so that one is zero.
	if v2.I != 0 || v2.N != seven || v2.S != Numeric24FromInt(7) || v2.P != nil || len(v2.L) != 1 || v2.L[0] != Zero {
		t.Fatalf("encoding/json/v2 reading nulls: %+v, want the int zero and the fields left at 7", v2)
	}

	// Called directly, the same.
	n := seven
	if err := n.UnmarshalJSON([]byte("null")); err != nil || n != seven {
		t.Fatalf("UnmarshalJSON(null) gives %s, %v", n, err)
	}
}

func TestJSONStreamingDocuments(t *testing.T) {
	type inner struct {
		Price Numeric   `json:"price"`
		Qty   Numeric24 `json:"qty"`
	}
	type doc struct {
		Levels []inner              `json:"levels"`
		Named  map[string]Numeric   `json:"named"`
		Keyed  map[Numeric24]string `json:"keyed"`
		Maybe  *Numeric             `json:"maybe"`
		Fixed  [2]Numeric24         `json:"fixed"`
	}
	third := FromInt(1).Div(FromInt(3))
	big := MustFromString(strings.Repeat("9", 36))
	want := doc{
		Levels: []inner{{MustFromString("101.25"), Numeric24FromInt(3)}, {NaN(), MustFromString("-0.5").Numeric24()}},
		Named:  map[string]Numeric{"third": third, "over": big.Mul(big)},
		Keyed:  map[Numeric24]string{Numeric24FromInt(2): "two"},
		Maybe:  &third,
		Fixed:  [2]Numeric24{Numeric24FromInt(1), Numeric24FromInt(-1)},
	}
	check := func(name string, got doc, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(got.Levels) != 2 || got.Levels[0] != want.Levels[0] || !got.Levels[1].Price.IsNaN() || got.Levels[1].Qty != want.Levels[1].Qty {
			t.Fatalf("%s: levels %v", name, got.Levels)
		}
		if got.Named["third"] != third || !got.Named["over"].HasOverflow() || got.Keyed[Numeric24FromInt(2)] != "two" {
			t.Fatalf("%s: maps %v %v", name, got.Named, got.Keyed)
		}
		if got.Maybe == nil || *got.Maybe != third || got.Fixed != want.Fixed {
			t.Fatalf("%s: %v %v", name, got.Maybe, got.Fixed)
		}
	}

	oldText, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	newText, err := jsonv2.Marshal(want, jsonv2.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	// Each package reads what the other wrote.
	for name, text := range map[string][]byte{"written by encoding/json": oldText, "written by encoding/json/v2": newText} {
		var a, b doc
		err := json.Unmarshal(text, &a)
		check(name+", read by encoding/json", a, err)
		err = jsonv2.Unmarshal(text, &b)
		check(name+", read by encoding/json/v2", b, err)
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

func TestJSONStreamingAllocations(t *testing.T) {
	if SkipAllocationTests() {
		t.Skip("allocation counts mean nothing under coverage or the race detector")
	}
	wide := MustFromString("-123456789012345678901234567890123456.123456789012345678901234567890123456")
	narrow, _ := Numeric24FromString("~-123456789012345678.123456789012345678901234567890123456")
	type level struct {
		Price Numeric   `json:"price"`
		Qty   Numeric24 `json:"qty"`
	}
	rec := level{wide, narrow}

	enc := jsontext.NewEncoder(io.Discard)
	var err error
	for name, run := range map[string]func(){
		"Numeric.MarshalJSONTo":   func() { err = wide.MarshalJSONTo(enc) },
		"Numeric24.MarshalJSONTo": func() { err = narrow.MarshalJSONTo(enc) },
		"MarshalEncode of a struct with both": func() {
			err = jsonv2.MarshalEncode(enc, &rec)
		},
	} {
		run() // the first use sizes the encoder's buffer
		if n := testing.AllocsPerRun(200, run); n != 0 || err != nil {
			t.Errorf("%s: %v allocations, error %v", name, n, err)
		}
	}

	// Reading goes through UnmarshalJSON, which does not allocate either.
	var back level
	recText, _ := jsonv2.Marshal(&rec)
	recDec := jsontext.NewDecoder(&repeated{text: string(recText) + "\n"})
	read := func() { err = jsonv2.UnmarshalDecode(recDec, &back) }
	read()
	if n := testing.AllocsPerRun(300, read); n != 0 || err != nil {
		t.Errorf("UnmarshalDecode of a struct with both: %v allocations, error %v", n, err)
	}
	if back != rec {
		t.Errorf("the struct read back as %+v, want %+v", back, rec)
	}
}

// FuzzJSON holds encoding/json/v2 to UnmarshalJSON on any valid JSON value,
// and checks that what is read survives being written and read again.
func FuzzJSON(f *testing.F) {
	for _, s := range []string{
		`0`, `-1.5`, `"1.5"`, `"NaN"`, `"\u003c"`, `"~~1"`, `null`, `true`, `{"a":[1]}`, ` "2" `, `1e400`, `"\ud83d\ude00"`,
		`"0.000000000000000000000000000000000001"`, `123456789012345678901234567890123456789`,
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if !jsontext.Value(data).IsValid() {
			return
		}
		trimmed := bytes.TrimSpace(data)
		if string(trimmed) == "null" {
			return // TestJSONStreamingNull
		}
		sentinel := FromInt(7)
		direct, got := sentinel, sentinel
		directErr := direct.UnmarshalJSON(trimmed)
		err := jsonv2.Unmarshal(data, &got)
		if (err == nil) != (directErr == nil) || got != direct {
			t.Fatalf("%q: encoding/json/v2 gives %s, %v; UnmarshalJSON gives %s, %v", data, got, err, direct, directErr)
		}

		sentinel24 := Numeric24FromInt(7)
		direct24, got24 := sentinel24, sentinel24
		directErr = direct24.UnmarshalJSON(trimmed)
		err = jsonv2.Unmarshal(data, &got24)
		if (err == nil) != (directErr == nil) || got24 != direct24 {
			t.Fatalf("%q: encoding/json/v2 gives Numeric24 %s, %v; UnmarshalJSON gives %s, %v", data, got24, err, direct24, directErr)
		}
		if directErr != nil {
			return
		}

		text, err := jsonv2.Marshal(got)
		if err != nil {
			t.Fatalf("%q: cannot write %s: %v", data, got, err)
		}
		var again Numeric
		if err := jsonv2.Unmarshal(text, &again); err != nil || again != got {
			t.Fatalf("%q: %s written as %s reads back as %s, %v", data, got, text, again, err)
		}
	})
}
