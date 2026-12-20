// Package home locates the chantier directory: the predictable place agent
// sessions start in when they belong to no project.
package home

import (
	"os"
	"path/filepath"
)

// DirName is the chantier directory's name inside the user's home directory.
const DirName = ".chantier"

// In returns the chantier directory inside the given home directory.
func In(userHome string) string {
	return filepath.Join(userHome, DirName)
}

// Dir returns the chantier directory inside the current user's home directory.
func Dir() (string, error) {
	userHome, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return In(userHome), nil
}
