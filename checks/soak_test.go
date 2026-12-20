package checks

import (
	"math/rand"
	"os"
	"strconv"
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

// soak returns the number of generated cases to run in place of n.
func soak(n int) int { return n * soakFactor }

// seeded returns a random source for a generated test. The seed is fixed so
// that a failure can be reproduced.
func seeded(seed int64) *rand.Rand { return rand.New(rand.NewSource(seed + seedShift)) }
