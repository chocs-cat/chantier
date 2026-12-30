package manifest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStopOffering(t *testing.T) {
	const top = "# Mine.\nspec = 1 # the first\n"
	tests := map[string]struct{ old, want string }{
		"no table":              {top, top + "\n[plugin]\noffer = false\n"},
		"no final newline":      {"spec = 1\n[sessions]\nrecord = false # so", "spec = 1\n[sessions]\nrecord = false # so\n\n[plugin]\noffer = false\n"},
		"CRLF":                  {"spec = 1\r\n[mcp]\r\n# x\r\n", "spec = 1\r\n[mcp]\r\n# x\r\n\r\n[plugin]\r\noffer = false\r\n"},
		"one line":              {"spec = 1", "spec = 1\n\n[plugin]\noffer = false\n"},
		"an empty table":        {top + "[plugin] # none\n\n# Next.\n[mcp]\n", top + "[plugin] # none\noffer = false\n\n# Next.\n[mcp]\n"},
		"an empty table, CRLF":  {"spec = 1\r\n[plugin]\r\n[mcp]\r\n", "spec = 1\r\n[plugin]\r\noffer = false\r\n[mcp]\r\n"},
		"an empty table at end": {top + "  [ \"plugin\" ]", top + "  [ \"plugin\" ]\noffer = false\n"},
		"a header in a string": {
			"spec = 1\n[harnesses.codex.config]\na = '''\n[plugin]\n'''\n[plugin]\n",
			"spec = 1\n[harnesses.codex.config]\na = '''\n[plugin]\n'''\n[plugin]\noffer = false\n",
		},
		"a header only in a string": {
			"spec = 1\nharnesses.codex.config.a = '''\n[plugin]\n'''\n",
			"spec = 1\nharnesses.codex.config.a = '''\n[plugin]\n'''\n\n[plugin]\noffer = false\n",
		},
		"dates":        {"spec = 1\n[harnesses.codex.config]\na = 2026-12-30T10:00:00+01:00\nb = 10:00:00\n", "spec = 1\n[harnesses.codex.config]\na = 2026-12-30T10:00:00+01:00\nb = 10:00:00\n\n[plugin]\noffer = false\n"},
		"saved before": {top + "plugin.offer = false\n", top + "plugin.offer = false\n"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			dir := write(t, test.old)
			path := filepath.Join(dir, Name)
			if err := os.Chmod(path, 0o640); err != nil {
				t.Fatal(err)
			}
			before := mustRead(t, dir)
			if err := StopOffering(dir); err != nil {
				t.Fatal(err)
			}
			check(t, dir, test.want, 0o640)
			if after := mustRead(t, dir); after.OfferPlugin || after.RecordSessions != before.RecordSessions {
				t.Errorf("it reads as %+v, and was %+v", after, before)
			}
		})
	}
}

// check checks the manifest's content and mode, and that nothing is beside it.
func check(t *testing.T, dir, want string, mode os.FileMode) {
	t.Helper()
	path := filepath.Join(dir, Name)
	if got, err := os.ReadFile(path); err != nil || string(got) != want {
		t.Errorf("the file holds %q, %v, want %q", got, err, want)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != mode {
		t.Errorf("the file is %v, %v, want the mode %v", info, err, mode)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Errorf("the directory holds %v, %v, want only the manifest", entries, err)
	}
}

func TestStopOfferingThroughALink(t *testing.T) {
	theirs, dir := write(t, "spec = 1\n"), t.TempDir()
	link := filepath.Join(dir, Name)
	if err := os.Symlink(filepath.Join(theirs, Name), link); err != nil {
		t.Fatal(err)
	}
	if err := StopOffering(dir); err != nil {
		t.Fatal(err)
	}
	const want = "spec = 1\n\n[plugin]\noffer = false\n"
	check(t, theirs, want, 0o600)
	check(t, dir, want, 0o600)
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link is %v, %v", info, err)
	}
}

func TestStopOfferingRefuses(t *testing.T) {
	tests := map[string]struct {
		content             string
		fileMode, directory os.FileMode
	}{
		"offered on purpose": {"spec = 1\n[plugin]\noffer = true\n", 0o600, 0o700},
		"an inline table":    {"spec = 1\nplugin = {}\n", 0o600, 0o700},
		"a broken file":      {"spec =\n", 0o600, 0o700},
		"a read-only file":   {"spec = 1\n", 0o400, 0o700},
		"a read-only folder": {"spec = 1\n", 0o600, 0o500},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			if os.Getuid() == 0 && strings.HasPrefix(name, "a read-only") {
				t.Skip("root can write anywhere")
			}
			dir := write(t, test.content)
			for path, mode := range map[string]os.FileMode{filepath.Join(dir, Name): test.fileMode, dir: test.directory} {
				if err := os.Chmod(path, mode); err != nil {
					t.Fatal(err)
				}
			}
			t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
			if err := StopOffering(dir); err == nil || !strings.Contains(err.Error(), "offer = false") || !strings.Contains(err.Error(), "[plugin]") {
				t.Errorf("the error is %v, want one that says what to put in the file", err)
			}
			check(t, dir, test.content, test.fileMode)
		})
	}
}
