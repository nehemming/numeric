package wordint

import (
	"errors"
	"fmt"
	"math/big"
	"math/rand"
	"testing"

	"github.com/nehemming/numeric/internal/base"
)

// value returns x as a big.Int.
func value(x []uint64) *big.Int {
	v := new(big.Int)
	for _, w := range x {
		v.Lsh(v, 64).Or(v, new(big.Int).SetUint64(w))
	}
	return v
}

// randomWords fills x with a number of a random length in bits, which is
// what finds the cases a division meets: short divisors, equal top words,
// estimates that are too large.
func randomWords(r *rand.Rand, x []uint64) {
	clear(x)
	bitsLeft := r.Intn(len(x)*64 + 1)
	for i := len(x) - 1; i >= 0 && bitsLeft > 0; i-- {
		w := r.Uint64()
		switch r.Intn(6) {
		case 0:
			w = 0
		case 1:
			w = ^uint64(0)
		case 2:
			w = 1 << 63
		}
		if bitsLeft < 64 {
			w &= 1<<uint(bitsLeft) - 1
		}
		x[i] = w
		bitsLeft -= 64
	}
}

func TestDivRem(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for _, n := range []int{2, 4} {
		for range 400_000 {
			x, y := make([]uint64, n), make([]uint64, n)
			randomWords(r, x)
			randomWords(r, y)
			if r.Intn(8) == 0 {
				copy(y, x) // equal, and nearly equal
				y[n-1] ^= uint64(r.Intn(3))
			}
			if IsZero(y) {
				continue
			}
			q, rem := make([]uint64, n), make([]uint64, n)
			DivRem(q, rem, x, y)
			wq, wr := new(big.Int).QuoRem(value(x), value(y), new(big.Int))
			if value(q).Cmp(wq) != 0 || value(rem).Cmp(wr) != 0 {
				t.Fatalf("%x / %x = %x rem %x, want %x rem %x", x, y, q, rem, wq, wr)
			}
			// The results may be written over the operands.
			xa, ya := append([]uint64(nil), x...), append([]uint64(nil), y...)
			DivRem(xa, ya, xa, ya)
			if value(xa).Cmp(wq) != 0 || value(ya).Cmp(wr) != 0 {
				t.Fatalf("%x / %x in place = %x rem %x", x, y, xa, ya)
			}
		}
	}
}

// TestDivRemHardCases are the textbook ones: an estimate two too large, and
// the step that has to put the divisor back.
func TestDivRemHardCases(t *testing.T) {
	m := ^uint64(0)
	for _, c := range [][2][]uint64{
		{{m, m, m, m}, {0, 0, m, m}},
		{{m, m, m, m}, {0, 1, 0, 0}},
		{{1 << 63, 0, 0, 0}, {0, 1 << 63, 0, 1}},
		{{0, m - 1, m, m}, {0, 0, m, m}},
		{{1 << 63, 0, 0, 0}, {0, 0, 1<<63 + 1, 0}},
		{{0x7fff800000000000, 0, 0, 0}, {0, 0x800000000001, 0, 0}},
		{{0, 0x8000000000000000, 0, 3}, {0, 0x2000000000000000, 0, 1}},
		{{m, m}, {1, m}},
		{{1 << 63, 0}, {1, 1}},
		{{m, 0}, {1 << 63, m}},
	} {
		x, y := c[0], c[1]
		q, rem := make([]uint64, len(x)), make([]uint64, len(x))
		DivRem(q, rem, x, y)
		wq, wr := new(big.Int).QuoRem(value(x), value(y), new(big.Int))
		if value(q).Cmp(wq) != 0 || value(rem).Cmp(wr) != 0 {
			t.Errorf("%x / %x = %x rem %x, want %x rem %x", x, y, q, rem, wq, wr)
		}
	}
}

func TestText(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	for _, n := range []int{2, 4} {
		for i := range 200_000 {
			x := make([]uint64, n)
			randomWords(r, x)
			if i < 2 {
				for j := range x {
					x[j] = uint64(-i) // zero, and the largest
				}
			}
			want := value(x)
			dec := string(AppendDecimal([]byte("="), x))
			if dec != "="+want.String() {
				t.Fatalf("%x in decimal is %s, want %s", x, dec, want)
			}
			if got := string(AppendHex(nil, x, false)); got != want.Text(16) {
				t.Fatalf("%x in hex is %s", x, got)
			}
			if got := string(AppendHex(nil, x, true)); got != fmt.Sprintf("%X", want) {
				t.Fatalf("%x in capitals is %s", x, got)
			}
			back, backBytes := make([]uint64, n), make([]uint64, n)
			if ParseString(back, dec[1:]) != ParseOK || ParseBytes(backBytes, []byte("000"+dec[1:])) != ParseOK ||
				value(back).Cmp(want) != 0 || value(backBytes).Cmp(want) != 0 {
				t.Fatalf("%s read back as %x and %x", dec, back, backBytes)
			}
			if BitLen(x) != want.BitLen() || IsZero(x) != (want.Sign() == 0) {
				t.Fatalf("%x: BitLen %d, IsZero %v", x, BitLen(x), IsZero(x))
			}
			f, _ := new(big.Float).SetInt(want).Float64()
			if got := Float64(x); got != f {
				t.Fatalf("%x as a float64 is %v, want %v", x, got, f)
			}
		}
		// One past the largest, and well past it.
		limit := new(big.Int).Lsh(big.NewInt(1), uint(64*n))
		z := make([]uint64, n)
		for _, s := range []string{limit.String(), limit.String() + "0", new(big.Int).Mul(limit, limit).String()} {
			z[0] = 7
			if ParseString(z, s) != ParseOutOfRange || !IsZero(z) {
				t.Errorf("%s read as %x", s, z)
			}
		}
		if ParseString(z, new(big.Int).Sub(limit, big.NewInt(1)).String()) != ParseOK || z[0] != ^uint64(0) {
			t.Errorf("the largest value read as %x", z)
		}
	}
	z := make([]uint64, 2)
	for s, want := range map[string]int{"": ParseNoDigits, "12a": ParseBadChar, "-1": ParseBadChar, "1 2": ParseBadChar, "1.0": ParseBadChar, "٣": ParseBadChar, "0": ParseOK, "00": ParseOK} {
		if got := ParseString(z, s); got != want || got != ParseBytes(z, []byte(s)) {
			t.Errorf("ParseString(%q) = %d, want %d", s, got, want)
		}
	}
}

// TestFloat64Rounding checks the halfway cases, where rounding twice would
// give the wrong answer.
func TestFloat64Rounding(t *testing.T) {
	for _, x := range [][]uint64{
		{1, 0x0000000000000400},                  // exactly half: to even, down
		{1, 0x0000000000000401},                  // just over half: up
		{1, 0x0000000000000c00},                  // half, odd below: up
		{1, 0x00000000000003ff},                  // just under
		{0x0010000000000000, 0x8000000000000000}, // half, at a word boundary
		{0x0010000000000000, 0x8000000000000001}, //
		{0, 1, 0x0000000000000400, 1},            // half, with a bit far below
		{0, 1, 0x0000000000000400, 0},
		{^uint64(0), ^uint64(0), ^uint64(0), ^uint64(0)},
		{0x001fffffffffffff, 0xfc00000000000000}, // rounds up into a new bit
	} {
		want, _ := new(big.Float).SetInt(value(x)).Float64()
		if got := Float64(x); got != want {
			t.Errorf("%x as a float64 is %v, want %v", x, got, want)
		}
	}
}

func TestFormat(t *testing.T) {
	x := []uint64{0, 255}
	for _, tt := range []struct {
		format string
		neg    bool
		want   string
	}{
		{"%v", false, "255"}, {"%v", true, "-255"}, {"%d", true, "-255"}, {"%s", false, "255"},
		{"%+d", false, "+255"}, {"% d", false, " 255"}, {"%+d", true, "-255"},
		{"%x", false, "ff"}, {"%X", true, "-FF"}, {"%#x", true, "-0xff"}, {"%#X", false, "0XFF"},
		{"%q", true, `"-255"`}, {"%#v", true, "T(-255)"},
		{"%6d", true, "  -255"}, {"%-6d|", true, "-255  |"}, {"%06d", true, "-00255"}, {"%08x", false, "000000ff"},
		{"%#08x", false, "0x0000ff"}, {"%2d", false, "255"}, {"%8q", false, `   "255"`},
		{"%e", true, "%!e(T=-255)"}, {"%t", false, "%!t(T=255)"},
	} {
		if got := fmt.Sprintf(tt.format, formatter{tt.neg, x}); got != tt.want {
			t.Errorf("%s = %q, want %q", tt.format, got, tt.want)
		}
	}
	// What it prints for a number is what fmt prints for a big.Int.
	r := rand.New(rand.NewSource(3))
	for range 20_000 {
		x := make([]uint64, 4)
		randomWords(r, x)
		neg := r.Intn(2) == 0 && !IsZero(x)
		want := value(x)
		if neg {
			want.Neg(want)
		}
		format := []string{"%v", "%d", "%+d", "% d", "%x", "%X", "%#x", "%40d", "%-40d", "%040d", "%+090d", "%#070x", "%s"}[r.Intn(13)]
		if got := fmt.Sprintf(format, formatter{neg, x}); got != fmt.Sprintf(format, want) {
			t.Fatalf("%s of %s = %q, want %q", format, want, got, fmt.Sprintf(format, want))
		}
	}
}

type formatter struct {
	neg bool
	x   []uint64
}

func (f formatter) Format(st fmt.State, verb rune) { Format(st, verb, f.neg, f.x, "T") }

func TestNoAllocations(t *testing.T) {
	x, y := []uint64{1, 2, 3, 4}, []uint64{0, 0, 5, 6}
	q, r := make([]uint64, 4), make([]uint64, 4)
	buf := make([]byte, 0, 100)
	text := []byte("123456789012345678901234567890")
	if got := testing.AllocsPerRun(100, func() {
		DivRem(q, r, x, y)
		buf = AppendDecimal(buf[:0], x)
		buf = AppendHex(buf[:0], x, true)
		_ = ParseBytes(q, text)
		_ = ParseString(q, "123456789012345678901234567890")
		_ = Float64(x)
	}); got != 0 {
		t.Errorf("%v allocations, want none", got)
	}
}

// ParseError names each way a text is refused, and is nil for one that was
// read.
func TestParseError(t *testing.T) {
	if err := ParseError(ParseOK, "12"); err != nil {
		t.Errorf("ParseOK gave %v", err)
	}
	for result, want := range map[int]error{
		ParseNoDigits: base.ErrNoDigitsInInput, ParseBadChar: base.ErrInvalidCharacter, ParseBadChar + 99: base.ErrIntegerOutOfRange,
	} {
		if err := ParseError(result, "x"); !errors.Is(err, want) {
			t.Errorf("result %d gave %v, want %v", result, err, want)
		}
	}
}
