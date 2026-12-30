package tui

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// withHarnesses makes PATH a folder with only stand-ins for these commands,
// which run the script, so that no test reaches a real harness. It returns the
// folder.
func withHarnesses(t *testing.T, script string, commands ...string) string {
	t.Helper()
	bin := t.TempDir()
	for _, command := range commands {
		standIn(t, bin, command, script)
	}
	t.Setenv("PATH", bin)
	return bin
}

// openNotesToStart returns the notes tab on a screen of 80 by 24, which runs
// harnesses where they are, without a terminal to hand over.
func openNotesToStart(t *testing.T, dir string) model {
	t.Helper()
	m := openNotes(t, dir)
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m.exec = func(cmd *exec.Cmd, done tea.ExecCallback) tea.Cmd {
		return func() tea.Msg { return done(cmd.Run()) }
	}
	return m
}

func pressAll(t *testing.T, m model, codes ...rune) (model, tea.Cmd) {
	t.Helper()
	var cmd tea.Cmd
	for _, code := range codes {
		m, cmd = press(t, m, code)
	}
	return m, cmd
}

// checkFits checks that the view fits a screen of 80 by 24, apart from the
// title, which has the temporary directory's path.
func checkFits(t *testing.T, m model) {
	t.Helper()
	lines := strings.Split(m.View().Content, "\n")
	if len(lines) > 24 {
		t.Errorf("the view has %d lines on a screen of 24", len(lines))
	}
	for _, line := range lines {
		text := strings.TrimRight(ansi.Strip(line), " ")
		if ansi.StringWidth(text) > 80 && !strings.Contains(text, "chantier: ") {
			t.Errorf("%q is wider than 80 columns", text)
		}
	}
}

func TestStartsASessionFromANote(t *testing.T) {
	for _, exit := range []string{"0", "3"} {
		t.Run("exit status "+exit, func(t *testing.T) {
			dir := t.TempDir()
			put(t, filepath.Join(dir, "chantier.toml"), "spec = 1\nharnesses.enabled = ['claude-code', 'codex']")
			putNote(t, dir, "a.md", "one", 2)
			second := putNote(t, dir, "b.md", "two", 1)
			bin := withHarnesses(t, "printf -- '---\\nsubject: three\\n---\\n' >notes/c.md\nexit "+exit, "claude", "codex", "agy")
			m := openNotesToStart(t, dir)

			// Only Enter starts something, and Esc goes back.
			m, _ = pressAll(t, m, 'j', 's')
			checkScreen(t, m, "Start a session from two in:", "> claude-code", "codex", "esc back")
			checkGone(t, m, "antigravity")
			checkFits(t, m)
			for _, code := range []rune{'q', 's', 'd', ' ', tea.KeyTab, tea.KeyUp} {
				var cmd tea.Cmd
				if m, cmd = press(t, m, code); cmd != nil {
					t.Errorf("%q does something", code)
				}
			}
			checkScreen(t, m, "> claude-code")
			m, cmd := press(t, m, tea.KeyEscape)
			if cmd != nil {
				t.Error("going back does something")
			}
			checkScreen(t, m, "[Notes]", "2 notes")

			// What the note says by then is what counts.
			m, _ = pressAll(t, m, 's', tea.KeyDown, tea.KeyDown)
			checkScreen(t, m, "> codex")
			put(t, second, "---\nsubject: \"-p $HOME\"\ncreated: 2026-12-01T12:00:00Z\n---\nText.\n")
			before, err := os.ReadFile(second)
			if err != nil {
				t.Fatal(err)
			}
			m, cmd = press(t, m, tea.KeyEnter)
			m = finish(t, m, cmd)

			checkScreen(t, m, "[Notes]", "3 notes", "three", "-p $HOME")
			if exit != "0" {
				checkScreen(t, m, "codex ended with exit status "+exit)
			} else {
				checkGone(t, m, "ended")
			}
			if got := m.tab().list.SelectedItem().(noteItem).Path; got != second {
				t.Errorf("%s is selected, want %s", got, second)
			}
			message, err := os.ReadFile(filepath.Join(bin, "codex.log"))
			if err != nil || !strings.Contains(string(message), "-p $HOME") || !strings.Contains(string(message), second) {
				t.Errorf("codex got %q, %v, want the subject and %s", message, err, second)
			}
			if exists(filepath.Join(bin, "claude.log")) {
				t.Error("claude ran too")
			}
			if after, err := os.ReadFile(second); err != nil || !slices.Equal(before, after) {
				t.Errorf("the note is %q, %v, want it unchanged", after, err)
			}
		})
	}
}

func TestStartsNothingWithoutAHarness(t *testing.T) {
	const valid = "spec = 1\nharnesses.enabled = ['codex']"
	long := strings.Repeat("long-", 1000)
	for name, test := range map[string]struct {
		manifest string
		says     []string
	}{
		"none on the PATH": {valid, []string{"no harness enabled in chantier.toml"}},
		"an error":         {"spec = 1\n\"no\\u001b[2Jpe\\n\" = 1", []string{"chantier.toml", "is not a setting"}},
		"a long error":     {"spec = 1\n" + long + " = 1", []string{"chantier.toml", "long-", "…"}},
		"no manifest":      {"", []string{"chantier.toml", "no such file"}},
	} {
		t.Run(name, func(t *testing.T) {
			withHarnesses(t, "", "claude")
			dir := t.TempDir()
			if test.manifest != "" {
				put(t, filepath.Join(dir, "chantier.toml"), test.manifest)
			}
			putNote(t, dir, "a.md", "one", 1)
			m, cmd := press(t, openNotesToStart(t, dir), 's')
			if cmd != nil {
				t.Error("something runs")
			}
			checkScreen(t, m, append(test.says, "[Notes]", "Can't start a session")...)
			checkFits(t, m)
			if strings.ContainsAny(strings.ReplaceAll(ansi.Strip(m.View().Content), "\n", ""), "\x1b\x07\r") {
				t.Error("the screen has control characters of the file's")
			}
		})
	}
}

func TestStartsNothingFromANoteThatIsGone(t *testing.T) {
	bin := withHarnesses(t, "", "claude")
	for name, replace := range map[string]func(path string) error{
		"gone":     func(string) error { return nil },
		"a folder": func(path string) error { return os.Mkdir(path, 0o755) },
	} {
		for _, whileChoosing := range []bool{false, true} {
			dir := t.TempDir()
			put(t, filepath.Join(dir, "chantier.toml"), "spec = 1")
			path := putNote(t, dir, "a.md", "lost", 2)
			putNote(t, dir, "b.md", "left", 1)
			m := openNotesToStart(t, dir)
			if whileChoosing {
				m, _ = press(t, m, 's')
			}
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if err := replace(path); err != nil {
				t.Fatal(err)
			}
			code := 's'
			if whileChoosing {
				code = tea.KeyEnter
			}
			m, cmd := press(t, m, code)
			m = finish(t, m, cmd)
			checkScreen(t, m, "Can't start a session from lost", "1 note", "left")
			if exists(filepath.Join(bin, "claude.log")) {
				t.Errorf("%s: a session started", name)
			}
		}
	}
}

func TestReportsAHarnessThatCannotStart(t *testing.T) {
	bin := withHarnesses(t, "", "claude")
	dir := t.TempDir()
	put(t, filepath.Join(dir, "chantier.toml"), "spec = 1")
	putNote(t, dir, "a.md", "one", 1)
	m, _ := press(t, openNotesToStart(t, dir), 's')
	if err := os.Remove(filepath.Join(bin, "claude")); err != nil {
		t.Fatal(err)
	}
	m, cmd := press(t, m, tea.KeyEnter)
	m = finish(t, m, cmd)
	checkScreen(t, m, "Can't start claude-code", "not found", "[Notes]", "1 note")
}

func TestTheSessionKeyIsOnlyForNotes(t *testing.T) {
	withHarnesses(t, "", "claude")
	dir := t.TempDir()
	put(t, filepath.Join(dir, "chantier.toml"), "spec = 1")
	putSkill(t, dir, "review", "Review a change.")
	for name, m := range map[string]model{"skills": openModel(t, dir), "no notes": openNotesToStart(t, dir)} {
		m, cmd := press(t, m, 's')
		if cmd != nil || m.choice != nil || m.notice != "" {
			t.Errorf("%s: the key does something", name)
		}
	}

	putNote(t, dir, "a.md", "sync", 1)
	m, _ := pressAll(t, openNotesToStart(t, dir), '/', 's')
	if m.choice != nil || m.tab().list.FilterValue() != "s" {
		t.Errorf("in a filter, the key isn't text: the filter is %q", m.tab().list.FilterValue())
	}
}
