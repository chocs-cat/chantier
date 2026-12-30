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

const question = "Install it?"

func TestOffersThePlugin(t *testing.T) {
	dir, bin := withAgy(t, "")
	standIn(t, bin, "codex", `echo '{"installed": [], "available": []}'`)
	m := openLooked(t, dir)
	checkScreen(t, m, "Codex and Antigravity don't have it", question, "i install", "m not now", "x don't ask again", "No skills")
	checkFits(t, m)

	// Only one of them can be installed.
	m, cmd := press(t, m, 'i')
	checkScreen(t, m, "Installing chantier's plugin in Codex and Antigravity")
	checkGone(t, m, question)
	m = finish(t, m, cmd)
	checkScreen(t, m, "Installed chantier's plugin in Antigravity.", "Can't install chantier's plugin in Codex", "doesn't list")
	checkGone(t, m, "Installing")
	checkFits(t, m)
	if got := content(t, filepath.Join(bin, "plugins")); !strings.Contains(got, "1.2.3") {
		t.Errorf("Antigravity has %q", got)
	}
}

func TestNotNow(t *testing.T) {
	dir, bin := withAgy(t, "")
	manifest := filepath.Join(dir, "chantier.toml")
	before := content(t, manifest)
	m, cmd := press(t, openLooked(t, dir), 'm')
	checkGone(t, m, question)
	if cmd != nil || content(t, manifest) != before || strings.Contains(content(t, filepath.Join(bin, "calls")), "install") {
		t.Error("it changed something")
	}
	if got := m.farewell(); got != "" {
		t.Errorf("it prints %q", got)
	}
	checkScreen(t, openLooked(t, dir), question)
}

func TestDoNotAskAgain(t *testing.T) {
	dir, _ := withAgy(t, "")
	m, _ := press(t, openLooked(t, dir), 'x')
	checkScreen(t, m, "not to offer the plugin again")
	checkGone(t, m, question)
	if got, want := content(t, filepath.Join(dir, "chantier.toml")), "spec = 1\n\n[plugin]\noffer = false\n"; got != want {
		t.Errorf("chantier.toml holds %q, want %q", got, want)
	}
	if got := m.farewell(); got != "" {
		t.Errorf("it prints %q", got)
	}
	checkGone(t, openLooked(t, dir), question)
}

func TestDoNotAskAgainWhenItCannotBeSaved(t *testing.T) {
	dir, _ := withAgy(t, "")
	manifest := filepath.Join(dir, "chantier.toml")
	const before = "spec = 1\nplugin = {}\n"
	put(t, manifest, before)
	m, _ := press(t, openLooked(t, dir), 'x')
	checkScreen(t, m, "Can't save that", "Quit to get what to add")
	checkFits(t, m)
	after := m.farewell()
	if got := content(t, manifest); got != before {
		t.Errorf("chantier.toml holds %q", got)
	}
	if want := "\n" + manifest + ":\n\n[plugin]\noffer = false\n"; !strings.Contains(after, want) {
		t.Errorf("it printed %q, want %q in it", after, want)
	}
	put(t, manifest, "spec = 1\nplugin = { offer = false }\n")
	if got := m.farewell(); got != "" {
		t.Errorf("once the file has it, it still prints %q", got)
	}
}

// The harnesses can answer whatever the user is doing. The question waits, and
// what is typed meanwhile isn't an answer.
func TestTheOfferWaits(t *testing.T) {
	answers := []rune{'i', 'm', 'x'}
	for name, test := range map[string]struct{ start, end []rune }{
		"a new skill":   {[]rune{'n'}, []rune{tea.KeyEscape}},
		"a deletion":    {[]rune{'d'}, []rune{tea.KeyEscape}},
		"a filter":      {[]rune{'/'}, []rune{tea.KeyEscape}},
		"an editor":     {[]rune{tea.KeyEnter}, nil},
		"instructions":  {[]rune{'a'}, nil},
		"the first key": {nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			dir, bin := withAgy(t, "")
			put(t, filepath.Join(dir, "AGENTS.md"), "")
			putSkill(t, dir, "review", "Review a change.")
			m := openModel(t, dir)
			m.edit = func(string) tea.Cmd { return nil }
			m, _ = pressAll(t, m, test.start...)
			m, _ = send(t, m, m.refreshPlugin()())
			if len(test.start) > 0 {
				checkGone(t, m, question)
			}
			m, _ = pressAll(t, m, answers...)
			m, _ = pressAll(t, m, test.end...)
			if test.start != nil && test.end == nil {
				m, _ = send(t, m, editedMsg{})
			}
			checkScreen(t, m, question)
			// Nor is what is typed as it appears, until the keyboard has rested.
			stale := pausedMsg{m.offer.pauses}
			m, _ = pressAll(t, m, answers...)
			m, _ = send(t, m, stale)
			m, _ = pressAll(t, m, answers...)
			checkScreen(t, m, question)
			if got := content(t, filepath.Join(dir, "chantier.toml")); got != "spec = 1\n" {
				t.Errorf("chantier.toml holds %q", got)
			}
			if got := content(t, filepath.Join(bin, "calls")); strings.Contains(got, "install") {
				t.Errorf("it ran %q", got)
			}
			// Then the other keys still do what they do.
			m, _ = send(t, m, pausedMsg{m.offer.pauses})
			m, _ = press(t, m, tea.KeyTab)
			checkScreen(t, m, "[Notes]", question)
			m, _ = press(t, m, 'm')
			checkGone(t, m, question)
		})
	}
}

// Quitting before the plugin is installed says how to finish that.
func TestQuitsWhileInstalling(t *testing.T) {
	dir, _ := withAgy(t, "")
	m, _ := press(t, openLooked(t, dir), 'i')
	if got, want := m.farewell(), "\nchantier --dir '"+dir+"' plugin install antigravity\n"; !strings.Contains(got, want) {
		t.Errorf("it prints %q, want %q in it", got, want)
	}
}
