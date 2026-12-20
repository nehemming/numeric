package numeric

// The tests in this file check the innermost routines directly against
// math/big and strconv: the base-1e18 multiplication, its reduction step, the
// wide multiplication the powers use, and the shortcuts to and from float64.
// The public-API oracles reach all of them too, but random decimal operands
// rarely produce the cases that matter here: a digit one short of a carry, a
// column as full as it can be, a value at the edge of what a float holds.

import (
	"math"
	"math/big"
	"math/rand"
	"slices"
	"strconv"
	"testing"
)

// limbsBig is the integer the limbs of x spell, flag bits ignored.
func limbsBig(x []uint32) *big.Int {
	b := new(big.Int)
	r := big.NewInt(radix)
	for _, d := range x {
		b.Mul(b, r).Add(b, big.NewInt(int64(d&valMask)))
	}
	return b
}

// setLimbs writes the integer b into x, which must be wide enough for it.
func setLimbs(x []uint32, b *big.Int) {
	b = new(big.Int).Set(b)
	r, d := big.NewInt(radix), new(big.Int)
	for i := len(x) - 1; i >= 0; i-- {
		b.QuoRem(b, r, d)
		x[i] = uint32(d.Uint64())
	}
}

// fillLimbs sets x to a value chosen to stress carries: all nines, nearly all
// nines, or a run of limbs that are each full, nearly full, tiny or random.
func fillLimbs(r *rand.Rand, x []uint32) {
	clear(x)
	switch r.Intn(8) {
	case 0:
		for i := range x {
			x[i] = maxLimb
		}
		return
	case 1:
		for i := range x {
			x[i] = maxLimb - uint32(r.Intn(2))
		}
		return
	}
	lo := r.Intn(len(x))
	hi := lo + r.Intn(len(x)-lo)
	for i := lo; i <= hi; i++ {
		switch r.Intn(5) {
		case 0:
			x[i] = maxLimb
		case 1:
			x[i] = uint32(r.Intn(3))
		case 2:
			x[i] = maxLimb - uint32(r.Intn(3))
		default:
			x[i] = uint32(r.Intn(radix))
		}
	}
}

// nearCarry builds operands whose product has base-1e18 digits just below a
// carry (a third of 1e18-1 times 3, a ninth times 9, and so on), which is
// what the ripple at the end of mulMag exists for.
func nearCarry(r *rand.Rand, x, y []uint32) {
	clear(x)
	clear(y)
	third := []uint32{333333333, 333333333} // (1e18-1)/3
	ninth := []uint32{111111111, 111111111} // (1e18-1)/9
	half := []uint32{500000000, 0}
	nines := []uint32{maxLimb, maxLimb}
	pick := func() []uint32 {
		switch r.Intn(6) {
		case 0:
			return third
		case 1:
			return ninth
		case 2:
			return half
		case 3:
			return nines
		case 4:
			return []uint32{0, 0}
		}
		return []uint32{uint32(r.Intn(3)), uint32(r.Intn(radix))}
	}
	for i := 0; i+1 < len(x); i += 2 {
		copy(x[i:], pick())
		if r.Intn(2) == 0 {
			y[i+1] = []uint32{3, 9, 2, 6, 18, 27, 1}[r.Intn(7)]
		}
		if r.Intn(8) == 0 {
			copy(y[i:], pick())
		}
	}
}

// checkMulMag compares one mulMag call with the exact product.
func checkMulMag(t *testing.T, x, y []uint32) {
	t.Helper()
	n := len(x)
	z := make([]uint32, n)
	for i := range z {
		z[i] = 0xdeadbeef // every limb must be overwritten
	}
	over, inexact := mulMag(z, x, y)
	scale := new(big.Int).Exp(big.NewInt(radix), big.NewInt(fracLimbs), nil)
	capacity := new(big.Int).Exp(big.NewInt(radix), big.NewInt(int64(n)), nil)
	q, rem := new(big.Int).QuoRem(new(big.Int).Mul(limbsBig(x), limbsBig(y)), scale, new(big.Int))
	wantOver, wantInexact := q.Cmp(capacity) >= 0, rem.Sign() != 0
	if over != wantOver || inexact != wantInexact {
		t.Fatalf("mulMag(%v, %v): over %v, inexact %v; want %v, %v", x, y, over, inexact, wantOver, wantInexact)
	}
	if over {
		return
	}
	for _, d := range z {
		if d > maxLimb {
			t.Fatalf("mulMag(%v, %v) = %v: a limb is out of range", x, y, z)
		}
	}
	if limbsBig(z).Cmp(q) != 0 {
		t.Fatalf("mulMag(%v, %v) = %v; want %s", x, y, z, q)
	}
}

func TestMulMagAgainstBig(t *testing.T) {
	count := soak(300_000)
	if quick() {
		count = 30_000
	}
	r := seeded(4242)
	for _, n := range []int{6, 8} {
		x, y := make([]uint32, n), make([]uint32, n)
		for range count {
			fillLimbs(r, x)
			fillLimbs(r, y)
			// Flag bits on the operands must be ignored.
			for j := range 4 {
				if r.Intn(4) == 0 {
					x[j] |= flagBit
				}
				if r.Intn(4) == 0 {
					y[j] |= flagBit
				}
			}
			checkMulMag(t, x, y)
		}
		for i := range count {
			nearCarry(r, x, y)
			if i&1 == 1 {
				checkMulMag(t, y, x)
			} else {
				checkMulMag(t, x, y)
			}
		}
	}
}

// The carry ripple at the end of mulMag is taken about once in 1e17 random
// products, so each step of it is driven here by a product chosen to need it:
// (1e18-1)/9 * 9 = 1e18-1 in one column, with a carry arriving from below.
func TestMulMagRipple(t *testing.T) {
	for _, n := range []int{6, 8} {
		pairs := n / 2
		// x: every double limb is (1e18-1)/9. y = 9 + 9e-18, so each column of
		// the product is 1e18-1 plus what the column below sends up.
		x, y := make([]uint32, n), make([]uint32, n)
		for i := range n {
			x[i] = 111111111
		}
		for hi := range pairs {
			for lo := hi; lo < pairs; lo++ {
				clear(y)
				y[2*hi+1] = 9
				y[2*lo+1] += 9
				checkMulMag(t, x, y)
				checkMulMag(t, y, x)
				y[n-1]++
				checkMulMag(t, x, y)
			}
		}
		// Products that are an exact power of ten, 2^m 5^k times 5^(m-k):
		// every digit below the leading one is zero, so a carry runs the
		// whole way up from the lowest column. Each pair is also tried with
		// its two lowest limbs zero, which is the short form mulMag takes for
		// operands of up to 18 decimals and has a carry chain of its own.
		capacity := new(big.Int).Exp(big.NewInt(radix), big.NewInt(int64(n)), nil)
		double := new(big.Int).SetUint64(radix2)
		for m := 1; m <= 9*2*n; m++ {
			for k := 0; k <= m; k++ {
				bx := new(big.Int).Lsh(big.NewInt(1), uint(m))
				bx.Mul(bx, new(big.Int).Exp(big.NewInt(5), big.NewInt(int64(k)), nil))
				by := new(big.Int).Exp(big.NewInt(5), big.NewInt(int64(m-k)), nil)
				for range 2 {
					if bx.Cmp(capacity) < 0 && by.Cmp(capacity) < 0 {
						setLimbs(x, bx)
						setLimbs(y, by)
						checkMulMag(t, x, y)
						checkMulMag(t, y, x)
					}
					bx.Mul(bx, double)
					by.Mul(by, double)
				}
			}
		}
		// All nines squared, and all nines times one more than a power of the
		// radix: the longest carries there are.
		for i := range x {
			x[i] = maxLimb
		}
		checkMulMag(t, x, x)
		for i := range n {
			clear(y)
			y[i] = 1
			y[n-1] |= 1
			checkMulMag(t, x, y)
		}
	}
}

// divRadix2 and its lazy form against math/big over the whole range they
// accept, and at the places where the estimate is furthest out.
func TestDivRadix2(t *testing.T) {
	r := seeded(11)
	radixSq := new(big.Int).SetUint64(radix2)
	two64 := new(big.Int).Lsh(big.NewInt(1), 64)
	var short [2]int
	check := func(hi, lo uint64) {
		n := new(big.Int).SetUint64(hi)
		n.Mul(n, two64).Add(n, new(big.Int).SetUint64(lo))
		wantQ, wantR := new(big.Int).QuoRem(n, radixSq, new(big.Int))
		q, rem := divRadix2(hi, lo)
		if q != wantQ.Uint64() || rem != wantR.Uint64() {
			t.Fatalf("divRadix2(%d, %d) = %d, %d; want %s, %s", hi, lo, q, rem, wantQ, wantR)
		}
		lq, lr := lazyDivRadix2(hi, lo)
		if lq > q || q-lq > 1 || lr != rem+(q-lq)*radix2 {
			t.Fatalf("lazyDivRadix2(%d, %d) = %d, %d; the true quotient is %d", hi, lo, lq, lr, q)
		}
		short[q-lq]++
	}
	const topHi = 1<<59 - 1 // the value must be below 2^123
	for range soak(2_000_000) {
		hi, lo := r.Uint64()&topHi, r.Uint64()
		switch r.Intn(6) {
		case 0:
			hi >>= uint(r.Intn(59)) // every magnitude
		case 1:
			hi, lo = topHi-uint64(r.Intn(1000)), lo|(1<<59-1) // just under the limit
		case 2:
			// A multiple of radix2, or one either side of it.
			n := new(big.Int).Mul(radixSq, new(big.Int).SetUint64(r.Uint64()>>uint(1+r.Intn(60))))
			n.Add(n, big.NewInt(int64(r.Intn(3)-1)))
			if n.Sign() < 0 || n.BitLen() > 123 {
				continue
			}
			hi, lo = new(big.Int).Rsh(n, 64).Uint64(), n.Uint64()
		case 3:
			lo |= 1<<59 - 1 // the bits the estimate ignores, all set
		}
		check(hi, lo)
	}
	check(0, 0)
	check(0, radix2-1)
	check(0, radix2)
	check(topHi, math.MaxUint64)
	if short[0] == 0 || short[1] == 0 {
		t.Errorf("estimate exact %d times and one short %d times; both must be exercised", short[0], short[1])
	}
}

// checkMulWide compares one mulWide call with the exact product.
func checkMulWide(t *testing.T, x, y []uint32, frac int) {
	t.Helper()
	w := len(x)
	z := make([]uint32, w)
	over, inexact := mulWide(z, x, y, frac)
	radixBig := big.NewInt(radix)
	scale := new(big.Int).Exp(radixBig, big.NewInt(int64(frac)), nil)
	capacity := new(big.Int).Exp(radixBig, big.NewInt(int64(w)), nil)
	q, rem := new(big.Int).QuoRem(new(big.Int).Mul(limbsBig(x), limbsBig(y)), scale, new(big.Int))
	wantOver, wantInexact := q.Cmp(capacity) >= 0, rem.Sign() != 0
	if over != wantOver || inexact != wantInexact {
		t.Fatalf("mulWide(%v, %v, %d): over %v, inexact %v; want %v, %v", x, y, frac, over, inexact, wantOver, wantInexact)
	}
	if !over && limbsBig(z).Cmp(q) != 0 {
		t.Fatalf("mulWide(%v, %v, %d) = %v; want %s", x, y, frac, z, q)
	}
}

// mulWide at every width and scale, as a product of two values and as a
// square (the same slice twice, which takes its own path), with operands of
// all nines, where a column and the carry out of it are as large as they get.
func TestMulWideAgainstBig(t *testing.T) {
	r := seeded(99)
	for w := 1; w <= wideMax; w++ {
		x, y := make([]uint32, w), make([]uint32, w)
		for frac := range w {
			for rep := range 8 {
				for i := range x {
					x[i], y[i] = maxLimb, maxLimb
					if rep > 0 {
						x[i] -= uint32(r.Intn(rep))
						y[i] -= uint32(r.Intn(rep))
					}
					if rep >= 5 && r.Intn(6) == 0 {
						x[i] = 0
					}
				}
				checkMulWide(t, x, y, frac)
				checkMulWide(t, x, x, frac)
				// The same with the top limbs cleared, so that the product
				// fits and its digits are compared, not just its overflow.
				// With 38 limbs of nines the carry out of a column passes
				// 2^64.
				for lead := 1; lead <= 4 && lead < w; lead++ {
					x[lead-1], y[lead-1] = 0, 0
					checkMulWide(t, x, y, frac)
					checkMulWide(t, x, x, frac)
				}
				fillLimbs(r, x)
				fillLimbs(r, y)
				checkMulWide(t, x, y, frac)
				checkMulWide(t, y, y, frac)
			}
		}
	}
	count := soak(60_000)
	if quick() {
		count = 6_000
	}
	for range count {
		w := 1 + r.Intn(wideMax)
		x, y := make([]uint32, w), make([]uint32, w)
		fillLimbs(r, x)
		fillLimbs(r, y)
		frac := r.Intn(w)
		checkMulWide(t, x, y, frac)
		checkMulWide(t, x, x, frac)
	}
}

// The columns of a product are tallest, and the carries between them largest,
// when neither whole part is large enough to push the product out of range:
// a product that overflows is not compared digit by digit, so operands of
// all nines prove little. Here every double limb is 1e18 less a chosen
// amount, so that the columns are near their bounds while what each leaves
// behind is anywhere from nothing to nearly 1e18, and the top double limbs
// are mostly zero or small so that the product is kept and checked.
func TestMulMagTallColumns(t *testing.T) {
	count := soak(400_000)
	if quick() {
		count = 60_000
	}
	r := seeded(77)
	less := []uint64{1, 2, 3, 300_000_000, 500_000_000, 700_000_000, 999_999_999, 1_000_000_000, 1_000_000_001, 1_414_213_562}
	digit := func() uint64 {
		switch r.Intn(12) {
		case 0:
			return uint64(r.Intn(3))
		case 1:
			return radix2/2 - uint64(r.Intn(3))
		default:
			return radix2 - less[r.Intn(len(less))]
		}
	}
	for _, n := range []int{6, 8} {
		x, y := make([]uint32, n), make([]uint32, n)
		fill := func(z []uint32, top int) {
			for i := 0; i < n; i += 2 {
				d := digit()
				if i == 0 {
					// The top double limb: nothing, little, or like the rest.
					switch top {
					case 0:
						d = 0
					case 1:
						d = uint64(1 + r.Intn(3))
					}
				}
				z[i], z[i+1] = unpair(d)
			}
			if r.Intn(4) == 0 {
				z[n-2], z[n-1] = 0, 0 // at most 18 decimals: the short form
			}
		}
		for range count {
			fill(x, r.Intn(3))
			fill(y, r.Intn(2)*r.Intn(3)) // usually nothing
			checkMulMag(t, x, y)
			checkMulMag(t, y, x)
		}
	}

	// Products just past the range with the top column at its fullest and
	// carries arriving from below, in both forms of the wide multiply.
	for _, tc := range [][2][4]uint64{
		{{2, 1, radix2 - 1, 0}, {0, radix2 - 1, radix2/2 - 1, 0}},
		{{2, 1, radix2 - 1, 1}, {0, radix2 - 1, radix2/2 - 1, 0}},
		{{2, 1, radix2 - 1, radix2 - 1}, {0, radix2 - 1, radix2/2 - 1, radix2 - 1}},
		{{2, 0, radix2 - 1, radix2 - 1}, {0, radix2 - 1, radix2 - 1, radix2 - 1}},
		{{2, 0, 0, 0}, {0, radix2 - 1, radix2 - 1, radix2 - 1}},
		{{2, 0, 1, 0}, {0, radix2 - 1, radix2 - 1, radix2 - 1}},
		{{2, 0, 0, 1}, {0, radix2 - 1, radix2 - 1, radix2 - 1}},
	} {
		var x, y [8]uint32
		for i := range 4 {
			x[2*i], x[2*i+1] = unpair(tc[0][i])
			y[2*i], y[2*i+1] = unpair(tc[1][i])
		}
		checkMulMag(t, x[:], y[:])
		checkMulMag(t, y[:], x[:])
	}
}

// Float64 takes a shortcut for values of up to nine decimals that fit 53 bits,
// and FromFloat64 for whole numbers. Both must give what the general path
// through strconv gives, bit for bit.
func TestFloat64ShortcutsAgainstStrconv(t *testing.T) {
	count := soak(1_000_000)
	if quick() {
		count = 100_000
	}
	r := seeded(2024)
	for _, n := range []int{6, 8} {
		x := make([]uint32, n)
		w := n - fracLimbs // first fraction limb
		for range count {
			clear(x)
			// A whole part of every size, straddling 2^53, and a fraction of
			// up to nine decimals with or without trailing zeros; sometimes
			// more decimals, which must take the general path.
			whole := (r.Uint64() >> uint(r.Intn(64))) % radix2
			if r.Intn(16) == 0 {
				whole = 1<<53 - uint64(r.Intn(4)) + uint64(r.Intn(4))
			}
			x[w-2], x[w-1] = uint32(whole/radix), uint32(whole%radix)
			x[w] = uint32(r.Intn(radix))
			switch r.Intn(4) {
			case 0:
				x[w] -= x[w] % pow10[r.Intn(10)]
			case 1:
				x[w+1] = uint32(r.Intn(radix))
			case 2:
				x[w] = 0
			}
			if r.Intn(2) == 0 {
				x[0] |= flagBit // negative
			}
			if r.Intn(8) == 0 {
				x[3] |= flagBit // inexact: must make no difference
			}
			var buf [maxTextLen]byte
			b := buf[:0]
			if x[0]&flagBit != 0 {
				b = append(b, '-')
			}
			text := string(appendMag(b, x, -1))
			want, err := strconv.ParseFloat(text, 64)
			if err != nil {
				t.Fatal(err)
			}
			if got := toFloat64(x); math.Float64bits(got) != math.Float64bits(want) {
				t.Fatalf("toFloat64(%s) = %v (%#x); strconv gives %v (%#x)", text, got, math.Float64bits(got), want, math.Float64bits(want))
			}
		}

		fromText := func(f float64) []uint32 {
			z := make([]uint32, n)
			var buf [32]byte
			if err := parseBytes(z, strconv.AppendFloat(buf[:0], f, 'e', -1, 64)); err != nil {
				t.Fatalf("%v: %v", f, err)
			}
			return z
		}
		checkFrom := func(f float64) {
			t.Helper()
			got := make([]uint32, n)
			fromFloat64(got, f)
			if want := fromText(f); string(appendText(nil, got)) != string(appendText(nil, want)) {
				t.Fatalf("fromFloat64(%v) = %s; by way of text it is %s", f, appendText(nil, got), appendText(nil, want))
			}
		}
		for range count {
			f := float64(r.Uint64() >> uint(10+r.Intn(54)))
			if r.Intn(2) == 0 {
				f = -f
			}
			if r.Intn(4) == 0 {
				f += 0.5 // not whole: the general path
			}
			checkFrom(f)
		}
		for _, f := range []float64{
			0, math.Copysign(0, -1), 1, -1, 0.5, -0.5,
			1<<53 - 1, 1 << 53, 1<<53 + 2, -(1<<53 - 1), -(1 << 53),
			1e17, 1e18, 123456789012345678, math.SmallestNonzeroFloat64,
		} {
			checkFrom(f)
		}
	}
}

// appendMag secures room for the longest result before it writes. Its callers
// already hand it a buffer that large, so the growth is driven directly here.
func TestAppendMagGrows(t *testing.T) {
	x := make([]uint32, 8)
	for i := range x {
		x[i] = maxLimb
	}
	want := "999999999999999999999999999999999999.999999999999999999999999999999999999"
	for _, room := range []int{0, 1, 10, maxMagLen - 1, maxMagLen, maxMagLen + 1} {
		b := make([]byte, 2, 2+room)
		b[0], b[1] = '>', '>'
		if got := string(appendMag(b, x, -1)); got != ">>"+want {
			t.Errorf("room %d: %q", room, got)
		}
	}
}

// The four marks of a value live in the top bits of its first four limbs,
// one to a limb. Every operation reads and writes them through three small
// helpers, so they are checked here directly for all sixteen combinations:
// each mark lands on its own limb, replaces what was there, and leaves the
// digits alone.
func TestFlagHelpers(t *testing.T) {
	r := seeded(47)
	for _, n := range []int{6, 8} {
		for f := range uint32(16) {
			for prior := range uint32(16) {
				mag := make([]uint32, n)
				for i := range mag {
					mag[i] = uint32(r.Intn(radix))
				}
				// setFlags replaces whatever marks were there.
				z := slices.Clone(mag)
				for i := range 4 {
					z[i] |= prior >> i & 1 << 31
				}
				if got := getFlags(z); got != prior {
					t.Fatalf("getFlags of marks %04b on %d limbs is %04b", prior, n, got)
				}
				setFlags(z, f)
				// addFlags sets marks on digits that carry none.
				added := slices.Clone(mag)
				addFlags(added, f)
				for name, got := range map[string][]uint32{"setFlags": z, "addFlags": added} {
					if getFlags(got) != f {
						t.Fatalf("%s(%04b) over %04b on %d limbs reads back as %04b", name, f, prior, n, getFlags(got))
					}
					for i := range got {
						wantMark := uint32(0)
						if i < 4 {
							wantMark = f >> i & 1
						}
						if got[i]&valMask != mag[i] || got[i]>>31 != wantMark {
							t.Fatalf("%s(%04b) over %04b on %d limbs: limb %d is %#x, want digits %d and mark %d",
								name, f, prior, n, i, got[i], mag[i], wantMark)
						}
					}
				}
			}
		}
	}
}

// addCount against math/big: any count an int can hold, added at any limb.
// Sum and Avg use it for the overflows and inexact values in a list, whose
// carries past the first limb need a billion of them to happen.
func TestAddCount(t *testing.T) {
	r := seeded(67)
	billion := big.NewInt(radix)
	value := func(z []uint32) *big.Int {
		v := new(big.Int)
		for _, d := range z {
			v.Mul(v, billion).Add(v, big.NewInt(int64(d)))
		}
		return v
	}
	counts := []uint64{0, 1, radix - 1, radix, radix + 1, 2 * radix, radix*radix - 1, radix * radix, math.MaxInt64, math.MaxUint64}
	for i := range soak(200_000) {
		var z [maxLimbs + 3]uint32
		// The top three limbs are room for the carry, as the callers leave.
		for j := 3; j < len(z); j++ {
			switch r.Intn(3) {
			case 0:
				z[j] = maxLimb
			case 1:
				z[j] = uint32(r.Intn(radix))
			}
		}
		li := 3 + r.Intn(len(z)-3)
		v := r.Uint64() >> r.Intn(64)
		if i < 40*len(counts) {
			v = counts[i%len(counts)]
		}
		weight := new(big.Int).Exp(billion, big.NewInt(int64(len(z)-1-li)), nil)
		want := new(big.Int).SetUint64(v)
		want.Mul(want, weight).Add(want, value(z[:]))
		before := z
		addCount(z[:], li, v)
		if got := value(z[:]); got.Cmp(want) != 0 {
			t.Fatalf("addCount(%v, %d, %d) = %v", before, li, v, z)
		}
		for _, d := range z {
			if d > maxLimb {
				t.Fatalf("addCount(%v, %d, %d) left a limb out of range: %v", before, li, v, z)
			}
		}
	}
}
