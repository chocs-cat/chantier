package render

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/chocs-cat/chantier/internal/state"
)

// Backup is a copy of a file a forced render replaced or removed.
type Backup struct {
	Path, Copy string
}

// backUp copies the named files of dir into a new directory in the state
// directory's backups/, so no earlier copy is overwritten (DEC-12). It returns
// the copies it made, also when it fails. A symbolic link is followed.
func backUp(dir, stateDir string, names []string) ([]Backup, error) {
	if len(names) == 0 {
		return nil, nil
	}
	into, err := state.NewBackup(stateDir)
	if err != nil {
		return nil, err
	}
	var made []Backup
	for _, name := range names {
		name = filepath.FromSlash(name)
		b := Backup{Path: filepath.Join(dir, name), Copy: filepath.Join(into, name)}
		if err := copyFile(b.Path, b.Copy); err != nil {
			return made, fmt.Errorf("back up %s: %w", b.Path, err)
		}
		made = append(made, b)
	}
	return made, nil
}

// copyFile copies a file to a new one that only the user can read, and
// returns once it is on disk.
func copyFile(from, to string) (err error) {
	source, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { _ = source.Close() }()
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return err
	}
	target, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, state.FileMode)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := target.Close(); err == nil {
			err = closeErr
		}
	}()
	if _, err := io.Copy(target, source); err != nil {
		return err
	}
	return target.Sync()
}
