package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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
	onPath(t) // a harness would replace the test process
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
	onPath(t) // a harness would replace the test process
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

// onPath makes PATH a directory that holds only stand-ins for the commands, so
// that no test reaches a real harness.
func onPath(t *testing.T, commands ...string) {
	t.Helper()
	bin := t.TempDir()
	for _, command := range commands {
		symlink(t, os.Args[0], filepath.Join(bin, command))
	}
	t.Setenv("PATH", bin)
}

func TestResumeRunsTheHarness(t *testing.T) {
	dir, index := listHome(t)
	dir, err := filepath.EvalSymlinks(dir) // as the helper reports it
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", filepath.Dir(dir))
	onPath(t, harnessCommands...)
	put(t, index, indexLine(t, dir, "claude-1", nil)+
		indexLine(t, dir, "codex-1", map[string]string{"harness": "codex"})+
		indexLine(t, dir, "agy-1", map[string]string{"harness": "antigravity"})+
		indexLine(t, dir, "gone-1", map[string]string{"transcript": "/deleted/gone.jsonl"}))

	tests := []struct {
		id      string
		command string
		args    []string
	}{
		{"claude-1", "claude", []string{"--resume", "claude-1"}},
		{"cl", "claude", []string{"--resume", "claude-1"}},
		{"cod", "codex", []string{"resume", "codex-1"}},
		{"a", "agy", []string{"-r", "agy-1"}},
		{"gone", "claude", []string{"--resume", "gone-1"}},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			cmd := chantier(t, []string{"PWD=/stale"}, "sessions", "resume", tt.id)
			cmd.Dir = t.TempDir()
			cmd.Stdin = strings.NewReader("typed\n")
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			var exit *exec.ExitError
			if err := cmd.Run(); !errors.As(err, &exit) || exit.ExitCode() != helperExit {
				t.Fatalf("Run() = %v, want the harness's exit status, %d; stderr is %q", err, helperExit, stderr.String())
			}
			// The first line being the helper's says that chantier printed
			// nothing before it.
			first, rest, _ := strings.Cut(stdout.String(), "\n")
			var got started
			if err := json.Unmarshal([]byte(first), &got); err != nil {
				t.Fatalf("the output starts with %q: %v", first, err)
			}
			if rest != "typed\n" || stderr.String() != "helper log\n" {
				t.Errorf("the harness's output is %q and %q, want its input and its log", rest, stderr.String())
			}
			if got.Command != tt.command || !slices.Equal(got.Args, tt.args) {
				t.Errorf("ran %s %q, want %s %q", got.Command, got.Args, tt.command, tt.args)
			}
			if got.Cwd != dir || !slices.Contains(got.Env, "PWD="+dir) {
				t.Errorf("ran in %q with %q, want %q and PWD the same", got.Cwd, got.Env, dir)
			}
		})
	}
}

func TestResumeCannotRunTheHarness(t *testing.T) {
	dir, index := listHome(t)
	onPath(t, "claude", "agy")
	put(t, index, indexLine(t, dir, "no-command", map[string]string{"harness": "codex"})+
		indexLine(t, dir, "unknown", map[string]string{"harness": "new\x1b[2Jharness"}))

	for id, want := range map[string]string{"no-command": `"codex"`, "unknown": `"newharness"`} {
		// In a process of its own: a failure to fail would replace this one.
		cmd := chantier(t, nil, "sessions", "resume", id)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		var exit *exec.ExitError
		if err := cmd.Run(); !errors.As(err, &exit) || exit.ExitCode() != 1 {
			t.Errorf("%s: Run() = %v, want exit status 1", id, err)
		}
		if stdout.Len() != 0 {
			t.Errorf("%s: printed %q on standard output, want nothing", id, stdout.String())
		}
		contains(t, "the error", stderr.String(), id, want)
	}
}
