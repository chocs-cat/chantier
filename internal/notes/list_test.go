package notes

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode"
)

func put(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func link(t *testing.T, target, path string) {
	t.Helper()
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
}

func list(t *testing.T, dir string) []Entry {
	t.Helper()
	found, err := List(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range found {
		for _, text := range []string{entry.Title, entry.From, entry.Problem, entry.FileName()} {
			if strings.ContainsFunc(text, unicode.IsControl) {
				t.Errorf("%q holds a control character", text)
			}
		}
	}
	return found
}

func titles(entries []Entry) []string {
	var found []string
	for _, entry := range entries {
		found = append(found, entry.Title)
	}
	return found
}

func TestListNewestFirst(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "notes")
	for file, content := range map[string]string{
		"a.md":           "---\nsubject: oldest\ncreated: 2026-12-01T10:00:00Z\ndir: /work/a\nunknown: [1]\n---\nx",
		"b.md":           "---\nsubject: newest\ncreated: \"2026-12-03T00:30:00+02:00\"\n---\n", // before the next in the day, after it in time
		"c.md":           "---\ncreated: 2026-12-02T20:00:00Z\n---\n",
		"d.md":           "Written by hand.",
		"e.md":           "",
		"f.md":           "---\nNo front matter: the line has no end.",
		"g.md":           "---\nsubject: 2026\n---\n",
		"not-a-note.txt": "x",
	} {
		put(t, filepath.Join(folder, file), content)
	}
	put(t, filepath.Join(folder, "folder.md/inner.md"), "x")
	for i, name := range []string{"d.md", "e.md", "f.md", "g.md"} { // each older than the one before
		at := time.Date(2026, 12, 2, 12-i, 0, 0, 0, time.UTC)
		if err := os.Chtimes(filepath.Join(folder, name), at, at); err != nil {
			t.Fatal(err)
		}
	}
	found := list(t, dir)
	want := []string{"newest", "c.md", "d.md", "e.md", "f.md", "2026", "oldest"}
	if got := titles(found); !slices.Equal(got, want) {
		t.Fatalf("listed %q, want %q", got, want)
	}
	for _, entry := range found {
		if entry.Problem != "" {
			t.Errorf("%s has the problem %q", entry.Title, entry.Problem)
		}
	}
	if last := found[len(found)-1]; last.From != "/work/a" || last.Path != filepath.Join(folder, "a.md") {
		t.Errorf("the note is %+v, want its directory and its path", last)
	}
}

func TestListReadsWhatAddWrites(t *testing.T) {
	dir := t.TempDir()
	path := add(t, dir, note("a: \"subject\"", "x"))
	want := Entry{Title: "a: \"subject\"", Added: created.Truncate(time.Second), From: "/work", Path: path}
	found := list(t, dir)
	if len(found) != 1 || !found[0].Added.Equal(want.Added) {
		t.Fatalf("listed %+v, want %+v", found, want)
	}
	if found[0].Added = want.Added; found[0] != want {
		t.Errorf("listed %+v, want %+v", found[0], want)
	}
}

func TestListNamesWhatCannotBeRead(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "notes")
	put(t, filepath.Join(folder, "good.md"), "---\nsubject: good\n---\n")
	put(t, filepath.Join(folder, "yaml.md"), "---\nsubject: [\n---\n")
	put(t, filepath.Join(folder, "time.md"), "---\nsubject: x\ncreated: yesterday\n---\n")
	put(t, filepath.Join(folder, "text.md"), "---\njust text\n---\n")
	link(t, "gone", filepath.Join(folder, "dead.md"))
	if err := syscall.Mkfifo(filepath.Join(folder, "pipe.md"), 0o600); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"good": "", "yaml.md": "front matter", "time.md": "front matter", "text.md": "front matter",
		"dead.md": "leads nowhere", "pipe.md": "isn't a file",
	}
	if os.Getuid() != 0 { // no mode stops root
		put(t, filepath.Join(folder, "locked.md"), "x")
		if err := os.Chmod(filepath.Join(folder, "locked.md"), 0); err != nil {
			t.Fatal(err)
		}
		want["locked.md"] = "permission denied"
	}
	found := list(t, dir)
	if len(found) != len(want) {
		t.Errorf("listed %q, want %d notes", titles(found), len(want))
	}
	for _, entry := range found {
		problem, ok := want[entry.Title]
		if !ok || (problem == "") != (entry.Problem == "") || !strings.Contains(entry.Problem, problem) {
			t.Errorf("%s has the problem %q, want one with %q", entry.Title, entry.Problem, problem)
		}
		if entry.Added.IsZero() {
			t.Errorf("%s has no time", entry.Title)
		}
	}
}

func TestListThroughLinks(t *testing.T) {
	dir, elsewhere := t.TempDir(), t.TempDir()
	put(t, filepath.Join(elsewhere, "real/target"), "---\nsubject: linked\n---\n")
	if err := os.Mkdir(filepath.Join(elsewhere, "folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	link(t, "../real/target", filepath.Join(elsewhere, "folder/note.md"))
	link(t, "../real", filepath.Join(elsewhere, "folder/a-folder.md"))
	link(t, filepath.Join(elsewhere, "folder"), filepath.Join(dir, "notes"))
	if got := titles(list(t, dir)); !slices.Equal(got, []string{"linked"}) {
		t.Errorf("listed %q, want only the linked note", got)
	}
}

func TestListWithoutNotes(t *testing.T) {
	dir := t.TempDir()
	for _, what := range []string{"a missing notes/", "an empty one"} {
		if found := list(t, dir); len(found) != 0 {
			t.Errorf("%s: listed %+v", what, found)
		}
		_ = os.Mkdir(filepath.Join(dir, "notes"), 0o755)
	}
}

func TestListSaysWhyItCannot(t *testing.T) {
	for want, prepare := range map[string]func(path string){
		"isn't a directory": func(path string) { put(t, path, "mine") },
		"leads nowhere":     func(path string) { link(t, "gone", path) },
		"permission denied": func(path string) {
			if os.Getuid() == 0 {
				t.Skip("root can read everything")
			}
			if err := os.Mkdir(path, 0o300); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(want, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "a\x1b[31mb")
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			prepare(filepath.Join(dir, "notes"))
			found, err := List(dir)
			if len(found) != 0 || err == nil || !strings.Contains(err.Error(), want) || strings.ContainsRune(err.Error(), '\x1b') {
				t.Errorf("listed %+v, %v, want a printable error with %q", found, err, want)
			}
		})
	}
}

func TestListShowsNoControlCharacters(t *testing.T) {
	dir := t.TempDir()
	add(t, dir, Note{Subject: "a\x1b[31m\u202eb", Created: created, Dir: "/w\nx\x07", Body: "x"})
	put(t, filepath.Join(dir, "notes/\x1b[2Jred\n.md"), "x")
	put(t, filepath.Join(dir, "notes/bad\x1b[2J.md"), "---\n\x1b: [\n---\n")
	if got := titles(list(t, dir)); !slices.Contains(got, "ab") || !slices.Contains(got, "red .md") || !slices.Contains(got, "bad.md") {
		t.Errorf("listed %q", got)
	}
}

func TestCheckFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "notes/a.md")
	put(t, path, "x")
	entry := list(t, dir)[0]
	if err := entry.CheckFile(); err != nil {
		t.Error(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := entry.CheckFile(); err == nil || !strings.Contains(err.Error(), "no longer there") {
		t.Errorf("for a note that is gone, the error is %v", err)
	}
	link(t, "gone", path)
	if err := entry.CheckFile(); err == nil || !strings.Contains(err.Error(), "leads nowhere") {
		t.Errorf("for a dead link, the error is %v", err)
	}
}
