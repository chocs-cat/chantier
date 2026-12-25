package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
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
