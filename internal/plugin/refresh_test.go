package plugin

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/chocs-cat/chantier/internal/harness"
)

func TestSortOut(t *testing.T) {
	has := func(version string) Status { return Status{Installed: true, Version: version} }
	const missing, older, alone = "missing", "older", "left alone"
	tests := map[string]struct {
		folder  string // the version there, or "none"
		own     string
		harness Status // but for its name
		want    string
	}{
		"missing":                     {"none", "1.2.3", Status{}, missing},
		"missing, beside the same":    {"1.2.3", "1.2.3", Status{}, missing},
		"missing, beside an older":    {"1.2.2", "1.2.3", Status{}, missing},
		"missing, beside a newer":     {"1.2.4", "1.2.3", Status{}, alone},
		"missing, beside an odd one":  {"1.2.4-rc.1", "1.2.3", Status{}, alone},
		"missing, beside a broken":    {"", "1.2.3", Status{}, alone},
		"missing, only a marketplace": {"none", "1.2.3", Status{Elsewhere: "/x"}, alone},
		"older":                       {"1.2.2", "1.2.3", has("1.2.2"), older},
		"older, by its numbers":       {"none", "0.10.0", has("0.9.12"), older},
		"older, the folder done":      {"1.2.3", "1.2.3", has("1.2.2"), older},
		"older, beside a newer":       {"2.0.0", "1.2.3", has("1.2.2"), alone},
		"the same":                    {"1.2.3", "1.2.3", has("1.2.3"), alone},
		"newer":                       {"1.2.2", "1.2.3", has("1.10.0"), alone},
		"of a version it can't tell":  {"1.2.2", "1.2.3", has("devel"), alone},
		"of no version":               {"1.2.2", "1.2.3", has(""), alone},
		"turned off":                  {"1.2.2", "1.2.3", Status{Installed: true, Version: "1.2.2", Off: true}, alone},
		"from elsewhere":              {"1.2.2", "1.2.3", Status{Installed: true, Version: "1.2.2", Elsewhere: "/x"}, alone},
		"one that can't say":          {"1.2.2", "1.2.3", Status{Err: errors.New("no")}, alone},

		"missing, for a development build":          {"none", "devel", Status{}, missing},
		"missing, for one, beside its own":          {"devel", "devel", Status{}, missing},
		"missing, for one, beside a release":        {"0.0.1", "devel", Status{}, alone},
		"older, for a development build":            {"none", "0.6.1-0.20261230-abc", has("0.6.0"), alone},
		"a development build's, for another of its": {"none", "0.6.1-0.20261230-abc", has("0.6.1-0.20261229-abc"), alone},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			folder := filepath.Join(t.TempDir(), "plugin")
			if test.folder != "none" {
				if err := write(folder, test.folder); err != nil {
					t.Fatal(err)
				}
			}
			s := test.harness
			s.Harness, s.Found = harness.Codex, true
			gone := Status{Harness: harness.Antigravity} // which has no command
			missingIn, olderIn := sortOut([]Status{s, gone}, folder, test.own)
			got := alone
			switch {
			case slices.Equal(missingIn, []string{harness.Codex}) && len(olderIn) == 0:
				got = missing
			case slices.Equal(olderIn, []string{harness.Codex}) && len(missingIn) == 0:
				got = older
			case len(missingIn)+len(olderIn) > 0:
				got = "neither"
			}
			if got != test.want {
				t.Errorf("it is %s (%q, %q), want %s", got, missingIn, olderIn, test.want)
			}
		})
	}
}

// chantierDir returns a chantier directory with this manifest after the version.
func chantierDir(t *testing.T, manifest string) string {
	t.Helper()
	dir := t.TempDir()
	put(t, filepath.Join(dir, "chantier.toml"), "spec = 1\n"+manifest)
	return dir
}

// older sets up the plugin's folder and each harness with an older version, and
// has the harness get 1.2.3 when it is installed.
func (f fake) older(names ...string) {
	f.t.Helper()
	if err := write(f.folder, "1.2.2"); err != nil {
		f.t.Fatal(err)
	}
	for _, name := range names {
		f.has(name, "plugins", "1.2.2", ours, false)
		f.has(name, "installed", "1.2.3", ours, false)
	}
}

func TestRefresh(t *testing.T) {
	for _, offer := range []string{"true", "false"} {
		t.Run("offer = "+offer, func(t *testing.T) {
			f := newFake(t, harness.Names()...)
			f.older(harness.ClaudeCode, harness.Antigravity)
			found, err := Refresh(t.Context(), "1.2.3", chantierDir(t, "plugin.offer = "+offer))
			if err != nil || len(found.Failed) > 0 {
				t.Fatalf("Refresh() = %+v, %v", found, err)
			}
			var wantMissing []string
			if offer == "true" {
				wantMissing = []string{harness.Codex}
			}
			if !slices.Equal(found.Missing, wantMissing) {
				t.Errorf("it is missing in %q, want %q", found.Missing, wantMissing)
			}
			var refreshed []string
			for _, r := range found.Refreshed {
				refreshed = append(refreshed, r.Before.Harness)
				if r.Err != nil {
					t.Errorf("%s: %v", r.Before.Harness, r.Err)
				}
			}
			if want := []string{harness.ClaudeCode, harness.Antigravity}; !slices.Equal(refreshed, want) {
				t.Errorf("it refreshed %q, want %q", refreshed, want)
			}
			if got := versionIn(f.folder); got != "1.2.3" {
				t.Errorf("the folder has the version %q", got)
			}
		})
	}
}

func TestRefreshLeavesAlone(t *testing.T) {
	tests := map[string]struct {
		manifest string
		own      string
		prepare  func(f fake)
	}{
		"missing ones": {"", "1.2.3", func(fake) {}},
		"turned off":   {"", "1.2.3", func(f fake) { f.has(harness.Codex, "plugins", "1.2.2", ours, true) }},
		"elsewhere":    {"", "1.2.3", func(f fake) { f.has(harness.Codex, "plugins", "1.2.2", another, false) }},
		"newer":        {"", "1.2.3", func(f fake) { f.has(harness.Codex, "plugins", "1.2.4", ours, false) }},
		"a newer folder": {"", "1.2.1", func(f fake) {
			f.older()
			f.has(harness.Codex, "plugins", "1.2.0", ours, false)
		}},
		"a development build": {"", "devel", func(f fake) { f.older(harness.Codex) }},
		"one that can't load it": {"", "1.2.3", func(f fake) {
			f.set(harness.ClaudeCode, "markets", captured(f.t, "claude-markets.json", "", ours, false))
			f.set(harness.ClaudeCode, "plugins", captured(f.t, "claude-broken.json", "1.2.2", ours, false))
		}},
		"not enabled":       {"harnesses.enabled = ['antigravity']", "1.2.3", func(f fake) { f.older(harness.Codex) }},
		"a broken manifest": {"x = ", "1.2.3", func(f fake) { f.older(harness.Codex) }},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFake(t, harness.ClaudeCode, harness.Codex)
			test.prepare(f)
			before := versionIn(f.folder)
			found, err := Refresh(t.Context(), test.own, chantierDir(t, test.manifest))
			if err != nil || len(found.Refreshed) > 0 {
				t.Errorf("Refresh() = %+v, %v, want nothing refreshed", found, err)
			}
			if broken := name == "one that can't load it"; broken != (len(found.Failed) == 1) {
				t.Errorf("it reports %+v", found.Failed)
			}
			if calls := f.calls(); len(calls) > 0 {
				t.Errorf("it ran %q", calls)
			}
			if after := versionIn(f.folder); after != before {
				t.Errorf("the folder has the version %q, and had %q", after, before)
			}
			if _, err := os.Lstat(filepath.Join(f.root, "home", ".local", "state")); err == nil {
				t.Error("it made the state directory")
			}
		})
	}
	t.Run("no harness", func(t *testing.T) {
		newFake(t)
		if found, err := Refresh(t.Context(), "1.2.3", chantierDir(t, "")); err != nil || len(found.Missing) > 0 {
			t.Errorf("Refresh() = %+v, %v, want nothing", found, err)
		}
	})
}

// One that fails or hangs doesn't keep the others from being refreshed.
func TestRefreshBesideAFailure(t *testing.T) {
	const list = "plugin list --marketplace chantier --available --json"
	for name, test := range map[string]struct{ file, on, want string }{
		"can't say":     {"fail", list, "the reason"},
		"never answers": {"hang", list, "longer than"},
		"can't install": {"fail", "plugin add chantier@chantier", "the reason"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake(t, harness.Codex, harness.Antigravity)
			f.older(harness.Codex, harness.Antigravity)
			f.set(harness.Codex, test.file, test.on)
			limit := listLimit
			t.Cleanup(func() { listLimit = limit })
			listLimit = 2 * time.Second
			found, err := Refresh(t.Context(), "1.2.3", chantierDir(t, ""))
			if err != nil {
				t.Fatal(err)
			}
			problems := map[string]error{}
			for _, s := range found.Failed {
				problems[s.Harness] = s.Err
			}
			refreshed := false
			for _, r := range found.Refreshed {
				if r.Err != nil {
					problems[r.Before.Harness] = r.Err
				} else if r.Before.Harness == harness.Antigravity {
					refreshed = true
				}
			}
			if err := problems[harness.Codex]; len(problems) != 1 || err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("the problems are %v, want Codex's, with %q", problems, test.want)
			}
			if !refreshed {
				t.Error("the other wasn't refreshed")
			}
		})
	}
}

// Another chantier can have refreshed the plugin between the first look and the
// lock.
func TestRefreshLooksAgain(t *testing.T) {
	f := newFake(t, harness.Codex)
	f.older(harness.Codex)
	f.edit(harness.Codex, "case \"$*\" in\n", "case \"$*\" in\n\"plugin list\"*) /bin/cat plugins; /bin/mv installed plugins 2>/dev/null; exit 0 ;;\n")
	found, err := Refresh(t.Context(), "1.2.3", chantierDir(t, ""))
	if err != nil || len(found.Refreshed) > 0 || len(f.calls()) > 0 {
		t.Errorf("Refresh() = %+v, %v, and it ran %q, want nothing refreshed", found, err, f.calls())
	}
}

// edit changes a harness's stand-in.
func (f fake) edit(name, old, replacement string) {
	f.t.Helper()
	path := filepath.Join(f.root, "bin", commandNames[name])
	script, err := os.ReadFile(path)
	if err != nil {
		f.t.Fatal(err)
	}
	put(f.t, path, strings.Replace(string(script), old, replacement, 1))
}

// Stopping lets the command that runs finish, starts no other, and leaves the
// rest to the next time.
func TestRefreshStopped(t *testing.T) {
	f := newFake(t, harness.Codex, harness.Antigravity)
	f.older(harness.Codex, harness.Antigravity)
	f.edit(harness.Codex, "case \"$*\" in\n", `case "$*" in
"plugin marketplace add"*)
	: >started
	while [ ! -f go ]; do /bin/sleep 0.01; done
	: >finished ;;
esac
case "$*" in
`)
	dir := chantierDir(t, "")
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error)
	go func() {
		_, err := Refresh(ctx, "1.2.3", dir)
		done <- err
	}()
	started, finished := filepath.Join(f.root, "codex.d", "started"), filepath.Join(f.root, "codex.d", "finished")
	for deadline := time.Now().Add(time.Minute); !exists(started); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("it didn't start to install")
		}
	}
	stop()
	put(t, filepath.Join(f.root, "codex.d", "go"), "")
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Errorf("the error is %v", err)
	}
	if !exists(finished) {
		t.Error("the command that ran was cut short")
	}
	if got, want := f.calls(), []string{"codex plugin marketplace add <folder>"}; !slices.Equal(got, want) {
		t.Errorf("it ran %q, want %q", got, want)
	}

	found, err := Refresh(t.Context(), "1.2.3", dir)
	if err != nil || len(found.Refreshed) != 2 || found.Refreshed[0].Err != nil || found.Refreshed[1].Err != nil {
		t.Errorf("the next time, Refresh() = %+v, %v, want both refreshed", found, err)
	}
}

func TestAdd(t *testing.T) {
	f := newFake(t, harness.Names()...)
	// One was installed since the question, and one can't be.
	f.has(harness.ClaudeCode, "plugins", "1.2.3", ours, true)
	f.has(harness.Antigravity, "installed", "1.2.3", ours, false)
	f.set(harness.Codex, "fail", "plugin add chantier@chantier")
	results, err := Add(t.Context(), "1.2.3", harness.Names())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, r := range results {
		got[r.Before.Harness] = r.Err == nil
	}
	if want := map[string]bool{harness.Codex: false, harness.Antigravity: true}; !maps.Equal(got, want) {
		t.Errorf("Add() = %+v, want %v", results, want)
	}
	for _, call := range f.calls() {
		if strings.HasPrefix(call, "claude ") {
			t.Errorf("it ran %q", call)
		}
	}
}

func TestAddBesideANewerOne(t *testing.T) {
	f := newFake(t, harness.Codex)
	if err := write(f.folder, "1.3.0"); err != nil {
		t.Fatal(err)
	}
	if results, err := Add(t.Context(), "1.2.3", []string{harness.Codex}); err == nil || !strings.Contains(err.Error(), "1.3.0") {
		t.Errorf("Add() = %+v, %v, want an error that names the newer version", results, err)
	}
	if got := versionIn(f.folder); got != "1.3.0" || len(f.calls()) > 0 {
		t.Errorf("the folder has the version %q, and it ran %q", got, f.calls())
	}
}
