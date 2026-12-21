package numeric

import (
	"encoding"
	"encoding/json"
	"strings"
	"testing"
)

// The fuzz targets run their seed corpus as part of an ordinary go test, and
// explore further with, for example:
//
//	go test -run '^$' -fuzz FuzzParse -fuzztime 1m

var fuzzSeeds = []string{
	"", "0", "-0", "+1", "1", "-1", "0.1", ".5", "5.", "1e3", "1E-3", "1e+3", "NaN", "~1", "<1", "-<1", "~<1", "~-0", "~~1", "~~-0", "~~~1",
	"999999999999999999", "1000000000000000000", "999999999999999999.999999999999999999999999999999999999",
	"999999999999999999999999999999999999.999999999999999999999999999999999999",
	"1000000000000000000000000000000000000", "0.0000000000000000000000000000000000001",
	"0.000000000000000000000000000000000001", "123456789.123456789", "1000000000", "0.000000001",
	"-93758924720332047.05", "0.3", "277080000003010090.00020002", "-80.050631771",
	"9.999999999999999999999999999999999999", "-2.00000000000000000060002",
	"1-2", "1.5-", "1-e5", "+", "-", ".", "e", "1e", "1e9223372036854775808", "1e18446744073709551617",
	"0e99", "1e-99", " 1 ", "\t1\n", "1 2", "1,000", "0x10", "١٢٣", "1\x00", "--1", "~~1", "<<1", "1.2.3", "Inf", "nan",
	// The text of an overflow, in each type: the narrow one's is not an
	// overflow of the wide one.
	"<999999999999999999.999999999999999999999999999999999999", "-<999999999999999999.999999999999999999999999999999999999",
	"~<999999999999999999.999999999999999999999999999999999999",
	"<999999999999999999999999999999999999.999999999999999999999999999999999999",
	"~-<999999999999999999999999999999999999.999999999999999999999999999999999999",
}

// checkParsed checks what must hold for the result of parsing any input.
func checkParsed[T num[T], P numPtr[T]](t *testing.T, k kind[T], in string, v T, err error) {
	t.Helper()
	if err != nil {
		if !v.IsNaN() {
			t.Fatalf("%s: parse %q failed (%v) but returned %s, want NaN", k.name, in, err, v)
		}
		if n := len(err.Error()); n > 400 {
			t.Fatalf("%s: parse error for a %d byte input is %d bytes long", k.name, len(in), n)
		}
		return
	}

	// Text is canonical: it reads back as the same value and prints the same.
	text := v.String()
	back, err := k.parse(text)
	if err != nil || any(back) != any(v) {
		t.Fatalf("%s: %q printed as %q, which read back as %s (%v)", k.name, in, text, back, err)
	}
	for _, c := range []byte(text) {
		if (c < '0' || c > '9') && !strings.ContainsRune("~<-.NaN", rune(c)) {
			t.Fatalf("%s: %q printed as %q", k.name, in, text)
		}
	}

	// Binary and JSON are lossless.
	bin, err := any(v).(encoding.BinaryMarshaler).MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var fromBin T
	if err := P(&fromBin).UnmarshalBinary(bin); err != nil || any(fromBin) != any(v) {
		t.Fatalf("%s: %q did not survive binary: %s (%v)", k.name, in, fromBin, err)
	}
	js, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var fromJSON T
	if err := json.Unmarshal(js, P(&fromJSON)); err != nil || any(fromJSON) != any(v) {
		t.Fatalf("%s: %q did not survive JSON %s: %s (%v)", k.name, in, js, fromJSON, err)
	}

	// The value is self-consistent.
	if v.Cmp(v) != 0 || v.IsEqual(v) == v.IsNaN() { //nolint:gocritic // comparing a value with itself is the point
		t.Fatalf("%s: %q does not compare with itself", k.name, in)
	}
	if !v.IsNaN() && any(v.Neg().Neg()) != any(v) {
		t.Fatalf("%s: negating %q twice gave %s", k.name, in, v.Neg().Neg())
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range fuzzSeeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, in string) {
		n, err := Numeric24FromString(in)
		checkParsed(t, kind24, in, n, err)
		nb, errb := Numeric24FromBytes([]byte(in))
		if nb != n || (err == nil) != (errb == nil) {
			t.Fatalf("Numeric24FromBytes(%q) = %s, %v; Numeric24FromString gave %s, %v", in, nb, errb, n, err)
		}

		w, err32 := FromString(in)
		checkParsed(t, kind32, in, w, err32)
		wb, errb := FromBytes([]byte(in))
		if wb != w || (err32 == nil) != (errb == nil) {
			t.Fatalf("FromBytes(%q) = %s, %v; FromString gave %s, %v", in, wb, errb, w, err32)
		}

		// The two widths accept the same language and agree wherever the
		// narrow one can hold the value.
		if (err == nil) != (err32 == nil) {
			t.Fatalf("%q: Numeric24 error %v, Numeric error %v", in, err, err32)
		}
		if err != nil {
			return
		}
		if !n.HasOverflow() && n.String() != w.String() {
			t.Fatalf("%q: Numeric24 %s, Numeric %s", in, n, w)
		}

		// The Append forms write the same text as the string forms, in place
		// when there is room, and nothing beyond it, whatever spare capacity
		// the buffer happens to have.
		spare, places := len(in)*37%200, len(in)%40
		checkAppend(t, spare, w.String(), func(b []byte) []byte { out, _ := w.AppendText(b); return out })
		checkAppend(t, spare, n.String(), func(b []byte) []byte { out, _ := n.AppendText(b); return out })
		checkAppend(t, spare, w.StringFixed(places), func(b []byte) []byte { return w.AppendFixed(b, places) })
		checkAppend(t, spare, n.StringFixed(places), func(b []byte) []byte { return n.AppendFixed(b, places) })
		if !n.HasOverflow() && n.Numeric().Numeric24() != n {
			t.Fatalf("%q: %s changed on the way through Numeric", in, n)
		}
		// Narrowing gives what the narrow parse gave. When that is an overflow
		// the two may differ in the inexact flag: the parser reports a plain
		// overflow, while narrowing carries over the taint of a wide value
		// that had already lost digits.
		//
		// One text is an overflow to the narrow type and NaN to the wide one:
		// the narrow type's own overflow, written with a "<". It says only
		// that a value is beyond the narrow range, which the wide type cannot
		// place, and NaN stays NaN when narrowed.
		narrowed := w.Numeric24()
		switch {
		case n.HasOverflow() && w.IsNaN():
			if !strings.Contains(in, "<") || !narrowed.IsNaN() {
				t.Fatalf("%q: Numeric24 %s, Numeric %s narrowed to %s, want NaN for overflow text only", in, n, w, narrowed)
			}
		case n.HasOverflow():
			if !narrowed.HasOverflow() || narrowed.Sign() != n.Sign() {
				t.Fatalf("%q: Numeric %s narrowed to %s, want %s", in, w, narrowed, n)
			}
		case narrowed != n:
			t.Fatalf("%q: Numeric %s narrowed to %s, want %s", in, w, narrowed, n)
		}
	})
}

// checkAppend calls an Append method on the start of a filled buffer with
// spare bytes of room and checks that it wrote want and nothing else.
func checkAppend(t *testing.T, spare int, want string, appendTo func([]byte) []byte) {
	t.Helper()
	const prefix, filler = "=>", 0xAA
	line := make([]byte, len(prefix)+spare)
	copy(line, prefix)
	for i := len(prefix); i < len(line); i++ {
		line[i] = filler
	}
	got := appendTo(line[:len(prefix)])
	if string(got) != prefix+want {
		t.Fatalf("appending %q with %d spare bytes gave %q", want, spare, got)
	}
	if inPlace := &got[0] == &line[0]; inPlace != (spare >= len(want)) {
		t.Fatalf("appending %q with %d spare bytes: written in place is %v", want, spare, inPlace)
	}
	for i := len(prefix) + len(want); i < len(line); i++ {
		if line[i] != filler {
			t.Fatalf("appending %q with %d spare bytes also changed the byte %d places after it", want, spare, i-len(prefix)-len(want)+1)
		}
	}
}

// finite returns the canonical text of in for k, and whether in is a finite
// exact value the math/big oracle can model.
func finite[T num[T]](k kind[T], in string) (string, bool) {
	v, err := k.parse(in)
	if err != nil || v.IsNaN() || v.HasOverflow() || !v.IsExact() {
		return "", false
	}
	return v.String(), true
}

func FuzzArithmetic(f *testing.F) {
	for i, s := range fuzzSeeds {
		f.Add(s, fuzzSeeds[(i*7+3)%len(fuzzSeeds)])
	}
	f.Fuzz(func(t *testing.T, a, b string) {
		if xs, ok := finite(kind24, a); ok {
			if ys, ok := finite(kind24, b); ok {
				checkArithmetic(t, kind24, xs, ys)
			}
		}
		if xs, ok := finite(kind32, a); ok {
			if ys, ok := finite(kind32, b); ok {
				checkArithmetic(t, kind32, xs, ys)
			}
		}
	})
}

func FuzzRound(f *testing.F) {
	for i, s := range fuzzSeeds {
		f.Add(s, fuzzSeeds[(i*5+1)%len(fuzzSeeds)], i-20, uint8(i))
	}
	f.Fuzz(func(t *testing.T, a, b string, places int, mode uint8) {
		m := allModes[int(mode)%len(allModes)]
		// Any places value must be safe; the oracle only needs a sane range.
		if xs, ok := finite(kind24, a); ok {
			_ = kind24.must(t, xs).Round(places, m)
			_ = kind24.must(t, xs).StringFixed(places)
			if ys, ok := finite(kind24, b); ok && places > -1000 && places < 1000 {
				checkRounding(t, kind24, xs, ys, places, m)
			}
		}
		if xs, ok := finite(kind32, a); ok {
			_ = kind32.must(t, xs).Round(places, m)
			_ = kind32.must(t, xs).StringFixed(places)
			if ys, ok := finite(kind32, b); ok && places > -1000 && places < 1000 {
				checkRounding(t, kind32, xs, ys, places, m)
			}
		}
	})
}

// checkBinary checks that arbitrary bytes either fail to decode or decode to
// a value that is well formed.
func checkBinary[T num[T], P numPtr[T]](t *testing.T, k kind[T], data []byte) {
	t.Helper()
	var v T
	if err := P(&v).UnmarshalBinary(data); err != nil {
		var zero T
		if any(v) != any(zero) {
			t.Fatalf("%s: a failed UnmarshalBinary changed the receiver to %s", k.name, v)
		}
		return
	}
	checkParsed[T, P](t, k, "binary", v, nil)
}

func FuzzBinary(f *testing.F) {
	for _, s := range fuzzSeeds {
		if n, err := Numeric24FromString(s); err == nil {
			b, _ := n.MarshalBinary()
			f.Add(b)
		}
		if n, err := FromString(s); err == nil {
			b, _ := n.MarshalBinary()
			f.Add(b)
		}
	}
	f.Add([]byte{})
	f.Add(make([]byte, 24))
	f.Add([]byte(strings.Repeat("\xff", 24)))
	f.Add([]byte(strings.Repeat("\xff", 32)))
	f.Fuzz(func(t *testing.T, data []byte) {
		checkBinary(t, kind24, data)
		checkBinary(t, kind32, data)
	})
}

func FuzzPow(f *testing.F) {
	for i, s := range fuzzSeeds {
		f.Add(s, i-20)
	}
	f.Add("1.0001", 365)
	f.Add("0.999999999999999999999999999999999999", 1000)
	f.Add("3", -1)
	f.Fuzz(func(t *testing.T, a string, e int) {
		// Any exponent must be safe; math/big can only confirm modest ones.
		if xs, ok := finite(kind24, a); ok {
			_ = kind24.must(t, xs).Pow(e)
			if e > -400 && e < 400 {
				checkPow(t, kind24, xs, e, false)
			}
		}
		if xs, ok := finite(kind32, a); ok {
			_ = kind32.must(t, xs).Pow(e)
			if e > -400 && e < 400 {
				checkPow(t, kind32, xs, e, false)
			}
		}
	})
}

// FuzzMarks drives the soundness oracle of marks_test.go: three operands,
// each exact, truncated or approximate, go through every operation, and what
// the marks of each result claim is checked against exact rational
// arithmetic.
func FuzzMarks(f *testing.F) {
	for i, s := range fuzzSeeds {
		f.Add(s, fuzzSeeds[(i*7+3)%len(fuzzSeeds)], fuzzSeeds[(i*11+5)%len(fuzzSeeds)], fuzzSeeds[(i*5+1)%len(fuzzSeeds)],
			uint8(i), int8(i-3), int8(i-20), uint8(i))
	}
	f.Fuzz(func(t *testing.T, a, b, c, q string, marks uint8, e, places int8, mode uint8) {
		fuzzMarks(t, kind24, a, b, c, q, marks, e, places, mode)
		fuzzMarks(t, kind32, a, b, c, q, marks, e, places, mode)
	})
}

func fuzzMarks[T num[T]](t *testing.T, k kind[T], a, b, c, q string, marks uint8, e, places int8, mode uint8) {
	var ops [4]operand
	for i, in := range []string{a, b, c, q} {
		text, ok := finite(k, in)
		if !ok {
			return
		}
		mark := 0
		if i < 3 {
			// Two bits of marks pick the kind of each operand; the step is exact.
			mark = int(marks>>(2*i)) % 3
		}
		if mark != 0 && marks>>6&1 != 0 && text == "0" {
			text = "-0" // an inexact zero may be negative
		}
		ops[i] = newOperand(t, mark, text)
	}
	if e < -6 || e > 8 {
		e %= 7 // exact powers of rationals grow quickly
	}
	checkMarks(t, k, ops[0], ops[1], ops[2], ops[3], int(e), int(places), allModes[int(mode)%len(allModes)], map[string]int{})
}
