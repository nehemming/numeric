//go:build race

package nsql

// raceEnabled reports whether the race detector is on, under which
// allocation counts mean nothing.
const raceEnabled = true
