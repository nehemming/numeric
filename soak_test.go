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

// raceDivisor is how far the generated tests are cut down under the race
// detector. They run on one goroutine, where the detector has nothing to
// find, and it makes the math/big oracles several times slower. The tests
// that do use goroutines are not sized by soak.
const raceDivisor = 10

// quick reports whether the generated tests run at their short size: when
// asked to with -short, and under the race detector, for the reason above.
func quick() bool { return testing.Short() || raceEnabled }

// soak returns the number of generated cases to run in place of n.
func soak(n int) int {
	n *= soakFactor
	if raceEnabled {
		n = max(n/raceDivisor, 1)
	}
	return n
}

// seeded returns a random source for a generated test. The seed is fixed so
// that a failure can be reproduced.
func seeded(seed int64) *rand.Rand { return rand.New(rand.NewSource(seed + seedShift)) }
