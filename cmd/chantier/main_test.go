package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chocs-cat/chantier/internal/home"
)

func TestRunPrintsDir(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(home.EnvVar, filepath.Join(dir, "env"))

	var stdout, stderr bytes.Buffer
	if code := run([]string{"--dir", dir}, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("run() = %d, stderr %q", code, stderr.String())
	}
	if got := strings.TrimSpace(stdout.String()); got != dir {
		t.Errorf("printed %q, want %q", got, dir)
	}
}

func TestRunRejectsRelativeEnv(t *testing.T) {
	t.Setenv(home.EnvVar, "relative")

	var stdout, stderr bytes.Buffer
	if code := run(nil, strings.NewReader(""), &stdout, &stderr); code != 1 {
		t.Fatalf("run() = %d, want 1", code)
	}
	if stdout.Len() != 0 {
		t.Errorf("printed %q on stdout, want nothing", stdout.String())
	}
	if !strings.Contains(stderr.String(), home.EnvVar) {
		t.Errorf("stderr %q should name %s", stderr.String(), home.EnvVar)
	}
}

func TestRunUnknownFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--nope"}, strings.NewReader(""), &stdout, &stderr); code != 2 {
		t.Fatalf("run() = %d, want 2", code)
	}
}

func TestRunUnknownCommand(t *testing.T) {
	for _, args := range [][]string{{"nope"}, {"sessions", "nope"}, {"notes"}, {"notes", "nope"}, {"plugin", "nope"}, {"mcp"}, {"mcp", "nope"}} {
		var stdout, stderr bytes.Buffer
		if code := run(args, strings.NewReader(""), &stdout, &stderr); code != 2 {
			t.Errorf("run(%q) = %d, want 2", args, code)
		}
		if stdout.Len() != 0 || !strings.Contains(stderr.String(), strings.Join(args, " ")) {
			t.Errorf("run(%q) printed %q and %q, want an error naming the command", args, stdout.String(), stderr.String())
		}
	}
}

func TestRunVersion(t *testing.T) {
	old := version
	t.Cleanup(func() { version = old })
	version = "1.2.3"
	// A broken CHANTIER_HOME must not stop --version from answering.
	t.Setenv(home.EnvVar, "relative")

	var stdout, stderr bytes.Buffer
	if code := run([]string{"--version"}, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("run() = %d, stderr %q", code, stderr.String())
	}
	if got := strings.TrimSpace(stdout.String()); got != "chantier 1.2.3" {
		t.Errorf("printed %q, want %q", got, "chantier 1.2.3")
	}
}

func TestVersionStringFallsBack(t *testing.T) {
	old := version
	t.Cleanup(func() { version = old })
	version = ""

	// A test binary's module version is "(devel)" or empty.
	if got := versionString(); got == "" || strings.HasPrefix(got, "v") {
		t.Errorf("versionString() = %q, want a version without a leading v", got)
	}
}
