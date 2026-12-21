package u256

import (
	"testing"
	"unsafe"
)

// The memory layout, as the README gives it: four 64-bit words, the most
// significant first, each in the byte order of the machine.
func TestMemoryLayout(t *testing.T) {
	if s := unsafe.Sizeof(UInt{}); s != Size {
		t.Fatalf("UInt is %d bytes", s)
	}
	for text, want := range map[string][4]uint64{
		"0":                    {0, 0, 0, 0},
		"1":                    {0, 0, 0, 1},
		"18446744073709551616": {0, 0, 1, 0}, // 2^64
		"6277101735386680763835789423207666416102355444464034512896":                     {1, 0, 0, 0},                                                                     // 2^192
		"115792089237316195423570985008687907853269984665640564039457584007913129639935": {0xffffffffffffffff, 0xffffffffffffffff, 0xffffffffffffffff, 0xffffffffffffffff}, // the largest
	} {
		x := MustFromString(text)
		if got := *(*[4]uint64)(unsafe.Pointer(&x)); got != want {
			t.Errorf("%s is %#x, want %#x", text, got, want)
		}
	}
}
