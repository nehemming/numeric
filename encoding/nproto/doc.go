// Package nproto carries the numeric types in protocol buffer messages.
//
// There are two ways to put a number on the wire, and this package supports
// both.
//
// # The binary messages: closed systems
//
// The messages N256 and N192, defined in proto/numeric/v1/numeric.proto
// and generated into this package, hold a value in the fixed binary form of
// numeric.Numeric.MarshalBinary: 32 bytes, or 24 for N192. Nothing is
// lost: NaN, an overflow and both inexact marks all survive. Use them between
// services that all understand the form, which the .proto file documents byte
// by byte for readers in other languages.
//
//	import "numeric/v1/numeric.proto";
//
//	message Level {
//	  numeric.v1.N256 price = 1;
//	  numeric.v1.N256 quantity = 2;
//	}
//
// NewN256 and NewN192 make a message from a value, and AsN256 and AsN192
// read one back:
//
//	level := &pb.Level{Price: nproto.NewN256(price), Quantity: nproto.NewN256(qty)}
//	price, err := level.GetPrice().AsN256()
//
// Because the form keeps every mark, a nil error from AsN256 means the
// bytes were well formed, not that the value is an ordinary number: one that
// was written as NaN is read as NaN. Check IsExact where only an ordinary
// number will do.
//
// N128 is the same for the 16-byte numeric.N128, with NewN128 and AsN128. The
// three decimal messages read each other's bytes: a field can be widened, or
// narrowed, while older writers are still in use. Narrowing a value that does
// not fit gives an overflow or an inexact value, as the conversion methods of
// the types do, and not an error. Widening a truncated N128 to N192 or
// N256 marks it approximate.
//
// N384 and N512 are the same kind of message, with 48 and 64 bytes, NewN384 and
// AsN384, and NewN512 and AsN512. They are not widenings of N256: their fraction
// starts at a different limb, so a reader must reject any other length.
//
// # The integer messages
//
// I128, U128, I256 and U256 hold the integers of the same names in their
// binary form: two's complement, most significant byte first, in 16 or 32
// bytes. NewI128 and AsI128, and so on for each, convert. A message of one
// width reads the bytes of the other width of its own sign; a number that
// does not fit the narrower type is an error, since an integer cannot record
// that it overflowed.
//
// # google.type.Decimal: open interfaces
//
// For a public interface, or any reader that should not need this library,
// use Google's standard google.type.Decimal, which holds the number as
// decimal text that every language can read.
//
//	import "google/type/decimal.proto";
//
//	message Quote {
//	  google.type.Decimal price = 1;
//	}
//
// NewDecimalN256 and FromDecimalN256 convert to and from it, and their N192
// forms do the same for that type. A Decimal can only hold a plain number, so
// both directions are strict: NewDecimalN256 refuses NaN, an overflow and an
// inexact value, and FromDecimalN256 refuses text the type does not hold exactly.
// A nil error from either therefore does mean an ordinary, exact number.
// NewDecimalN128 and FromDecimalN128 are the forms for numeric.N128.
//
// The integers go the same way through NewDecimalI128, FromDecimalI128 and
// the like. An integer is always a plain number, so writing one cannot fail.
// Reading accepts digits after an optional sign and nothing else: a Decimal
// with a decimal point or an exponent is refused.
//
// # Absent fields
//
// A message field that was never set is nil in Go. Following the convention
// of the protocol buffer well-known types, a nil message of any of these
// kinds reads as zero, as does one with no value in it. Where absent and zero
// must be told apart, test the field against nil before reading it, or
// declare the field optional in the .proto file and use its Has method.
//
// # This module
//
// The package is a module of its own, so that the main numeric module stays
// free of dependencies. Only a program that imports nproto takes on the
// protocol buffer runtime and Google's common types.
package nproto

//go:generate buf generate
