// Package sqln256 adapts n256.Numeric to database/sql: four types that
// implement sql.Scanner and driver.Valuer, for NUMERIC and text columns, with
// and without NULL. Package nsql, the parent of this one, describes them;
// every numeric type has such a package, with the same names.
package sqln256

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"encoding/json/jsontext"
	"fmt"
	"io"

	"github.com/nehemming/numeric/encoding/nsql"
	"github.com/nehemming/numeric/n256"
)

// The errors, as package nsql has them.
const (
	// ErrCannotCoerceScannedType is returned by Scan for a source type it
	// does not understand.
	ErrCannotCoerceScannedType = nsql.ErrCannotCoerceScannedType

	// ErrIsUnderOverNaN is returned by Scan and Value when the number is NaN,
	// has overflowed or is inexact, and the column cannot represent that.
	ErrIsUnderOverNaN = nsql.ErrIsUnderOverNaN
)

// nullBinary is the binary form of an invalid nullable value.
const nullBinary = 0

type (
	// NumericVal is a n256.Numeric for a NOT NULL NUMERIC or DECIMAL
	// column. Such a column holds plain numbers only, so Scan and Value both
	// fail for a value that is NaN, overflowed or inexact.
	NumericVal struct {
		n256.Numeric
	}

	// NumericStr is a n256.Numeric for a text column. NaN, overflow and
	// inexact values are stored in the numeric text form, and NULL is read as
	// NaN.
	NumericStr struct {
		n256.Numeric
	}

	// NullNumericVal is a nullable n256.Numeric for a NUMERIC or DECIMAL
	// column. Only an invalid value is NULL. Scan and Value fail for a value
	// that is NaN, overflowed or inexact: a number that cannot be stored is
	// an error, never a silent NULL.
	//
	// The zero value is invalid, and so NULL. The methods of the embedded
	// Numeric act on the number alone and take no account of Valid: IsZero
	// in particular, so the json "omitzero" option omits a valid zero. The
	// encoding methods are defined on this type so that Valid survives them.
	NullNumericVal struct {
		n256.Numeric

		Valid bool // Valid is true if the value is not NULL
	}

	// NullNumericStr is a nullable n256.Numeric for a text column. NaN,
	// overflow and inexact values are stored in the numeric text form; only
	// an invalid value is stored as NULL.
	//
	// The zero value is invalid, and so NULL. The methods of the embedded
	// Numeric act on the number alone and take no account of Valid: IsZero
	// in particular, so the json "omitzero" option omits a valid zero. The
	// encoding methods are defined on this type so that Valid survives them.
	NullNumericStr struct {
		n256.Numeric

		Valid bool // Valid is true if the value is not NULL
	}
)

var (
	_ sql.Scanner      = (*NumericVal)(nil)
	_ sql.Scanner      = (*NumericStr)(nil)
	_ sql.Scanner      = (*NullNumericVal)(nil)
	_ sql.Scanner      = (*NullNumericStr)(nil)
	_ driver.Valuer    = NumericVal{}
	_ driver.Valuer    = NumericStr{}
	_ driver.Valuer    = NullNumericVal{}
	_ driver.Valuer    = NullNumericStr{}
	_ json.Marshaler   = NullNumericVal{}
	_ json.Marshaler   = NullNumericStr{}
	_ json.Unmarshaler = (*NullNumericVal)(nil)
	_ json.Unmarshaler = (*NullNumericStr)(nil)
	_ fmt.Formatter    = NullNumericVal{}
	_ fmt.Formatter    = NullNumericStr{}
)

// scanNumeric converts a non-NULL value handed over by a database driver.
// Integers and floats outside the range of the type are errors rather than
// overflows, since a column value that does not fit is never what was meant.
// Byte slices are parsed in place and not retained, as Scan requires.
//
// plain is set for a numeric column, where text must be a plain number too:
// one that is NaN, out of range or has more decimals than the type holds is
// an error, as the same value arriving as an integer or float would be.
func scanNumeric(value any, into string, plain bool) (num n256.Numeric, err error) {
	defer func() {
		if err == nil && plain && num.IsUnderOverNaN() {
			num, err = n256.NaN(), fmt.Errorf("%w: scanned %s into %s", ErrIsUnderOverNaN, num, into)
		}
	}()
	switch v := value.(type) {
	case int64:
		if err := n256.ValidateIntRange(v); err != nil {
			return n256.NaN(), err
		}
		return n256.FromInt(v), nil
	case float64:
		if err := n256.ValidateFloatRange(v); err != nil {
			return n256.NaN(), err
		}
		return n256.FromFloat64(v), nil
	case []byte:
		return n256.FromBytes(v)
	case string:
		return n256.FromString(v)
	}
	return n256.NaN(), fmt.Errorf("%w: %T into %s", ErrCannotCoerceScannedType, value, into)
}

// Scan implements sql.Scanner. NULL is an error, and so is a value that is
// NaN, out of range or too precise to hold exactly. On error the receiver is
// left unchanged.
func (nv *NumericVal) Scan(value any) error {
	num, err := scanNumeric(value, "NumericVal", true)
	if err != nil {
		return err
	}
	nv.Numeric = num
	return nil
}

// Value implements driver.Valuer. It returns ErrIsUnderOverNaN if the number
// is NaN, has overflowed or is inexact.
func (nv NumericVal) Value() (driver.Value, error) {
	if nv.IsUnderOverNaN() {
		return nil, ErrIsUnderOverNaN
	}
	return nv.String(), nil
}

// Scan implements sql.Scanner. NULL is read as NaN. On error the receiver is
// left unchanged.
func (ns *NumericStr) Scan(value any) error {
	if value == nil {
		ns.Numeric = n256.NaN()
		return nil
	}
	num, err := scanNumeric(value, "NumericStr", false)
	if err != nil {
		return err
	}
	ns.Numeric = num
	return nil
}

// Value implements driver.Valuer. Every value, including NaN, is written as
// its numeric text form.
func (ns NumericStr) Value() (driver.Value, error) {
	return ns.String(), nil
}

// Scan implements sql.Scanner. NULL leaves the receiver invalid and holding
// NaN. A value that is NaN, out of range or too precise to hold exactly is an
// error. On error the receiver is left unchanged.
func (nv *NullNumericVal) Scan(value any) error {
	if value == nil {
		nv.Numeric, nv.Valid = n256.NaN(), false
		return nil
	}
	num, err := scanNumeric(value, "NullNumericVal", true)
	if err != nil {
		return err
	}
	nv.Numeric, nv.Valid = num, true
	return nil
}

// Value implements driver.Valuer. An invalid value is written as NULL. It
// returns ErrIsUnderOverNaN if a valid number is NaN, has overflowed or is
// inexact.
func (nv NullNumericVal) Value() (driver.Value, error) {
	switch {
	case !nv.Valid:
		return nil, nil //nolint:nilnil // a nil driver.Value with no error is how database/sql spells NULL
	case nv.IsUnderOverNaN():
		return nil, ErrIsUnderOverNaN
	}
	return nv.Numeric.String(), nil
}

// Scan implements sql.Scanner. NULL leaves the receiver invalid and holding
// NaN. On error the receiver is left unchanged.
func (ns *NullNumericStr) Scan(value any) error {
	if value == nil {
		ns.Numeric, ns.Valid = n256.NaN(), false
		return nil
	}
	num, err := scanNumeric(value, "NullNumericStr", false)
	if err != nil {
		return err
	}
	ns.Numeric, ns.Valid = num, true
	return nil
}

// Value implements driver.Valuer. An invalid value is written as NULL and
// everything else as its numeric text form.
func (ns NullNumericStr) Value() (driver.Value, error) {
	if !ns.Valid {
		return nil, nil //nolint:nilnil // a nil driver.Value with no error is how database/sql spells NULL
	}
	return ns.Numeric.String(), nil
}

// String returns the numeric text form, or "null" if the value is invalid.
func (nv NullNumericVal) String() string {
	if !nv.Valid {
		return "null"
	}
	return nv.Numeric.String()
}

// String returns the numeric text form, or "null" if the value is invalid.
func (ns NullNumericStr) String() string {
	if !ns.Valid {
		return "null"
	}
	return ns.Numeric.String()
}

// Format implements fmt.Formatter. An invalid value prints as "null" under
// every verb; otherwise the number is formatted as it would be on its own.
func (nv NullNumericVal) Format(f fmt.State, verb rune) {
	if !nv.Valid {
		_, _ = io.WriteString(f, "null")
		return
	}
	nv.Numeric.Format(f, verb)
}

// Format implements fmt.Formatter. An invalid value prints as "null" under
// every verb; otherwise the number is formatted as it would be on its own.
func (ns NullNumericStr) Format(f fmt.State, verb rune) {
	if !ns.Valid {
		_, _ = io.WriteString(f, "null")
		return
	}
	ns.Numeric.Format(f, verb)
}

// MarshalJSONTo implements json.MarshalerTo of encoding/json/v2, which
// encoding/json also prefers to MarshalJSON. An invalid value is JSON null.
// It does not allocate.
func (nv NullNumericVal) MarshalJSONTo(enc *jsontext.Encoder) error {
	if !nv.Valid {
		return enc.WriteToken(jsontext.Null)
	}
	return nv.Numeric.MarshalJSONTo(enc)
}

// MarshalJSON implements json.Marshaler. An invalid value is JSON null.
func (nv NullNumericVal) MarshalJSON() ([]byte, error) {
	if !nv.Valid {
		return []byte("null"), nil
	}
	return nv.Numeric.MarshalJSON()
}

// UnmarshalJSON implements json.Unmarshaler. JSON null leaves the receiver
// invalid and holding NaN. Anything else is read as the number is, and is
// valid even if it is NaN, overflowed or inexact: Value then refuses to store
// it, which a NULL would not.
func (nv *NullNumericVal) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		nv.Numeric, nv.Valid = n256.NaN(), false
		return nil
	}
	if err := nv.Numeric.UnmarshalJSON(data); err != nil {
		return err
	}
	nv.Valid = true
	return nil
}

// MarshalJSONTo implements json.MarshalerTo of encoding/json/v2, which
// encoding/json also prefers to MarshalJSON. An invalid value is JSON null.
// It does not allocate.
func (ns NullNumericStr) MarshalJSONTo(enc *jsontext.Encoder) error {
	if !ns.Valid {
		return enc.WriteToken(jsontext.Null)
	}
	return ns.Numeric.MarshalJSONTo(enc)
}

// MarshalJSON implements json.Marshaler. An invalid value is JSON null.
func (ns NullNumericStr) MarshalJSON() ([]byte, error) {
	if !ns.Valid {
		return []byte("null"), nil
	}
	return ns.Numeric.MarshalJSON()
}

// UnmarshalJSON implements json.Unmarshaler. JSON null leaves the receiver
// invalid.
func (ns *NullNumericStr) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		ns.Numeric, ns.Valid = n256.NaN(), false
		return nil
	}
	if err := ns.Numeric.UnmarshalJSON(data); err != nil {
		return err
	}
	ns.Valid = true
	return nil
}

// The text and binary forms of the nullable types. An invalid value is empty
// text, and a single zero byte in binary; anything else is the number's own
// form. Without these the methods of the embedded number would be used, which
// know nothing of Valid, and a value decoded from text, XML or gob would stay
// invalid and be stored as NULL.

// MarshalText implements encoding.TextMarshaler. An invalid value is empty.
func (nv NullNumericVal) MarshalText() ([]byte, error) {
	return nv.AppendText(nil)
}

// AppendText implements encoding.TextAppender. An invalid value appends
// nothing.
func (nv NullNumericVal) AppendText(b []byte) ([]byte, error) {
	if !nv.Valid {
		return b, nil
	}
	return nv.Numeric.AppendText(b)
}

// UnmarshalText implements encoding.TextUnmarshaler. Empty text leaves the
// receiver invalid and holding NaN. On error the receiver is left unchanged.
func (nv *NullNumericVal) UnmarshalText(text []byte) error {
	if len(text) == 0 {
		nv.Numeric, nv.Valid = n256.NaN(), false
		return nil
	}
	if err := nv.Numeric.UnmarshalText(text); err != nil {
		return err
	}
	nv.Valid = true
	return nil
}

// MarshalBinary implements encoding.BinaryMarshaler. An invalid value is a
// single zero byte.
func (nv NullNumericVal) MarshalBinary() ([]byte, error) {
	return nv.AppendBinary(nil)
}

// AppendBinary implements encoding.BinaryAppender.
func (nv NullNumericVal) AppendBinary(b []byte) ([]byte, error) {
	if !nv.Valid {
		return append(b, nullBinary), nil
	}
	return nv.Numeric.AppendBinary(b)
}

// UnmarshalBinary implements encoding.BinaryUnmarshaler. On error the
// receiver is left unchanged.
func (nv *NullNumericVal) UnmarshalBinary(data []byte) error {
	if len(data) == 1 && data[0] == nullBinary {
		nv.Numeric, nv.Valid = n256.NaN(), false
		return nil
	}
	if err := nv.Numeric.UnmarshalBinary(data); err != nil {
		return err
	}
	nv.Valid = true
	return nil
}

// MarshalText implements encoding.TextMarshaler. An invalid value is empty.
func (ns NullNumericStr) MarshalText() ([]byte, error) {
	return ns.AppendText(nil)
}

// AppendText implements encoding.TextAppender. An invalid value appends
// nothing.
func (ns NullNumericStr) AppendText(b []byte) ([]byte, error) {
	if !ns.Valid {
		return b, nil
	}
	return ns.Numeric.AppendText(b)
}

// UnmarshalText implements encoding.TextUnmarshaler. Empty text leaves the
// receiver invalid and holding NaN. On error the receiver is left unchanged.
func (ns *NullNumericStr) UnmarshalText(text []byte) error {
	if len(text) == 0 {
		ns.Numeric, ns.Valid = n256.NaN(), false
		return nil
	}
	if err := ns.Numeric.UnmarshalText(text); err != nil {
		return err
	}
	ns.Valid = true
	return nil
}

// MarshalBinary implements encoding.BinaryMarshaler. An invalid value is a
// single zero byte.
func (ns NullNumericStr) MarshalBinary() ([]byte, error) {
	return ns.AppendBinary(nil)
}

// AppendBinary implements encoding.BinaryAppender.
func (ns NullNumericStr) AppendBinary(b []byte) ([]byte, error) {
	if !ns.Valid {
		return append(b, nullBinary), nil
	}
	return ns.Numeric.AppendBinary(b)
}

// UnmarshalBinary implements encoding.BinaryUnmarshaler. On error the
// receiver is left unchanged.
func (ns *NullNumericStr) UnmarshalBinary(data []byte) error {
	if len(data) == 1 && data[0] == nullBinary {
		ns.Numeric, ns.Valid = n256.NaN(), false
		return nil
	}
	if err := ns.Numeric.UnmarshalBinary(data); err != nil {
		return err
	}
	ns.Valid = true
	return nil
}

// OrNull returns nv as a nullable value that is NULL if the number cannot be
// stored in a numeric column: NaN, an overflow or an inexact value. It is the
// choice, made where a value is written, to store NULL for such a number
// where Value alone would return ErrIsUnderOverNaN:
//
//	db.Exec("UPDATE t SET price = ?", price.OrNull())
func (nv NumericVal) OrNull() NullNumericVal {
	if nv.IsUnderOverNaN() {
		return NullNumericVal{Numeric: n256.NaN()}
	}
	return NullNumericVal{Numeric: nv.Numeric, Valid: true}
}

// OrNull returns nv, made NULL if it is valid but holds a number that cannot
// be stored in a numeric column: NaN, an overflow or an inexact value. It is
// the choice, made where a value is written, to store NULL for such a number
// where Value alone would return ErrIsUnderOverNaN:
//
//	db.Exec("UPDATE t SET price = ?", price.OrNull())
func (nv NullNumericVal) OrNull() NullNumericVal {
	if !nv.Valid || nv.IsUnderOverNaN() {
		return NullNumericVal{Numeric: n256.NaN()}
	}
	return nv
}
