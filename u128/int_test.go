package u128_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"math/rand"
	"os"
	"strconv"
	"testing"
	"unsafe"

	xint "github.com/nehemming/numeric/u128"
)

// This file is the same for each of the four integer packages but for the
// import above and the package clause. It finds out from the package what
// it is testing, its size and whether it is signed, and checks everything
// against math/big.

var (
	minValue = xint.MinValue().Big()
	maxValue = xint.MaxValue().Big()
	modulus  = new(big.Int).Lsh(big.NewInt(1), xint.Bits)
	signed   = minValue.Sign() < 0
	typeName = fmt.Sprintf("%T", xint.Zero())
)

// cases returns how many generated cases to run in place of n: a tenth in
// short mode, and NUMERIC_SOAK times as many when that is set.
func cases(n int) int {
	if v, err := strconv.Atoi(os.Getenv("NUMERIC_SOAK")); err == nil && v > 0 {
		n *= v
	}
	if testing.Short() {
		n = max(n/10, 1)
	}
	return n
}

func inRange(v *big.Int) bool { return v.Cmp(minValue) >= 0 && v.Cmp(maxValue) <= 0 }

// wrap returns v as the type holds it when it is out of range: reduced
// modulo two to the power of its size, into its range.
func wrap(v *big.Int) *big.Int {
	w := new(big.Int).Mod(v, modulus)
	if w.Cmp(maxValue) > 0 {
		w.Sub(w, modulus)
	}
	return w
}

// from returns the UInt with the value v, which must be in range.
func from(t testing.TB, v *big.Int) xint.UInt {
	t.Helper()
	x, ok := xint.FromBig(v)
	if !ok || x.Big().Cmp(v) != 0 {
		t.Fatalf("FromBig(%s) = %s, %v", v, x, ok)
	}
	return x
}

// random returns a value in range, of a random length in bits, with the
// values at the edges turning up often.
func random(r *rand.Rand) *big.Int {
	switch r.Intn(24) {
	case 0:
		return new(big.Int).Set(maxValue)
	case 1:
		return new(big.Int).Set(minValue)
	case 2:
		return wrap(big.NewInt(int64(r.Intn(5) - 2)))
	case 3:
		return wrap(new(big.Int).Add(maxValue, big.NewInt(int64(r.Intn(5)-2))))
	}
	words := make([]big.Word, (xint.Bits+63)/64)
	for i := range words {
		w := r.Uint64()
		switch r.Intn(6) {
		case 0:
			w = 0
		case 1:
			w = math.MaxUint64
		}
		words[i] = big.Word(w)
	}
	v := new(big.Int).SetBits(words)
	v.Rsh(v, uint(r.Intn(xint.Bits+1)))
	if signed && r.Intn(2) == 0 {
		v.Neg(v)
	}
	return wrap(v)
}

func TestSizeAndLimits(t *testing.T) {
	if got := unsafe.Sizeof(xint.UInt{}); got != xint.Size || xint.Size*8 != xint.Bits {
		t.Fatalf("a UInt is %d bytes, Size is %d and Bits %d", got, xint.Size, xint.Bits)
	}
	wantMin, wantMax := big.NewInt(0), new(big.Int).Sub(modulus, big.NewInt(1))
	if signed {
		half := new(big.Int).Rsh(modulus, 1)
		wantMin, wantMax = new(big.Int).Neg(half), new(big.Int).Sub(half, big.NewInt(1))
	}
	if minValue.Cmp(wantMin) != 0 || maxValue.Cmp(wantMax) != 0 {
		t.Errorf("the range is %s to %s", minValue, maxValue)
	}
	if !xint.Zero().IsZero() || xint.Zero() != (xint.UInt{}) || xint.One().String() != "1" {
		t.Error("Zero or One")
	}
}

func TestArithmetic(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for range cases(300_000) {
		bx, by := random(r), random(r)
		x, y := from(t, bx), from(t, by)
		check := func(op string, got xint.UInt, ok bool, want *big.Int) {
			t.Helper()
			if got.Big().Cmp(wrap(want)) != 0 || ok != inRange(want) {
				t.Fatalf("%s %s %s = %s, %v; want %s, %v", bx, op, by, got, ok, wrap(want), inRange(want))
			}
		}
		sum, ok := x.Add(y)
		check("+", sum, ok, new(big.Int).Add(bx, by))
		check("wrapping +", x.WrappingAdd(y), inRange(new(big.Int).Add(bx, by)), new(big.Int).Add(bx, by))
		diff, ok := x.Sub(y)
		check("-", diff, ok, new(big.Int).Sub(bx, by))
		check("wrapping -", x.WrappingSub(y), inRange(new(big.Int).Sub(bx, by)), new(big.Int).Sub(bx, by))
		product, ok := x.Mul(y)
		check("*", product, ok, new(big.Int).Mul(bx, by))
		check("wrapping *", x.WrappingMul(y), inRange(new(big.Int).Mul(bx, by)), new(big.Int).Mul(bx, by))
		neg, ok := x.Neg()
		check("neg", neg, ok, new(big.Int).Neg(bx))
		check("wrapping neg", x.WrappingNeg(), inRange(new(big.Int).Neg(bx)), new(big.Int).Neg(bx))
		abs, ok := x.Abs()
		check("abs", abs, ok, new(big.Int).Abs(bx))
		total, ok := xint.Sum(x, y)
		check("sum", total, ok, new(big.Int).Add(bx, by))

		q, m, ok := x.DivRem(y)
		dq, okq := x.Div(y)
		dm, okm := x.Mod(y)
		if by.Sign() == 0 {
			if ok || okq || okm || !q.IsZero() || !m.IsZero() || !dq.IsZero() || !dm.IsZero() {
				t.Fatalf("%s / 0 = %s rem %s, %v", bx, q, m, ok)
			}
		} else {
			// Toward zero, the remainder taking the sign of the dividend, as
			// Go's own integers divide. Only the smallest value over minus
			// one is out of range.
			wq, wm := new(big.Int).QuoRem(bx, by, new(big.Int))
			check("/", q, ok, wq)
			if m.Big().Cmp(wm) != 0 || dq != q || dm != m || okq != ok || !okm {
				t.Fatalf("%s %% %s = %s (Mod %s, %v), want %s", bx, by, m, dm, okm, wm)
			}
		}

		if x.Cmp(y) != bx.Cmp(by) || x.IsEqual(y) != (bx.Cmp(by) == 0) || x.IsLessThan(y) != (bx.Cmp(by) < 0) ||
			x.IsLessThanEqual(y) != (bx.Cmp(by) <= 0) || x.IsGreaterThan(y) != (bx.Cmp(by) > 0) || x.IsGreaterEqual(y) != (bx.Cmp(by) >= 0) {
			t.Fatalf("%s compared with %s gives %d", bx, by, x.Cmp(y))
		}
		lo, hi := bx, by
		if bx.Cmp(by) > 0 {
			lo, hi = by, bx
		}
		if x.Min(y).Big().Cmp(lo) != 0 || x.Max(y).Big().Cmp(hi) != 0 {
			t.Fatalf("Min and Max of %s and %s are %s and %s", bx, by, x.Min(y), x.Max(y))
		}
		if x.IsZero() != (bx.Sign() == 0) || x.Sign() != bx.Sign() || x.IsNegative() != (bx.Sign() < 0) || x.IsPositive() != (bx.Sign() > 0) {
			t.Fatalf("the sign of %s is %d", bx, x.Sign())
		}

		check("and", x.And(y), true, new(big.Int).And(bx, by))
		check("or", x.Or(y), true, new(big.Int).Or(bx, by))
		check("xor", x.Xor(y), true, new(big.Int).Xor(bx, by))
		not := new(big.Int).Not(bx) // -x - 1, which for an unsigned type wraps to all bits inverted
		check("not", x.Not(), inRange(not), not)
		n := uint(r.Intn(xint.Bits + 70))
		lsh := new(big.Int).Lsh(bx, n)
		check(fmt.Sprintf("<< %d", n), x.Lsh(n), inRange(lsh), lsh)
		check(fmt.Sprintf(">> %d", n), x.Rsh(n), true, new(big.Int).Rsh(bx, n))
		if i := uint(r.Intn(xint.Bits + 10)); x.Bit(i) != wrapBit(bx, i) {
			t.Fatalf("bit %d of %s is %d", i, bx, x.Bit(i))
		}
		tz := int(new(big.Int).Abs(bx).TrailingZeroBits())
		if bx.Sign() == 0 {
			tz = xint.Bits
		}
		if x.BitLen() != bx.BitLen() || x.TrailingZeros() != tz {
			t.Fatalf("%s: BitLen %d, TrailingZeros %d; want %d, %d", bx, x.BitLen(), x.TrailingZeros(), bx.BitLen(), tz)
		}
	}
}

// wrapBit returns bit i of v as the type holds it: in two's complement, and
// zero above the top.
func wrapBit(v *big.Int, i uint) uint {
	if i >= xint.Bits {
		return 0
	}
	return new(big.Int).Mod(v, modulus).Bit(int(i))
}

func TestPow(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	for range cases(30_000) {
		bx := random(r)
		if r.Intn(2) == 0 {
			bx = big.NewInt(int64(r.Intn(41) - 20))
			bx = wrap(bx)
			if !signed {
				bx.Abs(bx).Mod(bx, big.NewInt(21))
			}
		}
		exp := uint(r.Intn(70))
		want := new(big.Int).Exp(bx, big.NewInt(int64(exp)), nil)
		got, ok := from(t, bx).Pow(exp)
		if got.Big().Cmp(wrap(want)) != 0 || ok != inRange(want) {
			t.Fatalf("%s to the power %d = %s, %v; want %s, %v", bx, exp, got, ok, wrap(want), inRange(want))
		}
	}
	if p, ok := xint.Zero().Pow(0); !ok || p != xint.One() {
		t.Errorf("0 to the power 0 = %s, %v", p, ok)
	}
}

func TestSumReportsARunningOverflow(t *testing.T) {
	top := xint.MaxValue()
	if _, ok := xint.Sum(top, xint.One()); ok {
		t.Error("the largest value and one more was reported in range")
	}
	if s, ok := xint.Sum(); !ok || !s.IsZero() {
		t.Error("the sum of nothing")
	}
	if s, ok := xint.Sum(xint.One(), xint.One(), xint.One()); !ok || s.String() != "3" {
		t.Errorf("1+1+1 = %s, %v", s, ok)
	}
}

func TestConversions(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	for range cases(200_000) {
		bx := random(r)
		if r.Intn(3) == 0 {
			bx = wrap(big.NewInt(r.Int63() >> uint(r.Intn(64)) * int64(1-2*r.Intn(2))))
			if !signed {
				bx.Abs(bx)
			}
		}
		x := from(t, bx)
		i, ok := x.Int64()
		if ok != bx.IsInt64() || ok && i != bx.Int64() {
			t.Fatalf("Int64 of %s = %d, %v", bx, i, ok)
		}
		u, ok := x.Uint64()
		if ok != bx.IsUint64() || ok && u != bx.Uint64() {
			t.Fatalf("Uint64 of %s = %d, %v", bx, u, ok)
		}
		wantF, _ := new(big.Float).SetInt(bx).Float64()
		if got := x.Float64(); got != wantF {
			t.Fatalf("Float64 of %s = %v, want %v", bx, got, wantF)
		}
		// A float64 comes back as the integer it holds.
		if back, ok := xint.FromFloat64(wantF); true {
			held, _ := new(big.Float).SetFloat64(wantF).Int(nil)
			if ok != inRange(held) || ok && back.Big().Cmp(held) != 0 || !ok && !back.IsZero() {
				t.Fatalf("FromFloat64(%v) = %s, %v; the float holds %s", wantF, back, ok, held)
			}
		}

		if x.String() != bx.String() {
			t.Fatalf("%s prints as %s", bx, x)
		}
		back, err := xint.FromString(bx.String())
		backBytes, errBytes := xint.FromBytes([]byte("+" + new(big.Int).Abs(bx).String()))
		if err != nil || back != x || bx.Sign() >= 0 && (errBytes != nil || backBytes != x) {
			t.Fatalf("%s read back as %s (%v) and %s (%v)", bx, back, err, backBytes, errBytes)
		}
		text, _ := x.MarshalText()
		appended, _ := x.AppendText([]byte("="))
		var fromText, fromJSON, fromBinary xint.UInt
		if string(text) != bx.String() || string(appended) != "="+bx.String() || fromText.UnmarshalText(text) != nil || fromText != x {
			t.Fatalf("%s as text is %s, read back as %s", bx, text, fromText)
		}
		js, err := json.Marshal(x)
		if err != nil || string(js) != `"`+bx.String()+`"` || json.Unmarshal(js, &fromJSON) != nil || fromJSON != x {
			t.Fatalf("%s as JSON is %s (%v), read back as %s", bx, js, err, fromJSON)
		}
		if err := json.Unmarshal([]byte(bx.String()), &fromJSON); err != nil || fromJSON != x {
			t.Fatalf("%s as a JSON number read as %s (%v)", bx, fromJSON, err)
		}
		// The binary form is the value in two's complement, most significant
		// byte first.
		bin, _ := x.MarshalBinary()
		want := make([]byte, xint.Size)
		new(big.Int).Mod(bx, modulus).FillBytes(want)
		appendedBin, _ := x.AppendBinary([]byte{9})
		if string(bin) != string(want) || string(appendedBin[1:]) != string(want) || fromBinary.UnmarshalBinary(bin) != nil || fromBinary != x {
			t.Fatalf("%s in binary is %x, want %x; read back as %s", bx, bin, want, fromBinary)
		}
	}
}

func TestFromSmallerTypes(t *testing.T) {
	for _, v := range []int64{0, 1, -1, 42, -42, math.MaxInt64, math.MinInt64} {
		x, ok := xint.FromInt64(v)
		if ok != (signed || v >= 0) || ok && x.Big().Cmp(big.NewInt(v)) != 0 || !ok && !x.IsZero() {
			t.Errorf("FromInt64(%d) = %s, %v", v, x, ok)
		}
	}
	for _, v := range []uint64{0, 1, math.MaxInt64, math.MaxInt64 + 1, math.MaxUint64} {
		if x := xint.FromUint64(v); x.Big().Cmp(new(big.Int).SetUint64(v)) != 0 {
			t.Errorf("FromUint64(%d) = %s", v, x)
		}
	}
	for _, v := range []*big.Int{new(big.Int).Add(maxValue, big.NewInt(1)), new(big.Int).Sub(minValue, big.NewInt(1)), new(big.Int).Lsh(maxValue, 70)} {
		if x, ok := xint.FromBig(v); ok || !x.IsZero() {
			t.Errorf("FromBig(%s) = %s, %v", v, x, ok)
		}
	}
	for _, f := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), math.Ldexp(1, xint.Bits), -math.Ldexp(1, xint.Bits+1)} {
		if x, ok := xint.FromFloat64(f); ok || !x.IsZero() {
			t.Errorf("FromFloat64(%v) = %s, %v", f, x, ok)
		}
	}
	for f, want := range map[float64]string{0: "0", 0.99: "0", -0.99: "0", 1: "1", 2.5: "2", 1e15 + 0.5: "1000000000000000", 0x1p70: "1180591620717411303424"} {
		if x, ok := xint.FromFloat64(f); !ok || x.String() != want {
			t.Errorf("FromFloat64(%v) = %s, %v; want %s", f, x, ok, want)
		}
	}
	if x, ok := xint.FromFloat64(-2.5); ok != signed || signed && x.String() != "-2" {
		t.Errorf("FromFloat64(-2.5) = %s, %v", x, ok)
	}
}

func TestParse(t *testing.T) {
	for _, ok := range []string{"0", "+0", "-0", "7", "+7", "0007", maxValue.String(), minValue.String()} {
		x, err := xint.FromString(ok)
		want, _ := new(big.Int).SetString(ok, 10)
		p, errP := xint.Parse(ok)
		pb, errPB := xint.ParseBytes([]byte(ok))
		if err != nil || errP != nil || errPB != nil || x.Big().Cmp(want) != 0 || p != x || pb != x || xint.MustFromString(ok) != x {
			t.Errorf("FromString(%q) = %s, %v", ok, x, err)
		}
	}
	for bad, want := range map[string]error{
		"": xint.ErrNoDigitsInInput, "+": xint.ErrNoDigitsInInput, "-": xint.ErrNoDigitsInInput,
		"1.0": xint.ErrInvalidCharacter, "1 2": xint.ErrInvalidCharacter, "1e3": xint.ErrInvalidCharacter, "0x10": xint.ErrInvalidCharacter,
		"--1": xint.ErrInvalidCharacter, "1_000": xint.ErrInvalidCharacter, "NaN": xint.ErrInvalidCharacter,
		new(big.Int).Add(maxValue, big.NewInt(1)).String(): xint.ErrIntegerOutOfRange,
		new(big.Int).Sub(minValue, big.NewInt(1)).String(): xint.ErrIntegerOutOfRange,
		maxValue.String() + "0":                            xint.ErrIntegerOutOfRange,
	} {
		x, err := xint.FromString(bad)
		xb, errB := xint.FromBytes([]byte(bad))
		if !errors.Is(err, want) || !errors.Is(errB, want) || !x.IsZero() || !xb.IsZero() {
			t.Errorf("FromString(%q) = %s, %v; want %v", bad, x, err, want)
		}
	}
	if _, err := xint.FromString(string(make([]byte, 500))); err == nil || len(err.Error()) > 400 {
		t.Errorf("the error for a long input: %v", err)
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("MustFromString did not panic")
			}
		}()
		xint.MustFromString("x")
	}()

	keep := xint.One()
	for _, bad := range []string{`"x"`, `"1`, `"1\u0030"`, `1.5`, `true`, ``} {
		if err := keep.UnmarshalJSON([]byte(bad)); err == nil || keep != xint.One() {
			t.Errorf("UnmarshalJSON(%s) = %v, value now %s", bad, err, keep)
		}
	}
	if err := keep.UnmarshalJSON([]byte("null")); err != nil || keep != xint.One() {
		t.Errorf("null changed the value to %s (%v)", keep, err)
	}
	if err := keep.UnmarshalText([]byte("x")); err == nil || keep != xint.One() {
		t.Errorf("bad text changed the value to %s (%v)", keep, err)
	}
	for _, n := range []int{0, xint.Size - 1, xint.Size + 1} {
		if err := keep.UnmarshalBinary(make([]byte, n)); !errors.Is(err, xint.ErrInvalidBinary) || keep != xint.One() {
			t.Errorf("%d bytes of binary: %v, value now %s", n, err, keep)
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{"0", "-1", "+5", "340282366920938463463374607431768211455", "x", ""} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		x, err := xint.FromString(s)
		digits := s
		if len(s) > 0 && s[0] == '+' {
			digits = s[1:]
		}
		want, ok := new(big.Int).SetString(digits, 10)
		for _, c := range []byte(digits) {
			ok = ok && (c >= '0' && c <= '9' || c == '-') // big.Int also reads '_' and a second sign
		}
		if ok = ok && len(digits) > 0 && digits[0] != '+' && (digits == s || digits[0] != '-') && inRange(want); ok != (err == nil) {
			t.Fatalf("FromString(%q) = %s, %v", s, x, err)
		}
		if ok && x.Big().Cmp(want) != 0 || !ok && !x.IsZero() {
			t.Fatalf("FromString(%q) = %s, want %s", s, x, want)
		}
	})
}

func TestFormat(t *testing.T) {
	r := rand.New(rand.NewSource(4))
	for range cases(20_000) {
		bx := random(r)
		x := from(t, bx)
		format := []string{"%v", "%d", "%s", "%+d", "% d", "%x", "%X", "%#x", "%90d", "%-90d|", "%090d", "%+085d", "%#070x"}[r.Intn(13)]
		if got, want := fmt.Sprintf(format, x), fmt.Sprintf(format, bx); got != want {
			t.Fatalf("%s of %s = %q, want %q", format, bx, got, want)
		}
	}
	x, _ := xint.FromInt64(42)
	if got := fmt.Sprintf("%#v|%q|%T|%e", x, x, x, x); got != typeName+`(42)|"42"|`+typeName+`|%!e(`+typeName+`=42)` {
		t.Errorf("the other verbs: %s", got)
	}
}

func TestNoAllocations(t *testing.T) {
	x, y := from(t, new(big.Int).Rsh(maxValue, 3)), xint.FromUint64(1_000_003)
	buf := make([]byte, 0, 128)
	text := []byte("123456789012345678901234567890")
	vals := []xint.UInt{y, y, y}
	var sink xint.UInt
	if got := testing.AllocsPerRun(200, func() {
		sink, _ = x.Add(y)
		sink, _ = sink.Sub(y)
		sink, _ = sink.Mul(y)
		sink = sink.WrappingMul(x).WrappingAdd(y).WrappingSub(x).WrappingNeg()
		q, m, _ := x.DivRem(sink.Or(y))
		sink, _ = q.Add(m)
		sink, _ = sink.Pow(3)
		sink = sink.And(x).Xor(y).Not().Lsh(7).Rsh(9)
		p, _ := xint.FromBytes(text)
		s, _ := xint.Sum(vals...)
		sink = sink.Max(p).Min(s)
		buf, _ = x.AppendText(buf[:0])
		buf, _ = x.AppendBinary(buf[:0])
		_ = sink.UnmarshalBinary(buf)
		_ = sink.UnmarshalText(text)
		_ = sink.Cmp(x) + sink.BitLen() + sink.TrailingZeros() + sink.Sign()
		_ = sink.Float64()
		_, _ = sink.Int64()
	}); got != 0 {
		t.Errorf("%v allocations, want none", got)
	}
}
