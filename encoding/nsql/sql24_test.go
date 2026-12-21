package nsql_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/nehemming/numeric"
)

func TestNumeric24Val_ScanAndValue(t *testing.T) {
	var nv Numeric24Val

	tests := []struct {
		input   any
		wantErr error
		wantStr string
		wantNil bool
	}{
		{int64(42), nil, "42", false},
		{int64(1e18), numeric.ErrIntegerOutOfRange, "", true},
		{float64(3.14), nil, "3.14", false},
		{float64(1e18), numeric.ErrFloatOutOfRange, "", true},
		{[]byte("123.456"), nil, "123.456", false},
		{"789.01", nil, "789.01", false},
		{nil, ErrCannotCoerceScannedType, "", true},
		{true, ErrCannotCoerceScannedType, "", true},
		{float64(1e50), numeric.ErrFloatOutOfRange, "", true}, // overflow
		{float64(0), nil, "0", false},
		// A numeric column holds plain numbers: marked, out-of-range and
		// over-precise text is an error, as the same integer or float is.
		{"~789.01", ErrIsUnderOverNaN, "", true},
		{"1000000000000000000", ErrIsUnderOverNaN, "", true},
		{[]byte("0.1234567890123456789012345678901234567"), ErrIsUnderOverNaN, "", true},
		{"NaN", ErrIsUnderOverNaN, "", true},
		{"", ErrIsUnderOverNaN, "", true},
		{[]byte(nil), ErrIsUnderOverNaN, "", true},
		{[]byte("123!456"), numeric.ErrInvalidCharacter, "", true},
		{"123!456", numeric.ErrInvalidCharacter, "", true},
	}

	for i, tt := range tests {
		nv = Numeric24Val{} // reset
		err := nv.Scan(tt.input)
		if (tt.wantErr != nil && !errors.Is(err, tt.wantErr)) || (tt.wantErr == nil && err != nil) {
			t.Errorf("Test %d (%v) : Scan() error = %v, want %v", i, tt.input, err, tt.wantErr)
			continue
		}
		if tt.wantErr != nil {
			nv.Numeric = numeric.N192NaN()
		}

		val, valErr := nv.Value()
		if tt.wantErr != nil || tt.wantNil {
			if val != nil {
				t.Errorf("Test %d  (%v): expected nil value, got %v", i, tt.input, val)
			}
		} else {
			if valErr != nil {
				t.Errorf("Test %d: Value() error = %v", i, valErr)
			}
			if valStr, ok := val.(string); !ok || valStr != tt.wantStr {
				t.Errorf("Test %d: Value = %v, want %v", i, val, tt.wantStr)
			}
		}
	}
}

func TestNumeric24Str_ScanAndValue(t *testing.T) {
	var ns Numeric24Str

	tests := []struct {
		input   any
		wantStr string
		wantErr error
	}{
		{nil, "NaN", nil},
		{int64(42), "42", nil},
		{int64(1e18), "", numeric.ErrIntegerOutOfRange},
		{float64(3.14), "3.14", nil},
		{float64(1e18), "", numeric.ErrFloatOutOfRange},
		{[]byte("1.618"), "1.618", nil},
		{"2.718", "2.718", nil},
		{true, "", ErrCannotCoerceScannedType},
		{[]byte("123!456"), "", numeric.ErrInvalidCharacter},
		{"123!456", "", numeric.ErrInvalidCharacter},
	}

	for i, tt := range tests {
		ns = Numeric24Str{}
		err := ns.Scan(tt.input)
		if (tt.wantErr != nil && !errors.Is(err, tt.wantErr)) || (tt.wantErr == nil && err != nil) {
			t.Errorf("Test %d: Scan() error = %v, want %v", i, err, tt.wantErr)
			continue
		}

		if tt.wantErr != nil {
			ns.Numeric = numeric.N192NaN()
		}

		val, valErr := ns.Value()
		if tt.wantErr != nil {
			if val != "NaN" {
				t.Errorf("Test %d: expected nil, got %v", i, val)
			}
			continue
		}

		if valErr != nil {
			t.Errorf("Test %d: Value() error = %v", i, valErr)
		}
		if valStr, ok := val.(string); !ok || valStr != tt.wantStr {
			t.Errorf("Test %d: Value = %v, want %v", i, val, tt.wantStr)
		}
	}
}

func TestNullNumeric24Val_ScanAndValue(t *testing.T) {
	var nv NullNumeric24Val

	tests := []struct {
		input         any
		expectedError error
		wantStr       string
		valid         bool
	}{
		{nil, nil, "null", false},
		{int64(100), nil, "100", true},
		{int64(1e18), numeric.ErrIntegerOutOfRange, "null", false},
		{float64(100.1), nil, "100.1", true},
		{float64(1e50), numeric.ErrFloatOutOfRange, "null", false}, // overflow
		{[]byte("256"), nil, "256", true},
		{"-512", nil, "-512", true},
		// A value that cannot be held is an error, not a silent NULL.
		{"~512", ErrIsUnderOverNaN, "null", false},
		{"1000000000000000000", ErrIsUnderOverNaN, "null", false},
		{[]byte("0.1234567890123456789012345678901234567"), ErrIsUnderOverNaN, "null", false},
		{"NaN", ErrIsUnderOverNaN, "null", false},
		{"", ErrIsUnderOverNaN, "null", false},
		{true, ErrCannotCoerceScannedType, "null", false}, // invalid type
		{[]byte("123!456"), numeric.ErrInvalidCharacter, "null", false},
		{"123!456", numeric.ErrInvalidCharacter, "null", false},
	}

	for i, tt := range tests {
		nv = NullNumeric24Val{}
		err := nv.Scan(tt.input)
		if tt.expectedError != nil && !errors.Is(err, tt.expectedError) {
			t.Errorf("Test %d: Scan() error = %v, want %v", i, err, tt.expectedError)
			continue
		} else if tt.expectedError == nil && err != nil {
			t.Errorf("Test %d: unexpected error = %v", i, err)
		}

		if nv.Valid != tt.valid {
			t.Errorf("Test %d: Valid = %v, want %v", i, nv.Valid, tt.valid)
		}

		gotStr := nv.String()
		if gotStr != tt.wantStr {
			t.Errorf("Test %d: String() = %s, want %s", i, gotStr, tt.wantStr)
		}

		val, valErr := nv.Value()
		if tt.valid {
			if valErr != nil {
				t.Errorf("Test %d: unexpected error from Value(): %v", i, valErr)
			}
			if valStr, ok := val.(string); !ok || valStr != tt.wantStr {
				t.Errorf("Test %d: Value = %v, want %v", i, val, tt.wantStr)
			}
		} else if val != nil {
			t.Errorf("Test %d: expected nil value, got %v", i, val)
		}
	}
}

func TestNullNumeric24Str_ScanAndValue(t *testing.T) {
	var ns NullNumeric24Str

	tests := []struct {
		input         any
		expectedError error
		wantStr       string
		valid         bool
	}{
		{nil, nil, "null", false},
		{int64(1234), nil, "1234", true},
		{int64(1e18), numeric.ErrIntegerOutOfRange, "null", false},
		{float64(0.001), nil, "0.001", true},
		{float64(1e50), numeric.ErrFloatOutOfRange, "null", false}, // overflow
		{[]byte("1.23"), nil, "1.23", true},
		{"456.789", nil, "456.789", true},
		{true, ErrCannotCoerceScannedType, "null", false},
		{[]byte("123!456"), numeric.ErrInvalidCharacter, "null", false},
		{"123!456", numeric.ErrInvalidCharacter, "null", false},
	}

	for i, tt := range tests {
		ns = NullNumeric24Str{}
		err := ns.Scan(tt.input)
		if tt.expectedError != nil && !errors.Is(err, tt.expectedError) {
			t.Errorf("Test %d: Scan() error = %v, want %v", i, err, tt.expectedError)
			continue
		} else if tt.expectedError == nil && err != nil {
			t.Errorf("Test %d: unexpected error = %v", i, err)
		}

		if ns.Valid != tt.valid {
			t.Errorf("Test %d: Valid = %v, want %v", i, ns.Valid, tt.valid)
		}

		gotStr := ns.String()
		if gotStr != tt.wantStr {
			t.Errorf("Test %d: String() = %s, want %s", i, gotStr, tt.wantStr)
		}

		val, valErr := ns.Value()
		if tt.valid {
			if valErr != nil {
				t.Errorf("Test %d: unexpected error from Value(): %v", i, valErr)
			}
			if valStr, ok := val.(string); !ok || valStr != tt.wantStr {
				t.Errorf("Test %d: Value = %v, want %v", i, val, tt.wantStr)
			}
		} else if val != nil {
			t.Errorf("Test %d: expected nil value, got %v", i, val)
		}
	}
}

func TestNullNumeric24Val_Format(t *testing.T) {
	tests := []struct {
		name   string
		n      NullNumeric24Val
		format string
		want   string
	}{
		{
			name:   "invalid value with %v",
			n:      NullNumeric24Val{Valid: false},
			format: "%v",
			want:   "null",
		},
		{
			name:   "valid value with %v",
			n:      NullNumeric24Val{Numeric: numeric.N192FromInt(42), Valid: true},
			format: "%v",
			want:   "42",
		},
		{
			name:   "valid value with %f",
			n:      NullNumeric24Val{Numeric: numeric.N192FromFloat64(3.14159), Valid: true},
			format: "%.2f",
			want:   "3.14",
		},
	}

	for _, tt := range tests {
		got := fmt.Sprintf(tt.format, tt.n)
		if got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestNullNumeric24Str_Format(t *testing.T) {
	tests := []struct {
		name   string
		n      NullNumeric24Str
		format string
		want   string
	}{
		{
			name:   "invalid value with %v",
			n:      NullNumeric24Str{Valid: false},
			format: "%v",
			want:   "null",
		},
		{
			name:   "valid value with %v",
			n:      NullNumeric24Str{Numeric: numeric.N192FromInt(99), Valid: true},
			format: "%v",
			want:   "99",
		},
		{
			name:   "valid value with %e",
			n:      NullNumeric24Str{Numeric: numeric.N192FromFloat64(1.23e4), Valid: true},
			format: "%e",
			want:   "1.230000e+04",
		},
		{
			name:   "valid value with %e",
			n:      NullNumeric24Str{Numeric: numeric.N192FromFloat64(1.23e4), Valid: true},
			format: "%-.1e",
			want:   "1.2e+04",
		},
	}

	for _, tt := range tests {
		got := fmt.Sprintf(tt.format, tt.n)
		if got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestNullNumeric24Val_JSONRoundTrip(t *testing.T) {
	tests := []struct {
		name     string
		value    NullNumeric24Val
		wantJSON string
	}{
		{
			name:     "valid int",
			value:    NullNumeric24Val{Numeric: numeric.N192FromInt(42), Valid: true},
			wantJSON: "\"42\"",
		},
		{
			name:     "valid float",
			value:    NullNumeric24Val{Numeric: numeric.N192FromFloat64(3.14), Valid: true},
			wantJSON: "\"3.14\"",
		},
		{
			name:     "null value",
			value:    NullNumeric24Val{Numeric: numeric.N192NaN(), Valid: false},
			wantJSON: "null",
		},
	}

	for _, tt := range tests {
		// Marshal to JSON
		data, err := json.Marshal(tt.value)
		if err != nil {
			t.Errorf("%s: Marshal failed: %v", tt.name, err)
			continue
		}

		if string(data) != tt.wantJSON {
			t.Errorf("%s: Marshal output = %s, want %s", tt.name, data, tt.wantJSON)
		}

		// Unmarshal back
		var result NullNumeric24Val
		if err := json.Unmarshal(data, &result); err != nil {
			t.Errorf("%s: Unmarshal failed: %v", tt.name, err)
			continue
		}

		if result.Valid != tt.value.Valid {
			t.Errorf("%s: Valid mismatch: got %v, want %v", tt.name, result.Valid, tt.value.Valid)
		}

		if result.Valid && result.String() != tt.value.String() {
			t.Errorf("%s: Value mismatch: got %s, want %s", tt.name, result.String(), tt.value.String())
		}
	}
}

func TestNullNumeric24Str_JSONRoundTrip(t *testing.T) {
	tests := []struct {
		name     string
		value    NullNumeric24Str
		wantJSON string
	}{
		{
			name:     "valid int",
			value:    NullNumeric24Str{Numeric: numeric.N192FromInt(99), Valid: true},
			wantJSON: "\"99\"",
		},
		{
			name:     "valid float",
			value:    NullNumeric24Str{Numeric: numeric.N192FromFloat64(2.718), Valid: true},
			wantJSON: "\"2.718\"",
		},
		{
			name:     "null value",
			value:    NullNumeric24Str{Numeric: numeric.N192NaN(), Valid: false},
			wantJSON: "null",
		},
	}

	for _, tt := range tests {
		// Marshal to JSON
		data, err := json.Marshal(tt.value)
		if err != nil {
			t.Errorf("%s: Marshal failed: %v", tt.name, err)
			continue
		}

		if string(data) != tt.wantJSON {
			t.Errorf("%s: Marshal output = %s, want %s", tt.name, data, tt.wantJSON)
		}

		// Unmarshal back
		var result NullNumeric24Str
		if err := json.Unmarshal(data, &result); err != nil {
			t.Errorf("%s: Unmarshal failed: %v", tt.name, err)
			continue
		}

		if result.Valid != tt.value.Valid {
			t.Errorf("%s: Valid mismatch: got %v, want %v", tt.name, result.Valid, tt.value.Valid)
		}

		if result.Valid && result.String() != tt.value.String() {
			t.Errorf("%s: Value mismatch: got %s, want %s", tt.name, result.String(), tt.value.String())
		}
	}
}
