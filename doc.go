// Package numeric provides exact decimal fixed-point numbers and wide
// integers that never allocate.
//
// Each type has a package of its own, named for its size in bits, and this
// package gathers them in one place:
//
//	Numeric, N256  n256.Numeric  32 bytes  36 digits before the point, 36 after
//	N192           n192.Numeric  24 bytes  18 digits before the point, 36 after
//	N128           n128.Numeric  16 bytes  18 digits before the point, 18 after
//	I128           i128.Int      16 bytes  signed integer of 128 bits
//	U128           u128.UInt      16 bytes  unsigned integer of 128 bits
//	I256           i256.Int      32 bytes  signed integer of 256 bits
//	U256           u256.UInt      32 bytes  unsigned integer of 256 bits
//
// The names here are aliases, so a numeric.N128 is an n128.Numeric and the
// two can be mixed freely. The functions of the default type have plain
// names (FromString, Sum) and those of the others carry the type as a
// prefix (N128FromString, U256Sum).
//
// There are two ways to use the module, and both are meant. A program that
// works with several types imports this package and has them side by side.
// A program that works with one imports that type's package, where every
// type is called Numeric or Int and every function has its plain name:
//
//	import dec "github.com/nehemming/numeric/n128"
//
// It can then move to another type by changing that line. The README of
// each package gives the type's exact layout in memory.
//
// Numeric is the decimal to reach for when in doubt. N192 keeps the 36
// decimal places in less memory for values known to stay below 1e18, and
// N128 is two machine words, with the 18 decimal places that currency
// amounts need. The decimal types convert to and from each other, and to
// and from the integers, which give a decimal's whole part.
//
// The rest of this page is about the decimal types, and applies to all
// three; where it says 36 decimal places, read 18 for N128. The integers
// are documented in their own packages: their arithmetic is checked, each
// operation returning its result and whether it is the true one.
//
// All are plain comparable values whose zero value is the number zero. Every
// arithmetic, comparison, rounding and parsing operation works on the stack.
// Only the methods that must return a new string or byte slice allocate, and
// String, StringFixed, MarshalText and MarshalBinary each have an Append form
// that does not.
//
// # The model
//
// A value is an integer count of units of 1e-36. An operation on exact values
// returns the true result, cut short toward zero at 36 decimal places if it
// has more. Addition, subtraction, Sum, and Round and Quantize of an exact
// value never need to cut anything. Pow cuts once, at the end, however many
// multiplications the power takes, and Avg divides the exact total once.
//
// Nothing is lost silently, and a result with no mark is exactly right. A
// result that is anything less is marked, and the mark says how much less:
//
//   - Truncated (written with a leading '~'): the true result, cut short at
//     the 36th decimal place. The true value lies strictly between the one
//     stored and the next one further from zero. This is what an operation
//     on exact values leaves when its result does not fit, such as 1 / 3.
//     IsTruncated reports it.
//   - Approximate (written with a leading '~~'): computed from a value that
//     was itself not exact. The digits are what the operands give as they
//     are stored, and are close to the true result, but errors add up along
//     a chain of operations and nothing says how far they have gone or on
//     which side: (1/3)*3 is ~~0.999999999999999999999999999999999999.
//     IsApproximate reports it.
//   - Overflow (written with a leading '<'): the magnitude is at or beyond the
//     limit of the range. The digits are saturated at the largest value and
//     say nothing more. HasOverflow reports it. An overflow written '~<' was
//     reached through a value that was not exact, and is a judgement on that
//     value's digits; one without the '~' is certain.
//   - NaN: nothing is known about the result, as for division by zero or the
//     difference of two overflows. IsNaN reports it.
//
// HasUnderflow reports either kind of inexact value, and an overflow written
// '~<'. IsExact reports the absence of every mark.
//
// Min and Max choose on the digits, which is certain between values that are
// exact, truncated or certainly out of range. Against an approximate value,
// or an overflow written '~<', the other may truly lie on either side, so
// the result is the one the digits give, marked as no more than that.
//
// A value that is not exact makes what is computed from it approximate. The
// exceptions are the cases where more is known, and each is as strong as it
// can be shown to be:
//
//   - The result does not depend on what was lost, and is exact: an exact
//     zero times a truncated value or a certain overflow is zero, an exact
//     zero divided by an exact or truncated value whose digits are not zero
//     is zero, and either of those to the power zero is one. A divisor whose
//     digits are zero gives NaN, as division by zero does, even a truncated
//     zero, which is not truly zero.
//   - Nothing certain comes of a value that claims nothing. An approximate
//     value, or an overflow written '~<', may truly be any number, zero
//     included, and where it came of dividing by such a value it may stand
//     for no number at all. So an exact zero times one is an approximate
//     zero, an exact zero divided by one is an approximate zero, and one to
//     the power zero is an approximate one. Only AsExact takes the mark off.
//   - A truncated value stays truncated, so that the result is still the
//     true one cut short, when it is negated, has an exact value added to it
//     or taken from it, is multiplied by exactly one or minus one, or is
//     divided by an exact whole number. So it does in a Sum or an Avg where
//     every other value is exact. Where the exact value outweighs it from the
//     other side of zero the stored digits are one unit less than plain
//     subtraction of the digits would give, because the true value is: 1
//     less a third is ~0.666666666666666666666666666666666666.
//   - Rounding, below.
//
// AsExact removes the mark from a value: the caller's statement that its
// digits are good enough. The strict readers and writers refuse marked values
// until that is done: Parse, the database adapters and the protocol buffer
// Decimal.
//
// # Rounding
//
// Round and Quantize give an exact result wherever the answer is certain, and
// rounding it again changes nothing.
//
//	third := numeric.FromInt(1).Div(numeric.FromInt(3)) // ~0.333333333333333333333333333333333333
//	third.Round(4, numeric.RoundHalfEven)               // 0.3333
//
// It is certain for an exact value, and for a truncated one too: that is its
// stored digits and a little more, away from zero, and so the true value
// rounds one way whatever the little more is. A value stored as ~2.5 is above
// the half-way point and rounds to 3 in every half mode, and ~2 has a ceiling
// of 3. One case is left. Rounding to 36 places has only the lost digits to
// go on: a directed mode (towards, away, ceiling, floor) still gives an exact
// answer, stepping one unit in the last place when it rounds away from the
// stored digits, but a half mode cannot tell whether they reach half a unit.
// The answer is then one of two, the stored digits or one unit more, and
// which is not known: the stored digits are returned, marked approximate.
// More than 36 places are taken as 36, the finest the type can round to.
//
// So rounding never returns a truncated value. Its result is exact, or it is
// approximate and says so.
//
// It is not certain for an approximate value, which may truly lie on either
// side of its digits. Those digits are rounded as they stand and the result
// is still approximate: ~~2.567 rounds to ~~2.57, and the ceiling of ~~2 is
// ~~2. To keep such a result as a plain number, say so with AsExact.
//
// Quantize rounds to a multiple of any step. A multiple of an inexact step is
// approximate. It has the same one case that cannot be settled: a truncated
// value under a half mode, when the digits it lost decide whether it reaches
// the half-way point between two multiples, which takes a step that is an odd
// number of units in the last place. The stored digits are then rounded,
// which gives one of the two multiples it could be, and the result is
// approximate.
//
// # Special values in arithmetic
//
// NaN is contagious: any operation with a NaN operand gives NaN. An overflow
// stands for some unknown magnitude at or beyond the limit of the range. An
// operation on one gives an overflow when every value the result could have
// is still out of range, and NaN when some of them are not:
//
//	overflow + 1              overflow: moved further out
//	overflow - 1              NaN: it may be back in range
//	overflow + overflow       overflow (same sign), NaN (opposite signs)
//	overflow * 2              overflow
//	overflow * 0.5            NaN
//	overflow * 0              0 for an exact zero, NaN for an inexact one
//	overflow / 0.5            overflow
//	overflow / 2              NaN
//	1 / overflow              NaN
//	0 / overflow              0
//	overflow ^ 2              overflow
//	overflow ^ -1             NaN
//	overflow.Round(2, mode)   overflow
//	x / 0                     NaN
//
// An inexact factor or divisor has to be clear of one by a wide margin, at
// least 2 or below 0.5, for an overflow to survive it. Sum knows that two
// overflows of one sign are two limits out, which a chain of Add calls cannot,
// so Sum(overflow, overflow, -1) is an overflow.
//
// An overflow met with a value that is not exact is judged on that value's
// digits, and the result, if it is still an overflow, is written '~<'.
//
// An exact zero has no sign. An inexact zero keeps the sign of what was
// dropped where that is known, and prints as "~0" or "~-0"; it still compares
// equal to zero.
//
// # Banding
//
// [Band] gathers a slice of records into bands of a fixed width and merges
// the records that share a band, which is how a level-2 price feed is
// aggregated: the band of a record is its price rounded to a multiple of a
// step, as [Numeric.Quantize] rounds it, and a function supplied by the
// caller adds each further record of a band to the first. The result is a
// slice of the same record type, one record for each band, in band order. It
// is built in a destination the caller provides, so nothing is allocated,
// and the same bands come out whatever order the input is in. [BandFunc]
// chooses the band with a function, for bands of unequal width. Both serve
// either type, through the constraint [Number].
//
// # Comparison
//
// Comparisons use the stored value and ignore the inexact marks, so ~1 and
// ~~1 equal 1. A positive overflow is above every finite value and a negative overflow
// below, and two overflows of one sign compare equal.
//
// Cmp is a total order suitable for sorting: NaN sorts first and equals
// itself. The predicates IsEqual, IsLessThan and the rest follow the usual
// rule for an unordered value instead, and are all false when either operand
// is NaN.
//
// The == operator compares representations. It is stricter than IsEqual for
// marked values, since 1 and ~1 differ under it, and looser for NaN, which is
// == to itself. Among exact values the two always agree, because a value has
// exactly one representation.
//
// # Text
//
// String, AppendText and the marshalers write the shortest decimal form with
// no exponent and no trailing zeros, preceded by the markers that apply, in
// the order '~' or '~~', '-', '<'. That text always reads back as the
// identical value. StringFixed and the fmt verbs write for display, and may drop the
// markers.
//
// FromString and FromBytes accept
//
//	[~[~]] [<] [+|-] [digits] [. [digits]] [e|E [+|-] digits]
//
// with the markers and sign in any order, each at most once and '~' at most
// twice, optionally surrounded by ASCII white space. There must be at least one digit before
// the exponent, on either side of the point: ".5" and "5." are both read.
// The exact text "NaN", and text that is empty or all white space, read as
// NaN. Digits that do not fit set the overflow or truncated mark rather than
// causing an error, so "1e-40" reads as ~0 and "1e40" as an overflow.
// Malformed text returns an error wrapping ErrParseFormatNumeric together
// with NaN, never a partial value.
//
// A nil error from FromString therefore does not mean an ordinary number.
// Parse and ParseBytes are the strict forms for input that must be one: they
// return an error wrapping ErrNotExact, and NaN, for anything that is not an
// exact value in range.
//
// # Encodings
//
// Values marshal to JSON as strings, so that no consumer loses digits by
// passing them through floating point. UnmarshalJSON also accepts a bare
// JSON number, and a JSON null leaves the receiver unchanged. MarshalJSONTo
// writes the same string straight into a jsontext.Encoder without
// allocating; encoding/json and encoding/json/v2 both use it. MarshalBinary
// produces a fixed-size form of 32 bytes, 24 for N192 and 16 for N128.
// UnmarshalBinary rejects any input of the wrong length or with a field out
// of range, and brings the remaining oddities, such as a negative exact zero,
// to the one representation their value has. The packages under
// encoding/nsql adapt every type to database/sql, and the encoding/nproto
// module to protocol buffers.
//
// # Formatting
//
// Every type implements fmt.Formatter. %v, %s and %q write the same text as
// String, padded to a width if one is given. %d writes the whole part and %f
// rounds half away from zero to its precision; both are exact, never passing
// through a float, and honour the usual flags. %e and %g format the nearest
// float64. Unlike a float64, a negative value that rounds to zero prints as
// zero with no minus sign, NaN never takes a sign, and an overflow always
// shows one. Under the numeric verbs an overflow prints as +Inf or -Inf and the
// inexact markers are not shown. Formatting through fmt does not allocate when
// the value is passed by pointer.
//
// # Platforms
//
// The package is pure Go and gives the same results, the same text and the
// same encodings everywhere. On amd64 and arm64 a value is held as 64-bit
// words, which Go passes in registers, and the common operations work on
// those words directly. On every other platform, and wherever the build tag
// numeric_portable is set, a Numeric or an N192 is held as an array of
// 32-bit limbs. Either way a Numeric is 32 bytes and an N192 is 24, and each
// form is held to the same tests. An N128 and the integers are 64-bit words
// everywhere.
//
// # Concurrency
//
// Values are immutable: every method with a value receiver returns a new
// value. They may be shared between goroutines freely. The Unmarshal and Scan
// methods, which have pointer receivers, modify the receiver and need the
// same care as any other write.
package numeric

//go:generate go run ./internal/gen
