package nsql_test

import (
	"testing"
	"unsafe"

	"github.com/nehemming/numeric/encoding/nsql/sqli128"
	"github.com/nehemming/numeric/encoding/nsql/sqli256"
	"github.com/nehemming/numeric/encoding/nsql/sqln128"
	"github.com/nehemming/numeric/encoding/nsql/sqln192"
	"github.com/nehemming/numeric/encoding/nsql/sqln256"
	"github.com/nehemming/numeric/encoding/nsql/sqln384"
	"github.com/nehemming/numeric/encoding/nsql/sqln512"
	"github.com/nehemming/numeric/encoding/nsql/sqlu128"
	"github.com/nehemming/numeric/encoding/nsql/sqlu256"
)

// A nullable adapter is its number and a flag, padded to the number's
// alignment, with no pointer: eight bytes more than the number where the
// number is 64-bit words on a 64-bit machine, which is what the README
// gives, and four where a word is aligned to four bytes.
func TestNullableSizes(t *testing.T) {
	for name, c := range map[string][3]uintptr{
		"sqln512.NullNumericVal": {unsafe.Sizeof(sqln512.NullNumericVal{}), unsafe.Sizeof(sqln512.NumericVal{}), unsafe.Alignof(sqln512.NumericVal{})},
		"sqln384.NullNumericVal": {unsafe.Sizeof(sqln384.NullNumericVal{}), unsafe.Sizeof(sqln384.NumericVal{}), unsafe.Alignof(sqln384.NumericVal{})},
		"sqln256.NullNumericVal": {unsafe.Sizeof(sqln256.NullNumericVal{}), unsafe.Sizeof(sqln256.NumericVal{}), unsafe.Alignof(sqln256.NumericVal{})},
		"sqln256.NullNumericStr": {unsafe.Sizeof(sqln256.NullNumericStr{}), unsafe.Sizeof(sqln256.NumericStr{}), unsafe.Alignof(sqln256.NumericStr{})},
		"sqln192.NullNumericVal": {unsafe.Sizeof(sqln192.NullNumericVal{}), unsafe.Sizeof(sqln192.NumericVal{}), unsafe.Alignof(sqln192.NumericVal{})},
		"sqln128.NullNumericVal": {unsafe.Sizeof(sqln128.NullNumericVal{}), unsafe.Sizeof(sqln128.NumericVal{}), unsafe.Alignof(sqln128.NumericVal{})},
		"sqli128.NullIntVal":     {unsafe.Sizeof(sqli128.NullIntVal{}), unsafe.Sizeof(sqli128.IntVal{}), unsafe.Alignof(sqli128.IntVal{})},
		"sqlu128.NullUIntVal":    {unsafe.Sizeof(sqlu128.NullUIntVal{}), unsafe.Sizeof(sqlu128.UIntVal{}), unsafe.Alignof(sqlu128.UIntVal{})},
		"sqli256.NullIntVal":     {unsafe.Sizeof(sqli256.NullIntVal{}), unsafe.Sizeof(sqli256.IntVal{}), unsafe.Alignof(sqli256.IntVal{})},
		"sqlu256.NullUIntVal":    {unsafe.Sizeof(sqlu256.NullUIntVal{}), unsafe.Sizeof(sqlu256.UIntVal{}), unsafe.Alignof(sqlu256.UIntVal{})},
	} {
		if c[0] != c[1]+c[2] {
			t.Errorf("%s is %d bytes, for a number of %d aligned to %d", name, c[0], c[1], c[2])
		}
	}
	if unsafe.Alignof(uint64(0)) == 8 && unsafe.Alignof(sqln256.NumericVal{}) == 8 {
		if a, b, c := unsafe.Sizeof(sqln256.NullNumericVal{}), unsafe.Sizeof(sqln192.NullNumericVal{}), unsafe.Sizeof(sqln128.NullNumericVal{}); a != 40 || b != 32 || c != 24 {
			t.Errorf("the nullable decimals are %d, %d and %d bytes; the README says 40, 32 and 24", a, b, c)
		}
	}
}
