// Package flock locks a file for one process at a time, for the state every
// chantier process shares.
package flock

import (
	"errors"
	"os"
	"time"
)

// ErrLocked is what Lock returns when another process still holds the lock.
var ErrLocked = errors.New("locked by another process")

// retry is how long Lock waits between attempts.
const retry = 5 * time.Millisecond

// Lock takes the exclusive lock on f, trying at least once and for no longer
// than wait. The lock lasts until f is closed, so a process that dies releases
// it.
func Lock(f *os.File, wait time.Duration) error {
	deadline := time.Now().Add(wait)
	for {
		err := tryLock(f)
		if !errors.Is(err, ErrLocked) || !time.Now().Before(deadline) {
			return err
		}
		time.Sleep(retry)
	}
}
