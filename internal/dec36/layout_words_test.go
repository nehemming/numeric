//go:build (amd64 || arm64) && !numeric_portable

package dec36

import (
	"testing"
	"unsafe"
)

// The memory layout on amd64 and arm64, as the README of each package gives
// it: 64-bit words, most significant first, each holding 18 digits as a
// number below 1e18 in its low 62 bits, with the flags in the top two.
func TestMemoryLayout(t *testing.T) {
	const top, next = uint64(1) << 63, uint64(1) << 62
	if s := unsafe.Sizeof(Numeric{}); s != 32 {
		t.Fatalf("Numeric is %d bytes", s)
	}
	if s := unsafe.Sizeof(Numeric24{}); s != 24 {
		t.Fatalf("Numeric24 is %d bytes", s)
	}
	words := func(s string) [4]uint64 {
		n := MustFromString(s)
		return *(*[4]uint64)(unsafe.Pointer(&n))
	}
	words24 := func(s string) [3]uint64 {
		n := Numeric24MustFromString(s)
		return *(*[3]uint64)(unsafe.Pointer(&n))
	}
	for text, want := range map[string][4]uint64{
		"0": {},
		"123456789012345678901234567890123456.111111111222222222333333333444444444": {
			123456789012345678, 901234567890123456, 111111111222222222, 333333333444444444,
		},
		"-1":    {top, 1, 0, 0},
		"NaN":   {next, 0, 0, 0},
		"~0.5":  {0, next, 500000000000000000, 0},
		"~~0.5": {0, next, top | 500000000000000000, 0},
		"-<1":   {top | 999999999999999999, top | 999999999999999999, 999999999999999999, 999999999999999999},
	} {
		if got := words(text); got != want {
			t.Errorf("Numeric %s is %#x, want %#x", text, got, want)
		}
	}
	for text, want := range map[string][3]uint64{
		"0": {},
		"123456789012345678.111111111222222222333333333444444444": {123456789012345678, 111111111222222222, 333333333444444444},
		"-1":    {top | 1, 0, 0},
		"NaN":   {next, 0, 0},
		"~0.5":  {0, next | 500000000000000000, 0},
		"~~0.5": {0, next | 500000000000000000, top},
		"<1":    {999999999999999999, top | 999999999999999999, 999999999999999999},
	} {
		if got := words24(text); got != want {
			t.Errorf("Numeric24 %s is %#x, want %#x", text, got, want)
		}
	}
}
