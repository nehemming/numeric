// Package nsql adapts the numeric types to database/sql. Each type implements
// sql.Scanner and driver.Valuer, so it can be passed straight to Query, Exec
// and Scan.
//
// There are four adapters for numeric.Numeric, differing in the kind of column
// they are meant for and in how they treat SQL NULL:
//
//   - NumericVal is for a NOT NULL NUMERIC or DECIMAL column. Such a column
//     holds plain numbers only, so both directions refuse anything else:
//     Value returns ErrIsUnderOverNaN for NaN, an overflow or an inexact
//     value, and Scan does the same for a value that is out of range or has
//     more decimal places than the type holds. Scanning NULL is an error.
//
//   - NumericStr is for a text column holding the numeric package's own text
//     form, so NaN, overflow and inexact values survive a round trip. NULL
//     scans as NaN.
//
//   - NullNumericVal is the nullable form of NumericVal. NULL scans to an
//     invalid value and only an invalid value is written as NULL. A valid
//     number that cannot be stored is an error, as for NumericVal, never a
//     silent NULL.
//
//   - NullNumericStr is the nullable form of NumericStr. Only an invalid value
//     is written as NULL; NaN, overflow and inexact values are written as
//     text.
//
// Numeric24Val, Numeric24Str, NullNumeric24Val and NullNumeric24Str are the
// same four adapters for numeric.Numeric24.
//
// Values are always sent to the database as text, which every driver accepts
// for a NUMERIC column and which loses no digits. They can be scanned from
// text, bytes, integers and floats. A float that arrives from a driver has
// already lost precision; prefer drivers and column types that deliver
// decimals as text.
//
// The nullable types marshal an invalid value as JSON null, as empty text,
// and as a single zero byte in binary, and read each of those back as
// invalid.
package nsql

import "github.com/nehemming/numeric/internal/base"

// The errors of every adapter package. They are constants, matched with
// errors.Is as any error is.
const (
	// ErrCannotCoerceScannedType is returned by Scan for a source type it
	// does not understand.
	ErrCannotCoerceScannedType base.Error = "cannot convert scanned value into type"

	// ErrIsUnderOverNaN is returned by Scan and Value when the number is NaN,
	// has overflowed or is inexact, and the column cannot represent that.
	ErrIsUnderOverNaN base.Error = "cannot convert value (NaN/Overflow/Underflow) to storage type"
)
