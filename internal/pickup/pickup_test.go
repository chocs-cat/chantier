package pickup

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/chocs-cat/chantier/internal/notes"
)

func put(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

// onPath makes PATH a folder with only stand-ins for these commands, which
// print where they run and their arguments, each ended by a NUL.
func onPath(t *testing.T, commands ...string) {
	t.Helper()
	bin := t.TempDir()
	for _, command := range commands {
		put(t, filepath.Join(bin, command), "#!/bin/sh\nprintf '%s\\0' \"${0##*/}\" \"$PWD\" \"$(/bin/pwd -P)\" \"$@\"\n", 0o755)
	}
	t.Setenv("PATH", bin)
}

func TestHarnesses(t *testing.T) {
	all := []string{"claude", "codex", "agy"}
	tests := []struct {
		name, manifest string
		commands       []string
		want           []string
	}{
		{"all by default", "spec = 1", all, []string{"claude-code", "codex", "antigravity"}},
		{"only enabled ones", "spec = 1\nharnesses.enabled = ['codex']", all, []string{"codex"}},
		{"only those on the PATH", "spec = 1", []string{"agy"}, []string{"antigravity"}},
		{"enabled, but not on the PATH", "spec = 1\nharnesses.enabled = ['codex']", []string{"claude"}, nil},
		{"none enabled", "spec = 1\nharnesses.enabled = []", all, nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			put(t, filepath.Join(dir, "chantier.toml"), test.manifest, 0o644)
			onPath(t, test.commands...)
			got, err := Harnesses(dir)
			if err != nil || !slices.Equal(got, test.want) {
				t.Errorf("Harnesses() = %q, %v, want %q", got, err, test.want)
			}
		})
	}
}

func TestHarnessesReportsTheManifest(t *testing.T) {
	onPath(t, "claude")
	dir := t.TempDir()
	for _, content := range []string{"", "spec = 1\nnope = 1"} { // the first is no file
		if content != "" {
			put(t, filepath.Join(dir, "chantier.toml"), content, 0o644)
		}
		got, err := Harnesses(dir)
		if err == nil || !strings.Contains(err.Error(), "chantier.toml") || len(got) != 0 {
			t.Errorf("with %q, Harnesses() = %q, %v, want an error about chantier.toml", content, got, err)
		}
	}
}

func TestCommand(t *testing.T) {
	onPath(t, "claude", "codex", "agy")
	target, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(t.TempDir(), "linked")
	if err := os.Symlink(target, linked); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(target, "notes/it's a $note.md")
	t.Setenv("PWD", "/stale")

	for _, dir := range []string{target, linked} {
		for subject, shown := range map[string]string{
			`'Fix "$HOME" ; $(x) *'`: `Fix "$HOME" ; $(x) *`,
			`"-p"`:                   "-p",
			`"/clear"`:               "/clear",
			`""`:                     "it's a $note.md",
		} {
			put(t, path, "---\nsubject: "+subject+"\n---\nText.\n", 0o644)
			listed, err := notes.List(dir)
			if err != nil || len(listed) != 1 {
				t.Fatalf("List() = %v, %v", listed, err)
			}
			for name, want := range map[string][]string{
				"claude-code": {"claude"},
				"codex":       {"codex"},
				"antigravity": {"agy", "-i"},
			} {
				cmd, err := Command(dir, name, listed[0])
				if err != nil {
					t.Fatal(err)
				}
				out, err := cmd.Output()
				if err != nil {
					t.Fatal(err)
				}
				got := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
				want = slices.Concat(want[:1], []string{dir, target}, want[1:])
				if len(got) != len(want)+1 || !slices.Equal(got[:len(want)], want) {
					t.Fatalf("%s got %q, want %q and one message", name, got, want)
				}
				message := got[len(want)]
				if start := message[:min(len(message), 80)]; !strings.Contains(start, shown) {
					t.Errorf("the message starts with %q, want %q in it", start, shown)
				}
				if strings.HasPrefix(message, shown) || !strings.Contains(message, filepath.Join(dir, "notes/it's a $note.md")) {
					t.Errorf("the message is %q, want the path in it, and the subject not first", message)
				}
			}
		}
	}
	if _, err := Command(target, "other", notes.Entry{}); err == nil {
		t.Error("an unknown harness gave a command")
	}
}
