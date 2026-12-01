//go:build unix

package database

import (
	"errors"
	"log"
	"os"
	"syscall"
	"time"
)

// acquireWriterLock takes an exclusive flock on "<db>.lock" so only one
// backend process uses the SQLite file at a time. On Toolforge the file
// lives on NFS and a webservice restart can briefly run the old and the
// new pod side by side; two processes on different hosts writing one
// WAL-mode SQLite file over NFS can corrupt it (likely cause of the
// 1 Dec 2026 "database disk image is malformed" outage). The new process
// waits for the old one to exit, up to wait. Errors never block startup.
func acquireWriterLock(dbPath string, wait time.Duration) func() {
	f, err := os.OpenFile(dbPath+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		log.Printf("[DB] WARNING: cannot open writer lock file: %v (continuing without it)", err)
		return func() {}
	}
	deadline := time.Now().Add(wait)
	lastLog := time.Time{}
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			log.Printf("[DB] Acquired single-writer lock %s", f.Name())
			return func() {
				_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
				_ = f.Close()
			}
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EAGAIN) {
			log.Printf("[DB] WARNING: writer lock unavailable: %v (continuing without it)", err)
			_ = f.Close()
			return func() {}
		}
		if time.Now().After(deadline) {
			log.Printf("[DB] WARNING: another process still holds %s after %s; continuing anyway", f.Name(), wait)
			_ = f.Close()
			return func() {}
		}
		if time.Since(lastLog) > 10*time.Second {
			log.Printf("[DB] Waiting for the previous backend process to release %s ...", f.Name())
			lastLog = time.Now()
		}
		time.Sleep(500 * time.Millisecond)
	}
}
