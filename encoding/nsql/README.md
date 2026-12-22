# Numeric for database/sql

Use the adapter for your [Numeric type](../../README.md#choosing-a-type) to read and write values with Go's `database/sql`. Each adapter implements `sql.Scanner` and `driver.Valuer`. The embedded number has the same type whether you imported its own package or the top-level `numeric` package.

## Read and write a price

For an N128 price in a `NOT NULL DECIMAL` column, scan into `*sqln128.NumericVal` and pass `sqln128.NumericVal` to `Exec`. These examples use PostgreSQL placeholders.

```go
import (
    "database/sql"

    "github.com/nehemming/numeric/encoding/nsql/sqln128"
    "github.com/nehemming/numeric/n128"
)

func readPrice(db *sql.DB, id int64) (n128.Numeric, error) {
    var price sqln128.NumericVal
    err := db.QueryRow("SELECT price FROM quotes WHERE id = $1", id).Scan(&price)
    return price.Numeric, err
}

func writePrice(db *sql.DB, id int64, price n128.Numeric) error {
    _, err := db.Exec("UPDATE quotes SET price = $1 WHERE id = $2",
        sqln128.NumericVal{Numeric: price}, id)
    return err
}
```

## Choose an adapter

Each package is under `github.com/nehemming/numeric/encoding/nsql/`.

| Number | Package | Required value | Nullable value |
|---|---|---|---|
| `n128.Numeric` | [`sqln128`](sqln128) | `NumericVal` | `NullNumericVal` |
| `n192.Numeric` | [`sqln192`](sqln192) | `NumericVal` | `NullNumericVal` |
| `n256.Numeric` | [`sqln256`](sqln256) | `NumericVal` | `NullNumericVal` |
| `n384.Numeric` | [`sqln384`](sqln384) | `NumericVal` | `NullNumericVal` |
| `n512.Numeric` | [`sqln512`](sqln512) | `NumericVal` | `NullNumericVal` |
| `i128.Int` | [`sqli128`](sqli128) | `IntVal` | `NullIntVal` |
| `u128.UInt` | [`sqlu128`](sqlu128) | `UIntVal` | `NullUIntVal` |
| `i256.Int` | [`sqli256`](sqli256) | `IntVal` | `NullIntVal` |
| `u256.UInt` | [`sqlu256`](sqlu256) | `UIntVal` | `NullUIntVal` |

**Decimal columns.** `NumericVal` and `NullNumericVal` require exact finite numbers when reading or writing a non-NULL value. Inexact results, overflow and NaN produce errors. Choose a database precision and scale that cover the values you plan to store. The adapter cannot detect rounding performed by the database after a write. Storing the entire N384 or N512 range requires a database that supports 108 or 144 digits of precision respectively, with scale 72.

**Text columns.** Each decimal adapter package also provides `NumericStr` and `NullNumericStr`. These preserve [marks](../../README.md#inexact-results-overflow-and-nan), overflow and NaN as text. `NumericStr` reads SQL `NULL` as NaN. Use `NullNumericStr` to distinguish the two.

**Integers.** The same integer adapters work with numeric or text columns. Scanning a fraction, an out-of-range integer or a floating-point value returns an error.

## Handle NULL explicitly

Nullable adapters embed a number and a `Valid` flag. Check `Valid` before using the number. A zero-value nullable adapter writes SQL `NULL`. Set `Valid: true` to store zero. Scanning `NULL` into a non-nullable `Val` adapter returns an error.

A valid `NullNumericVal` containing a marked decimal returns an error on write. If your schema uses `NULL` for an unavailable result, `OrNull()` makes that choice explicit.

```go
ratio := sqln128.NumericVal{Numeric: a.Div(b)}
_, err := db.Exec("UPDATE stats SET ratio = $1 WHERE id = $2", ratio.OrNull(), id)
return err
```

Here a division by zero **or a truncated quotient** becomes `NULL`. If a rounded quotient is acceptable, apply the required rounding policy before constructing the adapter.

## Driver values and errors

Adapters write non-NULL numbers as decimal strings. Prefer drivers that return decimal text or bytes so the source digits survive. Decimal adapters also accept `int64` and `float64`. A float may already have lost precision. Integer adapters accept `int64`, `uint64`, decimal strings and byte slices.

Use `errors.Is` with `nsql.ErrCannotCoerceScannedType` for an unsupported input type or `nsql.ErrIsUnderOverNaN` for a marked decimal rejected by a numeric adapter. Parsing and range errors can also come from the underlying number package.

## Storage

Nullable adapters store the flag alongside the number without a pointer. With eight-byte alignment they occupy 24 bytes for 128-bit values, 32 bytes for N192 and 40 bytes for 256-bit values. With four-byte alignment each size decreases by four bytes. The wide decimals always use four-byte alignment. Their nullable adapters occupy 52 bytes for N384 and 68 bytes for N512. See the [layout tests](sizes_test.go).

An invalid nullable value encodes as JSON `null` or empty text. Nullable decimals also encode an invalid value as a single zero byte in binary.
