package manifest

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// write puts a manifest in a new chantier directory, which it returns.
func write(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, Name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func mustRead(t *testing.T, dir string) *Manifest {
	t.Helper()
	m, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// specExample returns the example in the spec's "chantier.toml" section.
func specExample(t *testing.T) string {
	t.Helper()
	spec, err := os.ReadFile(filepath.Join("..", "..", "docs", "spec.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, rest, found := strings.Cut(string(spec), "```toml\n")
	example, _, closed := strings.Cut(rest, "```\n")
	if !found || !closed {
		t.Fatal("docs/spec.md has no toml example")
	}
	return example
}

func TestReadSpecExample(t *testing.T) {
	want := &Manifest{
		Harnesses: []string{"claude-code", "codex", "antigravity"},
		Settings: map[string]map[string]any{
			"claude-code": {"permissions": map[string]any{"allow": []any{"Bash(git status:*)"}}},
			"codex":       {"model_reasoning_effort": "high"},
		},
		RecordSessions: true,
		OfferPlugin:    true,
		Servers: map[string]Server{
			"github": {
				Command: "github-mcp-server",
				Args:    []string{"stdio"},
				Env: map[string]Value{
					"GITHUB_TOOLSETS":              {Plain: "repos,issues"},
					"GITHUB_PERSONAL_ACCESS_TOKEN": {Ref: "GITHUB_TOKEN"},
				},
				Only: []string{"claude-code", "codex", "antigravity"},
			},
			"figma": {
				URL:     "https://mcp.figma.com/mcp",
				Headers: map[string]Value{},
				Bearer:  "FIGMA_TOKEN",
				Only:    []string{"claude-code", "codex"},
			},
		},
	}
	if got := mustRead(t, write(t, specExample(t))); !reflect.DeepEqual(got, want) {
		t.Errorf("Read() =\n%+v\nwant\n%+v", got, want)
	}
}

func TestReadDefaults(t *testing.T) {
	want := &Manifest{
		Harnesses:      []string{"claude-code", "codex", "antigravity"},
		Settings:       map[string]map[string]any{},
		RecordSessions: true,
		OfferPlugin:    true,
		Servers:        map[string]Server{},
	}
	if got := mustRead(t, write(t, "spec = 1")); !reflect.DeepEqual(got, want) {
		t.Errorf("Read() =\n%+v\nwant\n%+v", got, want)
	}
}

func TestReadChoices(t *testing.T) {
	dir := write(t, `
spec = 1
harnesses.enabled = ["codex", "codex"]
sessions.record = false
plugin.offer = false
[mcp.servers.everywhere]
command = "a"
cwd = "tools/a"
[mcp.servers.nowhere]
command = "b"
cwd = "/srv/b"
only = []
[mcp.servers.web]
url = "https://example.com"
headers = { X-Plain = "", X-Secret = { env = "KEY" } }
`)
	m := mustRead(t, dir)
	if want := []string{"codex"}; !reflect.DeepEqual(m.Harnesses, want) {
		t.Errorf("Harnesses = %q, want %q", m.Harnesses, want)
	}
	if m.RecordSessions {
		t.Error("RecordSessions = true, want false")
	}
	if m.OfferPlugin {
		t.Error("OfferPlugin = true, want false")
	}
	everywhere, nowhere := m.Servers["everywhere"], m.Servers["nowhere"]
	if want := []string{"codex"}; !reflect.DeepEqual(everywhere.Only, want) {
		t.Errorf("Only = %q without a list, want the enabled harnesses, %q", everywhere.Only, want)
	}
	if len(nowhere.Only) != 0 {
		t.Errorf("Only = %q for an empty list, want none", nowhere.Only)
	}
	if want := filepath.Join(dir, "tools", "a"); everywhere.Cwd != want {
		t.Errorf("Cwd = %q for a relative path, want %q", everywhere.Cwd, want)
	}
	if nowhere.Cwd != "/srv/b" {
		t.Errorf("Cwd = %q for an absolute path, want /srv/b", nowhere.Cwd)
	}
	if got, want := m.Servers["web"].Headers, map[string]Value{"X-Plain": {}, "X-Secret": {Ref: "KEY"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("Headers = %+v, want %+v", got, want)
	}

	if m := mustRead(t, write(t, "spec = 1\nharnesses.enabled = []")); len(m.Harnesses) != 0 {
		t.Errorf("Harnesses = %q for an empty list, want none", m.Harnesses)
	}
}

// A harness's copied table is its own: nothing in it is checked, and all of
// it comes out.
func TestReadCopiesHarnessTablesUnchecked(t *testing.T) {
	m := mustRead(t, write(t, `
spec = 1
[harnesses.codex.config]
anything = "${HOME}"
[harnesses.codex.config.mcp_servers.own]
command = "x"
unknown = [1, 2.5, true]
[harnesses.antigravity.hooks]
PreToolUse = [{ command = "check" }]
[mcp.servers.other]
command = "y"
`))
	want := map[string]map[string]any{
		"codex": {
			"anything": "${HOME}",
			"mcp_servers": map[string]any{
				"own": map[string]any{"command": "x", "unknown": []any{int64(1), 2.5, true}},
			},
		},
		"antigravity": {"PreToolUse": []any{map[string]any{"command": "check"}}},
	}
	if !reflect.DeepEqual(m.Settings, want) {
		t.Errorf("Settings =\n%#v\nwant\n%#v", m.Settings, want)
	}
}

// The version is checked before anything else, since a later spec may define
// keys this one doesn't.
func TestReadRefusesOtherSpecs(t *testing.T) {
	for content, want := range map[string]string{
		"future = true":           "spec is missing",
		"spec = 2\nfuture = true": "spec is 2",
		"spec = \"1\"":            "spec must be",
	} {
		if _, err := Read(write(t, content)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Read() of %q: error %v, want %q", content, err, want)
		}
	}
}

func TestReadErrors(t *testing.T) {
	// Stands for a secret pasted into the manifest, which no error may show.
	const secret = "3cr3t" // without its s: an error may quote only the rest
	tests := []struct {
		name    string
		content string   // after "spec = 1"
		want    []string // in the message
	}{
		{"unknown top-level key", "server = 1", []string{"server is not"}},
		{"unknown harness table", "[harnesses.cursor.settings]", []string{"harnesses.cursor", "claude-code"}},
		{"unknown key beside a copied table", "[harnesses.codex.settings]", []string{"harnesses.codex.settings", "config"}},
		{"unknown sessions key", "sessions.recrod = true", []string{"sessions.recrod"}},
		{"unknown plugin key", "plugin.ofer = false", []string{"plugin.ofer", "offer"}},
		{"unknown mcp key", "[mcp.server.x]", []string{"mcp.server "}},
		{"unknown server key", "[mcp.servers.x]\ncommand = \"c\"\nonlyy = []", []string{"mcp.servers.x.onlyy"}},
		{"unknown reference key in env", "[mcp.servers.x]\ncommand = \"c\"\nenv.A = { env = \"B\", default = \"s3cr3t\" }", []string{"mcp.servers.x.env.A.default"}},
		{"unknown reference key in headers", "[mcp.servers.x]\nurl = \"u\"\nheaders.A = { evn = \"s3cr3t\" }", []string{"mcp.servers.x.headers.A.evn"}},
		{"unknown reference key in bearer", "[mcp.servers.x]\nurl = \"u\"\nbearer = { env = \"B\", token = \"s3cr3t\" }", []string{"mcp.servers.x.bearer.token"}},

		{"harnesses as a list", `harnesses = ["codex"]`, []string{"harnesses must be a table"}},
		{"unknown enabled harness", `harnesses.enabled = ["cursor"]`, []string{"harnesses.enabled", `"cursor"`, "claude-code"}},
		{"unknown harness in only", "[mcp.servers.x]\ncommand = \"c\"\nonly = [\"cursor\"]", []string{"mcp.servers.x.only", `"cursor"`}},
		{"mistyped enabled", `harnesses.enabled = "codex"`, []string{"harnesses.enabled must be"}},
		{"mistyped record", `sessions.record = "no"`, []string{"sessions.record must be"}},
		{"mistyped offer", `plugin.offer = "s3cr3t"`, []string{"plugin.offer must be true or false"}},
		{"plugin that isn't a table", "plugin = false", []string{"plugin must be a table"}},
		{"copied table that isn't one", "harnesses.codex.config = 1", []string{"harnesses.codex.config must be"}},
		{"server that isn't a table", "mcp.servers.x = \"s3cr3t\"", []string{"mcp.servers.x must be"}},

		{"server name", "[mcp.servers.\"my server\"]\ncommand = \"c\"", []string{`mcp.servers."my server"`, "server name"}},
		{"command and url", "[mcp.servers.x]\ncommand = \"c\"\nurl = \"u\"", []string{"mcp.servers.x has both"}},
		{"neither command nor url", "[mcp.servers.x]\nonly = []", []string{"mcp.servers.x needs"}},
		{"empty command", "[mcp.servers.x]\ncommand = \"\"", []string{"mcp.servers.x.command is empty"}},
		{"mistyped command", "[mcp.servers.x]\ncommand = [\"c\"]", []string{"mcp.servers.x.command must be"}},
		{"mistyped args", "[mcp.servers.x]\ncommand = \"c\"\nargs = [1]", []string{"mcp.servers.x.args must be"}},
		{"mistyped cwd", "[mcp.servers.x]\ncommand = \"c\"\ncwd = 1", []string{"mcp.servers.x.cwd must be"}},
		{"mistyped env value", "[mcp.servers.x]\ncommand = \"c\"\nenv.A = 1", []string{"mcp.servers.x.env.A must be"}},
		{"env in a url server", "[mcp.servers.x]\nurl = \"u\"\nenv.A = \"s3cr3t\"", []string{"mcp.servers.x.env can't"}},
		{"args in a url server", "[mcp.servers.x]\nurl = \"u\"\nargs = []", []string{"mcp.servers.x.args can't"}},
		{"cwd in a url server", "[mcp.servers.x]\nurl = \"u\"\ncwd = \"d\"", []string{"mcp.servers.x.cwd can't"}},
		{"headers in a command server", "[mcp.servers.x]\ncommand = \"c\"\nheaders.A = \"s3cr3t\"", []string{"mcp.servers.x.headers can't"}},
		{"bearer in a command server", "[mcp.servers.x]\ncommand = \"c\"\nbearer.env = \"B\"", []string{"mcp.servers.x.bearer can't"}},

		{"plain bearer", "[mcp.servers.x]\nurl = \"u\"\nbearer = \"s3cr3t\"", []string{"mcp.servers.x.bearer must be a reference"}},
		{"bearer and Authorization", "[mcp.servers.x]\nurl = \"u\"\nbearer.env = \"B\"\nheaders.authorization = \"s3cr3t\"", []string{"mcp.servers.x.bearer", "Authorization"}},
		{"variable name", "[mcp.servers.x]\ncommand = \"c\"\nenv.\"1A\" = \"s3cr3t\"", []string{"mcp.servers.x.env.1A", "variable name"}},
		{"referenced variable name", "[mcp.servers.x]\ncommand = \"c\"\nenv.A.env = \"s3cr3t-token\"", []string{"mcp.servers.x.env.A.env", "variable name"}},
		{"reference without a name", "[mcp.servers.x]\nurl = \"u\"\nheaders.A = {}", []string{"mcp.servers.x.headers.A must name"}},

		{"${ in command", "[mcp.servers.x]\ncommand = \"${C}\"", []string{"mcp.servers.x.command", "${"}},
		{"${ in args", "[mcp.servers.x]\ncommand = \"c\"\nargs = [\"a\", \"s3cr3t ${A}\"]", []string{"mcp.servers.x.args", "${"}},
		{"${ in env", "[mcp.servers.x]\ncommand = \"c\"\nenv.A = \"s3cr3t ${A}\"", []string{"mcp.servers.x.env.A", "${"}},
		{"${ in cwd", "[mcp.servers.x]\ncommand = \"c\"\ncwd = \"${D}\"", []string{"mcp.servers.x.cwd", "${"}},
		{"${ in url", "[mcp.servers.x]\nurl = \"https://${H}\"", []string{"mcp.servers.x.url", "${"}},
		{"${ in headers", "[mcp.servers.x]\nurl = \"u\"\nheaders.A = \"s3cr3t ${A}\"", []string{"mcp.servers.x.headers.A", "${"}},

		{"server declared twice", "[mcp.servers.x]\ncommand = \"c\"\n[harnesses.codex.config.mcp_servers.x]\ncommand = \"c\"", []string{"mcp.servers.x", "harnesses.codex.config"}},

		{"unquoted value", "[mcp.servers.x]\nurl = \"u\"\nbearer = s3cr3t", []string{"line 4"}},
		{"unquoted number", "[mcp.servers.x]\nurl = \"u\"\nbearer = 0s3cr3t", []string{"line 4"}},
		{"unclosed string", "[mcp.servers.x]\ncommand = \"c\"\nenv.A = \"s3cr3t\n", []string{"line 4"}},
		{"bad escape", "[mcp.servers.x]\ncommand = \"c\"\nenv.A = \"\\us3cr3t\"\n", []string{"line 4"}},
		{"repeated key", "[mcp.servers.x]\ncommand = \"c\"\nenv.A = \"s3cr3t\"\nenv.A = \"s3cr3t\"", []string{"line 5", "mcp.servers.x.env.A"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := write(t, "spec = 1\n"+tt.content)
			m, err := Read(dir)
			if err == nil {
				t.Fatalf("Read() = %+v, want an error", m)
			}
			for _, want := range append(tt.want, filepath.Join(dir, Name)) {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q should contain %q", err, want)
				}
			}
			if strings.Contains(err.Error(), secret) {
				t.Errorf("error %q shows a secret", err)
			}
		})
	}
}

func TestReadMissingFile(t *testing.T) {
	dir := t.TempDir()
	if _, err := Read(dir); err == nil || !strings.Contains(err.Error(), filepath.Join(dir, Name)) {
		t.Errorf("Read() error = %v, want one naming the file", err)
	}
}
