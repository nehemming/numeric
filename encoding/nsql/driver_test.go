package nsql_test

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nehemming/numeric"
)

// The other tests in this package call Scan and Value directly. These go
// through database/sql, as a program does: Exec converts its arguments with
// the adapters' Value methods and Rows.Scan hands column values to their Scan
// methods. The database is memDriver, a driver in a few lines that keeps
// whatever driver values it is sent and returns them unchanged, so each test
// decides what a column delivers: text, bytes, an integer, a float or NULL.

// memDriver is a database/sql driver holding named values in memory.
// "put <key>" with one argument stores it and "get <key>" returns it as a
// one-column row.
type memDriver struct {
	mu   sync.Mutex
	vals map[string]driver.Value
}

type memConn struct{ d *memDriver }

type memStmt struct {
	d       *memDriver
	op, key string
}

type memRows struct {
	val  driver.Value
	done bool
}

var errMemSyntax = errors.New("memdriver: want \"put <key>\" or \"get <key>\"")

func (d *memDriver) Open(string) (driver.Conn, error) { return memConn{d}, nil }

func (c memConn) Prepare(query string) (driver.Stmt, error) {
	op, key, ok := strings.Cut(query, " ")
	if !ok || (op != "put" && op != "get") {
		return nil, errMemSyntax
	}
	return memStmt{c.d, op, key}, nil
}

func (memConn) Close() error              { return nil }
func (memConn) Begin() (driver.Tx, error) { return nil, driver.ErrSkip }

func (memStmt) Close() error { return nil }

func (s memStmt) NumInput() int {
	if s.op == "put" {
		return 1
	}
	return 0
}

func (s memStmt) Exec(args []driver.Value) (driver.Result, error) {
	if s.op != "put" {
		return nil, errMemSyntax
	}
	s.d.mu.Lock()
	defer s.d.mu.Unlock()
	s.d.vals[s.key] = args[0]
	return driver.RowsAffected(1), nil
}

func (s memStmt) Query([]driver.Value) (driver.Rows, error) {
	if s.op != "get" {
		return nil, errMemSyntax
	}
	s.d.mu.Lock()
	defer s.d.mu.Unlock()
	val, ok := s.d.vals[s.key]
	return &memRows{val: val, done: !ok}, nil
}

func (*memRows) Columns() []string { return []string{"v"} }
func (*memRows) Close() error      { return nil }

func (r *memRows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}
	dest[0], r.done = r.val, true
	return nil
}

var (
	memOnce sync.Once
	mem     = &memDriver{vals: map[string]driver.Value{}}
)

func openMem(t *testing.T) *sql.DB {
	t.Helper()
	memOnce.Do(func() { sql.Register("numeric-mem", mem) })
	db, err := sql.Open("numeric-mem", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// adapter is what the eight types have in common, seen from a program.
type adapter interface {
	driver.Valuer
	fmt.Stringer
}

// roundTrip writes in through Exec and reads the column back into a new T
// through Scan.
func roundTrip[T adapter, P interface {
	*T
	sql.Scanner
}](db *sql.DB, key string, in T,
) (T, error) {
	var back T
	if _, err := db.Exec("put "+key, in); err != nil {
		return back, fmt.Errorf("exec: %w", err)
	}
	if err := db.QueryRow("get " + key).Scan(P(&back)); err != nil {
		return back, fmt.Errorf("scan: %w", err)
	}
	return back, nil
}

// scanAs stores a raw driver value, as a column of that kind would deliver
// it, and scans it into a new T.
func scanAs[T adapter, P interface {
	*T
	sql.Scanner
}](db *sql.DB, key string, raw any,
) (T, error) {
	var back T
	if _, err := db.Exec("put "+key, raw); err != nil {
		return back, fmt.Errorf("exec: %w", err)
	}
	err := db.QueryRow("get " + key).Scan(P(&back))
	return back, err
}

// Plain numbers survive a round trip through every adapter, at the limits of
// each type as well as in the middle.
func TestDatabaseRoundTripExact(t *testing.T) {
	db := openMem(t)
	common := []string{
		"0", "1", "-1", "12345.6789", "-0.000000000000000000000000000000000001",
		"999999999999999999.999999999999999999999999999999999999",
		"-999999999999999999.999999999999999999999999999999999999",
	}
	wideOnly := []string{
		wide, "-" + wide,
		"999999999999999999999999999999999999.999999999999999999999999999999999999",
	}
	for _, in := range append(common, wideOnly...) {
		n := numeric.MustFromString(in)
		check := func(name string, got fmt.Stringer, err error) {
			t.Helper()
			if err != nil || got.String() != n.String() {
				t.Errorf("%s(%s) came back as %v, error %v", name, in, got, err)
			}
		}
		got1, err := roundTrip(db, "k", NumericVal{Numeric: n})
		check("NumericVal", got1, err)
		got2, err := roundTrip(db, "k", NumericStr{Numeric: n})
		check("NumericStr", got2, err)
		got3, err := roundTrip(db, "k", NullNumericVal{Numeric: n, Valid: true})
		check("NullNumericVal", got3, err)
		if !got3.Valid {
			t.Errorf("NullNumericVal(%s) came back invalid", in)
		}
		got4, err := roundTrip(db, "k", NullNumericStr{Numeric: n, Valid: true})
		check("NullNumericStr", got4, err)
		if !got4.Valid {
			t.Errorf("NullNumericStr(%s) came back invalid", in)
		}
	}
	for _, in := range common {
		n := numeric.N192MustFromString(in)
		check := func(name string, got fmt.Stringer, err error) {
			t.Helper()
			if err != nil || got.String() != n.String() {
				t.Errorf("%s(%s) came back as %v, error %v", name, in, got, err)
			}
		}
		got1, err := roundTrip(db, "k", Numeric24Val{Numeric: n})
		check("Numeric24Val", got1, err)
		got2, err := roundTrip(db, "k", Numeric24Str{Numeric: n})
		check("Numeric24Str", got2, err)
		got3, err := roundTrip(db, "k", NullNumeric24Val{Numeric: n, Valid: true})
		check("NullNumeric24Val", got3, err)
		got4, err := roundTrip(db, "k", NullNumeric24Str{Numeric: n, Valid: true})
		check("NullNumeric24Str", got4, err)
		if !got3.Valid || !got4.Valid {
			t.Errorf("a nullable Numeric24 adapter (%s) came back invalid", in)
		}
	}
}

// A value that is not a plain number cannot go into a numeric column: Exec
// fails and nothing is stored. The text adapters carry it through intact.
func TestDatabaseMarkedValues(t *testing.T) {
	db := openMem(t)
	one, three := numeric.FromInt(1), numeric.FromInt(3)
	big := numeric.MustFromString("1e30")
	marked := map[string]numeric.Numeric{
		"NaN":               numeric.NaN(),
		"inexact":           one.Div(three),
		"overflow":          big.Mul(big),
		"negative overflow": big.Mul(big).Neg(),
	}
	for name, n := range marked {
		if n.IsExact() {
			t.Fatalf("%s: %v is an exact number; the test is wrong", name, n)
		}
		if _, err := db.Exec("put marked", NumericVal{Numeric: n}); !errors.Is(err, ErrIsUnderOverNaN) {
			t.Errorf("Exec(NumericVal %s): error %v, want ErrIsUnderOverNaN", name, err)
		}
		if _, err := db.Exec("put marked", NullNumericVal{Numeric: n, Valid: true}); !errors.Is(err, ErrIsUnderOverNaN) {
			t.Errorf("Exec(NullNumericVal %s): error %v, want ErrIsUnderOverNaN", name, err)
		}
		if err := db.QueryRow("get marked").Scan(new(NumericStr)); !errors.Is(err, sql.ErrNoRows) {
			t.Errorf("%s: a refused value was stored (error %v)", name, err)
		}

		got, err := roundTrip(db, "k", NumericStr{Numeric: n})
		if err != nil || got.String() != n.String() {
			t.Errorf("NumericStr(%s) came back as %v, error %v", name, got, err)
		}
		gotNull, err := roundTrip(db, "k", NullNumericStr{Numeric: n, Valid: true})
		if err != nil || gotNull.String() != n.String() || !gotNull.Valid {
			t.Errorf("NullNumericStr(%s) came back as %v, error %v", name, gotNull, err)
		}

		// The same text arriving in a numeric column is refused on the way
		// in, and the receiver keeps what it held.
		keep := NumericVal{Numeric: numeric.FromInt(7)}
		if _, err := db.Exec("put k", n.String()); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow("get k").Scan(&keep); err == nil || keep.String() != "7" {
			t.Errorf("Scan(%s) into NumericVal: error %v, receiver %v", name, err, keep)
		}
	}

	// The compact type follows the same rules through all four adapters.
	big24 := numeric.N192MustFromString("1e10")
	for name, n := range map[string]numeric.N192{
		"NaN":      numeric.N192NaN(),
		"inexact":  numeric.N192FromInt(1).Div(numeric.N192FromInt(3)),
		"overflow": big24.Mul(big24),
	} {
		if n.IsExact() {
			t.Fatalf("%s: %v is an exact number; the test is wrong", name, n)
		}
		if _, err := db.Exec("put k", Numeric24Val{Numeric: n}); !errors.Is(err, ErrIsUnderOverNaN) {
			t.Errorf("Exec(Numeric24Val %s): error %v, want ErrIsUnderOverNaN", name, err)
		}
		if _, err := db.Exec("put k", NullNumeric24Val{Numeric: n, Valid: true}); !errors.Is(err, ErrIsUnderOverNaN) {
			t.Errorf("Exec(NullNumeric24Val %s): error %v, want ErrIsUnderOverNaN", name, err)
		}
		if got, err := roundTrip(db, "k", Numeric24Str{Numeric: n}); err != nil || got.String() != n.String() {
			t.Errorf("Numeric24Str(%s) came back as %v, error %v", name, got, err)
		}
		got, err := roundTrip(db, "k", NullNumeric24Str{Numeric: n, Valid: true})
		if err != nil || got.String() != n.String() || !got.Valid {
			t.Errorf("NullNumeric24Str(%s) came back as %v, error %v", name, got, err)
		}
		keep := NullNumeric24Val{Numeric: numeric.N192FromInt(7), Valid: true}
		if err := db.QueryRow("get k").Scan(&keep); err == nil || keep.String() != "7" {
			t.Errorf("Scan(%s) into NullNumeric24Val: error %v, receiver %v", name, err, keep)
		}
	}
}

// SQL NULL: written by an invalid nullable value and by nothing else, read
// back as invalid, as NaN by the text adapter, and refused by NumericVal.
func TestDatabaseNull(t *testing.T) {
	db := openMem(t)

	gotVal, err := roundTrip(db, "k", NullNumericVal{})
	if err != nil || gotVal.Valid || !gotVal.IsNaN() {
		t.Errorf("NullNumericVal{} came back as %v valid %v, error %v", gotVal, gotVal.Valid, err)
	}
	mem.mu.Lock()
	stored := mem.vals["k"]
	mem.mu.Unlock()
	if stored != nil {
		t.Errorf("an invalid NullNumericVal was stored as %#v, want NULL", stored)
	}
	gotStr, err := roundTrip(db, "k", NullNumericStr{})
	if err != nil || gotStr.Valid {
		t.Errorf("NullNumericStr{} came back as %v valid %v, error %v", gotStr, gotStr.Valid, err)
	}
	got24, err := roundTrip(db, "k", NullNumeric24Val{})
	if err != nil || got24.Valid {
		t.Errorf("NullNumeric24Val{} came back valid %v, error %v", got24.Valid, err)
	}

	// A valid zero is not NULL.
	zero, err := roundTrip(db, "k", NullNumericVal{Valid: true})
	if err != nil || !zero.Valid || zero.String() != "0" {
		t.Errorf("a valid zero came back as %v valid %v, error %v", zero, zero.Valid, err)
	}

	// NULL in the column, read by the adapters that are not nullable.
	keep := NumericVal{Numeric: numeric.FromInt(7)}
	if _, err := db.Exec("put k", nil); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("get k").Scan(&keep); err == nil || keep.String() != "7" {
		t.Errorf("Scan(NULL) into NumericVal: error %v, receiver %v", err, keep)
	}
	text, err := scanAs[NumericStr](db, "k", nil)
	if err != nil || !text.IsNaN() {
		t.Errorf("Scan(NULL) into NumericStr: %v, error %v, want NaN", text, err)
	}
}

// What a driver may deliver for a numeric column: text, bytes, an integer or
// a float. Anything else is an error that says so.
func TestDatabaseColumnKinds(t *testing.T) {
	db := openMem(t)
	for _, tc := range []struct {
		raw  any
		want string
	}{
		{"42.5", "42.5"},
		{[]byte("42.5"), "42.5"},
		{[]byte("-0.000000000000000001"), "-0.000000000000000001"},
		{int64(42), "42"},
		{int64(-9223372036854775808), "-9223372036854775808"},
		{float64(42.5), "42.5"},
		{float64(0.1), "0.1"},
		{" 42.5 ", "42.5"}, // surrounding space is ignored, as a CHAR column pads with it
		{"12,5", ""},       // not a number
		{"", ""},           // empty text is not a number in a numeric column
		{true, ""},         // a boolean column
		{time.Time{}, ""},  // a timestamp column
	} {
		got, err := scanAs[NumericVal](db, "k", tc.raw)
		switch {
		case tc.want == "" && err == nil:
			t.Errorf("Scan(%#v) into NumericVal gave %v, want an error", tc.raw, got)
		case tc.want != "" && (err != nil || got.String() != tc.want):
			t.Errorf("Scan(%#v) into NumericVal gave %v, error %v, want %s", tc.raw, got, err, tc.want)
		}
		got24, err := scanAs[Numeric24Val](db, "k", tc.raw)
		switch {
		case tc.want == "-9223372036854775808":
			// Beyond the 18 whole digits of the compact type.
			if err == nil {
				t.Errorf("Scan(%#v) into Numeric24Val gave %v, want an error", tc.raw, got24)
			}
		case tc.want == "" && err == nil:
			t.Errorf("Scan(%#v) into Numeric24Val gave %v, want an error", tc.raw, got24)
		case tc.want != "" && (err != nil || got24.String() != tc.want):
			t.Errorf("Scan(%#v) into Numeric24Val gave %v, error %v, want %s", tc.raw, got24, err, tc.want)
		}
	}
	if _, err := scanAs[NumericVal](db, "k", true); !errors.Is(err, ErrCannotCoerceScannedType) {
		t.Errorf("Scan(true): error %v, want ErrCannotCoerceScannedType", err)
	}
}

// A driver may reuse the bytes it hands to Scan once Scan returns, so the
// adapters must not keep them.
func TestDatabaseBytesNotRetained(t *testing.T) {
	db := openMem(t)
	raw := []byte("12345.6789")
	got, err := scanAs[NumericVal](db, "k", raw)
	if err != nil {
		t.Fatal(err)
	}
	mem.mu.Lock()
	if stored, ok := mem.vals["k"].([]byte); ok {
		for i := range stored {
			stored[i] = '9'
		}
	}
	mem.mu.Unlock()
	for i := range raw {
		raw[i] = '9'
	}
	if got.String() != "12345.6789" {
		t.Errorf("the scanned value changed to %v when the driver's bytes were reused", got)
	}
}

// Many goroutines using the adapters through one pool: the adapters hold no
// shared state, which the race detector confirms here.
func TestDatabaseConcurrentUse(t *testing.T) {
	db := openMem(t)
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Go(func() {
			key := fmt.Sprintf("g%d", g)
			for i := range 200 {
				n := numeric.FromInt(int64(g*1000 + i)).Div(numeric.FromInt(8))
				got, err := roundTrip(db, key, NumericVal{Numeric: n})
				if err != nil || got.String() != n.String() {
					t.Errorf("goroutine %d: %v came back as %v, error %v", g, n, got, err)
					return
				}
			}
		})
	}
	wg.Wait()
}
