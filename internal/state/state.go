// Package state locates the directory chantier keeps its own state in, outside
// the chantier directory so agents working there never load it (DEC-4), and
// writes chantier's log there.
package state

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// EnvVar names the environment variable that moves the state directory's
// parent.
const EnvVar = "XDG_STATE_HOME"

// LogName is the log's file name in the state directory.
const LogName = "chantier.log"

// FileMode is the mode of every file chantier creates in the state directory:
// readable only by the user, as the spec's "State" section requires.
const FileMode = 0o600

const dirMode = 0o700

// Path returns the state directory, which may not exist yet. It is
// $XDG_STATE_HOME/chantier, or ~/.local/state/chantier when XDG_STATE_HOME is
// unset, empty or not an absolute path.
func Path() (string, error) {
	base := os.Getenv(EnvVar)
	if !filepath.IsAbs(base) {
		userHome, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("locate the state directory: %w", err)
		}
		base = filepath.Join(userHome, ".local", "state")
	}
	return filepath.Join(base, "chantier"), nil
}

// Dir returns the state directory and creates it when it is missing.
func Dir() (string, error) {
	dir, err := Path()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return "", fmt.Errorf("create the state directory: %w", err)
	}
	return dir, nil
}

// NewBackup creates a new folder in the backups/ of the state directory dir,
// which only the user can reach, so that no earlier backup is overwritten
// (DEC-12, DEC-37).
func NewBackup(dir string) (string, error) {
	parent := filepath.Join(dir, "backups")
	if err := os.MkdirAll(parent, dirMode); err != nil {
		return "", fmt.Errorf("make the backup directory: %w", err)
	}
	into, err := os.MkdirTemp(parent, time.Now().UTC().Format("20060102T150405Z")+"-*")
	if err != nil {
		return "", fmt.Errorf("make the backup directory: %w", err)
	}
	return into, nil
}

// Log adds a line to chantier's log, for commands that must stay silent.
func Log(message string) error {
	dir, err := Dir()
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, LogName), os.O_APPEND|os.O_CREATE|os.O_WRONLY, FileMode)
	if err != nil {
		return err
	}
	// One write, so lines from commands running at once don't mix.
	_, err = fmt.Fprintf(f, "%s %s\n", time.Now().UTC().Format(time.RFC3339), message)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}
