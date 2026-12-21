package u128

import (
	"testing"
	"unsafe"
)

// The memory layout, as the README gives it: two 64-bit words, the more
// significant first, each in the byte order of the machine.
func TestMemoryLayout(t *testing.T) {
	if s := unsafe.Sizeof(UInt{}); s != Size {
		t.Fatalf("UInt is %d bytes", s)
	}
	for text, want := range map[string][2]uint64{
		"0":                    {0, 0},
		"1":                    {0, 1},
		"18446744073709551616": {1, 0}, // 2^64
		"340282366920938463463374607431768211455": {0xffffffffffffffff, 0xffffffffffffffff}, // the largest
	} {
		x := MustFromString(text)
		if got := *(*[2]uint64)(unsafe.Pointer(&x)); got != want {
			t.Errorf("%s is %#x, want %#x", text, got, want)
		}
	}
}
