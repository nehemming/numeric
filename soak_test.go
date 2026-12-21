package numeric

import (
	"math/rand"
	"os"
	"strconv"
	"testing"
)

// The generated tests are sized for a normal run. Two environment variables
// turn them into a soak test:
//
//	NUMERIC_SOAK=50  runs fifty times as many generated cases
//	NUMERIC_SEED=7   shifts every random seed, so the cases are new ones
//
// Neither is needed for the tests to mean anything; they are there so that a
// release can be preceded by a much longer run on values never tried before.
var (
	soakFactor = envInt("NUMERIC_SOAK", 1)
	seedShift  = int64(envInt("NUMERIC_SEED", 0))
)

func envInt(name string, otherwise int) int {
	if v, err := strconv.Atoi(os.Getenv(name)); err == nil && v > 0 {
		return v
	}
	return otherwise
}

// quickDivisor is how far the generated tests are cut down at their short
// size. A normal run checks each operation against its math/big oracle on
// tens of thousands of generated operands; the short size keeps a tenth.
const quickDivisor = 10

// quick reports whether the generated tests run at their short size. There
// are two reasons to:
//
//   - -short, which CI passes on the processors it can only emulate. Nearly
//     all the time there goes on the oracle's big rationals, not on this
//     package, and emulation makes them many times slower. Those runs are to
//     show that the code behaves the same on another processor, which the
//     short size does; the full size runs on the processors CI has natively.
//   - the race detector. The generated tests run on one goroutine, where it
//     has nothing to find, and it too makes the oracles several times slower.
//     The tests that do use goroutines are not sized by soak.
func quick() bool { return testing.Short() || raceEnabled }

// soak returns the number of generated cases to run in place of n.
func soak(n int) int {
	n *= soakFactor
	if quick() {
		n = max(n/quickDivisor, 1)
	}
	return n
}

// seeded returns a random source for a generated test. The seed is fixed so
// that a failure can be reproduced.
func seeded(seed int64) *rand.Rand { return rand.New(rand.NewSource(seed + seedShift)) }
