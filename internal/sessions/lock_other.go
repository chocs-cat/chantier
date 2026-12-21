//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd)

package sessions

import (
	"errors"
	"os"
)

// tryLock fails: chantier releases only for systems with flock, and elsewhere
// it builds but doesn't index sessions.
func tryLock(*os.File) error {
	return errors.ErrUnsupported
}
