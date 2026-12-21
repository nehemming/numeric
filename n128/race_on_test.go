//go:build race

package n128_test

// raceEnabled reports whether the race detector is on. Under it sync.Pool
// deliberately discards items, so allocation counts mean nothing.
const raceEnabled = true
