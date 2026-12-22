package n128_test

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"strings"
	"testing"
	"unsafe"

	"github.com/nehemming/numeric/n128"
	"github.com/nehemming/numeric/n192"
	"github.com/nehemming/numeric/n256"
)

// specials are the values that are not plain numbers, and a few that are.
var specials = []string{
	"NaN", "<1", "-<1", "~<1", "~-<1", "0", "~0", "~-0", "~~0", "1", "-1", "~1", "~~1", "~~-2.5",
	"999999999999999999.999999999999999999", "-999999999999999999.999999999999999999",
	"0.000000000000000001", "~0.333333333333333333", "500000000000000000", "3", "0.5",
}

func TestSize(t *testing.T) {
	if got := unsafe.Sizeof(n128.Numeric{}); got != 16 {
		t.Fatalf("a Numeric is %d bytes, want 16", got)
	}
	if !n128.Zero().IsZero() || n128.Zero() != (n128.Numeric{}) || !n128.Zero().IsExact() {
		t.Error("the zero value is not an exact zero")
	}
}

func TestText(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{"0", "0"},
		{"-0", "0"},
		{"1.50", "1.5"},
		{"-19.99", "-19.99"},
		{"999999999999999999.999999999999999999", "999999999999999999.999999999999999999"},
		{"0.000000000000000001", "0.000000000000000001"},
		{"0.0000000000000000019", "~0.000000000000000001"}, // a nineteenth place is cut off
		{"-0.0000000000000000001", "~-0"},
		{"0.1234567890123456789012345678901234567890", "~0.123456789012345678"},
		{"1000000000000000000", "<999999999999999999.999999999999999999"},
		{"-1e18", "-<999999999999999999.999999999999999999"},
		{"1e-18", "0.000000000000000001"},
		{"NaN", "NaN"},
		{"<1", "<999999999999999999.999999999999999999"},
		{"~<1", "~<999999999999999999.999999999999999999"},
		{"~~1.5", "~~1.5"},
	} {
		n, err := n128.FromString(tt.in)
		if err != nil || n.String() != tt.want {
			t.Errorf("FromString(%q) = %s (%v), want %s", tt.in, n, err, tt.want)
		}
		back, err := n128.FromString(n.String())
		if err != nil || back != n {
			t.Errorf("%s read back as %s (%v)", n, back, err)
		}
		if b, err := n128.FromBytes([]byte(tt.in)); err != nil || b != n {
			t.Errorf("FromBytes(%q) = %s (%v), want %s", tt.in, b, err, n)
		}
	}
	for _, bad := range []string{"abc", "1.2.3", "--1", "1e"} {
		if n, err := n128.FromString(bad); err == nil || !n.IsNaN() {
			t.Errorf("FromString(%q) = %s, %v; want NaN and an error", bad, n, err)
		}
	}
}

func TestParseIsStrict(t *testing.T) {
	for _, ok := range []string{"0", "-1.5", "999999999999999999.999999999999999999", "0.000000000000000001", "1e-18", "+2"} {
		n, err := n128.Parse(ok)
		b, errB := n128.ParseBytes([]byte(ok))
		if err != nil || errB != nil || !n.IsExact() || n != b || n != must(t, ok) {
			t.Errorf("Parse(%q) = %s, %v", ok, n, err)
		}
	}
	for _, bad := range []string{"", "NaN", "~1", "<1", "1e18", "0.0000000000000000001", "0.1234567890123456789", "x"} {
		n, err := n128.Parse(bad)
		b, errB := n128.ParseBytes([]byte(bad))
		if err == nil || errB == nil || !n.IsNaN() || !b.IsNaN() {
			t.Errorf("Parse(%q) = %s, %v; want NaN and an error", bad, n, err)
			continue
		}
		if bad != "" && bad != "x" && (!errors.Is(err, n128.ErrNotExact) || !errors.Is(errB, n128.ErrNotExact)) {
			t.Errorf("Parse(%q): %v does not wrap ErrNotExact", bad, err)
		}
	}
	// Nineteen places is an error here although thirty-six would hold it.
	if _, err := n128.Parse("0.1234567890123456789"); err == nil || !strings.Contains(err.Error(), "inexact") {
		t.Errorf("Parse of nineteen places: %v", err)
	}
}

func TestBinary(t *testing.T) {
	for _, s := range specials {
		n := must(t, s)
		b, err := n.MarshalBinary()
		if err != nil || len(b) != 16 {
			t.Fatalf("MarshalBinary(%s) = %x, %v", n, b, err)
		}
		if a, _ := n.AppendBinary([]byte{7}); string(a[1:]) != string(b) || a[0] != 7 {
			t.Errorf("AppendBinary(%s) = %x, MarshalBinary %x", n, a, b)
		}
		var back n128.Numeric
		if err := back.UnmarshalBinary(b); err != nil || back != n {
			t.Errorf("%s read back from %x as %s (%v)", n, b, back, err)
		}
	}
	// The layout: the whole part and the decimals, each a big-endian word,
	// with the flags above them.
	b, _ := must(t, "-7.000000000000000005").MarshalBinary()
	if w0, w1 := binary.BigEndian.Uint64(b), binary.BigEndian.Uint64(b[8:]); w0 != 1<<63|7 || w1 != 5 {
		t.Errorf("-7.000000000000000005 is %#x %#x", w0, w1)
	}
	b, _ = must(t, "~~0.5").MarshalBinary()
	if w0, w1 := binary.BigEndian.Uint64(b), binary.BigEndian.Uint64(b[8:]); w0 != 0 || w1 != 1<<62|1<<61|500000000000000000 {
		t.Errorf("~~0.5 is %#x %#x", w0, w1)
	}

	word := func(w0, w1 uint64) []byte {
		return binary.BigEndian.AppendUint64(binary.BigEndian.AppendUint64(nil, w0), w1)
	}
	keep := must(t, "42")
	for name, data := range map[string][]byte{
		"short":                   make([]byte, 15),
		"long":                    make([]byte, 17),
		"whole out of range":      word(1e18, 0),
		"decimals out of range":   word(0, 1e18),
		"spare bit in word 0":     word(1<<61, 0),
		"spare bit in word 0 b":   word(1<<60, 0),
		"spare bit in word 1":     word(0, 1<<60),
		"approximate, not marked": word(1, 1<<61),
	} {
		n := keep
		if err := n.UnmarshalBinary(data); !errors.Is(err, n128.ErrInvalidBinary) || n != keep {
			t.Errorf("%s: %v, value now %s", name, err, n)
		}
	}
	// Other spellings of a special value are read as the one form it has.
	for want, data := range map[string][]byte{
		"0":   word(1<<63, 0),                        // a negative exact zero
		"NaN": word(1<<62|5, 1<<62|9),                // a NaN with digits
		"<1":  word(3, 1<<63|4),                      // an overflow with digits
		"-<1": word(1<<63|999999999999999999, 1<<63), // and a negative one
	} {
		var n n128.Numeric
		if err := n.UnmarshalBinary(data); err != nil || n != must(t, want) {
			t.Errorf("%x read as %s (%v), want %s", data, n, err, want)
		}
	}
}

func TestBinaryRoundTrip(t *testing.T) {
	r := rand.New(rand.NewSource(5))
	for range cases(50_000) {
		n := must(t, random(r))
		if r.Intn(3) == 0 {
			n = n.Div(must(t, random(r))) // marked values, and NaN
		}
		b, _ := n.MarshalBinary()
		var back n128.Numeric
		if err := back.UnmarshalBinary(b); err != nil || back != n {
			t.Fatalf("%s read back from %x as %s (%v)", n, b, back, err)
		}
		text, _ := n.MarshalText()
		if err := back.UnmarshalText(text); err != nil || back != n {
			t.Fatalf("%s read back from %q as %s (%v)", n, text, back, err)
		}
	}
}

func FuzzBinary(f *testing.F) {
	f.Add(make([]byte, 16))
	f.Add([]byte("\x80\x00\x00\x00\x00\x00\x00\x07\x60\x00\x00\x00\x00\x00\x00\x05"))
	f.Fuzz(func(t *testing.T, data []byte) {
		var n n128.Numeric
		if n.UnmarshalBinary(data) != nil {
			return
		}
		// Whatever is accepted is a value in its one form: writing it and
		// reading that back changes nothing, and neither does its text.
		b, _ := n.MarshalBinary()
		var again n128.Numeric
		if err := again.UnmarshalBinary(b); err != nil || again != n {
			t.Fatalf("%x read as %s, and that as %s (%v)", data, n, again, err)
		}
		if back, err := n128.FromString(n.String()); err != nil || back != n {
			t.Fatalf("%x read as %s, whose text reads as %s (%v)", data, n, back, err)
		}
	})
}

func FuzzParse(f *testing.F) {
	for _, s := range append([]string{"1.5", "-0.000000000000000001", "1e18", "0.0000000000000000001"}, specials...) {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		n, err := n128.FromString(s)
		wide, errWide := n192.FromString(s)
		if (err == nil) != (errWide == nil) {
			t.Fatalf("FromString(%q): %v, and for 36 places %v", s, err, errWide)
		}
		// It is the number the wider type reads, cut short.
		if n != wide.N128() {
			t.Fatalf("FromString(%q) = %s, and the wider type's %s cut short is %s", s, n, wide, wide.N128())
		}
		strict, err := n128.Parse(s)
		if (err == nil) != (n.IsExact() && errWide == nil) || err == nil && strict != n || err != nil && !strict.IsNaN() {
			t.Fatalf("Parse(%q) = %s, %v; FromString gives %s", s, strict, err, n)
		}
		if back, err := n128.FromString(n.String()); err != nil || back != n {
			t.Fatalf("FromString(%q) = %s, which reads back as %s (%v)", s, n, back, err)
		}
	})
}

func TestJSON(t *testing.T) {
	type doc struct {
		A n128.Numeric  `json:"a"`
		B *n128.Numeric `json:"b"`
	}
	for _, s := range specials {
		n := must(t, s)
		out, err := json.Marshal(doc{A: n, B: &n})
		if err != nil {
			t.Fatal(err)
		}
		var back doc
		if err := json.Unmarshal(out, &back); err != nil || back.A != n || *back.B != n {
			t.Errorf("%s as JSON %s read back as %s (%v)", n, out, back.A, err)
		}
	}
	keep := doc{A: must(t, "7")}
	if err := json.Unmarshal([]byte(`{"a":null,"b":null}`), &keep); err != nil || keep.A != must(t, "7") || keep.B != nil {
		t.Errorf("null changed the value to %s (%v)", keep.A, err)
	}
	var n n128.Numeric
	if err := json.Unmarshal([]byte(`"0.1234567890123456789"`), &n); err != nil || n.String() != "~0.123456789012345678" {
		t.Errorf("nineteen places from JSON: %s (%v)", n, err)
	}
	if err := json.Unmarshal([]byte(`1.25`), &n); err != nil || n.String() != "1.25" {
		t.Errorf("a JSON number: %s (%v)", n, err)
	}
	if err := json.Unmarshal([]byte(`"x"`), &n); err == nil || n.String() != "1.25" {
		t.Errorf("bad JSON: %s (%v)", n, err)
	}
}

// An overflow is written at fixed places as String writes it: the limit of
// this type, which has eighteen decimal places, and not that of the wider
// type the text is made through.
func TestFixedOfAnOverflow(t *testing.T) {
	for text, want := range map[string]string{
		"<1":    "<999999999999999999.999999999999999999",
		"-<1":   "-<999999999999999999.999999999999999999",
		"~<1":   "~<999999999999999999.999999999999999999",
		"~-<1":  "~-<999999999999999999.999999999999999999",
		"~~<1":  "~<999999999999999999.999999999999999999",
		"~~-<1": "~-<999999999999999999.999999999999999999",
	} {
		n, err := n128.FromString(text)
		if err != nil || !n.HasOverflow() {
			t.Fatalf("FromString(%q) = %s, %v", text, n, err)
		}
		if got := n.String(); got != want {
			t.Errorf("String of %s = %s, want %s", text, got, want)
		}
		for _, places := range []int{-1, 0, 2, 18, 19, 36, 99} {
			if got := n.StringFixed(places); got != want {
				t.Errorf("StringFixed(%d) of %s = %s, want %s", places, text, got, want)
			}
			if got := string(n.AppendFixed([]byte("x"), places)); got != "x"+want {
				t.Errorf("AppendFixed(%d) of %s = %s, want x%s", places, text, got, want)
			}
		}
		// What is written reads back as the same value.
		if back, err := n128.FromString(n.StringFixed(2)); err != nil || back != n {
			t.Errorf("FromString(StringFixed(2)) of %s = %s, %v", text, back, err)
		}
	}

	// A sum past the range, and a value that only rounds up to the limit,
	// which is still written as a one followed by zeros.
	top := must(t, "999999999999999999.999999999999999999")
	if got := top.Add(top).StringFixed(2); got != "<999999999999999999.999999999999999999" {
		t.Errorf("StringFixed(2) of a sum past the range = %s", got)
	}
	if got := top.StringFixed(2); got != "1000000000000000000.00" {
		t.Errorf("StringFixed(2) of the largest value = %s", got)
	}
	if got := n128.NaN().StringFixed(2); got != "NaN" {
		t.Errorf("StringFixed(2) of NaN = %s", got)
	}
}

func TestFormat(t *testing.T) {
	n := must(t, "-1234.5678")
	for verb, want := range map[string]string{
		"%v": "-1234.5678", "%s": "-1234.5678", "%d": "-1234", "%.2f": "-1234.57", "%12.1f": "     -1234.6",
		"%q": `"-1234.5678"`, "%#v": "n128.Numeric(-1234.5678)", "%T": "n128.Numeric", "%.20f": "-1234.56780000000000000000",
	} {
		if got := fmt.Sprintf(verb, n); got != want {
			t.Errorf("%s of %s = %q, want %q", verb, n, got, want)
		}
	}
	if got := must(t, "0.125").StringFixed(2); got != "0.13" {
		t.Errorf("StringFixed(2) of 0.125 = %s", got)
	}
	// No more places than the type holds.
	if got := must(t, "1.5").StringFixed(20); got != "1.500000000000000000" || string(must(t, "1.5").AppendFixed(nil, 99)) != got {
		t.Errorf("StringFixed(20) of 1.5 = %s", got)
	}
	if got := fmt.Sprintf("%#v", n192.MustFromString("2")); got != "n192.Numeric(2)" {
		t.Errorf("%%#v of a n192 value = %s", got)
	}
	if got := fmt.Sprintf("%#v|%x", n256.MustFromString("2"), n256.MustFromString("2")); got != "n256.Numeric(2)|%!x(n256.Numeric=2)" {
		t.Errorf("%%#v and %%x of an n256 value = %s", got)
	}
}

func TestDigits(t *testing.T) {
	for _, tt := range []struct {
		in               string
		precision, scale int
	}{
		{"0", 1, 0}, {"12.5", 3, 1}, {"1200", 4, 0}, {"0.05", 1, 2}, {"-0.0505", 3, 4},
		{"999999999999999999.999999999999999999", 36, 18}, {"0.000000000000000001", 1, 18},
		{"~0.333333333333333333", 18, 18}, {"NaN", 0, 0}, {"<1", 0, 0},
	} {
		if n := must(t, tt.in); n.Precision() != tt.precision || n.Scale() != tt.scale {
			t.Errorf("%s: precision %d, scale %d; want %d, %d", tt.in, n.Precision(), n.Scale(), tt.precision, tt.scale)
		}
	}
	for _, tt := range []struct {
		in     string
		digits int
		mode   n128.RoundMode
		want   string
	}{
		{"123.456", 2, n128.RoundHalfEven, "120"},
		{"123.456", 4, n128.RoundHalfEven, "123.5"},
		{"0.05049", 2, n128.RoundHalfEven, "0.05"},
		{"9.96", 2, n128.RoundHalfEven, "10"},
		{"-123.456", 1, n128.RoundFloor, "-200"},
		{"0", 3, n128.RoundAway, "0"},
		{"~0", 3, n128.RoundAway, "~0"},
		{"1", 0, n128.RoundAway, "NaN"},
		{"NaN", 2, n128.RoundAway, "NaN"},
		{"<1", 2, n128.RoundAway, "<999999999999999999.999999999999999999"},
		{"~0.333333333333333333", 2, n128.RoundHalfEven, "0.33"},
		{"~0.333333333333333333", 18, n128.RoundAway, "0.333333333333333334"},
		{"~0.333333333333333333", 30, n128.RoundAway, "0.333333333333333334"},
		{"~0.033333333333333333", 17, n128.RoundHalfEven, "~~0.033333333333333333"},
		{"~~2.5", 1, n128.RoundHalfEven, "~~2"},
		{"0.05", math.MaxInt, n128.RoundHalfEven, "0.05"},
		{"-0.000000000000000001", math.MaxInt, n128.RoundAway, "-0.000000000000000001"},
		{"123.456", math.MaxInt, n128.RoundFloor, "123.456"},
		{"999999999999999999", 1, n128.RoundAway, "<999999999999999999.999999999999999999"},
	} {
		if got := must(t, tt.in).RoundSignificant(tt.digits, tt.mode).String(); got != tt.want {
			t.Errorf("(%s).RoundSignificant(%d, %s) = %s, want %s", tt.in, tt.digits, tt.mode, got, tt.want)
		}
	}
	// On values of every size it is Round at the place the leading digit gives.
	r := rand.New(rand.NewSource(6))
	for range cases(20_000) {
		n := must(t, random(r))
		if n.IsZero() {
			continue
		}
		whole, _, _ := strings.Cut(strings.TrimLeft(n.String(), "-"), ".")
		top := len(whole) - 1
		if whole == "0" {
			_, frac, _ := strings.Cut(n.String(), ".")
			top = -(len(frac) - len(strings.TrimLeft(frac, "0"))) - 1
		}
		digits, mode := 1+r.Intn(40), modes[r.Intn(len(modes))]
		if got, want := n.RoundSignificant(digits, mode), n.Round(digits-1-top, mode); got != want {
			t.Fatalf("(%s).RoundSignificant(%d, %s) = %s, want %s", n, digits, mode, got, want)
		}
	}
}

// TestSpecialValuesFollowTheWiderType runs every operation on every pair of
// the special values and checks it against package n192, whose rules for
// them these are. The two reach the wider arithmetic by different routes:
// this type hands it its own storage widened, and here it is given the
// values as n192 reads them from text.
func TestSpecialValuesFollowTheWiderType(t *testing.T) {
	for _, sx := range specials {
		x, wx := must(t, sx), n192.MustFromString(sx)
		wantWide := wx
		if x.IsTruncated() {
			// The original tail spans 10^18 steps of the wider type.
			wantWide = n192.MustFromString("~" + sx)
		}
		if n192.FromN128(x) != wantWide || wx.N128() != x || n256.FromN128(x) != n256.FromN192(wantWide) {
			t.Errorf("widening %s gives %s and %s", x, n192.FromN128(x), n256.FromN128(x))
		}
		same := func(op string, got n128.Numeric, want n192.Numeric) {
			t.Helper()
			if got != want.N128() {
				t.Errorf("%s of %s = %s, and the wider type gives %s", op, sx, got, want)
			}
		}
		same("neg", x.Neg(), wx.Neg())
		same("abs", x.Abs(), wx.Abs())
		same("as exact", x.AsExact(), wx.AsExact())
		for exp := -2; exp <= 3; exp++ {
			same(fmt.Sprintf("power %d", exp), x.Pow(exp), wx.Pow(exp))
		}
		if x.IsNaN() != wx.IsNaN() || x.HasOverflow() != wx.HasOverflow() || x.IsExact() != wx.IsExact() ||
			x.IsTruncated() != wx.IsTruncated() || x.IsApproximate() != wx.IsApproximate() || x.HasUnderflow() != wx.HasUnderflow() ||
			x.IsZero() != wx.IsZero() || x.Sign() != wx.Sign() || x.IsNegative() != wx.IsNegative() || x.IsPositive() != wx.IsPositive() ||
			x.IsInteger() != wx.IsInteger() || x.Int() != wx.Int() || x.Float64() != wx.Float64() && !x.IsNaN() {
			t.Errorf("%s and the wider %s answer differently", x, wx)
		}
		// A truncated value is rounded by this type's own rule, which
		// TestMarksAreTrue checks; everything else follows the wider type.
		for _, mode := range append([]n128.RoundMode{99}, modes...) {
			for _, places := range []int{-19, -18, -1, 0, 1, 17, 18, 19, 40} {
				if !x.IsTruncated() {
					same(fmt.Sprintf("round %d %s", places, mode), x.Round(places, mode), wx.Round(min(places, 18), mode))
				}
			}
		}
		for _, sy := range specials {
			y, wy := must(t, sy), n192.MustFromString(sy)
			same("add "+sy, x.Add(y), wx.Add(wy))
			same("sub "+sy, x.Sub(y), wx.Sub(wy))
			same("mul "+sy, x.Mul(y), wx.Mul(wy))
			same("div "+sy, x.Div(y), wx.Div(wy))
			same("mod "+sy, x.Mod(y), wx.Mod(wy))
			q, m := x.DivRem(y)
			wq, wm := wx.DivRem(wy)
			same("quotient "+sy, q, wq)
			same("remainder "+sy, m, wm)
			same("min "+sy, x.Min(y), wx.Min(wy))
			same("max "+sy, x.Max(y), wx.Max(wy))
			same("sum "+sy, n128.Sum(x, y), n192.Sum(wx, wy))
			same("sum of 3 "+sy, n128.Sum(y, x, y), n192.Sum(wy, wx, wy))
			same("avg "+sy, n128.Avg(x, y), n192.Avg(wx, wy))
			if x.Cmp(y) != wx.Cmp(wy) || x.IsEqual(y) != wx.IsEqual(wy) || x.IsLessThan(y) != wx.IsLessThan(wy) ||
				x.IsGreaterThan(y) != wx.IsGreaterThan(wy) || x.IsLessThanEqual(y) != wx.IsLessThanEqual(wy) || x.IsGreaterEqual(y) != wx.IsGreaterEqual(wy) {
				t.Errorf("%s compared with %s is %d, and for the wider type %d", x, y, x.Cmp(y), wx.Cmp(wy))
			}
			if !x.IsTruncated() {
				for _, mode := range modes {
					same(fmt.Sprintf("quantize %s %s", sy, mode), x.Quantize(y, mode), wx.Quantize(wy, mode))
				}
			}
		}
	}
	if !n128.Avg().IsNaN() || !n128.Sum().IsZero() {
		t.Error("Sum and Avg of nothing")
	}
}

func TestWidenTruncated(t *testing.T) {
	// 1/3 and 1/6 both have a nonzero tail beyond place 18. A wider
	// decimal cannot recover it, even when rounded back to 18 places.
	for _, x := range []n128.Numeric{
		n128.FromInt(1).Div(n128.FromInt(3)),
		n128.FromInt(-1).Div(n128.FromInt(6)),
		n128.MustFromString("1e-19"), n128.MustFromString("-1e-19"),
	} {
		mid, wide := n192.FromN128(x), n256.FromN128(x)
		want := "~" + x.String()
		if mid.String() != want || wide.String() != want || wide != n256.FromN192(mid) {
			t.Errorf("widened %s to %s and %s, want %s", x, mid, wide, want)
		}
		for _, places := range []int{18, 19, 36} {
			if !mid.Round(places, n192.RoundHalfEven).IsApproximate() ||
				!wide.Round(places, n256.RoundHalfEven).IsApproximate() {
				t.Errorf("widened %s claims a definite answer at %d places", x, places)
			}
		}
	}
}

func TestConversions(t *testing.T) {
	// Up: exact for exact inputs. Down: cut short at eighteen places, and out of
	// range above eighteen digits.
	x := must(t, "-123456789012345678.123456789012345678")
	if got := n192.FromN128(x); got.String() != x.String() || !got.IsExact() {
		t.Errorf("as n192: %s", got)
	}
	if got := n256.FromN128(x); got.String() != x.String() || !got.IsExact() {
		t.Errorf("as n256: %s", got)
	}
	if got := n256.FromN128(must(t, "<1")); !got.IsNaN() {
		t.Errorf("an overflow as n256: %s, want NaN", got)
	}
	if got := n192.FromN128(must(t, "-<1")); got != n192.MustFromString("-<1") {
		t.Errorf("an overflow as n192: %s", got)
	}
	for _, tt := range []struct{ in, want string }{
		{"1.5", "1.5"},
		{"0.1234567890123456789", "~0.123456789012345678"},
		{"-0.000000000000000000000000000000000001", "~-0"},
		{"~~0.5", "~~0.5"},
		{"~0.5", "~0.5"},
		{"NaN", "NaN"},
		{"<1", "<999999999999999999.999999999999999999"},
	} {
		if got := n192.MustFromString(tt.in).N128().String(); got != tt.want {
			t.Errorf("n192 %s as n128 = %s, want %s", tt.in, got, tt.want)
		}
		if got := n256.MustFromString(tt.in).N128().String(); got != tt.want && tt.in != "<1" {
			t.Errorf("n256 %s as n128 = %s, want %s", tt.in, got, tt.want)
		}
	}
	if got := n256.MustFromString("1000000000000000000.5").N128(); !got.HasOverflow() {
		t.Errorf("nineteen whole digits as n128 = %s, want an overflow", got)
	}
	if n128.FromInt(-42).String() != "-42" || n128.FromFloat64(0.25).String() != "0.25" || n128.One(true).String() != "-1" || !n128.NaN().IsNaN() {
		t.Error("FromInt, FromFloat64, One or NaN")
	}
	if n128.ValidateIntRange(999999999999999999) != nil || n128.ValidateIntRange(1e18) == nil || n128.ValidateFloatRange(1e18) == nil || n128.ValidateFloatRange(1e17) != nil {
		t.Error("ValidateIntRange or ValidateFloatRange")
	}
	if v, ok := must(t, "-7.9").Int64(); v != -7 || !ok {
		t.Errorf("Int64 of -7.9 = %d, %v", v, ok)
	}
}

func TestBand(t *testing.T) {
	type level struct {
		price, size n128.Numeric
	}
	book := []level{{must(t, "100.12"), must(t, "1")}, {must(t, "100.18"), must(t, "2")}, {must(t, "100.31"), must(t, "4")}}
	out := n128.Band(nil, book, must(t, "0.1"), n128.RoundFloor,
		func(l *level) *n128.Numeric { return &l.price },
		func(band, item *level) { band.size = band.size.Add(item.size) })
	if len(out) != 2 || out[0].price.String() != "100.1" || out[0].size.String() != "3" || out[1].price.String() != "100.3" {
		t.Errorf("bands: %v", out)
	}
}

func TestNoAllocations(t *testing.T) {
	a, b := must(t, "123456.789"), must(t, "0.000321")
	buf := make([]byte, 0, 128)
	vals := []n128.Numeric{a, b, a, b}
	text := []byte("-98765.4321")
	var sink n128.Numeric
	var data [16]byte
	if got := testing.AllocsPerRun(200, func() {
		sink = a.Add(b).Sub(b).Mul(b).Div(a)
		sink = sink.Round(4, n128.RoundHalfEven).Quantize(b, n128.RoundFloor)
		sink = sink.Add(a.Pow(3)).Add(n128.Sum(vals...)).Add(n128.Avg(vals...))
		q, r := a.DivRem(b)
		sink = sink.Add(q).Add(r).RoundSignificant(5, n128.RoundAway)
		p, _ := n128.FromBytes(text)
		s, _ := n128.ParseBytes(text)
		sink = sink.Add(p).Add(s)
		buf, _ = sink.AppendText(buf[:0])
		buf = sink.AppendFixed(buf[:0], 4)
		bin, _ := sink.AppendBinary(data[:0])
		_ = sink.UnmarshalBinary(bin)
		_ = sink.UnmarshalText(text)
		_ = sink.Precision() + sink.Scale() + sink.Cmp(a)
		third := a.Div(n128.FromInt(3))
		sink = sink.Add(third.Round(18, n128.RoundAway)).Add(third.Quantize(b, n128.RoundHalfEven))
	}); got != 0 {
		t.Errorf("%v allocations, want none", got)
	}
	_ = sink
}
