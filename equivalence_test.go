package numeric_test

import (
	"database/sql/driver"
	"encoding"
	"encoding/json"
	"encoding/json/jsontext"
	"fmt"
	"testing"

	"github.com/nehemming/numeric/encoding/nsql/sqli128"
	"github.com/nehemming/numeric/encoding/nsql/sqli256"
	"github.com/nehemming/numeric/encoding/nsql/sqln128"
	"github.com/nehemming/numeric/encoding/nsql/sqln192"
	"github.com/nehemming/numeric/encoding/nsql/sqln256"
	"github.com/nehemming/numeric/encoding/nsql/sqln384"
	"github.com/nehemming/numeric/encoding/nsql/sqln512"
	"github.com/nehemming/numeric/encoding/nsql/sqlu128"
	"github.com/nehemming/numeric/encoding/nsql/sqlu256"
	"github.com/nehemming/numeric/i128"
	"github.com/nehemming/numeric/i256"
	"github.com/nehemming/numeric/n128"
	"github.com/nehemming/numeric/n192"
	"github.com/nehemming/numeric/n256"
	"github.com/nehemming/numeric/n384"
	"github.com/nehemming/numeric/n512"
	"github.com/nehemming/numeric/u128"
	"github.com/nehemming/numeric/u256"
)

// Every numeric type offers the same methods for text, JSON and binary forms,
// and the same string and format methods. This test fails if a type loses one,
// so the types stay functionally equivalent. The database adapters are checked
// too: each type has a nsql package, and each of those has a Scan and a Value.

// checkMethods reports any method the type is missing. Pointer methods are
// looked for on the pointer, value methods on the value.
func checkMethods(t *testing.T, name string, value any, ptr any) {
	t.Helper()
	if _, ok := value.(fmt.Stringer); !ok {
		t.Errorf("%s: no String", name)
	}
	if _, ok := value.(fmt.Formatter); !ok {
		t.Errorf("%s: no Format", name)
	}
	if _, ok := value.(encoding.TextMarshaler); !ok {
		t.Errorf("%s: no MarshalText", name)
	}
	if _, ok := value.(encoding.TextAppender); !ok {
		t.Errorf("%s: no AppendText", name)
	}
	if _, ok := ptr.(encoding.TextUnmarshaler); !ok {
		t.Errorf("%s: no UnmarshalText", name)
	}
	if _, ok := value.(encoding.BinaryMarshaler); !ok {
		t.Errorf("%s: no MarshalBinary", name)
	}
	if _, ok := value.(encoding.BinaryAppender); !ok {
		t.Errorf("%s: no AppendBinary", name)
	}
	if _, ok := ptr.(encoding.BinaryUnmarshaler); !ok {
		t.Errorf("%s: no UnmarshalBinary", name)
	}
	if _, ok := value.(json.Marshaler); !ok {
		t.Errorf("%s: no MarshalJSON", name)
	}
	if _, ok := ptr.(json.Unmarshaler); !ok {
		t.Errorf("%s: no UnmarshalJSON", name)
	}
	if _, ok := value.(interface {
		MarshalJSONTo(*jsontext.Encoder) error
	}); !ok {
		t.Errorf("%s: no MarshalJSONTo", name)
	}
}

func TestEveryTypeHasTheSameMethods(t *testing.T) {
	checkMethods(t, "n128", n128.Numeric{}, &n128.Numeric{})
	checkMethods(t, "n192", n192.Numeric{}, &n192.Numeric{})
	checkMethods(t, "n256", n256.Numeric{}, &n256.Numeric{})
	checkMethods(t, "n384", n384.Numeric{}, &n384.Numeric{})
	checkMethods(t, "n512", n512.Numeric{}, &n512.Numeric{})
	checkMethods(t, "i128", i128.Int{}, &i128.Int{})
	checkMethods(t, "u128", u128.UInt{}, &u128.UInt{})
	checkMethods(t, "i256", i256.Int{}, &i256.Int{})
	checkMethods(t, "u256", u256.UInt{}, &u256.UInt{})
}

// The database adapters for each type, as values and as pointers.
func TestEveryTypeHasADatabaseAdapter(t *testing.T) {
	scanner := func(name string, ptr any) {
		t.Helper()
		if _, ok := ptr.(interface{ Scan(any) error }); !ok {
			t.Errorf("%s: no Scan", name)
		}
	}
	valuer := func(name string, value any) {
		t.Helper()
		if _, ok := value.(interface{ Value() (driver.Value, error) }); !ok {
			t.Errorf("%s: no Value", name)
		}
	}
	scanner("sqln128", &sqln128.NullNumericVal{})
	valuer("sqln128", sqln128.NullNumericVal{})
	scanner("sqln192", &sqln192.NullNumericVal{})
	valuer("sqln192", sqln192.NullNumericVal{})
	scanner("sqln256", &sqln256.NullNumericVal{})
	valuer("sqln256", sqln256.NullNumericVal{})
	scanner("sqln384", &sqln384.NullNumericVal{})
	valuer("sqln384", sqln384.NullNumericVal{})
	scanner("sqln512", &sqln512.NullNumericVal{})
	valuer("sqln512", sqln512.NullNumericVal{})
	scanner("sqli128", &sqli128.NullIntVal{})
	valuer("sqli128", sqli128.NullIntVal{})
	scanner("sqlu128", &sqlu128.NullUIntVal{})
	valuer("sqlu128", sqlu128.NullUIntVal{})
	scanner("sqli256", &sqli256.NullIntVal{})
	valuer("sqli256", sqli256.NullIntVal{})
	scanner("sqlu256", &sqlu256.NullUIntVal{})
	valuer("sqlu256", sqlu256.NullUIntVal{})
}
