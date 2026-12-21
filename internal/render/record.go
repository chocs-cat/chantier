package render

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

// recordName is the render record's file name in the state directory, and
// lockName that of the file a render holds a lock on while it runs. The record
// can't be locked itself, since every render replaces it.
const (
	recordName = "render.json"
	lockName   = "render.lock"
)

// record is the render record, as the spec's "State" section defines it: by
// chantier directory, the hash of each file chantier wrote there.
type record map[string]map[string]string

var recordedHash = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func hash(content []byte) string {
	return fmt.Sprintf("sha256:%x", sha256.Sum256(content))
}

// readRecord returns an empty record when there is none yet. Anything it can't
// make sense of is an error: without the record, no file is known to be
// chantier's.
func readRecord(path string) (record, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return record{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the render record: %w", err)
	}
	var rec record
	if err := json.Unmarshal(data, &rec); err != nil {
		return nil, fmt.Errorf("read the render record %s: %w", path, err)
	}
	if rec == nil {
		return nil, fmt.Errorf("read the render record %s: it isn't a JSON object", path)
	}
	for dir, files := range rec {
		for name, sum := range files {
			if !filepath.IsLocal(filepath.FromSlash(name)) || !recordedHash.MatchString(sum) {
				return nil, fmt.Errorf("read the render record %s: the entry for %q in %q isn't one chantier writes", path, name, dir)
			}
		}
	}
	return rec, nil
}

func (rec record) write(path string) error {
	content, err := encodeJSON(rec)
	if err == nil {
		err = replaceFile(path, content)
	}
	if err != nil {
		return fmt.Errorf("write the render record: %w", err)
	}
	return nil
}

// replaceFile gives path the content in one step: whatever happens, it holds
// either what it held or all of the content. A symbolic link there is itself
// replaced, never followed. The file is readable only by the user.
func replaceFile(path string, content []byte) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".chantier-*.tmp")
	if err != nil {
		return err
	}
	_, err = temp.Write(content)
	if err == nil {
		err = temp.Sync()
	}
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(temp.Name(), path)
	}
	if err != nil {
		_ = os.Remove(temp.Name())
	}
	return err
}
