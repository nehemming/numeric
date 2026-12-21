// Package wordint holds the parts of the integer types that are the same for
// every width and are not worth writing out for each: division, and the
// conversions to and from text and floating point. The integer packages do
// addition, subtraction, multiplication and comparison themselves, on their
// own words.
//
// A number is a slice of two or four 64-bit words, most significant first,
// holding a magnitude. Signs are the caller's business. No function here
// allocates, and none keeps a slice it is given.
package wordint

import (
	"fmt"
	"math"
	"math/bits"
)

// MaxWords is the longest number the package handles.
const MaxWords = 4

// DivRem sets q to x / y and r to x % y. The four slices have the same
// length; q and r may each be one of x and y. y must not be zero.
func DivRem(q, r, x, y []uint64) {
	n := len(x)
	// Least significant word first from here on, with a word to spare above
	// the dividend for the shift that normalises it.
	var u [MaxWords + 1]uint64
	var v [MaxWords]uint64
	for i := range n {
		u[i], v[i] = x[n-1-i], y[n-1-i]
	}
	clear(q)
	clear(r)

	m := n // the words of the divisor
	for m > 1 && v[m-1] == 0 {
		m--
	}
	if m == 1 {
		var rem uint64
		for i := n - 1; i >= 0; i-- {
			q[n-1-i], rem = bits.Div64(rem, u[i], v[0])
		}
		r[n-1] = rem
		return
	}
	ul := n // the words of the dividend
	for ul > 0 && u[ul-1] == 0 {
		ul--
	}
	if ul < m {
		for i := range n {
			r[n-1-i] = u[i]
		}
		return
	}

	// Knuth, The Art of Computer Programming, volume 2, algorithm D. Shift
	// both so that the divisor's top bit is set, which makes each estimate
	// of a quotient word at most two too large.
	s := uint(bits.LeadingZeros64(v[m-1]))
	for i := m - 1; i > 0; i-- {
		v[i] = v[i]<<s | v[i-1]>>(64-s)
	}
	v[0] <<= s
	u[ul] = u[ul-1] >> (64 - s)
	for i := ul - 1; i > 0; i-- {
		u[i] = u[i]<<s | u[i-1]>>(64-s)
	}
	u[0] <<= s

	for j := ul - m; j >= 0; j-- {
		// Estimate the quotient word from the top two words of what is left
		// and the top word of the divisor, then correct it by the next.
		var qhat, rhat uint64
		settled := false
		if u[j+m] >= v[m-1] {
			qhat = math.MaxUint64
			rhat = u[j+m-1] + v[m-1]
			settled = rhat < v[m-1] // the remainder no longer fits a word
		} else {
			qhat, rhat = bits.Div64(u[j+m], u[j+m-1], v[m-1])
		}
		for !settled {
			hi, lo := bits.Mul64(qhat, v[m-2])
			if hi < rhat || hi == rhat && lo <= u[j+m-2] {
				break
			}
			qhat--
			rhat += v[m-1]
			settled = rhat < v[m-1]
		}

		// Take qhat times the divisor from what is left.
		var borrow, carry uint64
		for i := range m {
			hi, lo := bits.Mul64(qhat, v[i])
			var c uint64
			lo, c = bits.Add64(lo, carry, 0)
			carry = hi + c
			u[j+i], borrow = bits.Sub64(u[j+i], lo, borrow)
		}
		u[j+m], borrow = bits.Sub64(u[j+m], carry, borrow)
		if borrow != 0 {
			// One too many: put the divisor back once.
			qhat--
			var c uint64
			for i := range m {
				u[j+i], c = bits.Add64(u[j+i], v[i], c)
			}
			u[j+m] += c
		}
		q[n-1-j] = qhat
	}

	// What is left is the remainder, still shifted.
	for i := range m {
		r[n-1-i] = u[i]>>s | u[i+1]<<(64-s)
	}
}

// IsZero reports whether x is zero.
func IsZero(x []uint64) bool {
	var all uint64
	for _, w := range x {
		all |= w
	}
	return all == 0
}

// BitLen returns the number of bits needed to write x, which is 0 for zero.
func BitLen(x []uint64) int {
	for i, w := range x {
		if w != 0 {
			return (len(x)-i)*64 - bits.LeadingZeros64(w)
		}
	}
	return 0
}

// chunk is the largest power of ten a word holds, and chunkDigits its digits.
const (
	chunk       = 1e19
	chunkDigits = 19
)

// MaxDecimalLen is the most digits a number has in decimal.
const MaxDecimalLen = 78

// AppendDecimal appends x in decimal to b.
func AppendDecimal(b []byte, x []uint64) []byte {
	var u [MaxWords]uint64
	n := copy(u[:], x)
	// Divide by 1e19 until nothing is left; each remainder is 19 digits.
	var parts [5]uint64
	count := 0
	for {
		var rem uint64
		for i := range n {
			u[i], rem = bits.Div64(rem, u[i], chunk)
		}
		parts[count] = rem
		count++
		if IsZero(u[:n]) {
			break
		}
	}
	var buf [MaxDecimalLen + chunkDigits]byte
	at := len(buf)
	for i := range count {
		v := parts[i]
		for range chunkDigits {
			at--
			buf[at] = byte('0' + v%10)
			v /= 10
			if v == 0 && i == count-1 {
				break // the leading part has no zeros in front
			}
		}
	}
	return append(b, buf[at:]...)
}

// AppendHex appends x in hexadecimal to b, in capitals if upper.
func AppendHex(b []byte, x []uint64, upper bool) []byte {
	digits := "0123456789abcdef"
	if upper {
		digits = "0123456789ABCDEF"
	}
	started := false
	for _, w := range x {
		for shift := 60; shift >= 0; shift -= 4 {
			d := w >> uint(shift) & 15
			if d != 0 || started {
				b = append(b, digits[d])
				started = true
			}
		}
	}
	if !started {
		b = append(b, '0')
	}
	return b
}

// The results of ParseString and ParseBytes.
const (
	ParseOK         = iota
	ParseNoDigits   // there was nothing to read
	ParseBadChar    // something other than a digit
	ParseOutOfRange // the number does not fit
)

// ParseString sets z to the decimal number s, which must be digits and
// nothing else. On any result but ParseOK, z is zero.
//
// It is not inlined for the reason given in package dec36: a call to a
// generic function from another package would move the result to the heap.
//
//go:noinline
func ParseString(z []uint64, s string) int { return parse(z, s) }

// ParseBytes is ParseString for a byte slice, which it does not keep.
//
//go:noinline
func ParseBytes(z []uint64, s []byte) int { return parse(z, s) }

func parse[S ~string | ~[]byte](z []uint64, s S) int {
	clear(z)
	if len(s) == 0 {
		return ParseNoDigits
	}
	for at := 0; at < len(s); {
		// Up to 19 digits at a time: z = z * 10^k + those digits.
		var part, scale uint64 = 0, 1
		for ; at < len(s) && scale < chunk; at++ {
			d := s[at] - '0'
			if d > 9 {
				clear(z)
				return ParseBadChar
			}
			part = part*10 + uint64(d)
			scale *= 10
		}
		carry := part
		for i := len(z) - 1; i >= 0; i-- {
			hi, lo := bits.Mul64(z[i], scale)
			var c uint64
			z[i], c = bits.Add64(lo, carry, 0)
			carry = hi + c
		}
		if carry != 0 {
			clear(z)
			return ParseOutOfRange
		}
	}
	return ParseOK
}

// Float64 returns the float64 nearest to x, rounding to even.
func Float64(x []uint64) float64 {
	n := BitLen(x)
	if n <= 64 {
		return float64(x[len(x)-1])
	}
	// The top 64 bits, with a bit set at the bottom if anything below them
	// is: more than a float64 keeps, so it is rounded once, and correctly.
	shift := n - 64
	word, bit := len(x)-1-shift/64, uint(shift%64)
	top := x[word] >> bit
	if bit != 0 {
		top |= x[word-1] << (64 - bit)
	}
	lost := x[word] << (64 - bit)
	if bit == 0 {
		lost = 0
	}
	for _, w := range x[word+1:] {
		lost |= w
	}
	if lost != 0 {
		top |= 1
	}
	return math.Ldexp(float64(top), shift)
}

// Format writes the number of magnitude x, negative if neg, to st as verb
// asks, for a type's Format method. name is the type's name.
//
//	%v %s %d   decimal
//	%x %X      hexadecimal; with '#', after 0x
//	%q         decimal in double quotes
//	%#v        name(decimal)
//
// '+' and ' ' give a sign to a number that has none, and a width pads with
// spaces on the left, on the right with '-', or with zeros after the sign
// with '0'. Any other verb prints the usual %!verb(name=decimal) notice.
func Format(st fmt.State, verb rune, neg bool, x []uint64, name string) {
	var buf [MaxDecimalLen + len("-0x") + 2]byte
	b := buf[:0]
	switch {
	case neg:
		b = append(b, '-')
	case st.Flag('+') && verb != 'q' && verb != 's':
		b = append(b, '+')
	case st.Flag(' ') && verb != 'q' && verb != 's':
		b = append(b, ' ')
	}
	sign := len(b)
	switch verb {
	case 'v', 's', 'd':
		if verb == 'v' && st.Flag('#') {
			_, _ = fmt.Fprintf(st, "%s(%s)", name, AppendDecimal(b, x))
			return
		}
		b = AppendDecimal(b, x)
	case 'x', 'X':
		if st.Flag('#') {
			b = append(b, '0', byte(verb))
			sign = len(b)
		}
		b = AppendHex(b, x, verb == 'X')
	case 'q':
		b = append(b[:0], '"')
		if neg {
			b = append(b, '-')
		}
		b = append(AppendDecimal(b, x), '"')
		sign = 0
	default:
		_, _ = fmt.Fprintf(st, "%%!%c(%s=%s)", verb, name, AppendDecimal(b, x))
		return
	}
	width, ok := st.Width()
	pad := width - len(b)
	if !ok || pad <= 0 {
		_, _ = st.Write(b)
		return
	}
	var fill [1]byte
	fill[0] = ' '
	switch {
	case st.Flag('-'):
		_, _ = st.Write(b)
		for range pad {
			_, _ = st.Write(fill[:])
		}
	case st.Flag('0') && verb != 'q' && verb != 's':
		fill[0] = '0'
		_, _ = st.Write(b[:sign])
		for range pad {
			_, _ = st.Write(fill[:])
		}
		_, _ = st.Write(b[sign:])
	default:
		for range pad {
			_, _ = st.Write(fill[:])
		}
		_, _ = st.Write(b)
	}
}
