package numeric

import (
	"bytes"
	"math"
	"math/rand"
	"strings"
	"testing"
)

// The short paths of the storage (store_words.go, or fast.go where the
// storage is limbs) are a second way of doing what fxAdd, fxMul and fxCmp
// do, so they are held to those bit for bit: every flag and every
// digit, on operands of every kind. fxAdd and fxMul are in turn what the
// oracles in the other test files check, through the general path they
// still take for every operand here when called directly.

// fastOperands returns the text of values chosen to reach every branch of
// the short paths: each kind of mark, zeros of each kind, one and minus
// one, values that differ in one limb only, the ends of the range, and
// values the short paths must hand on.
func fastOperands[T num[T]](t *testing.T, k kind[T], r *rand.Rand, count int) []string {
	unit := "0." + strings.Repeat("0", fracDigits-1) + "1"
	plain := make([]string, 0, 64+count)
	plain = append(plain,
		"0", "1", "-1", "2", "-2", "3", "0.5", "-0.5", "10", "100", "-100", "1000000000", "999999999", "-1000000000",
		unit, "-"+unit, "0."+strings.Repeat("0", fracDigits-1)+"2", "0."+strings.Repeat("9", fracDigits),
		"1."+strings.Repeat("0", fracDigits-1)+"1", "0."+strings.Repeat("3", fracDigits), "-0."+strings.Repeat("6", fracDigits),
		"0.000000001", "0.000000000000000001", "0.000000000000000000000000001", "123456789.987654321",
		"1"+strings.Repeat("0", k.wholeDigits-1), "-1"+strings.Repeat("0", k.wholeDigits-1),
		"5"+strings.Repeat("0", k.wholeDigits-1), "-5"+strings.Repeat("0", k.wholeDigits-1),
		k.max(), "-"+k.max(), strings.Repeat("9", k.wholeDigits), "-"+strings.Repeat("9", k.wholeDigits-9),
	)
	for range count {
		plain = append(plain, k.random(r))
	}
	out := []string{"NaN", "<1", "-<1", "~<1", "~-<1", "~-0", "~~-0"}
	for _, p := range plain {
		out = append(out, p)
		switch r.Intn(4) {
		case 0:
			out = append(out, "~"+p)
		case 1:
			out = append(out, "~~"+p)
		}
	}
	for _, p := range plain[:24] {
		out = append(out, "~"+p, "~~"+p)
	}
	for _, s := range out {
		k.must(t, s) // every one of them parses
	}
	return out
}

// general32 and general24 do one operation by the general routines alone:
// the operands as limbs, fxAdd, fxMul or fxCmp, and the result packed again.
func general32(x, y Numeric) (sum, diff, prod, quo Numeric, order int) {
	xl, yl := x.limbs(), y.limbs()
	var s, d, p, q f32
	fxAdd(s[:], xl[:], yl[:], false)
	fxAdd(d[:], xl[:], yl[:], true)
	fxMul(p[:], xl[:], yl[:])
	fxDiv(q[:], xl[:], yl[:])
	return s.pack(), d.pack(), p.pack(), q.pack(), fxCmp(xl[:], yl[:])
}

func general24(x, y Numeric24) (sum, diff, prod, quo Numeric24, order int) {
	xl, yl := x.limbs(), y.limbs()
	var s, d, p, q f24
	fxAdd(s[:], xl[:], yl[:], false)
	fxAdd(d[:], xl[:], yl[:], true)
	fxMul(p[:], xl[:], yl[:])
	fxDiv(q[:], xl[:], yl[:])
	return s.pack(), d.pack(), p.pack(), q.pack(), fxCmp(xl[:], yl[:])
}

func TestFastPathsMatchGeneral(t *testing.T) {
	r := seeded(91)
	count := 1000
	if quick() {
		count = 150
	}

	wide := fastOperands(t, kind32, r, count)
	checked, marked, handedOn := 0, 0, 0
	for _, xs := range wide {
		x := MustFromString(xs)
		for _, ys := range wide {
			y := MustFromString(ys)
			sum, diff, prod, quo, order := general32(x, y)
			if got := x.add(y); got != sum {
				t.Fatalf("Numeric %s + %s: the short path gives %s (%x), the general one %s (%x)", xs, ys, got, got.limbs(), sum, sum.limbs())
			}
			if got := x.sub(y); got != diff {
				t.Fatalf("Numeric %s - %s: the short path gives %s (%x), the general one %s (%x)", xs, ys, got, got.limbs(), diff, diff.limbs())
			}
			if got := x.mul(y); got != prod {
				t.Fatalf("Numeric %s * %s: the short path gives %s (%x), the general one %s (%x)", xs, ys, got, got.limbs(), prod, prod.limbs())
			}
			if got := x.div(y); got != quo {
				t.Fatalf("Numeric %s / %s: the short path gives %s (%x), the general one %s (%x)", xs, ys, got, got.limbs(), quo, quo.limbs())
			}
			var wq, wr, wm f32
			xl, yl := x.limbs(), y.limbs()
			fxDivRem(wq[:], wr[:], xl[:], yl[:])
			fxDivRem(nil, wm[:], xl[:], yl[:])
			if gq, gr := x.divRem(y); gq != wq.pack() || gr != wr.pack() {
				t.Fatalf("Numeric %s divided by %s with remainder: the short path gives %s and %s, the general one %s and %s", xs, ys, gq, gr, wq.pack(), wr.pack())
			}
			if got := x.mod(y); got != wm.pack() {
				t.Fatalf("Numeric %s mod %s: the short path gives %s, the general one %s", xs, ys, got, wm.pack())
			}
			for _, mode := range quantizeModes {
				var wz f32
				fxQuantize(wz[:], xl[:], yl[:], mode)
				if got := x.quantize(y, mode); got != wz.pack() {
					t.Fatalf("Numeric %s to a multiple of %s, mode %d: the short path gives %s, the general one %s", xs, ys, mode, got, wz.pack())
				}
			}
			if got := x.cmp(y); got != order {
				t.Fatalf("Numeric %s compared with %s: the short path gives %d, the general one %d", xs, ys, got, order)
			}
			checked += 7 + len(quantizeModes)
			if !x.IsExact() || !y.IsExact() {
				marked++
			}
			if sum.IsNaN() || sum.HasOverflow() {
				handedOn++
			}
		}
	}

	narrow := fastOperands(t, kind24, r, count)
	for _, xs := range narrow {
		x := Numeric24MustFromString(xs)
		for _, ys := range narrow {
			y := Numeric24MustFromString(ys)
			sum, diff, prod, quo, order := general24(x, y)
			if got := x.add(y); got != sum {
				t.Fatalf("Numeric24 %s + %s: the short path gives %s (%x), the general one %s (%x)", xs, ys, got, got.limbs(), sum, sum.limbs())
			}
			if got := x.sub(y); got != diff {
				t.Fatalf("Numeric24 %s - %s: the short path gives %s (%x), the general one %s (%x)", xs, ys, got, got.limbs(), diff, diff.limbs())
			}
			if got := x.mul(y); got != prod {
				t.Fatalf("Numeric24 %s * %s: the short path gives %s (%x), the general one %s (%x)", xs, ys, got, got.limbs(), prod, prod.limbs())
			}
			if got := x.div(y); got != quo {
				t.Fatalf("Numeric24 %s / %s: the short path gives %s (%x), the general one %s (%x)", xs, ys, got, got.limbs(), quo, quo.limbs())
			}
			var wq, wr, wm f24
			xl, yl := x.limbs(), y.limbs()
			fxDivRem(wq[:], wr[:], xl[:], yl[:])
			fxDivRem(nil, wm[:], xl[:], yl[:])
			if gq, gr := x.divRem(y); gq != wq.pack() || gr != wr.pack() {
				t.Fatalf("Numeric24 %s divided by %s with remainder: the short path gives %s and %s, the general one %s and %s", xs, ys, gq, gr, wq.pack(), wr.pack())
			}
			if got := x.mod(y); got != wm.pack() {
				t.Fatalf("Numeric24 %s mod %s: the short path gives %s, the general one %s", xs, ys, got, wm.pack())
			}
			for _, mode := range quantizeModes {
				var wz f24
				fxQuantize(wz[:], xl[:], yl[:], mode)
				if got := x.quantize(y, mode); got != wz.pack() {
					t.Fatalf("Numeric24 %s to a multiple of %s, mode %d: the short path gives %s, the general one %s", xs, ys, mode, got, wz.pack())
				}
			}
			if got := x.cmp(y); got != order {
				t.Fatalf("Numeric24 %s compared with %s: the short path gives %d, the general one %d", xs, ys, got, order)
			}
			checked += 7 + len(quantizeModes)
			if !x.IsExact() || !y.IsExact() {
				marked++
			}
			if sum.IsNaN() || sum.HasOverflow() {
				handedOn++
			}
		}
	}
	if checked < 100_000 || marked < 10_000 || handedOn < 1_000 {
		t.Errorf("too little was compared: %d results, %d with a marked operand, %d NaN or out of range", checked, marked, handedOn)
	}
}

// The operations on one value: rounding at every place and in every mode,
// the changes of sign, the conversions to the built-in numbers and the
// conversion between the two types.
func TestShortPathsOfOneValue(t *testing.T) {
	r := seeded(97)
	count := 3000
	if quick() {
		count = 400
	}
	modes := []RoundMode{0, 1, 2, 3, 4, 5, 6, 7, RoundMode(99), RoundMode(-1)}
	places := []int{-40, -19, -18, -17, -1, 0, 1, 2, 8, 9, 10, 17, 18, 19, 26, 27, 28, 34, 35, 36, 37, 80}
	sameFloat := func(a, b float64) bool { return math.Float64bits(a) == math.Float64bits(b) }
	rounded, carried := 0, 0

	for _, s := range append(fastOperands(t, kind32, r, count), roundingOperands(kind32.wholeDigits)...) {
		x := MustFromString(s)
		l := x.limbs()
		var z f32
		for _, mode := range modes {
			for _, p := range append(places, r.Intn(fracDigits)) {
				fxRound(z[:], l[:], p, mode)
				want := z.pack()
				if got := x.round(p, mode); got != want {
					t.Fatalf("Numeric %s rounded to %d places, mode %d: the short path gives %s (%x), the general one %s (%x)", s, p, mode, got, got.limbs(), want, want.limbs())
				}
				rounded++
				if want.HasOverflow() && !x.HasOverflow() {
					carried++
				}
			}
		}
		fxNeg(z[:], l[:])
		if got, want := x.neg(), z.pack(); got != want {
			t.Fatalf("Numeric -(%s): the short path gives %s, the general one %s", s, got, want)
		}
		fxAbs(z[:], l[:])
		if got, want := x.abs(), z.pack(); got != want {
			t.Fatalf("Numeric |%s|: the short path gives %s, the general one %s", s, got, want)
		}
		checkText(t, "Numeric "+s, x.appendText, appendText(nil, l[:]))
		if got, want := x.String(), string(appendText(nil, l[:])); got != want {
			t.Fatalf("Numeric %s: String gives %q, the general routine %q", s, got, want)
		}
		gi, gok := x.int64()
		if wi, wok := toInt64(l[:]); gi != wi || gok != wok {
			t.Fatalf("Numeric %s as an int64: the short path gives %d, %t; the general one %d, %t", s, gi, gok, wi, wok)
		}
		if got, want := x.float64(), toFloat64(l[:]); !sameFloat(got, want) {
			t.Fatalf("Numeric %s as a float64: the short path gives %v, the general one %v", s, got, want)
		}
		var n f24
		convert(n[:], l[:])
		if got, want := x.narrow(), n.pack(); got != want {
			t.Fatalf("Numeric %s as a Numeric24: the short path gives %s (%x), the general one %s (%x)", s, got, got.limbs(), want, want.limbs())
		}
	}

	for _, s := range append(fastOperands(t, kind24, r, count), roundingOperands(kind24.wholeDigits)...) {
		x := Numeric24MustFromString(s)
		l := x.limbs()
		var z f24
		for _, mode := range modes {
			for _, p := range append(places, r.Intn(fracDigits)) {
				fxRound(z[:], l[:], p, mode)
				want := z.pack()
				if got := x.round(p, mode); got != want {
					t.Fatalf("Numeric24 %s rounded to %d places, mode %d: the short path gives %s (%x), the general one %s (%x)", s, p, mode, got, got.limbs(), want, want.limbs())
				}
				rounded++
				if want.HasOverflow() && !x.HasOverflow() {
					carried++
				}
			}
		}
		fxNeg(z[:], l[:])
		if got, want := x.neg(), z.pack(); got != want {
			t.Fatalf("Numeric24 -(%s): the short path gives %s, the general one %s", s, got, want)
		}
		fxAbs(z[:], l[:])
		if got, want := x.abs(), z.pack(); got != want {
			t.Fatalf("Numeric24 |%s|: the short path gives %s, the general one %s", s, got, want)
		}
		checkText(t, "Numeric24 "+s, x.appendText, appendText(nil, l[:]))
		if got, want := x.String(), string(appendText(nil, l[:])); got != want {
			t.Fatalf("Numeric24 %s: String gives %q, the general routine %q", s, got, want)
		}
		gi, gok := x.int64()
		if wi, wok := toInt64(l[:]); gi != wi || gok != wok {
			t.Fatalf("Numeric24 %s as an int64: the short path gives %d, %t; the general one %d, %t", s, gi, gok, wi, wok)
		}
		if got, want := x.float64(), toFloat64(l[:]); !sameFloat(got, want) {
			t.Fatalf("Numeric24 %s as a float64: the short path gives %v, the general one %v", s, got, want)
		}
		var w f32
		convert(w[:], l[:])
		if got, want := x.wide(), w.pack(); got != want {
			t.Fatalf("Numeric24 %s as a Numeric: the short path gives %s (%x), the general one %s (%x)", s, got, got.limbs(), want, want.limbs())
		}
	}
	if rounded < 100_000 || carried < 100 {
		t.Errorf("too little was compared: %d roundings, %d of them carried out of range", rounded, carried)
	}
}

// A remainder more than half the largest value the type holds: twice it does
// not fit, which is how it is known to be more than half the step.
func TestQuantizeWithALargeRemainder(t *testing.T) {
	const z35 = "00000000000000000000000000000000000"
	for _, c := range []struct{ x, step, down, up string }{
		{"6" + z35, "9" + z35, "0", "9" + z35},
		{"-6" + z35, "9" + z35, "0", "-9" + z35},
		{"5" + z35, "9" + z35, "0", "9" + z35},
		{"6" + z35 + ".5", "9" + z35, "0", "9" + z35},
	} {
		x, step := MustFromString(c.x), MustFromString(c.step)
		for _, mode := range quantizeModes {
			var wz f32
			xl, yl := x.limbs(), step.limbs()
			fxQuantize(wz[:], xl[:], yl[:], mode)
			if got := x.quantize(step, mode); got != wz.pack() {
				t.Errorf("%s to a multiple of %s, mode %d: the short path gives %s, the general one %s", c.x, c.step, mode, got, wz.pack())
			}
		}
		if got := x.Quantize(step, RoundTowards).String(); got != c.down {
			t.Errorf("%s to a multiple of %s toward zero = %s, want %s", c.x, c.step, got, c.down)
		}
		for _, mode := range []RoundMode{RoundAway, RoundHalfDown, RoundHalfUp, RoundHalfEven} {
			if got := x.Quantize(step, mode).String(); got != c.up {
				t.Errorf("%s to a multiple of %s, mode %d = %s, want %s", c.x, c.step, mode, got, c.up)
			}
		}
	}
}

// A square is one multiplication, and a whole number is built straight into
// its storage: both must be what the general routines give.
func TestSquareAndFromIntMatchGeneral(t *testing.T) {
	r := seeded(93)
	for _, s := range fastOperands(t, kind32, r, 400) {
		x := MustFromString(s)
		var want f32
		l := x.limbs()
		fxPow(want[:], l[:], 2)
		if got := x.Pow(2); got != want.pack() {
			t.Fatalf("Numeric %s squared: got %s, the general routine gives %s", s, got, want.pack())
		}
	}
	for _, s := range fastOperands(t, kind24, r, 400) {
		x := Numeric24MustFromString(s)
		var want f24
		l := x.limbs()
		fxPow(want[:], l[:], 2)
		if got := x.Pow(2); got != want.pack() {
			t.Fatalf("Numeric24 %s squared: got %s, the general routine gives %s", s, got, want.pack())
		}
	}

	const random = 20_000
	ints := make([]int64, 0, 23+2*random)
	ints = append(ints,
		0, 1, -1, 9, 10, 999_999_999, 1_000_000_000, 1_000_000_001, -999_999_999, -1_000_000_000,
		999_999_999_999_999_999, 1_000_000_000_000_000_000, 1_000_000_000_000_000_001,
		-999_999_999_999_999_999, -1_000_000_000_000_000_000, -1_000_000_000_000_000_001,
		math.MaxInt64, math.MaxInt64-1, math.MinInt64, math.MinInt64+1, 1<<62, -(1 << 62), 1<<53,
	)
	for range random {
		ints = append(ints, int64(r.Uint64()>>(r.Uint64()%64)), -int64(r.Uint64()>>(1+r.Uint64()%63)))
	}
	for _, v := range ints {
		var w32 f32
		fromInt64(w32[:], v)
		if got := FromInt(v); got != w32.pack() {
			t.Fatalf("FromInt(%d) = %s (%x), the general routine gives %s (%x)", v, got, got.limbs(), w32.pack(), w32)
		}
		var w24 f24
		fromInt64(w24[:], v)
		if got := Numeric24FromInt(v); got != w24.pack() {
			t.Fatalf("Numeric24FromInt(%d) = %s (%x), the general routine gives %s (%x)", v, got, got.limbs(), w24.pack(), w24)
		}
	}
}

// quantizeModes is every rounding mode, and two that are not modes.
var quantizeModes = []RoundMode{
	RoundTowards, RoundAway, RoundHalfDown, RoundHalfUp, RoundHalfEven, RoundCeiling, RoundFloor, 99, -1,
}

// checkText holds one way of appending a value's text to what the general
// routine writes, into buffers with every amount of room that matters: none,
// too little, exactly enough, and plenty. Whatever the room, the bytes
// already in the buffer stay, the text follows them, and nothing else in the
// buffer or after the text is touched.
func checkText(t *testing.T, name string, appendTo func([]byte) []byte, want []byte) {
	t.Helper()
	const prefix, guard = "ab:", byte(0xAA)
	for _, spare := range []int{0, 1, len(want) - 1, len(want), len(want) + 1, maxMagLen - 1, maxMagLen, maxTextLen - 1, maxTextLen, maxTextLen + 9, 200} {
		backing := bytes.Repeat([]byte{guard}, len(prefix)+spare+16)
		copy(backing, prefix)
		out := appendTo(backing[: len(prefix) : len(prefix)+spare])
		if string(out) != prefix+string(want) {
			t.Fatalf("%s with room for %d: got %q, want %q", name, spare, out, prefix+string(want))
		}
		untouched := backing[len(prefix):]
		if &out[0] == &backing[0] {
			untouched = backing[len(out):] // written in place: only the text may have changed
		}
		for i, c := range untouched {
			if c != guard {
				t.Fatalf("%s with room for %d: byte %d beyond the text was written", name, spare, i)
			}
		}
	}
}

// roundingOperands returns values that sit on, just under and just over a
// half at each kind of place, runs of nines that a rounding carries through,
// and whole numbers around the ends of an int64 and of what a float64 holds
// exactly.
func roundingOperands(wholeDigits int) []string {
	nines := strings.Repeat("9", fracDigits)
	out := []string{
		"0.5", "-0.5", "1.5", "-1.5", "2.5", "0.05", "0.15", "0.25", "0.005", "0.015", "1.005", "-1.005",
		"0.4" + nines[:20], "0.5" + strings.Repeat("0", 34) + "1", "0.49", "0.51",
		"0." + nines, "-0." + nines, "9." + nines, "99." + nines[:18], "0." + nines[:18] + "5", "0." + nines[:17] + "5",
		"0." + nines[:9] + "5", "0." + nines[:27] + "5", "0." + strings.Repeat("0", 17) + "5", "0." + strings.Repeat("0", 18) + "5",
		strings.Repeat("9", wholeDigits) + ".5", "-" + strings.Repeat("9", wholeDigits) + "." + nines,
		strings.Repeat("9", wholeDigits-1) + "." + nines, "5" + strings.Repeat("0", wholeDigits-1),
		"9223372036854775807", "9223372036854775808", "-9223372036854775808", "-9223372036854775809", "9223372036854775807.9",
		"18446744073709551615", "18446744073709551616", "18999999999999999999", "19000000000000000000",
		"9007199254740991", "9007199254740992", "9007199254740993", "-9007199254740991.5", "9007199254740991.000000001",
		"0.1", "0.3", "1.1", "123.456", "123456789.123456789", "1234567.12345678", "900719925474.0991", "9007199254740.99",
		"0.000000001", "0.0000000001", "1.0000000001", "0.123456789012345678", "4503599627370496.5",
	}
	keep := out[:0]
	for _, s := range out {
		whole, _, _ := strings.Cut(strings.TrimPrefix(s, "-"), ".")
		if len(whole) <= wholeDigits {
			keep = append(keep, s)
		}
	}
	return keep
}

// Whatever the storage, it holds exactly the limbs: every value goes to
// limbs and back unchanged, limbs that are packed come out as they went in,
// and the few questions answered from the storage directly are answered as
// the limbs answer them.
func TestStorageHoldsTheLimbs(t *testing.T) {
	r := seeded(95)
	count := 2000
	if quick() {
		count = 300
	}
	for _, s := range fastOperands(t, kind32, r, count) {
		x := MustFromString(s)
		l := x.limbs()
		if back := l.pack(); back != x || back.limbs() != l {
			t.Fatalf("Numeric %s: limbs %x pack to %s (%x)", s, l, back, back.limbs())
		}
		if x.flags() != getFlags(l[:]) || x.isNaN() != (getFlags(l[:])&flagNaN != 0) {
			t.Fatalf("Numeric %s: flags %b, the limbs say %b", s, x.flags(), getFlags(l[:]))
		}
		if want := isZeroMag(l[:]) && !x.isNaN(); x.isZero() != want {
			t.Fatalf("Numeric %s: isZero %t, the limbs say %t", s, x.isZero(), want)
		}
	}
	for _, s := range fastOperands(t, kind24, r, count) {
		x := Numeric24MustFromString(s)
		l := x.limbs()
		if back := l.pack(); back != x || back.limbs() != l {
			t.Fatalf("Numeric24 %s: limbs %x pack to %s (%x)", s, l, back, back.limbs())
		}
		if x.flags() != getFlags(l[:]) || x.isNaN() != (getFlags(l[:])&flagNaN != 0) {
			t.Fatalf("Numeric24 %s: flags %b, the limbs say %b", s, x.flags(), getFlags(l[:]))
		}
		if want := isZeroMag(l[:]) && !x.isNaN(); x.isZero() != want {
			t.Fatalf("Numeric24 %s: isZero %t, the limbs say %t", s, x.isZero(), want)
		}
	}
	// Every flag, alone and together, on limbs at the ends of their range.
	for f := range uint32(32) {
		var l f32
		var l24 f24
		for i := range l {
			l[i] = maxLimb * (f & 1)
		}
		for i := range l24 {
			l24[i] = maxLimb * (f >> 1 & 1)
		}
		setFlags(l[:], f)
		setFlags(l24[:], f)
		if x := l.pack(); x.limbs() != l || x.flags() != f {
			t.Fatalf("limbs %x with flags %b pack to %x, flags %b", l, f, x.limbs(), x.flags())
		}
		if x := l24.pack(); x.limbs() != l24 || x.flags() != f {
			t.Fatalf("limbs %x with flags %b pack to %x, flags %b", l24, f, x.limbs(), x.flags())
		}
	}
}

// divShort is a second way of dividing, so it is held to the first, divMag,
// on the magnitudes of every pair of operands: the same digits, and the same
// word on whether the quotient fits and whether anything is left over. Where
// the quotient does not fit, its digits are of no account and fxDiv writes
// over them.
func TestDivShortMatchesGeneral(t *testing.T) {
	r := seeded(93)
	count := 1000
	if quick() {
		count = 150
	}
	short, long, overflowed, exact := 0, 0, 0, 0
	compare := func(name string, x, y []uint32) {
		if isZeroMag(y) {
			return
		}
		got := make([]uint32, len(x))
		want := make([]uint32, len(x))
		over, inexact, ok := divShort(got, x, y)
		if !ok {
			long++
			if _, vh := limbRange(y); vh < 0 {
				t.Fatalf("%s: divShort declined a zero divisor", name)
			}
			for _, limb := range got {
				if limb != 0 {
					t.Fatalf("%s: divShort declined and still wrote %x", name, got)
				}
			}
			return
		}
		short++
		res := divMag(want, nil, x, y, fracLimbs, len(x)-1)
		if over != res.over || inexact != res.inexact {
			t.Fatalf("%s: divShort says over %t, inexact %t; divMag says over %t, inexact %t", name, over, inexact, res.over, res.inexact)
		}
		if over {
			overflowed++
			return
		}
		if !inexact {
			exact++
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("%s: divShort gives %d, divMag %d", name, got, want)
			}
		}
	}
	wide := fastOperands(t, kind32, r, count)
	for _, xs := range wide {
		x := MustFromString(xs)
		for _, ys := range wide {
			y := MustFromString(ys)
			xl, yl := x.limbs(), y.limbs()
			compare("Numeric "+xs+" / "+ys, xl[:], yl[:])
		}
	}
	narrow := fastOperands(t, kind24, r, count)
	for _, xs := range narrow {
		x := Numeric24MustFromString(xs)
		for _, ys := range narrow {
			y := Numeric24MustFromString(ys)
			xl, yl := x.limbs(), y.limbs()
			compare("Numeric24 "+xs+" / "+ys, xl[:], yl[:])
		}
	}
	if short < 20_000 || long < 20_000 || overflowed < 1_000 || exact < 1_000 {
		t.Errorf("too little was compared: %d short divisors, %d long, %d quotients out of range, %d exact", short, long, overflowed, exact)
	}
}
