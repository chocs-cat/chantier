package plugin

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/chocs-cat/chantier/internal/harness"
)

const (
	ours    = "{{folder}}"
	another = "/somewhere/else"
)

// has sets what the stand-in has: the plugin in this state.
func (f fake) has(name, file, version, source string, off bool) {
	f.t.Helper()
	switch name {
	case harness.ClaudeCode:
		if file == "plugins" {
			f.set(name, "markets", captured(f.t, "claude-markets.json", version, source, off))
		}
		f.set(name, file, captured(f.t, "claude-plugins.json", version, source, off))
	case harness.Codex:
		f.set(name, file, captured(f.t, "codex-installed.json", version, source, off))
	case harness.Antigravity:
		f.set(name, file, captured(f.t, "agy-plugins.json", version, source, off))
	}
}

func TestInstall(t *testing.T) {
	const remove = "codex plugin marketplace remove chantier"
	usual := map[string][]string{
		harness.ClaudeCode:  {"claude plugin marketplace add <folder>", "claude plugin install chantier@chantier"},
		harness.Codex:       {"codex plugin marketplace add <folder>", "codex plugin add chantier@chantier"},
		harness.Antigravity: {"agy plugin install <folder>"},
	}
	tests := []struct {
		name     string
		only     string // the one harness it is about
		prepare  func(f fake, name string)
		before   Status // but for its harness, and what Antigravity can't say
		first    string // what Codex takes before the usual commands
		followed string // and Antigravity after them
	}{
		{name: "missing", prepare: func(fake, string) {}},
		{
			name:    "older",
			prepare: func(f fake, name string) { f.has(name, "plugins", "0.0.9", ours, false) },
			before:  Status{Installed: true, Version: "0.0.9"},
		},
		{
			name:    "newer",
			prepare: func(f fake, name string) { f.has(name, "plugins", "99.0.0", ours, false) },
			before:  Status{Installed: true, Version: "99.0.0"},
		},
		{
			name: "turned off",
			prepare: func(f fake, name string) {
				f.has(name, "plugins", "1.2.3", ours, true)
				if name == harness.Antigravity {
					f.has(name, "installed", "1.2.3", ours, true)
					f.has(name, "enabled", "1.2.3", ours, false)
				}
			},
			before:   Status{Installed: true, Version: "1.2.3", Off: true},
			followed: "agy plugin enable chantier",
		},
		{
			name:    "from another marketplace",
			prepare: func(f fake, name string) { f.has(name, "plugins", "3.0.0", another, false) },
			before:  Status{Installed: true, Version: "3.0.0", Elsewhere: another},
			first:   remove,
		},
		{
			name: "only another marketplace", only: harness.Codex,
			prepare: func(f fake, name string) {
				f.set(name, "plugins", captured(f.t, "codex-available.json", "3.0.0", another, false))
			},
			before: Status{Elsewhere: another},
			first:  remove,
		},
		{
			name: "only another marketplace", only: harness.ClaudeCode,
			prepare: func(f fake, name string) {
				f.set(name, "markets", captured(f.t, "claude-markets.json", "3.0.0", another, false))
			},
			before: Status{Elsewhere: another},
		},
	}
	for _, test := range tests {
		for _, name := range harness.Names() {
			if test.only != "" && test.only != name {
				continue
			}
			t.Run(test.name+" in "+name, func(t *testing.T) {
				f := newFake(t, name)
				f.has(name, "installed", "1.2.3", ours, false)
				test.prepare(f, name)
				if name == harness.ClaudeCode && test.before.Installed && test.before.Elsewhere == "" {
					// It reads the folder, so that is where an old version is.
					if err := write(f.folder, test.before.Version); err != nil {
						t.Fatal(err)
					}
					f.has(name, "plugins", "1.2.3", ours, test.before.Off)
				}
				// Claude Code's marketplace leads to the folder once it is added.
				f.repoint(name)

				results, err := Install(t.Context(), "1.2.3", []string{name})
				if err != nil {
					t.Fatal(err)
				}
				before := test.before
				before.Harness, before.Found = name, true
				if name == harness.Antigravity {
					before.Elsewhere = ""
				}
				if got := results[0]; got.Err != nil || got.Before != before || got.Version != "1.2.3" {
					t.Errorf("Install() = %+v, want the state before %+v", got, before)
				}

				want := slices.Clone(usual[name])
				if name == harness.Codex && test.first != "" {
					want = slices.Insert(want, 0, test.first)
				}
				if name == harness.Antigravity && test.followed != "" {
					want = append(want, test.followed)
				}
				if got := f.calls(); !slices.Equal(got, want) {
					t.Errorf("it ran %q, want %q", got, want)
				}
				if got := versionIn(f.folder); got != "1.2.3" {
					t.Errorf("the folder has the version %q", got)
				}
				for _, from := range f.lines("from") {
					if from != filepath.Join(f.root, "home") {
						t.Errorf("it ran a command from %s, want the home directory", from)
					}
				}
			})
		}
	}
}

// repoint has the stand-in for Claude Code list chantier's marketplace once the
// plugin is installed.
func (f fake) repoint(name string) {
	f.t.Helper()
	if name != harness.ClaudeCode {
		return
	}
	path := filepath.Join(f.root, "bin", "claude")
	script, err := os.ReadFile(path)
	if err != nil {
		f.t.Fatal(err)
	}
	f.set(name, "markets.ours", captured(f.t, "claude-markets.json", "", ours, false))
	added := strings.Replace(string(script), "case \"$*\" in\n", "case \"$*\" in\n\"plugin marketplace add \"*) /bin/mv markets.ours markets ;;\n", 1)
	put(f.t, path, added)
}

// A marketplace whose folder is gone is replaced like any other.
func TestInstallOverABrokenOne(t *testing.T) {
	f := newFake(t, harness.ClaudeCode, harness.Codex)
	f.set(harness.ClaudeCode, "markets", captured(t, "claude-markets.json", "", another, false))
	f.set(harness.ClaudeCode, "plugins", captured(t, "claude-broken.json", "3.0.0", another, false))
	f.repoint(harness.ClaudeCode)
	// Codex fails until its marketplace is added again.
	path := filepath.Join(f.root, "bin", "codex")
	script, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	put(t, path, strings.Replace(string(script), "case \"$*\" in\n", `case "$*" in
"plugin marketplace add "*) : >added ;;
"plugin list"*) if [ ! -f added ]; then
	printf 'Error: failed to load configured marketplace snapshot(s):\n- `+"`chantier`"+` at /gone: marketplace root does not contain a supported manifest\n' >&2
	exit 1
fi ;;
esac
case "$*" in
`, 1))
	for _, name := range []string{harness.ClaudeCode, harness.Codex} {
		f.has(name, "installed", "1.2.3", ours, false)
	}
	results, err := Install(t.Context(), "1.2.3", []string{harness.ClaudeCode, harness.Codex})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range results {
		if r.Err != nil {
			t.Errorf("%s: %v", r.Before.Harness, r.Err)
		}
		if r.Before.Err == nil {
			t.Errorf("%s: want what was wrong before", r.Before.Harness)
		}
	}
}

func TestInstallFailures(t *testing.T) {
	f := newFake(t, harness.ClaudeCode, harness.Codex)
	f.set(harness.ClaudeCode, "fail", "plugin install chantier@chantier")
	f.has(harness.Codex, "installed", "1.2.3", ours, false)
	results, err := Install(t.Context(), "1.2.3", []string{harness.Antigravity, harness.ClaudeCode, harness.Codex})
	if err != nil {
		t.Fatal(err)
	}
	if err := results[0].Err; err == nil || !strings.Contains(err.Error(), "PATH") {
		t.Errorf("for a harness that isn't there, the error is %v", err)
	}
	if err := results[1].Err; err == nil || err.Error() != "`claude plugin install chantier@chantier` failed: Error: the reason - on two lines" {
		t.Errorf("for one that fails, the error is %v, want the harness's own reason", err)
	}
	if results[2].Err != nil {
		t.Errorf("the last one failed too: %v", results[2].Err)
	}
}

// A harness that says it worked, and still doesn't have the plugin, is a failure.
func TestInstallChecksAfterwards(t *testing.T) {
	for name, test := range map[string]struct {
		after func(f fake)
		want  string
	}{
		"not there":      {func(fake) {}, "doesn't list"},
		"still off":      {func(f fake) { f.has(harness.Codex, "installed", "1.2.3", ours, true) }, "turned off"},
		"still old":      {func(f fake) { f.has(harness.Codex, "installed", "1.0.0", ours, false) }, "1.0.0"},
		"from there":     {func(f fake) { f.has(harness.Codex, "installed", "1.2.3", another, false) }, another},
		"no list at all": {func(f fake) { f.set(harness.Codex, "installed", "oops") }, "expects"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake(t, harness.Codex)
			test.after(f)
			results, err := Install(t.Context(), "1.2.3", []string{harness.Codex})
			if err != nil {
				t.Fatal(err)
			}
			if err := results[0].Err; err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("the error is %v, want one with %q", err, test.want)
			}
		})
	}
}

func TestInstallNothingThere(t *testing.T) {
	f := newFake(t)
	results, err := Install(t.Context(), "1.2.3", []string{harness.Codex})
	if err != nil || results[0].Err == nil {
		t.Errorf("Install() = %+v, %v, want an error for Codex", results, err)
	}
	if _, err := os.Lstat(filepath.Join(f.root, "home", ".local")); !os.IsNotExist(err) {
		t.Error("it wrote the plugin for no harness")
	}
}

func TestCovered(t *testing.T) {
	newFake(t, harness.ClaudeCode, harness.Antigravity)
	manifest := func(content string) func(t *testing.T, dir string) {
		return func(t *testing.T, dir string) { put(t, filepath.Join(dir, "chantier.toml"), content) }
	}
	tests := map[string]struct {
		prepare func(t *testing.T, dir string)
		want    []string
		err     string
	}{
		"no directory":      {func(*testing.T, string) {}, []string{harness.ClaudeCode, harness.Antigravity}, ""},
		"some enabled":      {manifest("spec = 1\n[harnesses]\nenabled = [\"codex\", \"antigravity\"]\n"), []string{harness.Antigravity}, ""},
		"none on the PATH":  {manifest("spec = 1\n[harnesses]\nenabled = [\"codex\"]\n"), nil, "PATH"},
		"a broken manifest": {manifest("spec ="), nil, "chantier.toml"},
		"no manifest":       {func(t *testing.T, dir string) { put(t, filepath.Join(dir, "x"), "") }, nil, "chantier.toml"},
		"a file":            {func(t *testing.T, dir string) { put(t, dir, "") }, nil, "isn't a directory"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "chantier")
			test.prepare(t, dir)
			got, err := Covered(dir)
			if !slices.Equal(got, test.want) || (err == nil) != (test.err == "") {
				t.Fatalf("Covered() = %q, %v, want %q", got, err, test.want)
			}
			if err != nil && !strings.Contains(err.Error(), test.err) {
				t.Errorf("the error is %q, want one with %q", err, test.err)
			}
		})
	}
}
