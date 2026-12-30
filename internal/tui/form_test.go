package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// enter types the text, as one paste, then Enter.
func enter(t *testing.T, m model, text string) (model, tea.Cmd) {
	t.Helper()
	m, _ = send(t, m, tea.PasteMsg{Content: text})
	return press(t, m, tea.KeyEnter)
}

func checkGone(t *testing.T, m model, text string) {
	t.Helper()
	if screen := ansi.Strip(m.View().Content); strings.Contains(screen, text) {
		t.Errorf("the screen still shows %q:\n%s", text, screen)
	}
}

func TestCreatesASkill(t *testing.T) {
	for name, exit := range map[string]string{"the editor works": "0", "the editor fails": "3"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			putSkill(t, dir, "abc", "One.")
			putSkill(t, dir, "xyz", "Two.")
			log := standIn(t, t.TempDir(), "editor", "exit "+exit)
			t.Setenv("VISUAL", strings.TrimSuffix(log, ".log"))

			m := withEditor(openModel(t, dir))
			m.tab().list.SetFilterText("abc") // it doesn't hide the new skill
			m, _ = press(t, m, 'n')
			checkScreen(t, m, "New skill", "Name", "Description")
			// The list's keys are letters here.
			for _, code := range "new-q" {
				m, _ = press(t, m, code)
			}
			m, _ = press(t, m, tea.KeyEnter)
			m, cmd := enter(t, m, "Say: \"new\"")
			m = finish(t, m, cmd)

			path := filepath.Join(dir, ".agents/skills/new-q/SKILL.md")
			checkArgs(t, log, path)
			checkScreen(t, m, "3 skills", "new-q", `Say: "new"`)
			if got := m.tab().list.SelectedItem().(item).Path; got != path {
				t.Errorf("%s is selected, want the new skill", got)
			}
			if exit != "0" {
				checkScreen(t, m, "failed")
			}
		})
	}
}

func TestCorrectsANewSkill(t *testing.T) {
	dir := t.TempDir()
	taken := putSkill(t, dir, "taken", "Mine.")
	m := openModel(t, dir)
	var opened []string
	m.edit = func(path string) tea.Cmd {
		opened = append(opened, path)
		return nil
	}
	m, _ = press(t, m, 'n')
	m, _ = enter(t, m, "taken-")
	checkScreen(t, m, "hyphen", "taken-")
	m, _ = press(t, m, tea.KeyBackspace)
	checkGone(t, m, "hyphen.")
	m, _ = press(t, m, tea.KeyEnter)

	// A long paste isn't cut without a word.
	long := strings.Repeat("é", 1025)
	m, _ = enter(t, m, long)
	checkScreen(t, m, "1025 characters")
	if got := m.form.description.Value(); got != long {
		t.Errorf("the description now has %d bytes, want %d", len(got), len(long))
	}
	m, _ = press(t, m, tea.KeyBackspace)
	m, _ = press(t, m, tea.KeyEnter)

	// The name is only found taken now, and is the one to correct.
	checkScreen(t, m, "already")
	if content, err := os.ReadFile(taken); err != nil || !strings.Contains(string(content), "Mine.") {
		t.Errorf("the skill that was there is now %q, %v", content, err)
	}
	m, _ = enter(t, m, "-2")
	m, _ = press(t, m, tea.KeyEnter)
	want := filepath.Join(dir, ".agents/skills/taken-2/SKILL.md")
	if len(opened) != 1 || opened[0] != want {
		t.Errorf("opened %q, want only %q", opened, want)
	}
	if m.form != nil {
		t.Error("the form is still there")
	}
}

func TestGivesUpANewSkill(t *testing.T) {
	dir := t.TempDir()
	m := openModel(t, dir)
	m, _ = press(t, m, 'n')
	m, _ = enter(t, m, "new")
	m, _ = send(t, m, tea.PasteMsg{Content: "Something."})
	m, cmd := press(t, m, tea.KeyEscape)
	if cmd != nil {
		t.Error("something runs")
	}
	checkScreen(t, m, "No skills")
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Errorf("the directory holds %v, %v, want nothing", entries, err)
	}
	// What was typed doesn't come back.
	m, _ = press(t, m, 'n')
	checkGone(t, m, "Something.")
}

func TestQuitsFromTheForm(t *testing.T) {
	m, _ := press(t, openModel(t, t.TempDir()), 'n')
	_, cmd := send(t, m, tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if cmd == nil {
		t.Fatal("ctrl+c does nothing")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("ctrl+c doesn't quit")
	}
}
