package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chocs-cat/chantier/internal/manifest"
	"github.com/chocs-cat/chantier/internal/plugin"
)

// agyStandIn keeps the plugin as Antigravity does: a copy, which installing
// again doesn't turn on.
const agyStandIn = `#!/bin/sh
state=${0%/*}/state
case "$*" in
"plugin list --json")
	if [ -f "$state" ]; then . "$state"; echo "[{\"name\": \"chantier\", \"enabled\": $on, \"version\": \"$version\"}]"; else echo '[]'; fi ;;
"plugin install "*)
	on=true
	if [ -f "$state" ]; then . "$state"; fi
	while read -r line; do case $line in '"version"'*) version=${line#*: \"}; version=${version%\",} ;; esac; done <"$3/plugin.json"
	printf 'on=%s version=%s\n' "$on" "$version" >"$state" ;;
"plugin enable chantier") . "$state"; printf 'on=true version=%s\n' "$version" >"$state" ;;
*) exit 9 ;;
esac
`

// pluginHome sets up a home without a chantier directory where Antigravity is
// the only harness that works. Codex is there too, and fails. It returns the
// default chantier directory and the PATH's one folder.
func pluginHome(t *testing.T) (dir, bin string) {
	t.Helper()
	dir, _ = initHome(t)
	t.Setenv("XDG_DATA_HOME", "")
	bin = t.TempDir()
	t.Setenv("PATH", bin)
	for name, script := range map[string]string{
		"agy":   agyStandIn,
		"codex": "#!/bin/sh\necho 'no network today' >&2\nexit 1\n",
	} {
		put(t, filepath.Join(bin, name), script)
		if err := os.Chmod(filepath.Join(bin, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	old := version
	t.Cleanup(func() { version = old })
	version = "1.2.3"
	return dir, bin
}

func TestPluginInstall(t *testing.T) {
	dir, bin := pluginHome(t)
	folder := filepath.Join(filepath.Dir(dir), ".local", "share", "chantier", "plugin")

	// Nothing is written until there is a harness to cover.
	for want, args := range map[string][]string{
		"claude-code, codex, antigravity": {"codex", "nope"},
		"PATH":                            {"claude-code"},
	} {
		status := 1
		if len(args) == 2 {
			status = 2
		}
		_, stderr := initIn(t, status, append([]string{"plugin", "install"}, args...)...)
		contains(t, "stderr", stderr, want)
	}
	put(t, filepath.Join(dir, manifest.Name), "spec =")
	_, stderr := initIn(t, 1, "plugin", "install")
	contains(t, "stderr", stderr, manifest.Name)
	if _, err := os.Lstat(folder); !os.IsNotExist(err) {
		t.Fatalf("a command that failed made %s", folder)
	}

	// Only what the directory enables, then what is named, then every one there.
	put(t, filepath.Join(dir, manifest.Name), "spec = 1\n[harnesses]\nenabled = [\"antigravity\"]\n")
	stdout, stderr := initIn(t, 0, "plugin", "install")
	if !strings.HasPrefix(stdout, "Antigravity: installed 1.2.3\n") || stderr != "" {
		t.Errorf("printed %q and %q", stdout, stderr)
	}
	put(t, filepath.Join(bin, "state"), "on=false version=0.9.0\n")
	stdout, stderr = initIn(t, 1, "plugin", "install", "codex", "antigravity")
	contains(t, "stdout", stdout, "Antigravity: installed 1.2.3 in place of 0.9.0, and turned it on\n")
	contains(t, "stderr", stderr, "Codex: ", "no network today")
	remove(t, dir)
	stdout, stderr = initIn(t, 1, "plugin", "install")
	contains(t, "stdout", stdout, "Antigravity: installed 1.2.3 again\n")
	contains(t, "stderr", stderr, "Codex: ")
}

func TestWhatInstallDid(t *testing.T) {
	for want, before := range map[string]plugin.Status{
		"installed 2.0.0":                                                                {},
		"installed 2.0.0 again, and turned it on":                                        {Installed: true, Version: "2.0.0", Off: true},
		"installed 2.0.0 in place of 3.0.0":                                              {Installed: true, Version: "3.0.0"},
		"installed 2.0.0 in place of 2.0.0 from me/plugins":                              {Installed: true, Version: "2.0.0", Elsewhere: "me/plugins"},
		"installed 2.0.0, and replaced the marketplace of the same name from me/plugins": {Elsewhere: "me/plugins"},
	} {
		if got := whatInstallDid(plugin.Installed{Before: before, Version: "2.0.0"}); got != want {
			t.Errorf("for %+v it says %q, want %q", before, got, want)
		}
	}
}

func TestPlugin(t *testing.T) {
	dir, bin := pluginHome(t)
	stdout, stderr := initIn(t, 1, "plugin")
	want := "Claude Code: `claude` isn't on the PATH\n" +
		"Codex: chantier can't tell: `codex plugin list --marketplace chantier --available --json` failed: no network today\n" +
		"Antigravity: not installed: run `chantier plugin install antigravity`\n"
	if stdout != want || stderr != "" {
		t.Errorf("printed %q and %q, want %q", stdout, stderr, want)
	}
	remove(t, filepath.Join(bin, "codex"))
	put(t, filepath.Join(bin, "state"), "on=false version=0.9.0\n")
	stdout, _ = initIn(t, 0, "plugin")
	contains(t, "stdout", stdout, "Antigravity: installed, version 0.9.0, turned off\n")
	if _, err := os.Lstat(filepath.Join(filepath.Dir(dir), ".local", "share")); !os.IsNotExist(err) {
		t.Error("it wrote the plugin")
	}
}
