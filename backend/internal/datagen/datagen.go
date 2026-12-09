// Package datagen holds a process-wide "data generation" counter. Anything
// that changes contest data bumps it; cached aggregate responses remember the
// generation they were computed for and are discarded once it moves on.
package datagen

import (
	"sync"
	"sync/atomic"
)

var gen atomic.Uint64

// Per-contest generations, for changes that touch known contests only (the
// live word-count refresh). An ended contest's cached stats then survive
// recounts of running contests.
var (
	contestMu  sync.Mutex
	contestGen = map[int64]uint64{}
)

// BumpContests marks aggregates covering any of these contests as stale. A
// campaign's aggregates cover its editions' IDs, so bump the edition.
func BumpContests(ids ...int64) {
	contestMu.Lock()
	for _, id := range ids {
		contestGen[id]++
	}
	contestMu.Unlock()
}

// ContestsGen changes whenever one of ids is bumped (counters only grow, so
// their sum does too).
func ContestsGen(ids []int64) uint64 {
	contestMu.Lock()
	defer contestMu.Unlock()
	var sum uint64
	for _, id := range ids {
		sum += contestGen[id]
	}
	return sum
}

// Bump marks all previously computed aggregates as stale.
func Bump() { gen.Add(1) }

// Current returns the current generation.
func Current() uint64 { return gen.Load() }
