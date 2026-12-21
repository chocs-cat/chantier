package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDir(t *testing.T) {
	userHome := t.TempDir()
	t.Setenv("HOME", userHome)
	elsewhere := t.TempDir()
	fallback := filepath.Join(userHome, ".local", "state", "chantier")

	tests := []struct {
		name string
		env  string
		want string
	}{
		{name: "empty", env: "", want: fallback},
		{name: "relative", env: "some/where", want: fallback},
		{name: "absolute", env: elsewhere, want: filepath.Join(elsewhere, "chantier")},
		{name: "absolute and missing", env: filepath.Join(elsewhere, "new"), want: filepath.Join(elsewhere, "new", "chantier")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(EnvVar, tt.env)
			got, err := Dir()
			if err != nil {
				t.Fatalf("Dir() error: %v", err)
			}
			if got != tt.want {
				t.Errorf("Dir() = %q, want %q", got, tt.want)
			}
			checkMode(t, got, os.ModeDir|0o700)
		})
	}

	t.Run("unset", func(t *testing.T) {
		t.Setenv(EnvVar, elsewhere) // restores the variable afterwards
		if err := os.Unsetenv(EnvVar); err != nil {
			t.Fatal(err)
		}
		if got, err := Dir(); err != nil || got != fallback {
			t.Errorf("Dir() = %q, %v, want %q", got, err, fallback)
		}
	})
}

func TestLogAppendsPrivately(t *testing.T) {
	t.Setenv(EnvVar, t.TempDir())
	for _, message := range []string{"first problem", "second problem"} {
		if err := Log(message); err != nil {
			t.Fatalf("Log(%q) error: %v", message, err)
		}
	}
	dir, err := Dir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, LogName)
	checkMode(t, path, 0o600)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 || !strings.HasSuffix(lines[0], " first problem") || !strings.HasSuffix(lines[1], " second problem") {
		t.Errorf("log holds %q, want one line per problem", data)
	}
}

func checkMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode() != want {
		t.Errorf("%s has mode %v, want %v", path, info.Mode(), want)
	}
}
