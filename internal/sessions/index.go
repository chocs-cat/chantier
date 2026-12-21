// Package sessions keeps chantier's index of the sessions started in the
// chantier directory, across harnesses (DEC-7).
package sessions

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/chocs-cat/chantier/internal/state"
)

// IndexName is the index's file name in the state directory.
const IndexName = "sessions.jsonl"

// Entry is one session, and one line of the index, as the spec's "Sessions"
// section defines it.
type Entry struct {
	Harness    string    `json:"harness"`
	ID         string    `json:"id"`
	Dir        string    `json:"dir"`
	Started    time.Time `json:"started"`
	Transcript string    `json:"transcript,omitempty"`
	Title      string    `json:"title,omitempty"`
}

// errLocked is what tryLock returns while another process holds the lock.
var errLocked = errors.New("locked by another process")

// lockRetry is how long Add waits between attempts to lock the index.
const lockRetry = 5 * time.Millisecond

// Add appends the session to the index at path, creating the file when it is
// missing. A session already there, identified by its harness and id, is left
// as it is. The check and the append are one step across processes: Add holds
// a lock on the file for both (DEC-16), and gives up when it can't get it
// within wait.
func Add(path string, entry Entry, wait time.Duration) (err error) {
	line, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("encode the session: %w", err)
	}

	f, err := os.OpenFile(path, os.O_RDWR|os.O_APPEND|os.O_CREATE, state.FileMode)
	if err != nil {
		return fmt.Errorf("open the session index: %w", err)
	}
	// Closing the file also releases the lock.
	defer func() {
		if closeErr := f.Close(); err == nil && closeErr != nil {
			err = fmt.Errorf("close the session index: %w", closeErr)
		}
	}()
	if err := lock(f, wait); err != nil {
		return fmt.Errorf("lock the session index: %w", err)
	}

	index, err := io.ReadAll(f)
	if err != nil {
		return fmt.Errorf("read the session index: %w", err)
	}
	if contains(index, entry.Harness, entry.ID) {
		return nil
	}

	line = append(line, '\n')
	if len(index) > 0 && index[len(index)-1] != '\n' {
		// The last write was cut short: leave what it wrote on its own line.
		line = append([]byte{'\n'}, line...)
	}
	if _, err := f.Write(line); err != nil {
		return fmt.Errorf("write the session index: %w", err)
	}
	return nil
}

// contains reports whether the index holds the session. A line that can't be
// read is skipped.
func contains(index []byte, harness, id string) bool {
	for line := range bytes.Lines(index) {
		var entry struct {
			Harness string `json:"harness"`
			ID      string `json:"id"`
		}
		if json.Unmarshal(line, &entry) == nil && entry.Harness == harness && entry.ID == id {
			return true
		}
	}
	return false
}

// lock takes the exclusive lock on f, trying at least once and for no longer
// than wait.
func lock(f *os.File, wait time.Duration) error {
	deadline := time.Now().Add(wait)
	for {
		err := tryLock(f)
		if !errors.Is(err, errLocked) || !time.Now().Before(deadline) {
			return err
		}
		time.Sleep(lockRetry)
	}
}
