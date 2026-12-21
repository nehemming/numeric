//go:build !(amd64 || arm64) || numeric_portable

package dec36

import (
	"testing"
	"unsafe"
)

// The memory layout on every platform but amd64 and arm64, as the README of
// each package gives it: 32-bit limbs, most significant first, each holding
// nine digits as a number below 1e9 in its low 31 bits, with a flag in the
// top bit of each of the first five.
func TestMemoryLayout(t *testing.T) {
	const top = uint32(1) << 31
	if s := unsafe.Sizeof(Numeric{}); s != 32 {
		t.Fatalf("Numeric is %d bytes", s)
	}
	if s := unsafe.Sizeof(Numeric24{}); s != 24 {
		t.Fatalf("Numeric24 is %d bytes", s)
	}
	limbs := func(s string) [8]uint32 {
		n := MustFromString(s)
		return *(*[8]uint32)(unsafe.Pointer(&n))
	}
	limbs24 := func(s string) [6]uint32 {
		n := Numeric24MustFromString(s)
		return *(*[6]uint32)(unsafe.Pointer(&n))
	}
	const nines = 999999999
	for text, want := range map[string][8]uint32{
		"0": {},
		"123456789012345678901234567890123456.111111111222222222333333333444444444": {
			123456789, 12345678, 901234567, 890123456, 111111111, 222222222, 333333333, 444444444,
		},
		"-1":    {top, 0, 0, 1, 0, 0, 0, 0},
		"NaN":   {0, top, 0, 0, 0, 0, 0, 0},
		"~0.5":  {0, 0, 0, top, 500000000, 0, 0, 0},
		"~~0.5": {0, 0, 0, top, top | 500000000, 0, 0, 0},
		"-<1":   {top | nines, nines, top | nines, nines, nines, nines, nines, nines},
	} {
		if got := limbs(text); got != want {
			t.Errorf("Numeric %s is %#x, want %#x", text, got, want)
		}
	}
	for text, want := range map[string][6]uint32{
		"0": {},
		"123456789012345678.111111111222222222333333333444444444": {123456789, 12345678, 111111111, 222222222, 333333333, 444444444},
		"-1":    {top, 1, 0, 0, 0, 0},
		"NaN":   {0, top, 0, 0, 0, 0},
		"~0.5":  {0, 0, 500000000, top, 0, 0},
		"~~0.5": {0, 0, 500000000, top, top, 0},
		"<1":    {nines, nines, top | nines, nines, nines, nines},
	} {
		if got := limbs24(text); got != want {
			t.Errorf("Numeric24 %s is %#x, want %#x", text, got, want)
		}
	}
}
