package nproto_test

import (
	"bytes"
	"math/big"
	"regexp"
	"strings"
	"testing"

	"github.com/nehemming/numeric"
	"github.com/nehemming/numeric/encoding/nproto"
	"google.golang.org/genproto/googleapis/type/decimal"
	"google.golang.org/protobuf/proto"
)

// FuzzBinaryMessage reads arbitrary bytes as a message and as a value. Neither
// may panic, and whatever is accepted must be a value that goes back into a
// message and comes out the same.
func FuzzBinaryMessage(f *testing.F) {
	for _, text := range kind32.special() {
		n, _ := numeric.FromString(text)
		wire, _ := proto.Marshal(nproto.New(n))
		f.Add(wire)
		wire, _ = proto.Marshal(nproto.New24(n.N192()))
		f.Add(wire)
	}
	f.Add([]byte{})
	f.Add([]byte{0x0A, 0x00})
	f.Add([]byte{0x0A, 0x05, 1, 2, 3, 4, 5})
	f.Fuzz(func(t *testing.T, data []byte) {
		// The bytes as the value itself, and as a whole message.
		checkBinary(t, data)
		var m nproto.Numeric
		if proto.Unmarshal(data, &m) == nil {
			checkBinary(t, m.GetValue())
		}
	})
}

func checkBinary(t *testing.T, value []byte) {
	t.Helper()
	n, err := (&nproto.Numeric{Value: value}).AsNumeric()
	n24, err24 := (&nproto.Numeric24{Value: value}).AsNumeric24()
	wantErr := len(value) != 0 && len(value) != 24 && len(value) != 32
	if wantErr && (err == nil || err24 == nil) {
		t.Fatalf("%d bytes accepted: %v, %v", len(value), err, err24)
	}
	if (err == nil) != (err24 == nil) {
		t.Fatalf("%x: Numeric says %v, Numeric24 says %v", value, err, err24)
	}
	if err != nil {
		if !n.IsNaN() || !n24.IsNaN() {
			t.Fatalf("%x: refused, but read as %s and %s", value, n, n24)
		}

		return
	}
	// What was read is a value the library writes: it goes round unchanged.
	back, err := nproto.New(n).AsNumeric()
	if err != nil || back.String() != n.String() {
		t.Fatalf("%x read as %s, which came back as %s, %v", value, n, back, err)
	}
	back24, err := nproto.New24(n24).AsNumeric24()
	if err != nil || back24.String() != n24.String() {
		t.Fatalf("%x read as %s, which came back as %s, %v", value, n24, back24, err)
	}
	// The two readers agree wherever the narrow type can hold the value.
	switch len(value) {
	case 24:
		if n.String() != numeric.FromN192(n24).String() {
			t.Fatalf("%x: 24 bytes read as %s by Numeric and %s by Numeric24", value, n, n24)
		}
	case 32:
		if n24.String() != n.N192().String() {
			t.Fatalf("%x: 32 bytes read as %s by Numeric and %s by Numeric24", value, n, n24)
		}
	default:
		if !n.IsZero() || !n.IsExact() || !n24.IsZero() || !n24.IsExact() {
			t.Fatalf("no bytes read as %s and %s", n, n24)
		}
	}
	// Reading must not keep or change the caller's bytes.
	kept := bytes.Clone(value)
	m := &nproto.Numeric{Value: value}
	if _, err := m.AsNumeric(); err != nil || !bytes.Equal(value, kept) {
		t.Fatalf("reading changed the bytes: %x to %x", kept, value)
	}
}

// decimalText is the grammar google.type.Decimal gives for its value, with
// the ASCII white space numeric.Parse allows around it.
var decimalText = regexp.MustCompile(`^[ \t\n\v\f\r]*[+-]?([0-9]+\.?[0-9]*|\.[0-9]+)([eE][+-]?[0-9]+)?[ \t\n\v\f\r]*$`)

// FuzzDecimal reads arbitrary text as a Decimal. Whatever is accepted must be
// text the Decimal grammar allows, must be exactly the number the text says,
// and must go back into a Decimal and come out the same.
func FuzzDecimal(f *testing.F) {
	for _, s := range []string{
		"", "0", "+2.5", ".5", "5.", "2.5e8", "2.5E+8", "-0", "1e-36", "1e-37", "1E36", "1e35", "NaN", "~1", "<1",
		"1,5", "1_0", "0x10", "1/2", " 1 ", "1e", "--1", "9" + nines36, nines36 + "." + nines36, "1e999999999999999999",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		n, err := nproto.FromDecimal(&decimal.Decimal{Value: s})
		n24, err24 := nproto.FromDecimal24(&decimal.Decimal{Value: s})
		if err != nil {
			if !n.IsNaN() {
				t.Fatalf("%q refused, but read as %s", s, n)
			}
			if err24 == nil {
				t.Fatalf("%q refused by Numeric and read as %s by Numeric24", s, n24)
			}

			return
		}
		if !n.IsExact() {
			t.Fatalf("%q accepted as %s, which is not exact", s, n)
		}
		if s == "" {
			if !n.IsZero() {
				t.Fatalf("empty text read as %s", n)
			}

			return
		}
		if !decimalText.MatchString(s) {
			t.Fatalf("%q is not Decimal text, and was accepted as %s", s, n)
		}
		// Exponents beyond a few thousand cannot be in range unless the
		// value is zero, and would make the reference below enormous.
		if i := strings.IndexAny(s, "eE"); i < 0 || len(strings.TrimSpace(s[i:])) < 6 {
			want, ok := new(big.Rat).SetString(strings.TrimSpace(s))
			got, _ := new(big.Rat).SetString(n.String())
			if !ok || got.Cmp(want) != 0 {
				t.Fatalf("%q read as %s", s, n)
			}
		}
		d, err := nproto.NewDecimal(n)
		if err != nil {
			t.Fatalf("NewDecimal(%s) from %q: %v", n, s, err)
		}
		if back, err := nproto.FromDecimal(d); err != nil || back.String() != n.String() || d.GetValue() != n.String() {
			t.Fatalf("%q read as %s, written as %q, read back as %s, %v", s, n, d.GetValue(), back, err)
		}
		// The narrow type accepts it exactly when it fits, with the same value.
		if fits := n.N192().IsExact(); fits != (err24 == nil) || (fits && numeric.FromN192(n24).String() != n.String()) {
			t.Fatalf("%q: Numeric reads %s, Numeric24 reads %s, %v", s, n, n24, err24)
		}
	})
}
