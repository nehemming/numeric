package numeric

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"strconv"
	"sync"
	"unicode/utf8"
	"unsafe"
)

// maxTextLen is room for the longest text of any value: every digit, the
// decimal point and four prefix markers. No value has all four ("~~-" and
// "~-<" are the longest, since an overflow never carries the second '~'),
// but with room for them the writers need not rely on that.
const maxTextLen = 4 + maxLimbs*limbDigits + 1

// digitPairs is every two-digit number from 00 to 99, used to convert a limb
// two digits at a time.
const digitPairs = "00010203040506070809" +
	"10111213141516171819" +
	"20212223242526272829" +
	"30313233343536373839" +
	"40414243444546474849" +
	"50515253545556575859" +
	"60616263646566676869" +
	"70717273747576777879" +
	"80818283848586878889" +
	"90919293949596979899"

// put9 writes v as exactly nine decimal digits into dst.
func put9(dst []byte, v uint32) {
	_ = dst[8]
	for i := 7; i > 0; i -= 2 {
		q := v / 100
		r := (v - q*100) * 2
		v = q
		dst[i] = digitPairs[r]
		dst[i+1] = digitPairs[r+1]
	}
	dst[0] = byte('0' + v)
}

// maxMagLen is the longest text appendMag can produce: every digit of the
// widest type and the decimal point.
const maxMagLen = maxLimbs*limbDigits + 1

// appendMag appends the magnitude of x to b. With places < 0 the fraction is
// written with trailing zeros removed, and omitted entirely when it is zero.
// Otherwise exactly places decimal digits are written, truncating: the caller
// rounds first. places above fracDigits is treated as fracDigits.
//
// Only the limbs that contribute digits are converted, so a short number is
// cheap to print however wide the type. Room for the longest result is
// secured first, so that every limb can be converted straight into place.
//
// Nothing is written beyond the text returned, as with append itself: a
// caller may be formatting into the middle of a line it has already filled.
// The last limb of a fraction, which is the only one printed in part, is
// therefore converted aside and its wanted digits copied in.
func appendMag(b []byte, x []uint32, places int) []byte {
	n := len(x)
	whole := n - fracLimbs
	if cap(b)-len(b) < maxMagLen {
		b = slices.Grow(b, maxMagLen)
	}
	pos := len(b)
	d := b[:pos+maxMagLen]

	// Whole part: the first non-zero limb without its leading zeros, then
	// every later limb in full. A zero whole part is a single "0".
	i := 0
	for i < whole-1 && x[i]&valMask == 0 {
		i++
	}
	var t [limbDigits]byte
	put9(t[:], x[i]&valMask)
	lead := 0
	for lead < limbDigits-1 && t[lead] == '0' {
		lead++
	}
	pos += copy(d[pos:], t[lead:])
	for i++; i < whole; i++ {
		put9(d[pos:pos+limbDigits], x[i]&valMask)
		pos += limbDigits
	}

	if places < 0 {
		// Every limb up to the last non-zero one, less its trailing zeros.
		last := n - 1
		for last >= whole && x[last]&valMask == 0 {
			last--
		}
		if last < whole {
			return d[:pos]
		}
		d[pos] = '.'
		pos++
		for i = whole; i < last; i++ {
			put9(d[pos:pos+limbDigits], x[i]&valMask)
			pos += limbDigits
		}
		put9(t[:], x[last]&valMask)
		keep := limbDigits
		for t[keep-1] == '0' { // the limb is not zero, so this stops
			keep--
		}
		pos += copy(d[pos:], t[:keep])
		return d[:pos]
	}

	digits := min(places, fracDigits)
	if digits == 0 {
		return d[:pos]
	}
	d[pos] = '.'
	pos++
	end := pos + digits
	for i = whole; end-pos >= limbDigits; i++ {
		put9(d[pos:pos+limbDigits], x[i]&valMask)
		pos += limbDigits
	}
	if pos < end {
		put9(t[:], x[i]&valMask)
		copy(d[pos:end], t[:])
	}
	return d[:end]
}

// appendText appends the canonical text form of x to b: an optional '~' for
// an inexact value, '-' for a negative one, '<' for an overflow, then the
// digits; or "NaN".
func appendText(b []byte, x []uint32) []byte {
	if cap(b)-len(b) < maxTextLen {
		// b may have to grow. Format on the stack and append once, so that it
		// grows once and by no more than is needed.
		var buf [maxTextLen]byte
		return append(b, appendTextTo(buf[:0], x)...)
	}
	return appendTextTo(b, x)
}

// appendTextTo is appendText for a b that may be grown piecemeal.
func appendTextTo(b []byte, x []uint32) []byte {
	f := getFlags(x)
	if f&flagNaN != 0 {
		return append(b, "NaN"...)
	}
	if f&flagInexact != 0 {
		b = append(b, '~')
	}
	if f&flagApprox != 0 {
		b = append(b, '~')
	}
	if f&flagNeg != 0 {
		b = append(b, '-')
	}
	if f&flagOver != 0 {
		b = append(b, '<')
	}
	return appendMag(b, x, -1)
}

// appendFixed appends x rounded half away from zero to places decimal places
// and written with exactly that many, so "1.5" at two places is "1.50".
// places is clamped to 0..fracDigits. NaN and overflow are written as they
// are by appendText, since they have no fixed-point form.
//
// A finite value just below the limit of the range can round up to the limit
// itself, which the type cannot hold but the text can: it is written out.
func appendFixed(b []byte, x []uint32, places int) []byte {
	if cap(b)-len(b) < maxTextLen {
		// As in appendText: grow b once, by what is needed.
		var buf [maxTextLen]byte
		return append(b, appendFixedTo(buf[:0], x, places)...)
	}
	return appendFixedTo(b, x, places)
}

// appendFixedTo is appendFixed for a b that may be grown piecemeal.
func appendFixedTo(b []byte, x []uint32, places int) []byte {
	places = min(max(places, 0), fracDigits)
	var t [maxLimbs]uint32
	r := t[:len(x)]
	fxRound(r, x, places, RoundHalfUp)
	f := getFlags(r)
	if f&flagOver != 0 && getFlags(x)&flagOver == 0 {
		if f&flagNeg != 0 {
			b = append(b, '-')
		}
		return appendLimit(b, len(x), places)
	}
	if f&(flagNaN|flagOver) != 0 {
		return appendTextTo(b, r)
	}
	if f&flagNeg != 0 && !isZeroMag(r) {
		b = append(b, '-') // a zero is shown without a sign, whatever it keeps
	}
	return appendMag(b, r, places)
}

// appendLimit appends the limit of the range of an n-limb value, a one
// followed by zeros, with places decimal places.
func appendLimit(b []byte, n, places int) []byte {
	b = append(b, '1')
	b = appendZeros(b, (n-fracLimbs)*limbDigits)
	if places > 0 {
		b = append(b, '.')
		b = appendZeros(b, places)
	}
	return b
}

// appendZeros appends count zero digits.
func appendZeros(b []byte, count int) []byte {
	for ; count > 0; count -= len(padZeros) {
		b = append(b, padZeros[:min(count, len(padZeros))]...)
	}
	return b
}

// toFloat64 returns the float64 nearest to x. NaN maps to NaN and an overflow
// to an infinity of the same sign.
func toFloat64(x []uint32) float64 {
	f := getFlags(x)
	switch {
	case f&flagNaN != 0:
		return math.NaN()
	case f&flagOver != 0:
		if f&flagNeg != 0 {
			return math.Inf(-1)
		}
		return math.Inf(1)
	}

	// Integers below 2^53 are exactly representable, which covers most
	// values that started life as an integer.
	if v, ok := toUint64(x); ok && v < 1<<53 {
		fr := x[len(x)-fracLimbs:]
		if (fr[1]|fr[2]|fr[3])&valMask == 0 {
			// At most nine decimals: the value is m / 10^k for integers that
			// a float64 holds exactly when m is below 2^53, and the quotient
			// of two exact floats is correctly rounded, which makes it the
			// float nearest the decimal. This is the fast path strconv itself
			// takes; it covers most prices and quantities.
			frac, k := uint64(fr[0]&valMask), limbDigits
			switch {
			case frac == 0:
				k = 0 // a whole number
			case v > (1<<53-radix)/radix:
				// Too large to carry nine decimals; drop trailing zeros.
				for frac%10 == 0 {
					frac /= 10
					k--
				}
			}
			if scale := uint64(pow10[k]); v <= (1<<53-1-frac)/scale {
				r := float64(v*scale + frac)
				if k > 0 {
					r /= float64(scale)
				}
				if f&flagNeg != 0 {
					return -r
				}
				return r
			}
		}
	}

	// Otherwise hand every digit to strconv, which rounds correctly. The
	// buffer is local and ParseFloat does not retain its argument, so viewing
	// the bytes as a string is safe and saves an allocation.
	var buf [maxTextLen]byte
	b := buf[:0]
	if f&flagNeg != 0 {
		b = append(b, '-')
	}
	b = appendMag(b, x, -1)
	v, err := strconv.ParseFloat(unsafe.String(unsafe.SliceData(b), len(b)), 64) //nolint:gosec // see above: b is local and not retained
	if err != nil {
		return math.NaN() // unreachable: the text is always a valid decimal
	}
	return v
}

// fromFloat64 sets z to the shortest decimal that round-trips to v, which is
// the value a person would write for that float (0.1 gives 0.1, not the
// binary expansion). NaN maps to NaN and the infinities to overflow.
func fromFloat64(z []uint32, v float64) {
	switch {
	case math.IsNaN(v):
		setNaN(z)
		return
	case math.IsInf(v, 0):
		var f uint32
		if v < 0 {
			f = flagNeg
		}
		setOverflow(z, f)
		return
	}
	if a := math.Abs(v); a < 1<<53 && a == math.Trunc(a) {
		// A whole number below 2^53 is held exactly by a float64 and is its
		// own shortest decimal.
		fromInt64(z, int64(v))
		return
	}
	var buf [32]byte
	_ = parseBytes(z, strconv.AppendFloat(buf[:0], v, 'e', -1, 64))
}

// toUint64 returns the whole part of the magnitude of x, and whether it fits
// in a uint64.
func toUint64(x []uint32) (uint64, bool) {
	const e18 = radix * radix
	w := len(x) - fracLimbs
	lo := uint64(x[w-2]&valMask)*radix + uint64(x[w-1]&valMask) // below 1e18

	// Any limbs above those two count in units of 1e18, of which a uint64
	// holds 18 and a bit.
	var hi uint64
	for _, d := range x[:w-2] {
		if hi > 18 {
			return math.MaxUint64, false
		}
		hi = hi*radix + uint64(d&valMask)
	}
	v := hi*e18 + lo
	if hi > 18 || v < lo {
		return math.MaxUint64, false
	}
	return v, true
}

// toInt64 returns the whole part of x truncated toward zero. ok is false, and
// the result saturated, when x is NaN (giving 0), has overflowed, or is
// outside the range of int64.
func toInt64(x []uint32) (v int64, ok bool) {
	f := getFlags(x)
	if f&flagNaN != 0 {
		return 0, false
	}
	u, fits := toUint64(x)
	fits = fits && f&flagOver == 0
	if f&flagNeg != 0 {
		if !fits || u > 1<<63 {
			return math.MinInt64, false
		}
		return -int64(u), true // u == 1<<63 wraps to MinInt64, which is right
	}
	if !fits || u > math.MaxInt64 {
		return math.MaxInt64, false
	}
	return int64(u), true
}

// fromInt64 sets z to v, or to an overflow if z cannot hold it.
func fromInt64(z []uint32, v int64) {
	clear(z)
	u := uint64(v)
	var f uint32
	if v < 0 {
		u = -u
		f = flagNeg
	}
	for k := len(z) - fracLimbs - 1; u != 0; k-- {
		if k < 0 {
			setOverflow(z, f)
			return
		}
		q := u / radix
		z[k] = uint32(u - q*radix)
		u = q
	}
	addFlags(z, f)
}

// isInteger reports whether x is a finite value with no fractional part.
func isInteger(x []uint32) bool {
	if getFlags(x)&(flagNaN|flagOver|flagInexact) != 0 {
		return false
	}
	var frac uint32
	for _, d := range x[len(x)-fracLimbs:] {
		frac |= d
	}
	return frac&valMask == 0
}

// appendBinary appends the fixed-width big-endian encoding of x.
func appendBinary(b []byte, x []uint32) []byte {
	b = slices.Grow(b, 4*len(x)) // grow once rather than limb by limb
	for _, v := range x {
		b = binary.BigEndian.AppendUint32(b, v)
	}
	return b
}

// fromBinary decodes data into z, rejecting anything that is not a value this
// package could have produced: a wrong length, a limb outside its range, or a
// flag bit where no flag lives. Special values are restored to canonical form
// so that corrupt but well-formed input cannot create a second spelling of
// NaN, overflow or zero.
func fromBinary(z []uint32, data []byte) error {
	if len(data) != 4*len(z) {
		setNaN(z)
		return fmt.Errorf("%w: got %d bytes, want %d", ErrInvalidBinary, len(data), 4*len(z))
	}
	var f uint32
	for i := range z {
		v := binary.BigEndian.Uint32(data[4*i:])
		if v&valMask > maxLimb || (i > 4 && v&flagBit != 0) {
			setNaN(z)
			return fmt.Errorf("%w: limb %d out of range", ErrInvalidBinary, i)
		}
		if i <= 4 {
			f |= v >> 31 << i
		}
		z[i] = v & valMask
	}
	if f&(flagNaN|flagMarks) == flagApprox {
		setNaN(z)
		return fmt.Errorf("%w: approximate flag without the inexact flag", ErrInvalidBinary)
	}
	switch {
	case f&flagNaN != 0:
		setNaN(z)
	case f&flagOver != 0:
		setOverflow(z, f)
	default:
		finish(z, f)
	}
	return nil
}

// unquoteJSON returns the text inside the JSON value data. A bare value such
// as a JSON number is returned as it is. A string has its quotes removed and
// its escapes decoded into buf, which is only touched when there are escapes
// to decode.
//
// Escapes matter in practice: encoding/json rewrites '<' as \u003c when it
// marshals, so an overflow written by MarshalJSON arrives here escaped.
func unquoteJSON(buf, data []byte) ([]byte, error) {
	if len(data) < 2 || data[0] != '"' || data[len(data)-1] != '"' {
		return data, nil
	}
	data = data[1 : len(data)-1]
	esc := -1
	for i, c := range data {
		if c == '\\' {
			esc = i
			break
		}
	}
	if esc < 0 {
		return data, nil
	}
	buf = append(buf, data[:esc]...)
	for i := esc; i < len(data); i++ {
		c := data[i]
		if c != '\\' {
			buf = append(buf, c)
			continue
		}
		i++
		if i == len(data) {
			return nil, errJSONEscape
		}
		switch data[i] {
		case '"', '\\', '/':
			buf = append(buf, data[i])
		case 'b':
			buf = append(buf, '\b')
		case 'f':
			buf = append(buf, '\f')
		case 'n':
			buf = append(buf, '\n')
		case 'r':
			buf = append(buf, '\r')
		case 't':
			buf = append(buf, '\t')
		case 'u':
			// Only ASCII can appear in a number, so anything wider is an
			// invalid character rather than something to decode.
			if i+4 >= len(data) {
				return nil, errJSONEscape
			}
			var r uint32
			for _, h := range data[i+1 : i+5] {
				d, ok := hexDigit(h)
				if !ok {
					return nil, errJSONEscape
				}
				r = r<<4 | d
			}
			if r >= 0x80 {
				return nil, errJSONEscape
			}
			buf = append(buf, byte(r))
			i += 4
		default:
			return nil, errJSONEscape
		}
	}
	return buf, nil
}

var errJSONEscape = fmt.Errorf("%w: %w: unusable JSON string escape", ErrParseFormatNumeric, ErrInvalidCharacter)

func hexDigit(c byte) (uint32, bool) {
	switch {
	case c-'0' < 10:
		return uint32(c - '0'), true
	case c|0x20-'a' < 6:
		return uint32(c|0x20-'a') + 10, true
	}
	return 0, false
}

// fmtBuf is the scratch space used by format. It is pooled because the bytes
// are handed to an fmt.State, an interface call the compiler must assume
// retains them, which would otherwise force a heap allocation per call.
type fmtBuf struct{ b [2*maxTextLen + 16]byte }

var fmtPool = sync.Pool{New: func() any { return new(fmtBuf) }}

var (
	padSpaces = [32]byte{' ', ' ', ' ', ' ', ' ', ' ', ' ', ' ', ' ', ' ', ' ', ' ', ' ', ' ', ' ', ' ', ' ', ' ', ' ', ' ', ' ', ' ', ' ', ' ', ' ', ' ', ' ', ' ', ' ', ' ', ' ', ' '}
	padZeros  = [32]byte{'0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0', '0'}
)

// format implements fmt.Formatter for the value x of the type called name.
//
//	%v %s   canonical text, as String
//	%#v     name(text)
//	%q      the text in double quotes
//	%d      the whole part, truncated toward zero, exactly
//	%f %F   exact decimal with the given precision (default 6), rounded half
//	        away from zero; it does not pass through a float
//	%e %E %g %G  the nearest float64, formatted as fmt would
//
// Under the numeric verbs NaN prints as NaN and an overflow as +Inf or -Inf,
// so that neither can be mistaken for a number.
//
// Width and the '-', '+', ' ' and '0' flags behave as they do for the built-in
// numeric types. Any other verb produces the usual %!verb(name=text) notice.
func format(st fmt.State, verb rune, x []uint32, name string) {
	fb := fmtPool.Get().(*fmtBuf) //nolint:forcetypeassert // the pool only ever holds *fmtBuf
	b := fb.b[:0]
	f := getFlags(x)
	prec, hasPrec := st.Precision()

	numeric := false // true when sign and zero padding rules apply
	switch verb {
	case 'v':
		if st.Flag('#') {
			b = append(b, name...)
			b = append(b, '(')
			b = appendText(b, x)
			b = append(b, ')')
		} else {
			b = appendText(b, x)
		}
	case 's':
		b = appendText(b, x)
		if hasPrec && prec < len(b) {
			b = b[:max(prec, 0)]
		}
	case 'q':
		b = append(b, '"')
		b = appendText(b, x)
		b = append(b, '"')
	case 'd', 'f', 'F':
		numeric = true
		places := 0
		if verb != 'd' {
			places = 6
			if hasPrec {
				places = max(prec, 0)
			}
		}
		var t [maxLimbs]uint32
		r := t[:len(x)]
		if verb == 'd' {
			fxRound(r, x, 0, RoundTowards)
		} else {
			fxRound(r, x, min(places, fracDigits), RoundHalfUp)
		}
		rf := getFlags(r)
		if rf&flagOver == 0 && isZeroMag(r) {
			rf &^= flagNeg // a zero is shown without a sign, whatever it keeps
		}
		switch {
		case rf&flagNaN != 0:
			b = append(b, "NaN"...)
			numeric = false
		case rf&flagOver != 0 && f&flagOver == 0:
			// A finite value that rounds up to the limit of the range. That
			// takes fewer places than the type holds, so there are none
			// beyond them to pad.
			b = appendSign(b, st, rf)
			b = appendLimit(b, len(x), places)
		case rf&flagOver != 0:
			// An overflow has no digits worth printing as a number. Match
			// fmt, which always signs an infinity.
			if rf&flagNeg != 0 {
				b = append(b, "-Inf"...)
			} else {
				b = append(b, "+Inf"...)
			}
			numeric = false
		default:
			b = appendSign(b, st, rf)
			b = appendMag(b, r, min(places, fracDigits))
			// Precision beyond what the type holds is exact zeros.
			b = appendZeros(b, places-fracDigits)
		}
	case 'e', 'E', 'g', 'G':
		v := toFloat64(x)
		if !hasPrec {
			prec = -1
			if verb == 'e' || verb == 'E' {
				prec = 6
			}
		}
		if f&(flagNaN|flagOver) == 0 {
			numeric = true
			b = appendSign(b, st, f)
			v = math.Abs(v)
		}
		b = strconv.AppendFloat(b, v, byte(verb), prec, 64)
	default:
		b = append(b, "%!"...)
		b = utf8.AppendRune(b, verb)
		b = append(b, '(')
		b = append(b, name...)
		b = append(b, '=')
		b = appendText(b, x)
		b = append(b, ')')
	}

	writePadded(st, b, numeric)
	fmtPool.Put(fb)
}

// appendSign appends the sign fmt would print for a numeric verb.
func appendSign(b []byte, st fmt.State, f uint32) []byte {
	switch {
	case f&flagNeg != 0:
		return append(b, '-')
	case st.Flag('+'):
		return append(b, '+')
	case st.Flag(' '):
		return append(b, ' ')
	}
	return b
}

// writePadded writes b to st, padded to the requested width. For numeric
// output the '0' flag pads with zeros placed after any sign.
func writePadded(st fmt.State, b []byte, numeric bool) {
	width, ok := st.Width()
	pad := width - len(b)
	if !ok || pad <= 0 {
		_, _ = st.Write(b)
		return
	}
	switch {
	case st.Flag('-'):
		_, _ = st.Write(b)
		writePad(st, padSpaces[:], pad)
	case numeric && st.Flag('0'):
		sign := 0
		if len(b) > 0 && (b[0] == '-' || b[0] == '+' || b[0] == ' ') {
			sign = 1
		}
		_, _ = st.Write(b[:sign])
		writePad(st, padZeros[:], pad)
		_, _ = st.Write(b[sign:])
	default:
		writePad(st, padSpaces[:], pad)
		_, _ = st.Write(b)
	}
}

func writePad(st fmt.State, fill []byte, n int) {
	for ; n > 0; n -= len(fill) {
		_, _ = st.Write(fill[:min(n, len(fill))])
	}
}
