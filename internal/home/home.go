// Package home locates the chantier directory: the predictable place agent
// sessions start in when they belong to no project.
package home

import (
	"fmt"
	"os"
	"path/filepath"
)

// DirName is the chantier directory's name inside the user's home directory.
const DirName = ".chantier"

// EnvVar names the environment variable that moves the chantier directory.
const EnvVar = "CHANTIER_HOME"

// In returns the default chantier directory inside the given home directory.
func In(userHome string) string {
	return filepath.Join(userHome, DirName)
}

// Dir returns the chantier directory, as the spec's "The directory" section
// defines it. A non-empty override (the --dir option) wins and is made
// absolute against the current directory. Otherwise a non-empty CHANTIER_HOME
// is used, and must be an absolute path. Otherwise it is ~/.chantier
// (DEC-6).
func Dir(override string) (string, error) {
	if override != "" {
		abs, err := filepath.Abs(override)
		if err != nil {
			return "", fmt.Errorf("resolve --dir %q: %w", override, err)
		}
		return abs, nil
	}
	if env := os.Getenv(EnvVar); env != "" {
		if !filepath.IsAbs(env) {
			return "", fmt.Errorf("%s must be an absolute path, got %q", EnvVar, env)
		}
		return filepath.Clean(env), nil
	}
	userHome, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return In(userHome), nil
}
