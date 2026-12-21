//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd)

package flock

import (
	"errors"
	"os"
)

// tryLock fails: chantier releases only for systems with flock, and elsewhere
// it builds but can't index sessions or render.
func tryLock(*os.File) error {
	return errors.ErrUnsupported
}
