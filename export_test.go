package numeric

import "testing"

// SkipAllocationTests reports whether allocation counts are meaningless in
// this build: under coverage or the race detector, both of which change what
// the compiler and runtime allocate. It is exported to the external tests.
func SkipAllocationTests() bool { return raceEnabled || testing.CoverMode() != "" }
