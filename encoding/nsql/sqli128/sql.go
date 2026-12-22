// Package sqli128 adapts i128.Int to database/sql: two types that implement
// sql.Scanner and driver.Valuer, for a column that cannot be NULL and for one
// that can. Every integer type has such a package, with the same names.
//
// A value is written as its decimal text, which a NUMERIC or DECIMAL column
// and a text column both take, and no driver has to know the type. It is
// read from text, or from an integer the driver hands over. A float is
// refused, since a column of floats does not hold these numbers faithfully.
//
// An integer is always a plain number, so unlike the decimal adapters these
// have nothing to refuse on the way out and need no second form for text
// columns.
package sqli128

import (
	"database/sql/driver"
	"encoding/json/jsontext"
	"fmt"
	"io"

	"github.com/nehemming/numeric/encoding/nsql"
	"github.com/nehemming/numeric/i128"
)

// ErrCannotCoerceScannedType is returned when Scan is given a value of a type
// it cannot turn into a number.
const ErrCannotCoerceScannedType = nsql.ErrCannotCoerceScannedType

// nullBinary is the binary form of an invalid nullable value.
const nullBinary = 0

// IntVal is an i128.Int for a column that is NOT NULL. Scanning NULL into it
// is an error.
type IntVal struct {
	i128.Int
}

// NullIntVal is an i128.Int for a column that may be NULL. Valid is false
// for NULL, and the number is then zero. It holds no pointer.
type NullIntVal struct {
	i128.Int

	Valid bool
}

// scanInt converts a non-NULL value handed over by a database driver. A
// number that does not fit is an error. Byte slices are parsed in place and
// not retained, as Scan requires.
func scanInt(value any, into string) (i128.Int, error) {
	switch v := value.(type) {
	case int64:
		if x, ok := i128.FromInt64(v); ok {
			return x, nil
		}
		return i128.Int{}, fmt.Errorf("%w: scanned %d into %s", i128.ErrIntegerOutOfRange, v, into)
	case uint64:
		return i128.FromUint64(v), nil
	case []byte:
		return i128.FromBytes(v)
	case string:
		return i128.FromString(v)
	}
	return i128.Int{}, fmt.Errorf("%w: %T into %s", ErrCannotCoerceScannedType, value, into)
}

// Scan implements sql.Scanner. NULL is an error, and so is a value that is
// not a whole number or does not fit. On error the receiver is left
// unchanged.
func (iv *IntVal) Scan(value any) error {
	x, err := scanInt(value, "IntVal")
	if err != nil {
		return err
	}
	iv.Int = x
	return nil
}

// Value implements driver.Valuer. It returns the number in decimal.
func (iv IntVal) Value() (driver.Value, error) {
	return iv.String(), nil
}

// OrNull returns the value for a column that may be NULL. An integer is
// always a number, so the result is always valid; the method is here
// because the decimal adapters have it, where a value that is not a plain
// number is stored as NULL.
func (iv IntVal) OrNull() NullIntVal {
	return NullIntVal{Int: iv.Int, Valid: true}
}

// Scan implements sql.Scanner. NULL leaves the receiver invalid and zero. On
// error the receiver is left unchanged.
func (iv *NullIntVal) Scan(value any) error {
	if value == nil {
		iv.Int, iv.Valid = i128.Int{}, false
		return nil
	}
	x, err := scanInt(value, "NullIntVal")
	if err != nil {
		return err
	}
	iv.Int, iv.Valid = x, true
	return nil
}

// Value implements driver.Valuer. An invalid value is NULL.
func (iv NullIntVal) Value() (driver.Value, error) {
	if !iv.Valid {
		return nil, nil //nolint:nilnil // NULL is a nil value and no error
	}
	return iv.Int.String(), nil
}

// OrNull returns the value as it is. See IntVal.OrNull.
func (iv NullIntVal) OrNull() NullIntVal { return iv }

// String returns the number in decimal, or "null" if the value is invalid.
func (iv NullIntVal) String() string {
	if !iv.Valid {
		return "null"
	}
	return iv.Int.String()
}

// Format implements fmt.Formatter. An invalid value prints as "null" under
// every verb; otherwise the number is formatted as it would be on its own.
func (iv NullIntVal) Format(f fmt.State, verb rune) {
	if !iv.Valid {
		_, _ = io.WriteString(f, "null")
		return
	}
	iv.Int.Format(f, verb)
}

// MarshalJSONTo implements json.MarshalerTo of encoding/json/v2, which
// encoding/json also prefers to MarshalJSON. An invalid value is JSON null.
// Without this, the Int it embeds would supply its own method and write 0.
func (iv NullIntVal) MarshalJSONTo(enc *jsontext.Encoder) error {
	if !iv.Valid {
		return enc.WriteToken(jsontext.Null)
	}
	return iv.Int.MarshalJSONTo(enc)
}

// MarshalJSON implements json.Marshaler. An invalid value is JSON null.
func (iv NullIntVal) MarshalJSON() ([]byte, error) {
	if !iv.Valid {
		return []byte("null"), nil
	}
	return iv.Int.MarshalJSON()
}

// UnmarshalJSON implements json.Unmarshaler. JSON null leaves the receiver
// invalid and zero.
func (iv *NullIntVal) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		iv.Int, iv.Valid = i128.Int{}, false
		return nil
	}
	if err := iv.Int.UnmarshalJSON(data); err != nil {
		return err
	}
	iv.Valid = true
	return nil
}

// MarshalText implements encoding.TextMarshaler. An invalid value is empty
// text.
func (iv NullIntVal) MarshalText() ([]byte, error) {
	if !iv.Valid {
		return []byte{}, nil
	}
	return iv.Int.MarshalText()
}

// AppendText implements encoding.TextAppender. An invalid value appends
// nothing.
func (iv NullIntVal) AppendText(b []byte) ([]byte, error) {
	if !iv.Valid {
		return b, nil
	}
	return iv.Int.AppendText(b)
}

// MarshalBinary implements encoding.BinaryMarshaler. An invalid value is a
// single zero byte, which is not the length of any number.
func (iv NullIntVal) MarshalBinary() ([]byte, error) {
	return iv.AppendBinary(nil)
}

// AppendBinary implements encoding.BinaryAppender.
func (iv NullIntVal) AppendBinary(b []byte) ([]byte, error) {
	if !iv.Valid {
		return append(b, nullBinary), nil
	}
	return iv.Int.AppendBinary(b)
}

// UnmarshalBinary implements encoding.BinaryUnmarshaler. On error the
// receiver is left unchanged.
func (iv *NullIntVal) UnmarshalBinary(data []byte) error {
	if len(data) == 1 && data[0] == nullBinary {
		iv.Int, iv.Valid = i128.Int{}, false
		return nil
	}
	if err := iv.Int.UnmarshalBinary(data); err != nil {
		return err
	}
	iv.Valid = true
	return nil
}

// UnmarshalText implements encoding.TextUnmarshaler. Empty text leaves the
// receiver invalid and zero.
func (iv *NullIntVal) UnmarshalText(text []byte) error {
	if len(text) == 0 {
		iv.Int, iv.Valid = i128.Int{}, false
		return nil
	}
	if err := iv.Int.UnmarshalText(text); err != nil {
		return err
	}
	iv.Valid = true
	return nil
}
