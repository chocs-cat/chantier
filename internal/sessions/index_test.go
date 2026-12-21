package sessions

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chocs-cat/chantier/internal/flock"
)

// wait is long enough that only a lock never released runs it out.
const wait = 30 * time.Second

var started = time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)

func session(id string) Entry {
	return Entry{Harness: "codex", ID: id, Dir: "/home/someone/.chantier", Started: started}
}

func readIndex(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestAddOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), IndexName)
	again := session("a")
	again.Started = started.Add(time.Hour)
	again.Title = "later"
	other := session("a")
	other.Harness = "claude-code"

	for _, entry := range []Entry{session("a"), again, other} {
		if err := Add(path, entry, wait); err != nil {
			t.Fatalf("Add() error: %v", err)
		}
	}

	want := `{"harness":"codex","id":"a","dir":"/home/someone/.chantier","started":"2026-12-21T09:00:00Z"}
{"harness":"claude-code","id":"a","dir":"/home/someone/.chantier","started":"2026-12-21T09:00:00Z"}
`
	if got := readIndex(t, path); got != want {
		t.Errorf("index holds\n%swant\n%s", got, want)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode() != 0o600 {
		t.Errorf("index has mode %v, want 0600", info.Mode())
	}
}

// Each Add opens the file itself, and flock excludes openers, not processes,
// so goroutines contend for the index as separate processes do.
func TestAddConcurrently(t *testing.T) {
	path := filepath.Join(t.TempDir(), IndexName)
	const ids, copies = 10, 4

	var wg sync.WaitGroup
	for i := range ids * copies {
		wg.Go(func() {
			if err := Add(path, session(fmt.Sprint(i%ids)), wait); err != nil {
				t.Errorf("Add() error: %v", err)
			}
		})
	}
	wg.Wait()

	seen := map[string]int{}
	for line := range strings.Lines(readIndex(t, path)) {
		var entry Entry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("unreadable line %q: %v", line, err)
		}
		seen[entry.ID]++
	}
	if len(seen) != ids {
		t.Errorf("index holds %d sessions, want %d", len(seen), ids)
	}
	for id, n := range seen {
		if n != 1 {
			t.Errorf("session %s is there %d times, want once", id, n)
		}
	}
}

func TestAddAfterDamage(t *testing.T) {
	path := filepath.Join(t.TempDir(), IndexName)
	damaged := "not json\n" + `{"harness":"codex","id":"a","dir":"/home/some`
	if err := os.WriteFile(path, []byte(damaged), 0o600); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		if err := Add(path, session("a"), wait); err != nil {
			t.Fatalf("Add() error: %v", err)
		}
	}

	want := damaged + "\n" + `{"harness":"codex","id":"a","dir":"/home/someone/.chantier","started":"2026-12-21T09:00:00Z"}` + "\n"
	if got := readIndex(t, path); got != want {
		t.Errorf("index holds\n%swant\n%s", got, want)
	}
}

func TestAddGivesUpOnALockedIndex(t *testing.T) {
	path := filepath.Join(t.TempDir(), IndexName)
	holder, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Close() }()
	if err := flock.Lock(holder, 0); err != nil {
		t.Fatal(err)
	}

	if err := Add(path, session("a"), 0); !errors.Is(err, flock.ErrLocked) {
		t.Errorf("Add() error = %v, want %v", err, flock.ErrLocked)
	}
	if got := readIndex(t, path); got != "" {
		t.Errorf("index holds %q, want nothing", got)
	}
}
