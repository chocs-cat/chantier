package plugin

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/chocs-cat/chantier/internal/harness"
)

// lookAt returns the state of each harness, by name, and checks that looking
// wrote nothing.
func (f fake) lookAt() map[string]Status {
	f.t.Helper()
	all, err := Look(f.t.Context())
	if err != nil {
		f.t.Fatal(err)
	}
	if calls := f.calls(); len(calls) > 0 {
		f.t.Errorf("it ran %q, want only lists", calls)
	}
	if _, err := os.Lstat(f.folder); !os.IsNotExist(err) {
		f.t.Error("it made chantier's folder")
	}
	found := map[string]Status{}
	for i, name := range harness.Names() {
		if all[i].Harness != name {
			f.t.Errorf("harness %d is %s, want %s", i, all[i].Harness, name)
		}
		found[name] = all[i]
	}
	return found
}

func TestLook(t *testing.T) {
	const withToken = "https://token@example.com/me/plugins.git"
	tests := map[string]struct {
		prepare func(f fake, name string)
		want    Status
	}{
		"not installed": {func(fake, string) {}, Status{}},
		"installed":     {func(f fake, name string) { f.has(name, "plugins", "1.2.3", ours, false) }, Status{Installed: true, Version: "1.2.3"}},
		"turned off":    {func(f fake, name string) { f.has(name, "plugins", "1.2.3", ours, true) }, Status{Installed: true, Version: "1.2.3", Off: true}},
		"from elsewhere, without its token": {
			func(f fake, name string) { f.has(name, "plugins", "1.2.3", withToken, false) },
			Status{Installed: true, Version: "1.2.3", Elsewhere: "https://example.com/me/plugins.git"},
		},
	}
	for state, test := range tests {
		t.Run(state, func(t *testing.T) {
			f := newFake(t, harness.Names()...)
			for _, name := range harness.Names() {
				test.prepare(f, name)
			}
			for name, got := range f.lookAt() {
				want := test.want
				want.Harness, want.Found = name, true
				if name == harness.Antigravity {
					want.Elsewhere = "" // it doesn't say
				}
				if got != want {
					t.Errorf("it is %+v, want %+v", got, want)
				}
			}
		})
	}
	t.Run("no harness", func(t *testing.T) {
		for name, got := range newFake(t).lookAt() {
			if got != (Status{Harness: name}) {
				t.Errorf("it is %+v, want only the name", got)
			}
		}
	})
}

// One harness that can't say doesn't hide the others.
func TestLookFailures(t *testing.T) {
	const codexList = "plugin list --marketplace chantier --available --json"
	tests := map[string]struct {
		prepare func(f fake)
		want    string
	}{
		"fails":               {func(f fake) { f.set(harness.Codex, "fail", codexList) }, "failed: Error: the reason"},
		"prints no JSON":      {func(f fake) { f.set(harness.Codex, "plugins", "Update available!") }, "expects"},
		"prints other JSON":   {func(f fake) { f.set(harness.Codex, "plugins", `{"plugins": []}`) }, "expects"},
		"prints another type": {func(f fake) { f.set(harness.Codex, "plugins", `[]`) }, "expects"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFake(t, harness.Names()...)
			f.has(harness.ClaudeCode, "plugins", "1.2.3", ours, false)
			f.has(harness.Antigravity, "plugins", "1.2.3", ours, false)
			test.prepare(f)
			found := f.lookAt()
			if err := found[harness.Codex].Err; err == nil || !strings.Contains(err.Error(), test.want) || strings.ContainsAny(err.Error(), "\n\x1b") {
				t.Errorf("the error is %q, want one line with %q", err, test.want)
			}
			for _, name := range []string{harness.ClaudeCode, harness.Antigravity} {
				if got := found[name]; got.Err != nil || got.Version != "1.2.3" {
					t.Errorf("%s is %+v, want it installed", name, got)
				}
			}
		})
	}
}

func TestLookAtOneThatCannotLoad(t *testing.T) {
	f := newFake(t, harness.ClaudeCode)
	f.set(harness.ClaudeCode, "markets", captured(t, "claude-markets.json", "", ours, false))
	f.set(harness.ClaudeCode, "plugins", captured(t, "claude-broken.json", "1.2.3", ours, false))
	if got := f.lookAt()[harness.ClaudeCode]; got.Err == nil || !strings.Contains(got.Err.Error(), "cache-miss") || !got.Replaceable {
		t.Errorf("it is %+v, want Claude Code's error, which installing gets past", got)
	}
}

// It is the only harness, so nothing depends on how fast another answers.
func TestLookStopsWaiting(t *testing.T) {
	f := newFake(t, harness.Codex)
	f.set(harness.Codex, "hang", "plugin list --marketplace chantier --available --json")
	limit := listLimit
	t.Cleanup(func() { listLimit = limit })
	listLimit = 100 * time.Millisecond
	if err := f.lookAt()[harness.Codex].Err; err == nil || !strings.Contains(err.Error(), "longer than") {
		t.Errorf("the error is %v, want one that says it took too long", err)
	}
}
