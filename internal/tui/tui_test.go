package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/chocs-cat/chantier/internal/home"
)

func put(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func putSkill(t *testing.T, dir, name, description string) string {
	t.Helper()
	path := filepath.Join(dir, ".agents/skills", name, "SKILL.md")
	put(t, path, "---\nname: "+name+"\ndescription: "+description+"\n---\n")
	return path
}

// openModel returns the model as it is once the TUI is on the screen.
func openModel(t *testing.T, dir string) model {
	t.Helper()
	m := newModel(dir)
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
	m, _ = send(t, m, m.readSkills())
	return m
}

func send(t *testing.T, m model, msg tea.Msg) (model, tea.Cmd) {
	t.Helper()
	next, cmd := m.Update(msg)
	return next.(model), cmd
}

func press(t *testing.T, m model, code rune) (model, tea.Cmd) {
	t.Helper()
	msg := tea.KeyPressMsg{Code: code}
	if code > ' ' && code < tea.KeyExtended {
		msg.Text = string(code)
	}
	return send(t, m, msg)
}

func checkScreen(t *testing.T, m model, wants ...string) {
	t.Helper()
	screen := ansi.Strip(m.View().Content)
	for _, want := range wants {
		if !strings.Contains(screen, want) {
			t.Errorf("the screen doesn't show %q:\n%s", want, screen)
		}
	}
}

func TestShowsTheSkills(t *testing.T) {
	dir := t.TempDir()
	putSkill(t, dir, "review", "Review a change.")
	put(t, filepath.Join(dir, ".agents/skills/broken/SKILL.md"), "")
	m := openModel(t, dir)
	checkScreen(t, m, "2 skills", "review", "Review a change.", "broken", "problem: SKILL.md")
}

func TestShowsNoSkills(t *testing.T) {
	checkScreen(t, openModel(t, t.TempDir()), "No skills")
}

func TestShowsWhyTheSkillsCannotBeRead(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, ".agents/skills"), "a file")
	m := openModel(t, dir)
	checkScreen(t, m, "can't be read", "quit")
	if strings.Contains(m.View().Content, "No skills") {
		t.Error("the screen says there are no skills")
	}
}

func TestQuits(t *testing.T) {
	m := openModel(t, t.TempDir())
	for _, msg := range []tea.KeyPressMsg{{Code: 'q', Text: "q"}, {Code: 'c', Mod: tea.ModCtrl}} {
		_, cmd := send(t, m, msg)
		if cmd == nil {
			t.Fatalf("%s does nothing", msg)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("%s doesn't quit", msg)
		}
	}
}

// withEditor makes the model run the editor where it is, without a terminal to
// hand over.
func withEditor(m model) model {
	m.edit = func(path string) tea.Cmd {
		return func() tea.Msg { return editedMsg{editorCommand(path).Run()} }
	}
	return m
}

// finish runs the command and those that follow it.
func finish(t *testing.T, m model, cmd tea.Cmd) model {
	t.Helper()
	for cmd != nil {
		m, cmd = send(t, m, cmd())
	}
	return m
}

func TestOpensFiles(t *testing.T) {
	dir := t.TempDir()
	first, second := putSkill(t, dir, "first", "One."), filepath.Join(dir, ".agents/skills/second/SKILL.md")
	if err := os.Mkdir(filepath.Dir(second), 0o755); err != nil {
		t.Fatal(err)
	}
	instructions, claude := filepath.Join(dir, "AGENTS.md"), filepath.Join(dir, "CLAUDE.md")
	put(t, instructions, "")
	put(t, claude, "")
	log := standIn(t, t.TempDir(), "editor", "")
	t.Setenv("VISUAL", "editor")
	t.Setenv("PATH", filepath.Dir(log))

	m := withEditor(openModel(t, dir))
	for _, step := range []struct {
		keys []rune
		want string
	}{
		{[]rune{tea.KeyEnter}, first},
		{[]rune{'j', tea.KeyEnter}, second}, // it has no SKILL.md yet
		{[]rune{'a'}, instructions},
		{[]rune{'c'}, claude},
	} {
		var cmd tea.Cmd
		for _, code := range step.keys {
			m, cmd = press(t, m, code)
		}
		m = finish(t, m, cmd)
		checkArgs(t, log, step.want)
	}
}

// The keys that open files are letters in a filter.
func TestTypesAFilter(t *testing.T) {
	dir := t.TempDir()
	putSkill(t, dir, "abc", "One.")
	m := openModel(t, dir)
	m.edit = func(path string) tea.Cmd {
		t.Errorf("opened %s", path)
		return nil
	}
	for _, code := range []rune{'/', 'a', 'c', tea.KeyEnter} {
		m, _ = press(t, m, code)
	}
	if got := m.list.FilterValue(); got != "ac" {
		t.Errorf("the filter is %q, want %q", got, "ac")
	}
}

func TestReadsTheSkillsAgainAfterTheEditor(t *testing.T) {
	for name, exit := range map[string]string{"it worked": "0", "it failed": "3"} {
		for _, filter := range []string{"", "s"} {
			t.Run(name+" with the filter "+filter, func(t *testing.T) {
				dir := t.TempDir()
				putSkill(t, dir, "s1", "Old.")
				putSkill(t, dir, "s2", "Old.")
				script := "mkdir -p \"${1%/*}/../s0\"\nprintf -- '---\\nname: s2\\ndescription: New.\\n---\\n' >\"$1\"\nexit " + exit
				log := standIn(t, t.TempDir(), "editor", script)
				t.Setenv("VISUAL", log[:len(log)-len(".log")])

				m := withEditor(openModel(t, dir))
				if filter != "" {
					m.list.SetFilterText(filter)
				}
				m, _ = press(t, m, 'j')
				m, cmd := press(t, m, tea.KeyEnter)
				m = finish(t, m, cmd)
				checkScreen(t, m, "3 skills", "s0", "New.")
				if exit != "0" {
					checkScreen(t, m, "failed", "exit status "+exit)
				}
				// The same skill is still selected, one line further down.
				if got := m.list.SelectedItem().(item).Name; got != "s2" {
					t.Errorf("%s is selected, want s2", got)
				}
			})
		}
	}
}

func TestReportsAnEditorThatCannotStart(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "AGENTS.md"), "")
	t.Setenv("VISUAL", "no-such-editor --wait")
	m, cmd := press(t, withEditor(openModel(t, dir)), 'a')
	m = finish(t, m, cmd)
	checkScreen(t, m, "no-such-editor --wait", "no such command", "No skills")
	// The next key puts it away.
	m, _ = press(t, m, 'j')
	if strings.Contains(m.View().Content, "no-such-editor") {
		t.Error("the message is still there after a key")
	}
}

func TestNamesInitWhenAFileIsMissing(t *testing.T) {
	userHome := t.TempDir()
	t.Setenv("HOME", userHome)
	t.Setenv(home.EnvVar, "")
	usual, other := home.In(userHome), filepath.Join(userHome, "it's  mine")
	for dir, want := range map[string]string{
		usual: "run: chantier init",
		other: "chantier --dir '" + userHome + "/it'\\''s  mine' init",
	} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for code, name := range map[rune]string{'a': "AGENTS.md", 'c': "CLAUDE.md"} {
			m := openModel(t, dir)
			m, _ = send(t, m, tea.WindowSizeMsg{Width: 400, Height: 30})
			m, cmd := press(t, m, code)
			if cmd != nil {
				t.Errorf("%s: something runs", name)
			}
			checkScreen(t, m, name+" is missing", want)
			if _, err := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(err) {
				t.Errorf("%s was created", name)
			}
		}
	}
}

func TestTheNoticeFitsTheScreen(t *testing.T) {
	m := openModel(t, t.TempDir())
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 40, Height: 20})
	m, _ = press(t, m, 'a')
	if got := strings.Count(m.View().Content, "\n") + 1; got > 20 {
		t.Errorf("the view has %d lines on a screen of 20", got)
	}
	checkScreen(t, m, "init")
}
