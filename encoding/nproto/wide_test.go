package nproto_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/nehemming/numeric"
	"github.com/nehemming/numeric/encoding/nproto"
	"github.com/nehemming/numeric/n384"
	"github.com/nehemming/numeric/n512"
	"google.golang.org/genproto/googleapis/type/decimal"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// The wide types have the same layout as N256, with more limbs. Their
// fraction starts at a different limb, so the expected bytes are written out
// in full here, not derived from the code under test.

// hexLimbs joins limbs written as hex words, and pads the rest with zero limbs
// to the given count.
func hexLimbs(limbs int, words ...string) string {
	s := strings.Join(words, "")
	return s + strings.Repeat("00000000", limbs-len(words))
}

func TestWideWireFormatPinned(t *testing.T) {
	for _, tc := range []struct {
		name string
		msg  proto.Message
		want string
	}{
		// 1 is limb 3 of the whole part.
		{"n384 one", nproto.NewN384(n384.FromInt(1)), hexLimbs(12, "00000000", "00000000", "00000000", "00000001")},
		// -1234567890.5: negative flag, whole limbs 0,0,1,234567890, and the
		// fraction's first limb 500000000 = 0x1dcd6500 at limb 4.
		{"n384 negative", nproto.NewN384(n384.MustFromString("-1234567890.5")),
			hexLimbs(12, "80000000", "00000000", "00000001", "0dfb38d2", "1dcd6500")},
		{"n384 NaN", nproto.NewN384(n384.NaN()), hexLimbs(12, "00000000", "80000000")},
		{"n384 zero", nproto.NewN384(n384.Numeric{}), strings.Repeat("00", 48)},
		{"n512 one", nproto.NewN512(n512.FromInt(1)), hexLimbs(16, "00000000", "00000000", "00000000", "00000000", "00000000", "00000000", "00000000", "00000001")},
		{"n512 negative", nproto.NewN512(n512.MustFromString("-1234567890.5")),
			hexLimbs(16, "80000000", "00000000", "00000000", "00000000", "00000000", "00000000", "00000001", "0dfb38d2", "1dcd6500")},
		{"n512 NaN", nproto.NewN512(n512.NaN()), hexLimbs(16, "00000000", "80000000")},
		{"empty n384", &nproto.N384{}, ""},
		{"empty n512", &nproto.N512{}, ""},
	} {
		got, err := proto.MarshalOptions{Deterministic: true}.Marshal(tc.msg)
		if err != nil {
			t.Fatal(err)
		}
		want := tc.want
		if want != "" {
			// The message is field 1, length delimited, then the value.
			want = "0a" + lengthHex(len(want)/2) + want
		}
		if hexOf(got) != want {
			t.Errorf("%s on the wire:\n%s, want\n%s", tc.name, hexOf(got), want)
		}
	}
}

// lengthHex is a protobuf length prefix of n bytes for values under 128 bytes,
// as hex.
func lengthHex(n int) string {
	return hexOf([]byte{byte(n)})
}

func TestWideAbsentIsZero(t *testing.T) {
	var a nproto.N384
	if v, err := a.AsN384(); err != nil || !v.IsExact() || !v.IsEqual(n384.Numeric{}) {
		t.Errorf("absent N384 = %s, %v", v, err)
	}
	var b nproto.N512
	if v, err := b.AsN512(); err != nil || !v.IsExact() || !v.IsEqual(n512.Numeric{}) {
		t.Errorf("absent N512 = %s, %v", v, err)
	}
	var nilMsg *nproto.N384
	if v, err := nilMsg.AsN384(); err != nil || !v.IsEqual(n384.Numeric{}) {
		t.Errorf("nil N384 = %s, %v", v, err)
	}
}

// Values that are not NaN, overflow or inexact go over the wire and back as
// they were. The special values survive too, with their marks.
func TestWideBinaryRoundTrip(t *testing.T) {
	for _, text := range []string{
		"0", "1", "-1", "123.456", "-0.000000000000000000000000000000000000000000000000000000000000000000000000000001",
		"999999999999999999999999999999999999.999999999999999999999999999999999999999999999999999999999999999999999999",
		"~0.1", "-<1", "NaN", "<1",
	} {
		n := n384.MustFromString(text) // marks included
		b, err := nproto.NewN384(n).AsN384()
		if err != nil || !bytes.Equal(mustBinN384(n), mustBinN384(b)) {
			t.Errorf("N384 %q came back as %s, %v", text, b, err)
		}
		m, err := n512.FromString(text)
		if err != nil {
			t.Fatal(err)
		}
		c, err := nproto.NewN512(m).AsN512()
		if err != nil || !bytes.Equal(mustBinN512(m), mustBinN512(c)) {
			t.Errorf("N512 %q came back as %s, %v", text, c, err)
		}
	}
}

func mustBinN384(n n384.Numeric) []byte {
	b, _ := n.AppendBinary(nil)
	return b
}

func mustBinN512(n n512.Numeric) []byte {
	b, _ := n.AppendBinary(nil)
	return b
}

// A value of the wrong length is refused with NaN. In particular a 32-byte
// N256 value is not an N384: the fraction starts at a different limb.
func TestWideInvalidBinary(t *testing.T) {
	n256Bytes := make([]byte, 32)
	n256Bytes[31] = 1
	for _, tc := range []struct {
		name string
		msg  *nproto.N384
	}{
		{"32 bytes", &nproto.N384{Value: n256Bytes}},
		{"47 bytes", &nproto.N384{Value: make([]byte, 47)}},
		{"49 bytes", &nproto.N384{Value: make([]byte, 49)}},
	} {
		v, err := tc.msg.AsN384()
		if !errors.Is(err, numeric.ErrInvalidBinary) || !v.IsNaN() {
			t.Errorf("N384 with %s = %s, %v; want NaN wrapping ErrInvalidBinary", tc.name, v, err)
		}
	}
	if _, err := (&nproto.N512{Value: make([]byte, 48)}).AsN512(); !errors.Is(err, numeric.ErrInvalidBinary) {
		t.Errorf("N512 with 48 bytes: %v, want ErrInvalidBinary", err)
	}
	// A limb above 999,999,999 in the fraction is refused.
	bad := hexLimbs(12, "00000000", "00000000", "00000000", "00000001", "ffffffff")
	raw := mustHex(t, bad)
	if v, err := (&nproto.N384{Value: raw}).AsN384(); !errors.Is(err, numeric.ErrInvalidBinary) || !v.IsNaN() {
		t.Errorf("N384 with a bad limb = %s, %v", v, err)
	}
}

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b := make([]byte, len(s)/2)
	for i := range b {
		var v byte
		for _, c := range []byte{s[2*i], s[2*i+1]} {
			v <<= 4
			switch {
			case c >= '0' && c <= '9':
				v |= c - '0'
			case c >= 'a' && c <= 'f':
				v |= c - 'a' + 10
			default:
				t.Fatalf("bad hex %q", s)
			}
		}
		b[i] = v
	}
	return b
}

// Every exact value survives a google.type.Decimal, down to the last of the
// 72 decimal places.
func TestWideDecimalRoundTrip(t *testing.T) {
	for _, text := range []string{
		"0", "1", "-1234.5",
		"0.000000000000000000000000000000000000000000000000000000000000000000000001",
		"-999999999999999999999999999999999999.999999999999999999999999999999999999999999999999999999999999999999999999",
	} {
		n := n384.MustFromString(text)
		d, err := nproto.NewDecimalN384(n)
		if err != nil {
			t.Fatalf("%s: %v", text, err)
		}
		back, err := nproto.FromDecimalN384(d)
		if err != nil || !back.IsEqual(n) {
			t.Errorf("N384 %s came back as %s, %v", text, back, err)
		}
	}
	for _, text := range []string{
		"0", "1", "-1234.5",
		"0.000000000000000000000000000000000000000000000000000000000000000000000001",
	} {
		n := n512.MustFromString(text)
		d, err := nproto.NewDecimalN512(n)
		if err != nil {
			t.Fatalf("%s: %v", text, err)
		}
		back, err := nproto.FromDecimalN512(d)
		if err != nil || !back.IsEqual(n) {
			t.Errorf("N512 %s came back as %s, %v", text, back, err)
		}
	}
}

// A value a Decimal cannot say is refused, not written as a plain number.
func TestWideDecimalRefusesMarked(t *testing.T) {
	for _, n := range []string{"NaN", "~0.1", "<1"} {
		if _, err := nproto.NewDecimalN384(n384.MustFromString(n)); !errors.Is(err, numeric.ErrNotExact) {
			t.Errorf("N384 %s: %v, want ErrNotExact", n, err)
		}
		if _, err := nproto.NewDecimalN512(n512.MustFromString(n)); !errors.Is(err, numeric.ErrNotExact) {
			t.Errorf("N512 %s: %v, want ErrNotExact", n, err)
		}
	}
}

// Empty decimal text is zero, and text with too many places is refused.
func TestWideFromDecimalEdges(t *testing.T) {
	if v, err := nproto.FromDecimalN384(&decimal.Decimal{}); err != nil || !v.IsEqual(n384.Numeric{}) {
		t.Errorf("empty N384 decimal = %s, %v", v, err)
	}
	if v, err := nproto.FromDecimalN512(&decimal.Decimal{}); err != nil || !v.IsEqual(n512.Numeric{}) {
		t.Errorf("empty N512 decimal = %s, %v", v, err)
	}
	tooMany := "0." + strings.Repeat("1", 73)
	if _, err := nproto.FromDecimalN384(&decimal.Decimal{Value: tooMany}); err == nil {
		t.Errorf("N384 accepted 73 decimal places")
	}
}

// The wide messages survive protojson, where bytes travel as base64.
func TestWideJSON(t *testing.T) {
	for _, text := range []string{"1", "-<1", "NaN", "~0.1"} {
		js, err := protojson.Marshal(nproto.NewN384(n384.MustFromString(text)))
		if err != nil {
			t.Fatal(err)
		}
		var back nproto.N384
		if err := protojson.Unmarshal(js, &back); err != nil {
			t.Fatal(err)
		}
		v, err := back.AsN384()
		if err != nil || !bytes.Equal(mustBinN384(v), mustBinN384(n384.MustFromString(text))) {
			t.Errorf("N384 %s came back from JSON as %s, %v", text, v, err)
		}
	}
}
