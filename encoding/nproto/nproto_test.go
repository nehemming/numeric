package nproto_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math/big"
	"math/rand"
	"strings"
	"testing"

	"github.com/nehemming/numeric"
	"github.com/nehemming/numeric/encoding/nproto"
	"google.golang.org/genproto/googleapis/type/decimal"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
)

const (
	nines36 = "999999999999999999999999999999999999"
	nines18 = "999999999999999999"
	tiny    = "0.000000000000000000000000000000000001"
)

// kind describes one of the two types to the tests that cover both.
type kind[T any] struct {
	name     string
	limbs    int
	whole    int // digits before the decimal point
	parse    func(string) (T, error)
	text     func(T) string
	bin      func(T) []byte
	exact    func(T) bool
	wire     func(T) proto.Message   // New or New24
	read     func([]byte) (T, error) // a message with these bytes, read back
	unwire   func([]byte) (T, error) // unmarshal a whole message, read back
	decimal  func(T) (*decimal.Decimal, error)
	fromDec  func(*decimal.Decimal) (T, error)
	nilRead  func() (T, error)
	setTwice func(T, T) (first, second []byte, same bool)
}

func mustBin(b []byte, err error) []byte {
	if err != nil {
		panic(err)
	}

	return b
}

var kind32 = kind[numeric.Numeric]{
	name: "Numeric", limbs: 8, whole: 36,
	parse: numeric.FromString,
	text:  numeric.Numeric.String,
	bin:   func(n numeric.Numeric) []byte { return mustBin(n.MarshalBinary()) },
	exact: numeric.Numeric.IsExact,
	wire:  func(n numeric.Numeric) proto.Message { return nproto.New(n) },
	read:  func(b []byte) (numeric.Numeric, error) { return (&nproto.Numeric{Value: b}).AsNumeric() },
	unwire: func(b []byte) (numeric.Numeric, error) {
		var m nproto.Numeric
		if err := proto.Unmarshal(b, &m); err != nil {
			return numeric.NaN(), err
		}

		return m.AsNumeric()
	},
	decimal: nproto.NewDecimal,
	fromDec: nproto.FromDecimal,
	nilRead: func() (numeric.Numeric, error) { return (*nproto.Numeric)(nil).AsNumeric() },
	setTwice: func(a, b numeric.Numeric) ([]byte, []byte, bool) {
		var m nproto.Numeric
		m.Set(a)
		first := bytes.Clone(m.Value)
		p := &m.Value[0]
		m.Set(b)

		return first, m.Value, p == &m.Value[0]
	},
}

var kind24 = kind[numeric.Numeric24]{
	name: "Numeric24", limbs: 6, whole: 18,
	parse: numeric.Numeric24FromString,
	text:  numeric.Numeric24.String,
	bin:   func(n numeric.Numeric24) []byte { return mustBin(n.MarshalBinary()) },
	exact: numeric.Numeric24.IsExact,
	wire:  func(n numeric.Numeric24) proto.Message { return nproto.New24(n) },
	read:  func(b []byte) (numeric.Numeric24, error) { return (&nproto.Numeric24{Value: b}).AsNumeric24() },
	unwire: func(b []byte) (numeric.Numeric24, error) {
		var m nproto.Numeric24
		if err := proto.Unmarshal(b, &m); err != nil {
			return numeric.Numeric24NaN(), err
		}

		return m.AsNumeric24()
	},
	decimal: nproto.NewDecimal24,
	fromDec: nproto.FromDecimal24,
	nilRead: func() (numeric.Numeric24, error) { return (*nproto.Numeric24)(nil).AsNumeric24() },
	setTwice: func(a, b numeric.Numeric24) ([]byte, []byte, bool) {
		var m nproto.Numeric24
		m.Set(a)
		first := bytes.Clone(m.Value)
		p := &m.Value[0]
		m.Set(b)

		return first, m.Value, p == &m.Value[0]
	},
}

// both runs a test for each type.
func both(t *testing.T, f24 func(*testing.T, kind[numeric.Numeric24]), f32 func(*testing.T, kind[numeric.Numeric])) {
	t.Helper()
	t.Run(kind24.name, func(t *testing.T) { f24(t, kind24) })
	t.Run(kind32.name, func(t *testing.T) { f32(t, kind32) })
}

func (k kind[T]) must(t *testing.T, s string) T {
	t.Helper()
	n, err := k.parse(s)
	if err != nil {
		t.Fatalf("%s: cannot make %q: %v", k.name, s, err)
	}

	return n
}

// max is the largest value of the type, as text.
func (k kind[T]) max() string { return strings.Repeat("9", k.whole) + "." + nines36 }

// special are the values worth trying by name: the limits, the smallest
// fraction, and every kind of marked value.
func (k kind[T]) special() []string {
	return []string{
		"0", "1", "-1", "0.5", "-0.5", "1000000000", "999999999.999999999",
		k.max(), "-" + k.max(), tiny, "-" + tiny,
		strings.Repeat("9", k.whole), "1" + strings.Repeat("0", k.whole-1),
		"NaN", "~1.5", "~-1.5", "~0", "~-0", "<1", "-<1", "~<1", "~-<1",
		"~" + k.max(), "~-" + tiny,
		"~~1.5", "~~-1.5", "~~0", "~~-0", "~~" + k.max(), "~~-" + tiny,
	}
}

// random returns the text of a random value of the type, exact or inexact,
// biased toward the digits that fill or empty a limb.
func (k kind[T]) random(r *rand.Rand) string {
	digits := func(n int) string {
		b := make([]byte, n)
		mode := r.Intn(4)
		for i := range b {
			switch mode {
			case 0:
				b[i] = '9'
			case 1:
				b[i] = '0'
			default:
				b[i] = byte('0' + r.Intn(10))
			}
		}

		return string(b)
	}
	s := digits(1 + r.Intn(k.whole))
	if r.Intn(4) > 0 {
		s += "." + digits(1+r.Intn(36))
	}
	if r.Intn(2) == 0 {
		s = "-" + s
	}
	switch r.Intn(12) {
	case 0:
		s = "~" + s
	case 1:
		s = "~~" + s
	}

	return s
}

// documented builds the bytes that numeric.proto says stand for the value
// with the given text, from that description alone: it uses nothing of the
// library but the text it was given. It is how these tests know that what the
// .proto file tells readers in other languages is true.
func documented(t *testing.T, limbs int, text string) []byte {
	t.Helper()
	out := make([]byte, 4*limbs)
	flag := func(limb int) { out[4*limb] |= 0x80 }
	if text == "NaN" {
		flag(1)

		return out
	}
	digits := strings.NewReplacer("~", "", "<", "", "-", "").Replace(text)
	scaled := new(big.Int)
	if strings.Contains(text, "<") {
		// An overflow: every limb holds 999,999,999.
		scaled.Exp(big.NewInt(1_000_000_000), big.NewInt(int64(limbs)), nil)
		scaled.Sub(scaled, big.NewInt(1))
		flag(2)
	} else {
		v, ok := new(big.Rat).SetString(digits)
		if !ok {
			t.Fatalf("cannot read %q", text)
		}
		v.Mul(v, new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(36), nil)))
		if !v.IsInt() {
			t.Fatalf("%q has more than 36 decimal places", text)
		}
		scaled.Set(v.Num())
	}
	negative := strings.Contains(text, "-")
	if strings.Contains(text, "~") {
		flag(3)
		if strings.Contains(text, "~~") {
			flag(4)
		}
	} else if scaled.Sign() == 0 {
		negative = false // an exact zero is never negative
	}
	if negative {
		flag(0)
	}
	billion, limb := big.NewInt(1_000_000_000), new(big.Int)
	for i := limbs - 1; i >= 0; i-- {
		scaled.QuoRem(scaled, billion, limb)
		binary.BigEndian.PutUint32(out[4*i:], binary.BigEndian.Uint32(out[4*i:])|uint32(limb.Uint64()))
	}
	if scaled.Sign() != 0 {
		t.Fatalf("%q does not fit in %d limbs", text, limbs)
	}

	return out
}

// Every value goes into a message, over the wire and back unchanged, and the
// bytes in the message are the ones numeric.proto documents.
func TestBinaryRoundTrip(t *testing.T) {
	both(t, testBinaryRoundTrip[numeric.Numeric24], testBinaryRoundTrip[numeric.Numeric])
}

func testBinaryRoundTrip[T any](t *testing.T, k kind[T]) {
	check := func(text string) {
		t.Helper()
		n := k.must(t, text)
		want := documented(t, k.limbs, k.text(n))
		if got := k.bin(n); !bytes.Equal(got, want) {
			t.Fatalf("%s %s: the library writes\n%x, numeric.proto documents\n%x", k.name, text, got, want)
		}
		wire, err := proto.Marshal(k.wire(n))
		if err != nil {
			t.Fatalf("%s %s: Marshal: %v", k.name, text, err)
		}
		// Field 1, length-delimited, then the length, then the value.
		if frame := append([]byte{0x0A, byte(len(want))}, want...); !bytes.Equal(wire, frame) {
			t.Fatalf("%s %s: on the wire\n%x, want\n%x", k.name, text, wire, frame)
		}
		back, err := k.unwire(wire)
		if err != nil || !bytes.Equal(k.bin(back), want) || k.text(back) != k.text(n) {
			t.Fatalf("%s %s: read back as %s, %v", k.name, text, k.text(back), err)
		}
	}
	for _, text := range k.special() {
		check(text)
	}
	r := rand.New(rand.NewSource(1))
	for range 20_000 {
		check(k.random(r))
	}
}

// The layout is a contract with readers in other languages, so a few values
// are pinned byte for byte.
func TestWireFormatPinned(t *testing.T) {
	for _, tc := range []struct {
		msg  proto.Message
		want string
	}{
		{nproto.New(numeric.FromInt(1)), "0a20" + "00000000 00000000 00000000 00000001" + "00000000 00000000 00000000 00000000"},
		{nproto.New(mustParse(t, "-1234567890.5")), "0a20" + "80000000 00000000 00000001 0dfb38d2" + "1dcd6500 00000000 00000000 00000000"},
		{nproto.New(numeric.NaN()), "0a20" + "00000000 80000000 00000000 00000000" + "00000000 00000000 00000000 00000000"},
		{nproto.New(mustFrom(t, "~0.25")), "0a20" + "00000000 00000000 00000000 80000000" + "0ee6b280 00000000 00000000 00000000"},
		{nproto.New(mustFrom(t, "-<1")), "0a20" + "bb9ac9ff 3b9ac9ff bb9ac9ff 3b9ac9ff" + "3b9ac9ff 3b9ac9ff 3b9ac9ff 3b9ac9ff"},
		{nproto.New24(numeric.Numeric24FromInt(1)), "0a18" + "00000000 00000001" + "00000000 00000000 00000000 00000000"},
		{nproto.New(numeric.Numeric{}), "0a20" + strings.Repeat("00", 32)},
		{&nproto.Numeric{}, ""},
		{&nproto.Numeric24{}, ""},
	} {
		got, err := proto.MarshalOptions{Deterministic: true}.Marshal(tc.msg)
		if err != nil {
			t.Fatal(err)
		}
		if want := strings.ReplaceAll(tc.want, " ", ""); hexOf(got) != want {
			t.Errorf("%v on the wire:\n%s, want\n%s", tc.msg, hexOf(got), want)
		}
	}
}

func hexOf(b []byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, 0, 2*len(b))
	for _, c := range b {
		out = append(out, digits[c>>4], digits[c&15])
	}

	return string(out)
}

func mustParse(t *testing.T, s string) numeric.Numeric {
	t.Helper()
	n, err := numeric.Parse(s)
	if err != nil {
		t.Fatal(err)
	}

	return n
}

func mustFrom(t *testing.T, s string) numeric.Numeric {
	t.Helper()

	return kind32.must(t, s)
}

// A message that was never set, and one with nothing in it, is zero.
func TestAbsentIsZero(t *testing.T) {
	both(t, testAbsentIsZero[numeric.Numeric24], testAbsentIsZero[numeric.Numeric])
}

func testAbsentIsZero[T any](t *testing.T, k kind[T]) {
	zero := k.bin(k.must(t, "0"))
	for name, read := range map[string]func() (T, error){
		"nil message":   k.nilRead,
		"nil value":     func() (T, error) { return k.read(nil) },
		"empty value":   func() (T, error) { return k.read([]byte{}) },
		"empty message": func() (T, error) { return k.unwire(nil) },
		"empty field":   func() (T, error) { return k.unwire([]byte{0x0A, 0x00}) },
		"nil Decimal":   func() (T, error) { return k.fromDec(nil) },
		"empty Decimal": func() (T, error) { return k.fromDec(&decimal.Decimal{}) },
	} {
		got, err := read()
		if err != nil || !bytes.Equal(k.bin(got), zero) {
			t.Errorf("%s: %s reads as %s, %v; want an exact zero", k.name, name, k.text(got), err)
		}
	}
}

// Bytes that are not a value the library writes are refused, with NaN.
func TestInvalidBinary(t *testing.T) {
	both(t, testInvalidBinary[numeric.Numeric24], testInvalidBinary[numeric.Numeric])
}

func testInvalidBinary[T any](t *testing.T, k kind[T]) {
	nan := k.bin(k.must(t, "NaN"))
	good := k.bin(k.must(t, "1.5"))
	bad := map[string][]byte{}
	for _, n := range []int{1, 4, 23, 25, 28, 31, 33, 48, 64} {
		bad["length "+string(rune('0'+n/10))+string(rune('0'+n%10))] = make([]byte, n)
	}
	for limb := range k.limbs {
		over := bytes.Clone(good)
		binary.BigEndian.PutUint32(over[4*limb:], 1_000_000_000)
		bad["limb "+string(rune('0'+limb))+" too large"] = over
		full := bytes.Clone(good)
		binary.BigEndian.PutUint32(full[4*limb:], 0x7FFFFFFF)
		bad["limb "+string(rune('0'+limb))+" all ones"] = full
		if limb > 3 {
			// Limb 4 holds the approximate flag, which the exact value
			// here has no inexact flag to go with.
			flagged := bytes.Clone(good)
			flagged[4*limb] |= 0x80
			bad["flag in limb "+string(rune('0'+limb))] = flagged
		}
	}
	for name, b := range bad {
		got, err := k.read(b)
		if !errors.Is(err, numeric.ErrInvalidBinary) || !bytes.Equal(k.bin(got), nan) {
			t.Errorf("%s: %s: read as %s, %v; want NaN and ErrInvalidBinary", k.name, name, k.text(got), err)
		}
	}
	// One byte short of the largest value, as a whole message.
	if _, err := k.unwire(append([]byte{0x0A, byte(len(good) - 1)}, good[1:]...)); !errors.Is(err, numeric.ErrInvalidBinary) {
		t.Errorf("%s: a short value in a message: %v", k.name, err)
	}
}

// Numeric and Numeric24 have the same shape on the wire, so each reads the
// other's bytes: widening is exact, and narrowing overflows when it must.
func TestOtherWidth(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"0", "0"}, {"1.5", "1.5"}, {"-" + nines18 + "." + nines36, "-" + nines18 + "." + nines36},
		{"~1.5", "~1.5"}, {"~-" + tiny, "~-" + tiny}, {"NaN", "NaN"}, {"~~1.5", "~~1.5"}, {"~~-0", "~~-0"},
		{"<1", "NaN"}, {"-<1", "NaN"}, // an overflow of the narrow type may be in range for the wide one
	} {
		wire, err := proto.Marshal(nproto.New24(kind24.must(t, tc.in)))
		if err != nil {
			t.Fatal(err)
		}
		got, err := kind32.unwire(wire)
		if want := kind32.must(t, tc.want); err != nil || !bytes.Equal(kind32.bin(got), kind32.bin(want)) {
			t.Errorf("Numeric24 %s read as Numeric: %s, %v; want %s", tc.in, got, err, tc.want)
		}
	}
	for _, tc := range []struct{ in, want string }{
		{"0", "0"}, {"1.5", "1.5"}, {"-" + nines18 + "." + nines36, "-" + nines18 + "." + nines36},
		{"~1.5", "~1.5"}, {"NaN", "NaN"}, {"~~1.5", "~~1.5"}, {"~~1" + strings.Repeat("0", 18), "~<1"},
		{"1" + strings.Repeat("0", 18), "<1"}, {"-" + nines36, "-<1"}, {"<1", "<1"}, {"~-<1", "~-<1"},
	} {
		wire, err := proto.Marshal(nproto.New(kind32.must(t, tc.in)))
		if err != nil {
			t.Fatal(err)
		}
		got, err := kind24.unwire(wire)
		if want := kind24.must(t, tc.want); err != nil || !bytes.Equal(kind24.bin(got), kind24.bin(want)) {
			t.Errorf("Numeric %s read as Numeric24: %s, %v; want %s", tc.in, got, err, tc.want)
		}
	}
	// Bytes of the other width that are not a value are refused as any are.
	bad24, bad32 := make([]byte, 24), make([]byte, 32)
	binary.BigEndian.PutUint32(bad24[20:], 1_000_000_000)
	binary.BigEndian.PutUint32(bad32[28:], 1_000_000_000)
	if got, err := kind32.read(bad24); !errors.Is(err, numeric.ErrInvalidBinary) || !got.IsNaN() {
		t.Errorf("24 bad bytes read as Numeric: %s, %v", got, err)
	}
	if got, err := kind24.read(bad32); !errors.Is(err, numeric.ErrInvalidBinary) || !got.IsNaN() {
		t.Errorf("32 bad bytes read as Numeric24: %s, %v", got, err)
	}
}

// Set replaces the value in place and, once the message has held one, does
// not allocate.
func TestSet(t *testing.T) {
	both(t, testSet[numeric.Numeric24], testSet[numeric.Numeric])
	if raceEnabled || testing.CoverMode() != "" {
		return
	}
	var m nproto.Numeric
	var m24 nproto.Numeric24
	a, b := numeric.FromInt(7), numeric.Numeric24FromInt(7)
	m.Set(a)
	m24.Set(b)
	if n := testing.AllocsPerRun(100, func() { m.Set(a); m24.Set(b) }); n != 0 {
		t.Errorf("Set on a used message allocates %v times", n)
	}
}

func testSet[T any](t *testing.T, k kind[T]) {
	a, b := k.must(t, "-"+k.max()), k.must(t, "~0.25")
	first, second, same := k.setTwice(a, b)
	if !bytes.Equal(first, k.bin(a)) || !bytes.Equal(second, k.bin(b)) || !same {
		t.Errorf("%s: Set twice gave %x then %x, same bytes reused: %t", k.name, first, second, same)
	}
}

// The forms of text google.type.Decimal allows, and what must be refused.
func TestFromDecimal(t *testing.T) {
	both(t, testFromDecimal[numeric.Numeric24], testFromDecimal[numeric.Numeric])
}

func testFromDecimal[T any](t *testing.T, k kind[T]) {
	top := strings.Repeat("9", k.whole)
	for _, tc := range []struct{ in, want string }{
		// From the description of the type.
		{"", "0"}, {"2.5", "2.5"}, {"+2.5", "2.5"}, {"-2.5", "-2.5"}, {".5", "0.5"}, {"-.5", "-0.5"},
		{"5.", "5"}, {"2.5e8", "250000000"}, {"2.5E+8", "250000000"}, {"2.5E0", "2.5"}, {"2.5E-1", "0.25"},
		{"25e-1", "2.5"}, {"0", "0"}, {"-0", "0"}, {"0.0", "0"}, {"000.100", "0.1"}, {"0e99", "0"},
		// The limits.
		{top + "." + nines36, top + "." + nines36}, {"-" + top + "." + nines36, "-" + top + "." + nines36},
		{tiny, tiny}, {"1e-36", tiny}, {"1E" + string(rune('0'+(k.whole-1)/10)) + string(rune('0'+(k.whole-1)%10)), "1" + strings.Repeat("0", k.whole-1)},
		{"1.0000000000000000000000000000000000000000", "1"}, // zeros beyond the 36th place lose nothing
		// White space around the number is ignored.
		{" 2.5 ", "2.5"}, {"\t-2.5\r\n", "-2.5"},
	} {
		got, err := k.fromDec(&decimal.Decimal{Value: tc.in})
		if err != nil || k.text(got) != tc.want || !k.exact(got) {
			t.Errorf("%s: FromDecimal(%q) = %s, %v; want %s", k.name, tc.in, k.text(got), err, tc.want)
		}
	}
	nan := k.bin(k.must(t, "NaN"))
	for _, tc := range []struct {
		in   string
		want error
	}{
		// Well formed, but not a value the type holds exactly.
		{"1" + strings.Repeat("0", k.whole), numeric.ErrNotExact},
		{"-1e" + string(rune('0'+k.whole/10)) + string(rune('0'+k.whole%10)), numeric.ErrNotExact},
		{"1e-37", numeric.ErrNotExact}, {"0." + strings.Repeat("0", 36) + "1", numeric.ErrNotExact},
		{"0.1234567890123456789012345678901234567", numeric.ErrNotExact},
		{"1e999999999999", numeric.ErrNotExact},
		// The library's own marks are not part of a Decimal.
		{"NaN", numeric.ErrNotExact}, {"~1", numeric.ErrNotExact}, {"~~1", numeric.ErrNotExact}, {"<1", numeric.ErrNotExact}, {"-<1", numeric.ErrNotExact},
		// Not a number at all.
		{".", numeric.ErrParseFormatNumeric}, {"+", numeric.ErrParseFormatNumeric}, {"-", numeric.ErrParseFormatNumeric},
		{"e5", numeric.ErrParseFormatNumeric}, {"1e", numeric.ErrParseFormatNumeric}, {"1e+", numeric.ErrParseFormatNumeric},
		{"1,5", numeric.ErrParseFormatNumeric}, {"1,000", numeric.ErrParseFormatNumeric}, {"1 000", numeric.ErrParseFormatNumeric}, {"- 1", numeric.ErrParseFormatNumeric}, {"1 e5", numeric.ErrParseFormatNumeric}, {" ", numeric.ErrNotExact},
		{"1_000", numeric.ErrParseFormatNumeric}, {"0x10", numeric.ErrParseFormatNumeric}, {"1.2.3", numeric.ErrParseFormatNumeric},
		{"--1", numeric.ErrParseFormatNumeric}, {"1-", numeric.ErrParseFormatNumeric}, {"Infinity", numeric.ErrParseFormatNumeric},
		{"inf", numeric.ErrParseFormatNumeric}, {"nan", numeric.ErrParseFormatNumeric}, {"1/2", numeric.ErrParseFormatNumeric},
		{"١٢", numeric.ErrParseFormatNumeric}, {"1e5e5", numeric.ErrParseFormatNumeric}, {"$1", numeric.ErrParseFormatNumeric},
	} {
		got, err := k.fromDec(&decimal.Decimal{Value: tc.in})
		if !errors.Is(err, tc.want) || !bytes.Equal(k.bin(got), nan) {
			t.Errorf("%s: FromDecimal(%q) = %s, %v; want NaN and %v", k.name, tc.in, k.text(got), err, tc.want)
		}
	}
}

// NewDecimal writes plain text for a plain number and refuses anything else.
func TestNewDecimal(t *testing.T) {
	both(t, testNewDecimal[numeric.Numeric24], testNewDecimal[numeric.Numeric])
}

func testNewDecimal[T any](t *testing.T, k kind[T]) {
	for _, tc := range []struct{ in, want string }{
		{"0", "0"}, {"-0", "0"}, {"+2.50", "2.5"}, {"-.5", "-0.5"}, {"2.5e8", "250000000"},
		{k.max(), k.max()}, {"-" + k.max(), "-" + k.max()}, {tiny, tiny},
	} {
		d, err := k.decimal(k.must(t, tc.in))
		if err != nil || d.GetValue() != tc.want {
			t.Errorf("%s: NewDecimal(%s) = %q, %v; want %q", k.name, tc.in, d.GetValue(), err, tc.want)
		}
	}
	for _, in := range []string{"NaN", "~1", "~0", "~-0", "~~1", "~~-0", "<1", "-<1", "~<1"} {
		d, err := k.decimal(k.must(t, in))
		if d != nil || !errors.Is(err, numeric.ErrNotExact) || !strings.Contains(err.Error(), k.text(k.must(t, in))) {
			t.Errorf("%s: NewDecimal(%s) = %v, %v; want nil and an ErrNotExact naming the value", k.name, in, d, err)
		}
	}
}

// Every exact value survives a Decimal, on the wire and as JSON, and the text
// is the number it says it is.
func TestDecimalRoundTrip(t *testing.T) {
	both(t, testDecimalRoundTrip[numeric.Numeric24], testDecimalRoundTrip[numeric.Numeric])
}

func testDecimalRoundTrip[T any](t *testing.T, k kind[T]) {
	r := rand.New(rand.NewSource(2))
	for i := range 20_000 {
		text := strings.TrimLeft(k.random(r), "~")
		n := k.must(t, text)
		d, err := k.decimal(n)
		if err != nil {
			t.Fatalf("%s: NewDecimal(%s): %v", k.name, text, err)
		}
		want, _ := new(big.Rat).SetString(text)
		if got, ok := new(big.Rat).SetString(d.GetValue()); !ok || got.Cmp(want) != 0 {
			t.Fatalf("%s: NewDecimal(%s) says %q", k.name, text, d.GetValue())
		}
		wire, err := proto.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		var back decimal.Decimal
		if i%2 == 0 {
			err = proto.Unmarshal(wire, &back)
		} else {
			var js []byte
			if js, err = protojson.Marshal(d); err == nil {
				err = protojson.Unmarshal(js, &back)
			}
		}
		if err != nil {
			t.Fatal(err)
		}
		got, err := k.fromDec(&back)
		if err != nil || !bytes.Equal(k.bin(got), k.bin(n)) {
			t.Fatalf("%s: %s came back as %s, %v", k.name, text, k.text(got), err)
		}
	}
}

// The binary messages survive protojson, where bytes travel as base64.
func TestJSON(t *testing.T) {
	js, err := protojson.Marshal(nproto.New(numeric.FromInt(1)))
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"value":"AAAAAAAAAAAAAAAAAAAAAQAAAAAAAAAAAAAAAAAAAAA="}`; strings.ReplaceAll(string(js), " ", "") != want {
		t.Errorf("JSON is %s, want %s", js, want)
	}
	for _, text := range kind32.special() {
		n := kind32.must(t, text)
		js, err := protojson.Marshal(nproto.New(n))
		if err != nil {
			t.Fatal(err)
		}
		var back nproto.Numeric
		if err := protojson.Unmarshal(js, &back); err != nil {
			t.Fatal(err)
		}
		if got, err := back.AsNumeric(); err != nil || !bytes.Equal(kind32.bin(got), kind32.bin(n)) {
			t.Errorf("%s came back from JSON as %s, %v", text, got, err)
		}
	}
}

// The three message types as fields of somebody else's message, which is how
// they are used: a message is declared here as a .proto file would declare
// it, filled, sent and read back.
func TestAsFieldsOfAnotherMessage(t *testing.T) {
	field := func(name string, number int32, typeName string, repeated bool) *descriptorpb.FieldDescriptorProto {
		label := descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL
		if repeated {
			label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED
		}

		return &descriptorpb.FieldDescriptorProto{
			Name: new(name), Number: new(number), Label: label.Enum(),
			Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: new(typeName),
		}
	}
	file, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: new("book.proto"), Package: new("nprototest"), Syntax: new("proto3"),
		Dependency: []string{"numeric/v1/numeric.proto", "google/type/decimal.proto"},
		MessageType: []*descriptorpb.DescriptorProto{{
			Name: new("Level"),
			Field: []*descriptorpb.FieldDescriptorProto{
				field("price", 1, ".numeric.v1.Numeric", false),
				field("quantity", 2, ".numeric.v1.Numeric24", false),
				field("quote", 3, ".google.type.Decimal", false),
				field("fills", 4, ".numeric.v1.Numeric", true),
				field("unset", 5, ".numeric.v1.Numeric", false),
			},
		}},
	}, protoregistry.GlobalFiles)
	if err != nil {
		t.Fatal(err)
	}
	level := file.Messages().ByName("Level")
	fd := func(name string) protoreflect.FieldDescriptor { return level.Fields().ByName(protoreflect.Name(name)) }

	price := kind32.must(t, "-"+kind32.max())
	quantity := kind24.must(t, "~0.25")
	quote, err := nproto.NewDecimal(mustParse(t, "101.25"))
	if err != nil {
		t.Fatal(err)
	}
	fills := []string{"1", "NaN", "<1", "0"}

	out := dynamicpb.NewMessage(level)
	out.Set(fd("price"), protoreflect.ValueOfMessage(nproto.New(price).ProtoReflect()))
	out.Set(fd("quantity"), protoreflect.ValueOfMessage(nproto.New24(quantity).ProtoReflect()))
	out.Set(fd("quote"), protoreflect.ValueOfMessage(quote.ProtoReflect()))
	list := out.Mutable(fd("fills")).List()
	for _, f := range fills {
		list.Append(protoreflect.ValueOfMessage(nproto.New(kind32.must(t, f)).ProtoReflect()))
	}
	wire, err := proto.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}

	in := dynamicpb.NewMessage(level)
	if err := proto.Unmarshal(wire, in); err != nil {
		t.Fatal(err)
	}
	// into copies a field of the message read into one of the generated types.
	into := func(v protoreflect.Value, m proto.Message) {
		t.Helper()
		b, err := proto.Marshal(v.Message().Interface())
		if err == nil {
			err = proto.Unmarshal(b, m)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	var gotPrice, gotUnset nproto.Numeric
	var gotQuantity nproto.Numeric24
	var gotQuote decimal.Decimal
	into(in.Get(fd("price")), &gotPrice)
	into(in.Get(fd("quantity")), &gotQuantity)
	into(in.Get(fd("quote")), &gotQuote)
	into(in.Get(fd("unset")), &gotUnset)

	if got, err := gotPrice.AsNumeric(); err != nil || !bytes.Equal(kind32.bin(got), kind32.bin(price)) {
		t.Errorf("price came back as %s, %v", got, err)
	}
	if got, err := gotQuantity.AsNumeric24(); err != nil || !bytes.Equal(kind24.bin(got), kind24.bin(quantity)) {
		t.Errorf("quantity came back as %s, %v", got, err)
	}
	if got, err := nproto.FromDecimal(&gotQuote); err != nil || got.String() != "101.25" {
		t.Errorf("quote came back as %s, %v", got, err)
	}
	if in.Has(fd("unset")) {
		t.Error("the field that was never set is present")
	}
	if got, err := gotUnset.AsNumeric(); err != nil || !got.IsZero() || !got.IsExact() {
		t.Errorf("the field that was never set reads as %s, %v", got, err)
	}
	gotFills := in.Get(fd("fills")).List()
	if gotFills.Len() != len(fills) {
		t.Fatalf("%d fills came back, want %d", gotFills.Len(), len(fills))
	}
	for i, f := range fills {
		var m nproto.Numeric
		into(gotFills.Get(i), &m)
		if got, err := m.AsNumeric(); err != nil || !bytes.Equal(kind32.bin(got), kind32.bin(kind32.must(t, f))) {
			t.Errorf("fill %d came back as %s, %v; want %s", i, got, err, f)
		}
	}
}
