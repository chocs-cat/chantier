package notes

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/chocs-cat/chantier/internal/frontmatter"
)

var created = time.Date(2026, 12, 29, 23, 30, 5, 999, time.FixedZone("", 3600))

func note(subject, body string) Note {
	return Note{Subject: subject, Created: created, Dir: "/work", Body: body}
}

// add adds a note and returns the path of its file.
func add(t *testing.T, dir string, n Note) string {
	t.Helper()
	path, err := Add(dir, n)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// readBack returns the fields and the body of a note's file.
func readBack(t *testing.T, path string) (map[string]any, string) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	front, body, ok := frontmatter.Split(content)
	if !ok {
		t.Fatalf("%s has no front matter: %q", path, content)
	}
	var fields map[string]any
	if err := yaml.Unmarshal(front, &fields); err != nil {
		t.Fatal(err)
	}
	return fields, string(body)
}

// names returns the names of what is in the folder.
func names(t *testing.T, folder string) []string {
	t.Helper()
	entries, err := os.ReadDir(folder)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var found []string
	for _, entry := range entries {
		found = append(found, entry.Name())
	}
	return found
}

func TestAddReadsBackAsGiven(t *testing.T) {
	subjects := []string{
		`"quoted" and 'quoted'`, "a: b", "a # b", "# a", "été à Noël", "e\u0301te\u0301", "123", "true", "null", "~", "2026-12-29",
		"- a", "---", "[a", "{a", "*a", "&a", "!a", "%a", "@a", "`a`", " spaces around ", "a\tb", "../../etc/passwd", ".hidden", "日本語", "🙂",
		"a\x1b[31mb", strings.Repeat("a b ", 50), strings.Repeat("🙂", 200), strings.Repeat("語", 200),
	}
	bodies := []string{
		"x", "one\n---\ntwo\n---\n", "---\nsubject: other\n---\n", "\n\n  indented\r\n\ttab \n\n", "not UTF-8: \xff\x00", "\ufeffx",
	}
	dir := t.TempDir()
	for i, subject := range subjects {
		body := bodies[i%len(bodies)]
		path := add(t, dir, note(subject, body))
		if filepath.Dir(path) != filepath.Join(dir, "notes") || filepath.Ext(path) != ".md" || strings.HasPrefix(filepath.Base(path), ".") {
			t.Errorf("the note %q is at %s, want a visible .md file directly in notes/", subject, path)
		}
		fields, got := readBack(t, path)
		if fields["subject"] != subject {
			t.Errorf("the subject %q reads back as %#v", subject, fields["subject"])
		}
		if got != body {
			t.Errorf("the body %q reads back as %q", body, got)
		}
	}
	if found := names(t, filepath.Join(dir, "notes")); len(found) != len(subjects) {
		t.Errorf("%d notes left the files %q", len(subjects), found)
	}
}

func TestAddFields(t *testing.T) {
	n := note("x", "x")
	path := add(t, t.TempDir(), n)
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := "---\nsubject: x\ncreated: 2026-12-29T23:30:05+01:00\ndir: /work\n---\nx"; string(content) != want {
		t.Errorf("the file is\n%s\nwant\n%s", content, want)
	}
	n.Harness, n.Session = "codex", "0123"
	fields, _ := readBack(t, add(t, t.TempDir(), n))
	if fields["harness"] != "codex" || fields["session"] != "0123" {
		t.Errorf("the fields are %v, want the harness and the session as text", fields)
	}
}

func TestAddNeverReplaces(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "notes")
	first := add(t, dir, note("same", "first"))
	// A link that leads nowhere has a name too, and so does a temporary file
	// left by a run that was cut short.
	if err := os.Symlink("gone", strings.TrimSuffix(first, ".md")+"-2.md"); err != nil {
		t.Fatal(err)
	}
	left := filepath.Join(folder, ".chantier-"+strings.TrimSuffix(filepath.Base(first), ".md")+"-3.tmp")
	if err := os.WriteFile(left, []byte("left"), 0o600); err != nil {
		t.Fatal(err)
	}

	const count = 20
	paths := make([]string, count)
	errs := make([]error, count)
	var group sync.WaitGroup
	for i := range count {
		group.Go(func() {
			paths[i], errs[i] = Add(dir, note("same", strings.Repeat("x", i+1)))
		})
	}
	group.Wait()
	for i, path := range paths {
		if errs[i] != nil {
			t.Fatal(errs[i])
		}
		if _, body := readBack(t, path); body != strings.Repeat("x", i+1) {
			t.Errorf("%s holds %q, want the note that was added there", path, body)
		}
	}
	if _, body := readBack(t, first); body != "first" {
		t.Errorf("the first note is now %q", body)
	}
	if content, err := os.ReadFile(left); err != nil || string(content) != "left" {
		t.Errorf("the other temporary file is %q, %v", content, err)
	}
	if found := names(t, folder); len(found) != count+3 {
		t.Errorf("notes/ holds %q, want %d entries", found, count+3)
	}
}

func TestAddRefuses(t *testing.T) {
	file := func(t *testing.T, dir string) {
		if err := os.WriteFile(filepath.Join(dir, "notes"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	deadLink := func(t *testing.T, dir string) {
		if err := os.Symlink("gone", filepath.Join(dir, "notes")); err != nil {
			t.Fatal(err)
		}
	}
	missing := func(t *testing.T, dir string) {
		if err := os.Remove(dir); err != nil {
			t.Fatal(err)
		}
	}
	failing := func(t *testing.T, _ string) {
		old := rename
		t.Cleanup(func() { rename = old })
		rename = func(string, string) error { return errors.New("disk on fire") }
	}
	tests := []struct {
		what, subject, body string
		prepare             func(t *testing.T, dir string)
		want                string
	}{
		{"no subject", "", "x", nil, "needs a subject"},
		{"a blank subject", " \t\u202e", "x", nil, "needs a subject"},
		{"a subject too long", strings.Repeat("é", 201), "x", nil, "201 characters"},
		{"a line break", "a\nb", "x", nil, "line break"},
		{"a line break at the end", "a\r", "x", nil, "line break"},
		{"a Unicode line break", "a\u2028b", "x", nil, "line break"},
		{"a subject that isn't text", "a\xff", "x", nil, "valid text"},
		{"no note", "a", "", nil, "empty"},
		{"a blank note", "a", " \n\t\n", nil, "empty"},
		{"no chantier directory", "a", "x", missing, "init`"},
		{"a file at notes", "a", "x", file, "isn't a directory"},
		{"a dead link at notes", "a", "x", deadLink, "leads nowhere"},
		{"a write that fails", "a", "x", failing, "disk on fire"},
	}
	for _, test := range tests {
		t.Run(test.what, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "chantier")
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			if test.prepare != nil {
				test.prepare(t, dir)
			}
			before := names(t, dir)
			path, err := Add(dir, note(test.subject, test.body))
			if err == nil || path != "" || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Add() = %q, %v, want an error with %q", path, err, test.want)
			}
			after := names(t, dir)
			if test.what == "a write that fails" {
				after = names(t, filepath.Join(dir, "notes"))
			}
			if strings.Join(after, " ") != strings.Join(before, " ") {
				t.Errorf("it left %q, want %q", after, before)
			}
		})
	}
}

func TestAddPrivatelyAndThroughALink(t *testing.T) {
	dir, elsewhere := t.TempDir(), t.TempDir()
	path := add(t, dir, note("a", "x"))
	for path, want := range map[string]os.FileMode{path: 0o600, filepath.Dir(path): 0o700 | os.ModeDir} {
		if info, err := os.Stat(path); err != nil || info.Mode() != want {
			t.Errorf("%s is %v, %v, want the mode %v", path, info, err, want)
		}
	}

	if err := os.Rename(filepath.Join(dir, "notes"), filepath.Join(dir, "old")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(dir, "notes")); err != nil {
		t.Fatal(err)
	}
	path = add(t, dir, note("a", "linked"))
	content, err := os.ReadFile(filepath.Join(elsewhere, filepath.Base(path)))
	if err != nil || !bytes.HasSuffix(content, []byte("linked")) {
		t.Errorf("the folder notes leads to has %q, %v, want the note", content, err)
	}
}
