// Package datagen holds a process-wide "data generation" counter. Anything
// that changes contest data bumps it; cached aggregate responses remember the
// generation they were computed for and are discarded once it moves on.
package datagen

import "sync/atomic"

var gen atomic.Uint64

// Bump marks all previously computed aggregates as stale.
func Bump() { gen.Add(1) }

// Current returns the current generation.
func Current() uint64 { return gen.Load() }
