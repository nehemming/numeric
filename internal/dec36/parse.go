package dec36

import "fmt"

// text is the set of types the parser reads from. Parsing a []byte directly
// avoids both a copy and any need for unsafe conversions.
type text interface{ ~string | ~[]byte }

// maxErrorEcho bounds how much of a rejected input is quoted in an error, so
// that a hostile or accidental megabyte of input cannot be amplified into
// logs.
const maxErrorEcho = 64

// maxExponent caps the exponent while it is accumulated. Anything this large
// has long since overflowed or underflowed; the cap only stops the
// accumulator itself from wrapping.
const maxExponent = int64(1e17)

func isDigit(c byte) bool { return c-'0' < 10 }

// isSpace reports whether c is ASCII white space.
func isSpace(c byte) bool { return c == ' ' || c-'\t' < 5 }

// parseString and parseBytes are the entry points to parse for everything
// outside this file.
//
// They exist because of how the compiler treats generic functions. An
// exported function such as FromString is small enough to be inlined into its
// caller. If it called parse directly, a caller in another package would see
// a call to a generic instantiation, for which the compiler has no escape
// information there, and would move the result to the heap: one allocation
// for every parse, visible only from outside the package. A call to an
// ordinary function carries its escape information with it. The functions
// must not be inlined themselves, or the generic call would be exposed again.

//go:noinline
func parseString(z []uint32, s string) error { return parse(z, s) }

//go:noinline
func parseBytes(z []uint32, b []byte) error { return parse(z, b) }

//go:noinline
func parseStringStrict(z []uint32, s string) error { return strict(z, s, parse(z, s)) }

//go:noinline
func parseBytesStrict(z []uint32, b []byte) error { return strict(z, b, parse(z, b)) }

// strict turns a successful parse into an error, and z into NaN, unless the
// value is an ordinary number held exactly.
func strict[S text](z []uint32, s S, err error) error {
	if err != nil {
		return err
	}
	var why string
	switch f := getFlags(z); {
	case f&flagNaN != 0:
		why = "not a number"
	case f&flagOver != 0:
		why = "out of range"
	case f&flagInexact != 0:
		why = "inexact"
	default:
		return nil
	}
	setNaN(z)
	if len(s) > maxErrorEcho {
		return fmt.Errorf("%w: %s: %q... (%d bytes)", ErrNotExact, why, string(s[:maxErrorEcho]), len(s))
	}
	return fmt.Errorf("%w: %s: %q", ErrNotExact, why, string(s))
}

// parse reads the decimal text s into z.
//
// The accepted form is
//
//	[space] { '~' | '<' | '+' | '-' } digits [ '.' digits ] [ ('e'|'E') ['+'|'-'] digits ] [space]
//
// where each prefix marker may appear once, and '~' twice to mark a value as
// approximate; at least one mantissa digit is required, and the exact text
// "NaN" is also accepted. Empty input is NaN. Digits beyond the range of z set
// the overflow flag; non-zero digits beyond the last decimal place are dropped
// and set the inexact flag, which leaves an unmarked text truncated.
//
// The input is scanned once to validate it and find its structure, then the
// mantissa digits are placed directly into limbs. It runs in time linear in
// the input and allocates only when it has to build an error.
func parse[S text](z []uint32, s S) error {
	start, end := 0, len(s)
	for start < end && isSpace(s[start]) {
		start++
	}
	for end > start && isSpace(s[end-1]) {
		end--
	}
	if start == end {
		setNaN(z)
		return nil
	}
	if end-start == 3 && s[start] == 'N' && s[start+1] == 'a' && s[start+2] == 'N' {
		setNaN(z)
		return nil
	}

	// Prefix markers, in any order.
	var f uint32
	var signed bool
	i := start
prefix:
	for ; i < end; i++ {
		switch s[i] {
		case '~':
			// One marks a truncated value and two an approximate one.
			switch {
			case f&flagApprox != 0:
				return parseError(z, s, ErrMultipleUnderflowSymbols)
			case f&flagInexact != 0:
				f |= flagApprox
			default:
				f |= flagInexact
			}
		case '<':
			if f&flagOver != 0 {
				return parseError(z, s, ErrMultipleOverflowSymbols)
			}
			f |= flagOver
		case '-':
			if signed {
				return parseError(z, s, ErrMultipleMinusSigns)
			}
			signed = true
			f |= flagNeg
		case '+':
			if signed {
				return parseError(z, s, ErrMultiplePlusSigns)
			}
			signed = true
		default:
			break prefix
		}
	}

	// Mantissa.
	mantStart := i
	for i < end && isDigit(s[i]) {
		i++
	}
	intDigits := i - mantStart
	digits := intDigits
	point := false
	if i < end && s[i] == '.' {
		point = true
		i++
		fracStart := i
		for i < end && isDigit(s[i]) {
			i++
		}
		digits += i - fracStart
	}
	mantEnd := i
	if digits == 0 {
		if point || i == end || s[i] == 'e' || s[i] == 'E' {
			return parseError(z, s, ErrNoDigitsInInput)
		}
		return parseError(z, s, charError(s[i], false))
	}

	// Exponent.
	var exp int64
	inExp := false
	if i < end && (s[i] == 'e' || s[i] == 'E') {
		inExp = true
		i++
		neg := false
		if i < end && (s[i] == '+' || s[i] == '-') {
			neg = s[i] == '-'
			i++
		}
		expStart := i
		for i < end && isDigit(s[i]) {
			if exp < maxExponent {
				exp = exp*10 + int64(s[i]-'0')
			}
			i++
		}
		if i == expStart {
			if i < end {
				return parseError(z, s, charError(s[i], true))
			}
			return parseError(z, s, ErrNoExponentValue)
		}
		if neg {
			exp = -exp
		}
	}
	if i < end {
		return parseError(z, s, charError(s[i], inExp))
	}

	// Place the digits. Those of an overflow say nothing, with one exception
	// that is dealt with once they have been read. pos is the decimal position of the current digit
	// counted from the last decimal place, so pos 0 is the final digit z can
	// hold and anything below it is lost.
	clear(z)
	n := len(z)
	top := int64(n * limbDigits)
	pos := int64(intDigits) - 1 + exp + fracDigits
	var over, inexact bool
	li, k := -1, 0 // limb and power of ten for the next in-range digit
	for p := mantStart; p < mantEnd; p++ {
		c := s[p]
		if c == '.' {
			continue
		}
		d := uint32(c - '0')
		switch {
		case pos >= top:
			over = over || d != 0
		case pos < 0:
			inexact = inexact || d != 0
		default:
			if li < 0 {
				li, k = n-1-int(pos/limbDigits), int(pos%limbDigits)
			}
			z[li] += d * pow10[k]
			if k--; k < 0 {
				li, k = li+1, limbDigits-1
			}
		}
		pos--
	}
	if f&flagOver != 0 {
		// The digits String writes after '<' are the largest value of the
		// type that overflowed. If that is a narrower type than this one,
		// the value went beyond its range and may well be inside this one:
		// nothing is known of it here, as when such a value is converted.
		if !over && !inexact && narrowerLimit(z) {
			setNaN(z)
			return nil
		}
		setOverflow(z, f)
		return nil
	}
	if over {
		setOverflow(z, f)
		return nil
	}
	if inexact {
		f |= flagInexact
	}
	finish(z, f)
	return nil
}

// narrowerLimit reports whether the magnitude z is the largest value of a
// type with a smaller whole part than z, which is what the text of that
// type's overflow holds. There are two such types, both of 18 whole digits:
// N192, with 36 decimal places, and N128, with 18.
func narrowerLimit(z []uint32) bool {
	if len(z) <= len(f192{}) {
		return false
	}
	d := len(z) - len(f192{})
	for i := range d {
		if z[i] != 0 {
			return false
		}
	}
	for i := d; i < d+4; i++ {
		if z[i] != maxLimb {
			return false
		}
	}
	// The last 18 decimal places: all nines from N192, all zeros from N128.
	return (z[d+4] == maxLimb && z[d+5] == maxLimb) || (z[d+4] == 0 && z[d+5] == 0)
}

// charError classifies a character that cannot appear where it was found.
func charError(c byte, inExponent bool) error {
	switch c {
	case '.':
		return ErrInvalidDecimalPoint
	case 'e', 'E':
		if inExponent {
			return ErrMultipleExponents
		}
	case '+', '-':
		if inExponent {
			return ErrMultipleExponentSigns
		}
	}
	if c < 0x80 {
		return fmt.Errorf("%w: %q", ErrInvalidCharacter, rune(c))
	}
	return fmt.Errorf("%w: byte 0x%02x", ErrInvalidCharacter, c)
}

// parseError leaves z as NaN and wraps err with the offending input, quoted
// and truncated.
func parseError[S text](z []uint32, s S, err error) error {
	setNaN(z)
	// Only the part that is echoed is copied: the input may be a very large
	// byte slice, and a rejected one should cost no more than the message.
	if len(s) > maxErrorEcho {
		return fmt.Errorf("%w: %w: %q... (%d bytes)", ErrParseFormatNumeric, err, string(s[:maxErrorEcho]), len(s))
	}
	return fmt.Errorf("%w: %w: %q", ErrParseFormatNumeric, err, string(s))
}
