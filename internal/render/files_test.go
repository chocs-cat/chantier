package render

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/chocs-cat/chantier/internal/manifest"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// newDir returns a chantier directory with the manifest, at name inside a
// temporary directory, which it returns too.
func newDir(t *testing.T, name, content string) (dir, parent string) {
	t.Helper()
	parent = t.TempDir()
	dir = filepath.Join(parent, name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, manifest.Name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir, parent
}

func files(t *testing.T, dir string) ([]File, []Skipped, error) {
	t.Helper()
	m, err := manifest.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	return Files(m, dir)
}

func mustFiles(t *testing.T, dir string) ([]File, []Skipped) {
	t.Helper()
	list, skipped, err := files(t, dir)
	if err != nil {
		t.Fatal(err)
	}
	return list, skipped
}

// Each golden file holds every file rendered from a manifest, one after the
// other, for a chantier directory in /home/someone.
func TestFiles(t *testing.T) {
	spec, err := os.ReadFile(filepath.Join("..", "..", "docs", "spec.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(string(spec), "```toml\n")
	example, _, found := strings.Cut(rest, "```\n")
	if !found {
		t.Fatal("docs/spec.md has no toml example")
	}
	input := func(name string) string {
		data, err := os.ReadFile(filepath.Join("testdata", name+".toml"))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	tests := []struct {
		golden, dir, manifest string
	}{
		{"spec", ".chantier", example},
		{"servers", ".chantier", input("servers")},
		{"settings", ".chantier", input("settings")},
		{"no-record", ".chantier", input("no-record")},
		{"quoted-directory", `it's "a" $dir`, "spec = 1\n[mcp.servers.x]\ncommand = \"x\"\nenv.A.env = \"B\""},
	}
	for _, tt := range tests {
		t.Run(tt.golden, func(t *testing.T) {
			dir, parent := newDir(t, tt.dir, tt.manifest)
			list, skipped := mustFiles(t, dir)
			var b strings.Builder
			for _, s := range skipped {
				fmt.Fprintf(&b, "skipped %s for %s\n", s.Server, s.Harness)
			}
			for _, f := range list {
				fmt.Fprintf(&b, "=== %s\n%s", f.Path, f.Content)
			}
			got := strings.ReplaceAll(b.String(), parent, "/home/someone")

			path := filepath.Join("testdata", tt.golden+".golden")
			if *update {
				if err := os.WriteFile(path, []byte(got), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("Files() gives\n%s\nwant\n%s", got, want)
			}

			// Maps have no order of their own, so once isn't enough.
			for range 10 {
				if again, _ := mustFiles(t, dir); !reflect.DeepEqual(again, list) {
					t.Fatal("Files() gives other bytes the second time")
				}
			}
		})
	}
}

// The hook reaches chantier with the exact directory, whatever the shell makes
// of the characters in it.
func TestSessionHookRunsInAShell(t *testing.T) {
	dir, parent := newDir(t, "it's \"a\" $HOME `dir` \\ *", "spec = 1")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(parent, "chantier"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}

	type handler struct {
		Type, Command string
		Timeout       int
	}
	type groups struct {
		SessionStart []struct{ Hooks []handler }
	}
	list, _ := mustFiles(t, dir)
	hooks := map[string]handler{}
	for _, f := range list {
		var file struct {
			Hooks    groups
			Chantier struct{ SessionStart []handler }
		}
		var err error
		if strings.HasSuffix(f.Path, ".toml") {
			err = toml.Unmarshal(f.Content, &file)
		} else {
			err = json.Unmarshal(f.Content, &file)
		}
		if err != nil {
			t.Fatal(err)
		}
		switch f.Path {
		case ".claude/settings.json":
			hooks["claude-code"] = file.Hooks.SessionStart[0].Hooks[0]
		case ".codex/config.toml":
			hooks["codex"] = file.Hooks.SessionStart[0].Hooks[0]
		case ".agents/hooks.json":
			hooks["antigravity"] = file.Chantier.SessionStart[0]
		}
	}
	if len(hooks) != 3 {
		t.Fatalf("found the hooks of %d harnesses, want 3", len(hooks))
	}
	for name, hook := range hooks {
		cmd := exec.Command("sh", "-c", hook.Command)
		cmd.Env = append(os.Environ(), "PATH="+parent+":"+os.Getenv("PATH"))
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		if want := "--dir\n" + dir + "\nsessions\nrecord\n" + name + "\n"; string(out) != want {
			t.Errorf("%s's hook gives chantier\n%swant\n%s", name, out, want)
		}
		if hook.Type != "command" || hook.Timeout != hookTimeout {
			t.Errorf("%s's hook is %+v, want a command with a timeout of %d", name, hook, hookTimeout)
		}
	}
}

// localZone is set in the process TestTOMLReadsBack starts for itself.
const localZone = "CHANTIER_TEST_LOCAL_ZONE"

// The library's local dates depend on this machine's offset from UTC, which it
// takes when the process starts, so the test runs in one with an offset too.
func TestTOMLReadsBack(t *testing.T) {
	if os.Getenv(localZone) == "" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestTOMLReadsBack$")
		cmd.Env = append(os.Environ(), localZone+"=1", "TZ=Asia/Kolkata")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("east of UTC: %v\n%s", err, out)
		}
	} else if _, offset := time.Now().Zone(); offset == 0 {
		t.Fatal("this process is in UTC")
	}

	const table = `
"" = "empty"
"a.b \"c\" é" = "\u0000 \u001f \u007f \u0085 \\ \" ' \n\t é"
integers = [0x10, -1, 9223372036854775807]
floats = [1.0, -0.0, 1e100, 5e-324, 0.1, inf, -inf]
dates = [1979-05-27, 07:32:00, 07:32:00.123456, 1979-05-27T07:32:00.5, 1979-05-27T07:32:00Z, 1979-05-27T00:32:00.25-07:00]
date = 1979-05-27
time = 23:59:59
datetime = 1979-05-27T00:00:00
mixed = [1, "x", true, { a = 1979-05-27, b = {} }, [], [{}], [[1], ["y"]]]
inline = [{ a = 1 }, { b = [{ c = 07:32:00 }] }]
[empty]
[[tables]]
[[tables]]
x = 1
[[tables.nested]]
date = 1979-05-27
[tables.nested."deep er"]
y = 2
`
	var want, got map[string]any
	if _, err := toml.Decode(table, &want); err != nil {
		t.Fatal(err)
	}
	dir, _ := newDir(t, ".chantier", "spec = 1\nsessions.record = false\nharnesses.enabled = [\"codex\"]\n[harnesses.codex.config]\n"+
		strings.NewReplacer("[empty]", "[harnesses.codex.config.empty]", "[[tables", "[[harnesses.codex.config.tables", "[tables", "[harnesses.codex.config.tables").Replace(table))
	list, _ := mustFiles(t, dir)
	if _, err := toml.Decode(string(list[0].Content), &got); err != nil {
		t.Fatalf("%v in\n%s", err, list[0].Content)
	}
	// Printed, since a list of tables may come back spelled the other way.
	if g, w := fmt.Sprint(plain(got)), fmt.Sprint(plain(want)); g != w {
		t.Errorf("reads back as\n%s\nwant\n%s", g, w)
	}
}

// plain replaces every list of tables with a list of values.
func plain(value any) any {
	switch v := value.(type) {
	case map[string]any:
		for name, item := range v {
			v[name] = plain(item)
		}
	case []map[string]any:
		list := make([]any, len(v))
		for i, item := range v {
			list[i] = plain(item)
		}
		return list
	case []any:
		for i, item := range v {
			v[i] = plain(item)
		}
	case string:
		return fmt.Sprintf("%q", v)
	case float64, int64:
		return fmt.Sprintf("%T(%v)", v, v)
	}
	return value
}

func TestFilesErrors(t *testing.T) {
	tests := []struct {
		name, dir, content string
		want               []string
	}{
		{"date for JSON", "d", "harnesses.claude-code.settings.a.b = [\"s3cr3t\", {c = 1979-05-27}]", []string{"harnesses.claude-code.settings.a.b.c", "date"}},
		{"time for JSON", "d", "[[harnesses.antigravity.hooks.mine.Stop]]\ntimeout = 07:32:00", []string{"harnesses.antigravity.hooks.mine.Stop.timeout", "time"}},
		{"NaN for JSON", "d", "harnesses.claude-code.settings.\"a b\" = nan", []string{`harnesses.claude-code.settings."a b"`}},
		{"infinity for JSON", "d", "harnesses.claude-code.settings.a = [-inf]", []string{"harnesses.claude-code.settings.a"}},
		{"hook with chantier's name", "d", "harnesses.antigravity.hooks.chantier.Stop = []", []string{"harnesses.antigravity.hooks.chantier"}},
		{"hook with chantier's name, not recording", "d", "sessions.record = false\nharnesses.antigravity.hooks.chantier.Stop = []", []string{"harnesses.antigravity.hooks.chantier"}},
		{"Claude Code hooks", "d", "harnesses.claude-code.settings.hooks = \"s3cr3t\"", []string{"harnesses.claude-code.settings.hooks must"}},
		{"Codex hooks", "d", "[[harnesses.codex.config.hooks]]\na = \"s3cr3t\"", []string{"harnesses.codex.config.hooks must"}},
		{"SessionStart", "d", "harnesses.codex.config.hooks.SessionStart = \"s3cr3t\"", []string{"harnesses.codex.config.hooks.SessionStart must"}},
		{"Codex mcp_servers", "d", "harnesses.codex.config.mcp_servers = \"s3cr3t\"\nmcp.servers.x.command = \"x\"", []string{"harnesses.codex.config.mcp_servers must"}},
		{"${ in the directory", "${HOME}", "harnesses.enabled = []", []string{"${HOME}", "Claude Code"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir, _ := newDir(t, tt.dir, "spec = 1\n"+tt.content)
			list, _, err := files(t, dir)
			if err == nil {
				t.Fatalf("Files() = %+v, want an error", list)
			}
			for _, want := range tt.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q should contain %q", err, want)
				}
			}
			if strings.Contains(err.Error(), "s3cr3t") {
				t.Errorf("error %q shows a value", err)
			}
		})
	}

	// A path macOS wouldn't create.
	if _, _, err := Files(&manifest.Manifest{}, "/home/\xff"); err == nil || !strings.Contains(err.Error(), "UTF-8") {
		t.Errorf("Files() error = %v for a path that isn't UTF-8", err)
	}
}
