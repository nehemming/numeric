//go:build race

package numeric

// raceEnabled reports whether the race detector is on. Under it sync.Pool
// deliberately discards items, so allocation counts mean nothing.
const raceEnabled = true
