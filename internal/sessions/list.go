package sessions

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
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
	// Prompt is the start of the user's first message, only without a Title.
	Prompt string `json:"prompt,omitempty"`
}

// List returns the sessions of the chantier directory dir in the index at
// path, newest first, and how many gone ones it left out, which it does unless
// all is set (DEC-28, DEC-29).
func List(path, dir string, all bool) (listed []Session, hidden int, err error) {
	listed, err = ofDir(path, dir)
	if err != nil {
		return nil, 0, err
	}
	if !all {
		count := len(listed)
		listed = slices.DeleteFunc(listed, func(s Session) bool { return s.Gone })
		hidden = count - len(listed)
	}
	describeAll(listed)
	return listed, hidden, nil
}

// Find returns the sessions of the chantier directory dir that id may mean,
// gone ones included, newest first: those with that id, or else those whose id
// starts with it, as the spec's "Resuming a session" section defines it. Their
// titles are only read when there are several to choose from.
func Find(path, dir, id string) ([]Session, error) {
	found, err := ofDir(path, dir)
	if err != nil {
		return nil, err
	}
	complete := func(s Session) bool { return s.ID == id }
	if slices.ContainsFunc(found, complete) {
		found = slices.DeleteFunc(found, func(s Session) bool { return !complete(s) })
	} else {
		found = slices.DeleteFunc(found, func(s Session) bool { return !strings.HasPrefix(s.ID, id) })
	}
	if len(found) > 1 {
		describeAll(found)
	}
	return found, nil
}

// ofDir returns the sessions of the chantier directory dir in the index at
// path, newest first, without a prompt or their transcript's title. It takes
// no lock: an entry being written is a line that isn't complete yet, and is
// skipped like any other. No index means no session.
func ofDir(path, dir string) ([]Session, error) {
	index, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read the session index: %w", err)
	}

	var found []Session
	same := sameDir(dir)
	for line := range bytes.Lines(index) {
		var entry Entry
		if json.Unmarshal(line, &entry) != nil || entry.Harness == "" || entry.ID == "" || !same(entry.Dir) {
			continue
		}
		found = append(found, Session{Entry: entry, Gone: gone(entry.Transcript)})
	}
	// Reversed first, so that of two started in the same second, the one
	// indexed last comes first.
	slices.Reverse(found)
	slices.SortStableFunc(found, func(a, b Session) int { return b.Started.Compare(a.Started) })
	return found, nil
}

// describeAll gives each session its title or prompt, reading several
// transcripts at once since some are long.
func describeAll(listed []Session) {
	var readers sync.WaitGroup
	next := make(chan *Session)
	for range min(runtime.GOMAXPROCS(0), len(listed)) {
		readers.Go(func() {
			for session := range next {
				session.describe()
			}
		})
	}
	for i := range listed {
		next <- &listed[i]
	}
	close(next)
	readers.Wait()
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
