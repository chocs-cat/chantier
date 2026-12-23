package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chocs-cat/chantier/internal/home"
	"github.com/chocs-cat/chantier/internal/sessions"
)

// find looks a session up as `chantier sessions resume` does, and returns its
// harness and id.
func find(t *testing.T, dirFlag, id string) string {
	t.Helper()
	dir, err := home.Dir(dirFlag)
	if err != nil {
		t.Fatal(err)
	}
	session, err := findSession(dir, id)
	if err != nil {
		t.Errorf("with --dir %q, %q: %v", dirFlag, id, err)
	}
	return session.Harness + " " + session.ID
}

func TestResumeFindsTheSession(t *testing.T) {
	dir, index := listHome(t)
	put(t, index, indexLine(t, dir, "abc", nil)+
		indexLine(t, dir, "abcdef", nil)+
		indexLine(t, dir, "b-gone", map[string]string{"harness": "codex", "transcript": "/deleted/b.jsonl"})+
		indexLine(t, "/elsewhere", "b-other", nil))

	for id, want := range map[string]string{
		"abc":    "claude-code abc", // complete, though another starts with it
		"abcd":   "claude-code abcdef",
		"b":      "codex b-gone", // the other directory's doesn't count
		"b-gone": "codex b-gone",
	} {
		if got := find(t, "", id); got != want {
			t.Errorf("%q found %q, want %q", id, got, want)
		}
	}
}

func TestResumeFindsTheDirectoryByAnyPath(t *testing.T) {
	userHome, stateDir := setState(t)
	target := t.TempDir()
	linked := home.In(userHome)
	symlink(t, target, linked)
	put(t, filepath.Join(stateDir, sessions.IndexName),
		indexLine(t, linked, "by-link", nil)+indexLine(t, target, "by-path", nil))
	t.Chdir(target)

	check := func(dirFlag string) {
		t.Helper()
		for _, id := range []string{"by-link", "by-path"} {
			if got := find(t, dirFlag, id); got != "claude-code "+id {
				t.Errorf("with --dir %q, %q found %q", dirFlag, id, got)
			}
		}
	}
	for _, dirFlag := range []string{"", ".", target, linked} {
		check(dirFlag)
	}
	t.Setenv(home.EnvVar, target)
	check("")
}

func TestResumeWithSeveralMatches(t *testing.T) {
	dir, index := listHome(t)
	put(t, index, indexLine(t, dir, "ab-one", map[string]string{"title": hostile})+
		indexLine(t, dir, "ab-two", map[string]string{"harness": "codex", "transcript": "/deleted/two.jsonl"})+
		indexLine(t, dir, "ab\x1b[2J\nthree", map[string]string{"harness": "co\x1bdex"})+
		indexLine(t, dir, "other", nil)+
		indexLine(t, "/elsewhere", "ab-elsewhere", nil))

	stdout, stderr := list(t, 1, "sessions", "resume", "ab")
	if stdout != "" {
		t.Errorf("printed %q on standard output, want nothing", stdout)
	}
	contains(t, "the error", stderr, "ab-one", "Fix the red build now", "ab-two", "(gone)", "ab three")
	if strings.Contains(stderr, "other") || strings.Contains(stderr, "elsewhere") {
		t.Errorf("the error %q names a session that doesn't match", stderr)
	}
	if strings.ContainsAny(stderr, "\x1b\x07\r\t\u009b\u202e") {
		t.Errorf("the error %q has control characters", stderr)
	}
}

func TestResumeFailures(t *testing.T) {
	dir, index := listHome(t)
	_, stderr := list(t, 1, "sessions", "resume", "a\x1b[2J")
	contains(t, "without an index, the error", stderr, "no session", "`chantier sessions --all`")
	if strings.Contains(stderr, "\x1b") {
		t.Errorf("the error %q has control characters", stderr)
	}
	if _, err := os.Stat(filepath.Dir(index)); !os.IsNotExist(err) {
		t.Errorf("the state directory is there (%v), want nothing created", err)
	}

	put(t, index, indexLine(t, dir, "s", nil))
	for _, args := range [][]string{{}, {""}, {"s", "extra"}, {"--nope"}} {
		list(t, 2, append([]string{"sessions", "resume"}, args...)...)
	}

	// A directory can't be read as a file, for any user.
	remove(t, index)
	if err := os.Mkdir(index, 0o700); err != nil {
		t.Fatal(err)
	}
	_, stderr = list(t, 1, "sessions", "resume", "s")
	contains(t, "with an unreadable index, the error", stderr, index)
}
