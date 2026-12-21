package dec36

import (
	"testing"
	"unsafe"
)

// The memory layout of the 16-byte type, the same on every platform: two
// 64-bit words, each holding 18 digits in its low 60 bits, with the flags
// above them.
func TestN128MemoryLayout(t *testing.T) {
	const b63, b62, b61 = uint64(1) << 63, uint64(1) << 62, uint64(1) << 61
	if s := unsafe.Sizeof(N128{}); s != 16 {
		t.Fatalf("N128 is %d bytes", s)
	}
	for text, want := range map[string][2]uint64{
		"0":                                     {},
		"123456789012345678.111111111222222222": {123456789012345678, 111111111222222222},
		"-1":                                    {b63 | 1, 0},
		"NaN":                                   {b62, 0},
		"~0.5":                                  {0, b62 | 500000000000000000},
		"~~0.5":                                 {0, b62 | b61 | 500000000000000000},
		"-<1":                                   {b63 | 999999999999999999, b63 | 999999999999999999},
	} {
		n, err := N128Parse(text)
		if err != nil {
			n = Narrow128(N192MustFromString(text))
		}
		if got := *(*[2]uint64)(unsafe.Pointer(&n)); got != want {
			t.Errorf("N128 %s is %#x, want %#x", text, got, want)
		}
	}
}
