package nsql_test

import (
	"github.com/nehemming/numeric/encoding/nsql"
	"github.com/nehemming/numeric/encoding/nsql/sqln192"
	"github.com/nehemming/numeric/encoding/nsql/sqln256"
)

// The adapters of each numeric type are a package of their own, and every
// package has the same names. These tests cover them all in one place, so
// each gets a name that says which type it is for.
type (
	NumericVal     = sqln256.NumericVal
	NumericStr     = sqln256.NumericStr
	NullNumericVal = sqln256.NullNumericVal
	NullNumericStr = sqln256.NullNumericStr

	Numeric24Val     = sqln192.NumericVal
	Numeric24Str     = sqln192.NumericStr
	NullNumeric24Val = sqln192.NullNumericVal
	NullNumeric24Str = sqln192.NullNumericStr
)

const (
	ErrCannotCoerceScannedType = nsql.ErrCannotCoerceScannedType
	ErrIsUnderOverNaN          = nsql.ErrIsUnderOverNaN
)
