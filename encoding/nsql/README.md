# nsql

`encoding/nsql` adapts the numeric types to `database/sql`. Each type of the module has an adapter package of its own, named after it, and the adapter packages have the same names inside as each other.

| Type | Adapter package | Types in it |
|---|---|---|
| `n256.Numeric` | `encoding/nsql/sqln256` | `NumericVal`, `NullNumericVal`, `NumericStr`, `NullNumericStr` |
| `n192.Numeric` | `encoding/nsql/sqln192` | the same four |
| `n128.Numeric` | `encoding/nsql/sqln128` | the same four |
| `i128.Int` | `encoding/nsql/sqli128` | `IntVal`, `NullIntVal` |
| `u128.UInt` | `encoding/nsql/sqlu128` | `UIntVal`, `NullUIntVal` |
| `i256.Int` | `encoding/nsql/sqli256` | `IntVal`, `NullIntVal` |
| `u256.UInt` | `encoding/nsql/sqlu256` | `UIntVal`, `NullUIntVal` |

```go
import "github.com/nehemming/numeric/encoding/nsql/sqln128"

var price sqln128.NumericVal
err := db.QueryRow(`SELECT price FROM quotes WHERE id = $1`, id).Scan(&price)

_, err = db.Exec(`UPDATE quotes SET price = $1 WHERE id = $2`, sqln128.NumericVal{Numeric: p}, id)
```

Each adapter embeds its number, so the number's methods are there on the adapter: `price.Mul(qty)` works, and `price.Numeric` is the plain value.

## The decimal adapters

| Adapter | Column | NULL | A value that is NaN, overflowed or inexact |
|---|---|---|---|
| `NumericVal` | `NUMERIC` or `DECIMAL`, `NOT NULL` | scanning NULL is an error | refused in both directions with `nsql.ErrIsUnderOverNaN` |
| `NullNumericVal` | `NUMERIC` or `DECIMAL`, nullable | `Valid` is false | refused: a valid number that cannot be stored is an error, never a silent NULL |
| `NumericStr` | text, `NOT NULL` | scans as NaN | stored as the library's own text, marks included, and read back as it was |
| `NullNumericStr` | text, nullable | `Valid` is false | stored as text |

A numeric column holds plain numbers only, so the `Val` adapters are strict. Reading is strict too: a column value that is out of range, or has more decimal places than the type holds, is an error and leaves the destination unchanged.

### NULL in place of an error

Where a result that cannot be stored should become NULL and not fail the statement, call `OrNull` at the point of use:

```go
_, err = db.Exec(`UPDATE stats SET ratio = $1 WHERE id = $2`, sqln128.NumericVal{Numeric: a.Div(b)}.OrNull(), id)
```

`OrNull` returns the nullable adapter: valid for a plain number, and NULL for NaN, an overflow or an inexact value. There is one adapter type for the column and the choice between an error and NULL is made per statement, so no second set of types is needed. To store an inexact value as its digits, take the mark off first with `AsExact`.

## The integer adapters

`IntVal` is for a `NOT NULL` column and `NullIntVal` for a nullable one. An integer is always a plain number, so there is nothing to refuse on the way out and no text-column form. Scanning accepts text and the driver's integers; a float is refused, because a column of floats does not hold these numbers faithfully. A number that does not fit the type is an error.

## How NULL is held

The nullable adapters hold the number and a `Valid` flag side by side, as `sql.NullInt64` does. There is no pointer, so a slice of them is one block of memory that the garbage collector does not have to scan.

| Adapter | Size on amd64 and arm64 |
|---|---|
| `sqln256.NullNumericVal`, `sqli256.NullIntVal`, `sqlu256.NullUIntVal` | 40 bytes: the 32-byte number, the flag, and padding to a word |
| `sqln192.NullNumericVal` | 32 bytes |
| `sqln128.NullNumericVal`, `sqli128.NullIntVal`, `sqlu128.NullUIntVal` | 24 bytes |

On a platform that aligns the number to four bytes the padding is four bytes shorter.

The layout of the number inside is that of its own type; see the README of [`n256`](../../n256), [`n192`](../../n192), [`n128`](../../n128), [`i128`](../../i128), [`u128`](../../u128), [`i256`](../../i256) or [`u256`](../../u256).

## What goes to the database

Values are sent as decimal text, which every driver accepts for a `NUMERIC` column and which loses no digits. They can be scanned from text, bytes and integers, and the decimal adapters also from floats. A float that arrives from a driver has already lost precision; prefer drivers and column types that deliver decimals as text.

The nullable adapters write an invalid value as JSON `null` and as empty text, and read each of those back as invalid. The nullable decimal adapters also have a binary form, in which an invalid value is a single zero byte.

## Errors

`nsql.ErrCannotCoerceScannedType` and `nsql.ErrIsUnderOverNaN` are constants in this package, shared by every adapter and matched with `errors.Is`. Each adapter package has them under the same names.
