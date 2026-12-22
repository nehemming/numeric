package dec36

// Unpack192 returns the base-1e9 digits and flags for conversion in dec72.
func Unpack192(x N192) [6]uint32 { return x.limbs() }

// Unpack256 returns the base-1e9 digits and flags for conversion in dec72.
func Unpack256(x Numeric) [8]uint32 { return x.limbs() }

// Pack192 builds an N192 from canonical digits and flags supplied by dec72.
func Pack192(x [6]uint32) N192 { return (*f192)(&x).pack() }

// Pack256 builds a Numeric from canonical digits and flags supplied by dec72.
func Pack256(x [8]uint32) Numeric { return (*f256)(&x).pack() }
