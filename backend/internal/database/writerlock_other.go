//go:build !unix

package database

import "time"

// acquireWriterLock is a no-op where flock is unavailable (local Windows
// development has a single process anyway).
func acquireWriterLock(dbPath string, wait time.Duration) func() { return func() {} }
