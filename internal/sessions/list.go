package sessions

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// compressedSuffix is what Codex adds to a transcript's path when it
// compresses the file.
const compressedSuffix = ".zst"

// Session is a listed session. Its JSON fields are a contract, as the spec's
// "Listing sessions" section defines them (DEC-30).
type Session struct {
	Entry
	// Gone says that the session's transcript no longer exists.
	Gone bool `json:"gone"`
}

// List returns the sessions of the chantier directory dir in the index at
// path, newest first, and how many gone ones it left out, which it does unless
// all is set (DEC-28, DEC-29). It takes no lock: an entry being written is a
// line that isn't complete yet, and is skipped like any other. No index means
// no session.
func List(path, dir string, all bool) (listed []Session, hidden int, err error) {
	index, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, 0, fmt.Errorf("read the session index: %w", err)
	}

	same := sameDir(dir)
	for line := range bytes.Lines(index) {
		var entry Entry
		if json.Unmarshal(line, &entry) != nil || entry.Harness == "" || entry.ID == "" || !same(entry.Dir) {
			continue
		}
		session := Session{Entry: entry, Gone: gone(entry.Transcript)}
		if session.Gone && !all {
			hidden++
			continue
		}
		listed = append(listed, session)
	}
	// Reversed first, so that of two started in the same second, the one
	// indexed last comes first.
	slices.Reverse(listed)
	slices.SortStableFunc(listed, func(a, b Session) int { return b.Started.Compare(a.Started) })
	return listed, hidden, nil
}

// sameDir returns a function that reports whether a path is dir's or leads to
// the same directory.
func sameDir(dir string) func(string) bool {
	info, err := os.Stat(dir)
	known := map[string]bool{dir: true}
	return func(path string) bool {
		same, ok := known[path]
		if !ok {
			if err == nil && filepath.IsAbs(path) {
				found, statErr := os.Stat(path)
				same = statErr == nil && os.SameFile(info, found)
			}
			known[path] = same
		}
		return same
	}
}

// gone reports whether a transcript was at path and neither it nor its
// compressed file is there now. One that can't be checked isn't gone.
func gone(path string) bool {
	return path != "" && missing(path) && missing(path+compressedSuffix)
}

func missing(path string) bool {
	_, err := os.Stat(path)
	return errors.Is(err, fs.ErrNotExist)
}
