package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// agyWith is a stand-in for Antigravity that keeps the plugin as it does: a copy
// of what the folder holds when it is installed. It waits before it lists while
// there is a file wait, and doesn't install while there is one fail.
const agyWith = `bin=${0%/*}
echo "$*" >>"$bin/calls"
case "$*" in
"plugin list --json")
	while [ -f "$bin/wait" ]; do /bin/sleep 0.01; done
	/bin/cat "$bin/plugins" 2>/dev/null || echo '[]' ;;
"plugin install "*)
	if [ -f "$bin/fail" ]; then echo 'no room left' >&2; exit 1; fi
	while read -r line; do case $line in '"version"'*) version=${line#*: \"}; version=${version%\",} ;; esac; done <"$3/plugin.json"
	echo "[{\"name\": \"chantier\", \"enabled\": true, \"version\": \"$version\"}]" >"$bin/plugins" ;;
esac`

// withAgy sets up a home where Antigravity is the only harness, with this
// version of the plugin unless it is empty. It returns a chantier directory and
// the folder of the stand-in.
func withAgy(t *testing.T, version string) (dir, bin string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	dir = t.TempDir()
	put(t, filepath.Join(dir, "chantier.toml"), "spec = 1\n")
	bin = withHarnesses(t, agyWith, "agy")
	if version != "" {
		put(t, filepath.Join(bin, "plugins"), fmt.Sprintf(`[{"name": "chantier", "enabled": true, "version": %q}]`, version))
	}
	return dir, bin
}

func content(t *testing.T, path string) string {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(text)
}

// openLooked returns the model once it has looked for the plugin.
func openLooked(t *testing.T, dir string) model {
	t.Helper()
	m := openModel(t, dir)
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	return finish(t, m, m.refreshPlugin())
}

func TestRefreshesThePlugin(t *testing.T) {
	dir, bin := withAgy(t, "1.2.2")
	m := openLooked(t, dir)
	checkScreen(t, m, "Updated chantier's plugin in Antigravity")
	checkFits(t, m)
	if got := content(t, filepath.Join(bin, "plugins")); !strings.Contains(got, "1.2.3") {
		t.Errorf("Antigravity has %s", got)
	}
	// Then there is nothing left to do or to say.
	m = openLooked(t, dir)
	checkGone(t, m, "plugin")
}

func TestReportsAFailedRefresh(t *testing.T) {
	dir, bin := withAgy(t, "1.2.2")
	put(t, filepath.Join(bin, "fail"), "")
	m := openLooked(t, dir)
	checkScreen(t, m, "Can't install chantier's plugin in Antigravity", "no room left", "No skills")
	checkFits(t, m)
}

// The command that repairs a plugin is printed once the TUI is gone, in one piece.
func TestReportsAPluginThatCannotLoad(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "a-long-path-with-hyphens", "that-does-not-fit-in-80-columns", "mine")
	put(t, filepath.Join(dir, "chantier.toml"), "spec = 1\n")
	bin := withHarnesses(t, `case "$*" in
"plugin list --json") echo '[{"id": "chantier@chantier", "scope": "user", "errors": ["cache-miss"]}]' ;;
"plugin marketplace list --json") echo '[]' ;;
*) : >"$0.changed" ;;
esac`, "claude")
	m := openLooked(t, dir)
	checkScreen(t, m, "Can't check chantier's plugin in Claude Code", "cache-miss", "Quit")
	checkFits(t, m)
	lines := strings.Split(runKeys(t, dir, "cache-miss", "q"), "\n")
	if want := "chantier --dir '" + dir + "' plugin install claude-code"; !slices.Contains(lines, want) {
		t.Errorf("no line is %q:\n%s", want, strings.Join(lines, "\n"))
	}
	if exists(filepath.Join(bin, "claude.changed")) {
		t.Error("it repaired the plugin by itself")
	}
}

// A report waits while the user does something else, and doesn't take away what
// the screen says already.
func TestAReportWaits(t *testing.T) {
	const report = "Updated chantier's plugin"
	for name, during := range map[string][]rune{
		"a deletion": {'d'}, "a new skill": {'n'}, "a filter": {'/', 'r'},
	} {
		t.Run(name, func(t *testing.T) {
			dir, _ := withAgy(t, "1.2.2")
			putSkill(t, dir, "review", "Review a change.")
			m, _ := pressAll(t, openModel(t, dir), during...)
			m = finish(t, m, m.refreshPlugin())
			checkGone(t, m, report)
			m, _ = press(t, m, tea.KeyEscape)
			checkScreen(t, m, report)
			m, _ = press(t, m, 'j')
			checkGone(t, m, report)
		})
	}
	t.Run("a notice", func(t *testing.T) {
		dir, _ := withAgy(t, "1.2.2")
		m, _ := press(t, openModel(t, dir), 'a')
		m = finish(t, m, m.refreshPlugin())
		checkScreen(t, m, "AGENTS.md is missing", report)
	})
}

// A harness that doesn't answer holds up neither the lists nor quitting.
func TestUsableBeforeAHarnessAnswers(t *testing.T) {
	dir, bin := withAgy(t, "1.2.2")
	put(t, filepath.Join(bin, "wait"), "")
	t.Cleanup(func() { _ = os.Remove(filepath.Join(bin, "wait")) })
	started := time.Now()
	after := runKeys(t, dir, "No skills", "aq")
	if took := time.Since(started); took > 15*time.Second {
		t.Errorf("it took %s", took)
	}
	if !strings.Contains(after, "AGENTS.md is missing") {
		t.Errorf("it printed %q", after)
	}
	if got := content(t, filepath.Join(bin, "calls")); strings.Contains(got, "install") {
		t.Errorf("it ran %s", got)
	}
}
