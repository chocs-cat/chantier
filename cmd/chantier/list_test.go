package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/chocs-cat/chantier/internal/flock"
	"github.com/chocs-cat/chantier/internal/home"
	"github.com/chocs-cat/chantier/internal/sessions"
	"github.com/chocs-cat/chantier/internal/state"
)

// listHome creates ~/.chantier in a temporary home directory, and returns it
// and the index's path.
func listHome(t *testing.T) (dir, index string) {
	t.Helper()
	userHome, stateDir := setState(t)
	dir = home.In(userHome)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir, filepath.Join(stateDir, sessions.IndexName)
}

// indexLine is an index entry. The fields given override the usual ones.
func indexLine(t *testing.T, dir, id string, fields map[string]string) string {
	t.Helper()
	entry := map[string]string{"harness": "claude-code", "id": id, "dir": dir, "started": "2026-12-21T09:00:00Z"}
	for name, value := range fields {
		entry[name] = value
	}
	line, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	return string(line) + "\n"
}

// list runs `chantier sessions` and checks its status, and that it says
// something on standard error only when it fails.
func list(t *testing.T, status int, args ...string) (stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	if code := run(args, strings.NewReader(""), &out, &errOut); code != status {
		t.Fatalf("run(%q) = %d, want %d; it printed %q", args, code, status, errOut.String())
	}
	if (errOut.Len() > 0) != (status != 0) {
		t.Errorf("run(%q) = %d and printed %q on standard error", args, status, errOut.String())
	}
	return out.String(), errOut.String()
}

// listJSON returns the objects that `chantier sessions --json` prints.
func listJSON(t *testing.T, args ...string) []map[string]any {
	t.Helper()
	stdout, _ := list(t, 0, append(args, "--json")...)
	var objects []map[string]any
	if err := json.Unmarshal([]byte(stdout), &objects); err != nil || objects == nil {
		t.Fatalf("printed %q, want a JSON array: %v", stdout, err)
	}
	return objects
}

func ids(objects []map[string]any) string {
	var found []string
	for _, object := range objects {
		id, _ := object["id"].(string)
		found = append(found, id)
	}
	return strings.Join(found, " ")
}

func TestSessionsListsNewestFirst(t *testing.T) {
	dir, index := listHome(t)
	put(t, index, indexLine(t, dir, "middle", map[string]string{"started": "2026-12-21T09:00:00Z"})+
		"not json\n[]\nnull\n{}\n"+
		// The latest, though its text sorts first.
		indexLine(t, dir, "newest", map[string]string{"started": "2026-12-21T08:00:00-05:00", "title": "Fix the build"})+
		indexLine(t, dir, "oldest", map[string]string{"started": "2026-12-20T10:00:00Z", "harness": "codex"})+
		indexLine(t, dir, "same-second", nil)+
		indexLine(t, "/elsewhere", "other", nil)+
		`{"harness":"codex","id":"cut","dir":"`+dir)

	if got, want := ids(listJSON(t, "sessions")), "newest same-second middle oldest"; got != want {
		t.Errorf("listed %q, want %q", got, want)
	}

	stdout, _ := list(t, 0, "sessions")
	lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
	if len(lines) != 4 {
		t.Fatalf("printed %d lines, want one for each of the 4 sessions:\n%s", len(lines), stdout)
	}
	started := time.Date(2026, 12, 21, 13, 0, 0, 0, time.UTC).Local().Format("2006-01-02 15:04")
	contains(t, "the first line", lines[0], started, "claude-code", "newest", "Fix the build")
	contains(t, "the last line", lines[3], "codex", "oldest")
}

func TestSessionsFindsTheDirectoryByAnyPath(t *testing.T) {
	userHome, stateDir := setState(t)
	target := t.TempDir()
	linked := home.In(userHome)
	symlink(t, target, linked)
	put(t, filepath.Join(stateDir, sessions.IndexName),
		indexLine(t, linked, "by-link", nil)+indexLine(t, target, "by-path", nil)+indexLine(t, t.TempDir(), "other", nil))
	t.Chdir(target)

	const want = "by-path by-link"
	for _, args := range [][]string{{"sessions"}, {"--dir", ".", "sessions"}, {"--dir", target, "sessions"}, {"--dir", linked, "sessions"}} {
		if got := ids(listJSON(t, args...)); got != want {
			t.Errorf("run(%q) listed %q, want %q", args, got, want)
		}
	}
	t.Setenv(home.EnvVar, target)
	if got := ids(listJSON(t, "sessions")); got != want {
		t.Errorf("with %s, listed %q, want %q", home.EnvVar, got, want)
	}
}

func TestSessionsOfADirectoryThatIsMissing(t *testing.T) {
	userHome, stateDir := setState(t)
	put(t, filepath.Join(stateDir, sessions.IndexName),
		indexLine(t, home.In(userHome), "mine", nil)+indexLine(t, "/missing/too", "other", nil))
	if got := ids(listJSON(t, "sessions")); got != "mine" {
		t.Errorf("listed %q, want the session indexed under the same path", got)
	}
}

func TestSessionsGone(t *testing.T) {
	dir, index := listHome(t)
	transcripts := t.TempDir()
	at := func(name string) map[string]string {
		return map[string]string{"transcript": filepath.Join(transcripts, name)}
	}
	put(t, filepath.Join(transcripts, "there"), "")
	put(t, filepath.Join(transcripts, "compressed.zst"), "")
	put(t, index, indexLine(t, dir, "no-transcript", nil)+
		indexLine(t, dir, "there", at("there"))+
		indexLine(t, dir, "compressed", at("compressed"))+
		// A path through a file can't be checked, for any user.
		indexLine(t, dir, "unchecked", at("there/below"))+
		indexLine(t, dir, "gone", at("deleted")))

	if got, want := ids(listJSON(t, "sessions")), "unchecked compressed there no-transcript"; got != want {
		t.Errorf("listed %q, want %q", got, want)
	}
	stdout, _ := list(t, 0, "sessions")
	contains(t, "the list", stdout, "1 session is gone", "`chantier sessions --all`")

	for _, object := range listJSON(t, "sessions", "--all") {
		if want := object["id"] == "gone"; object["gone"] != want {
			t.Errorf("%v has gone = %v, want %v", object["id"], object["gone"], want)
		}
	}
	stdout, _ = list(t, 0, "sessions", "--all")
	if got := strings.Count(stdout, "(gone)"); got != 1 || strings.Count(stdout, "\n") != 5 {
		t.Errorf("--all printed\n%s\nwant 5 sessions, 1 marked as gone", stdout)
	}
}

func TestSessionsJSONFields(t *testing.T) {
	dir, index := listHome(t)
	put(t, index, indexLine(t, dir, "bare", nil)+
		indexLine(t, dir, "full", map[string]string{"transcript": "/deleted/full.jsonl", "title": "Fix <this> & that"}))

	want := []map[string]any{
		{
			"harness": "claude-code", "id": "full", "dir": dir, "started": "2026-12-21T09:00:00Z",
			"gone": true, "transcript": "/deleted/full.jsonl", "title": "Fix <this> & that",
		},
		{"harness": "claude-code", "id": "bare", "dir": dir, "started": "2026-12-21T09:00:00Z", "gone": false},
	}
	if got := listJSON(t, "sessions", "--all"); !reflect.DeepEqual(got, want) {
		t.Errorf("printed %v, want %v", got, want)
	}
}

func TestSessionsWithoutAnIndex(t *testing.T) {
	_, index := listHome(t)
	if stdout, _ := list(t, 0, "sessions", "--json"); stdout != "[]\n" {
		t.Errorf("--json printed %q, want []", stdout)
	}
	stdout, _ := list(t, 0, "sessions")
	contains(t, "the list", stdout, "no sessions")
	if _, err := os.Stat(filepath.Dir(index)); !os.IsNotExist(err) {
		t.Errorf("the state directory is there (%v), want nothing created", err)
	}
}

func TestSessionsFailures(t *testing.T) {
	_, index := listHome(t)
	// A directory can't be read as a file, for any user.
	if err := os.MkdirAll(index, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"sessions"}, {"sessions", "--json"}} {
		stdout, stderr := list(t, 1, args...)
		if stdout != "" {
			t.Errorf("run(%q) printed %q, want nothing", args, stdout)
		}
		contains(t, "the error", stderr, index)
	}
	list(t, 2, "sessions", "--nope")
	list(t, 2, "sessions", "--all", "extra")
}

func TestSessionsDoesNotWaitForTheIndex(t *testing.T) {
	dir, index := listHome(t)
	put(t, index, indexLine(t, dir, "s", nil))
	holder, err := os.Open(index)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Close() }()
	if err := flock.Lock(holder, 0); err != nil {
		t.Fatal(err)
	}
	// Waiting for the lock would hang the test: it is held until it ends.
	if got := ids(listJSON(t, "sessions")); got != "s" {
		t.Errorf("listed %q, want the session", got)
	}
}

// hostile is text that would break the list, or act on the terminal, if it
// were printed as it is.
const hostile = "Fix\nthe\t\x1b[31mred\x1b[0m \x1b]0;owned\x07build\x07\r\u009b2J\u202e now"

func TestSessionsKeepsControlCharactersOut(t *testing.T) {
	dir, index := listHome(t)
	put(t, index, indexLine(t, dir, "a\n\x1b[2Jb", map[string]string{"harness": "co\x1bcdex\n", "title": hostile}))
	stdout, _ := list(t, 0, "sessions")
	contains(t, "the list", stdout, "Fix the red build now", "codex", "a b")
	if strings.Count(stdout, "\n") != 1 || strings.ContainsAny(stdout, "\x1b\x07\r\t\u009b\u202e") {
		t.Errorf("printed %q, want one line without control characters", stdout)
	}
}

func TestSessionsUsesTheStateDirectory(t *testing.T) {
	dir, _ := listHome(t)
	t.Setenv(state.EnvVar, "")
	put(t, filepath.Join(filepath.Dir(dir), ".local", "state", "chantier", sessions.IndexName), indexLine(t, dir, "s", nil))
	if got := ids(listJSON(t, "sessions")); got != "s" {
		t.Errorf("listed %q, want the session in the default state directory", got)
	}
}
