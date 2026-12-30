package tui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/chocs-cat/chantier/internal/state"
)

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// kept returns the only copy in backups/.
func kept(t *testing.T, stateHome string) string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(stateHome, "chantier/backups/*/*"))
	if err != nil || len(found) != 1 {
		t.Fatalf("backups/ holds %q, %v, want one copy", found, err)
	}
	return found[0]
}

func TestDeletesASkillOnceConfirmed(t *testing.T) {
	for _, filter := range []string{"", "s"} {
		t.Run("with the filter "+filter, func(t *testing.T) {
			dir, stateHome := t.TempDir(), t.TempDir()
			t.Setenv(state.EnvVar, stateHome)
			// Its name says nothing about its folder, and it is broken.
			folder := filepath.Join(dir, ".agents/skills/s1")
			put(t, filepath.Join(folder, "SKILL.md"), "")
			putSkill(t, dir, "s2", "Two.")
			put(t, filepath.Join(dir, ".agents/skills/s3/SKILL.md"), "---\nname: s2\ndescription: Three.\n---\n")

			m := openModel(t, dir)
			if filter != "" {
				m.tab().list.SetFilterText(filter)
			}
			for _, no := range []rune{'n', tea.KeyEscape} {
				m, _ = press(t, m, 'd')
				checkScreen(t, m, "Delete the skill s1?", ".agents/skills/s1", "backups/")
				// Only y confirms.
				for _, other := range []rune{tea.KeyEnter, 'd', ' ', 'q'} {
					m, _ = press(t, m, other)
				}
				checkScreen(t, m, "Delete the skill s1?")
				m, _ = press(t, m, no)
				checkScreen(t, m, "s1", "Two.", "Three.")
			}
			if !exists(folder) || exists(filepath.Join(stateHome, "chantier")) {
				t.Fatal("something changed without a confirmation")
			}

			m, _ = press(t, m, 'd')
			m, cmd := press(t, m, 'y')
			m = finish(t, m, cmd)
			checkScreen(t, m, "Deleted s1", "Two.", "Three.")
			if exists(folder) || !exists(filepath.Join(kept(t, stateHome), "SKILL.md")) {
				t.Error("the skill didn't move to backups/")
			}

			// The one shown under another's name.
			m, _ = press(t, m, 'j')
			m, _ = press(t, m, 'd')
			checkScreen(t, m, "Delete the skill s2?", ".agents/skills/s3")
		})
	}
}

func TestDeletesOnlyALink(t *testing.T) {
	dir, stateHome, target := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv(state.EnvVar, stateHome)
	put(t, filepath.Join(target, "SKILL.md"), "")
	link := filepath.Join(dir, ".agents/skills/linked")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	m := openModel(t, dir)
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 1000, Height: 24})
	m, _ = press(t, m, 'd')
	checkScreen(t, m, "Only the link", target)
	m, _ = press(t, m, 'y')
	checkScreen(t, m, "Deleted linked", target, "No skills")
	if exists(link) || !exists(filepath.Join(target, "SKILL.md")) || exists(filepath.Join(stateHome, "chantier")) {
		t.Error("something other than the link changed")
	}
	if lines := strings.Split(m.farewell(), "\n"); !slices.Contains(lines, target) {
		t.Errorf("no line is %q: %q", target, lines)
	}
}

func TestDeletesANoteOnceConfirmed(t *testing.T) {
	dir, stateHome := t.TempDir(), t.TempDir()
	t.Setenv(state.EnvVar, stateHome)
	path := putNote(t, dir, "a.md", "one", 2)
	putNote(t, dir, "b.md", "two", 1)
	// Skills can't be deleted through a linked .agents, but notes can.
	if err := os.Symlink(t.TempDir(), filepath.Join(dir, ".agents")); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	m, _ := press(t, openNotes(t, dir), 'd')
	checkScreen(t, m, "Delete the note one?", "notes/a.md", "backups/")
	for _, other := range []rune{tea.KeyEnter, tea.KeyTab, 'd', 'q'} {
		m, _ = press(t, m, other)
	}
	checkScreen(t, m, "Delete the note one?")
	m, _ = press(t, m, 'n')
	checkScreen(t, m, "2 notes")
	if !exists(path) || exists(filepath.Join(stateHome, "chantier")) {
		t.Fatal("something changed without a confirmation")
	}

	m, _ = press(t, m, 'd')
	m, _ = press(t, m, 'y')
	checkScreen(t, m, "Deleted one", "1 note", "two")
	if got, err := os.ReadFile(kept(t, stateHome)); exists(path) || err != nil || string(got) != string(content) {
		t.Errorf("backups/ has %q, %v, want the whole note", got, err)
	}
}

func TestDeletesOnlyALinkToANote(t *testing.T) {
	dir, target := t.TempDir(), filepath.Join(t.TempDir(), "target.md")
	t.Setenv(state.EnvVar, t.TempDir())
	put(t, target, "x")
	putNote(t, dir, "b.md", "left", 1)
	link := filepath.Join(dir, "notes/a.md")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	m := openNotes(t, dir)
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 1000, Height: 24})
	m, _ = press(t, m, 'd')
	checkScreen(t, m, "Only the link notes/a.md goes", target)
	m, _ = press(t, m, 'y')
	checkScreen(t, m, "Deleted a.md", target, "1 note")
	if exists(link) || !exists(target) {
		t.Error("something other than the link changed")
	}
	if lines := strings.Split(m.farewell(), "\n"); !slices.Contains(lines, target) {
		t.Errorf("no line is %q: %q", target, lines)
	}
}

func TestDeletesNoNoteThatIsGone(t *testing.T) {
	for _, when := range []string{"before the question", "before the answer"} {
		t.Run(when, func(t *testing.T) {
			dir, stateHome := t.TempDir(), t.TempDir()
			t.Setenv(state.EnvVar, stateHome)
			path := putNote(t, dir, "a.md", "gone", 2)
			putNote(t, dir, "b.md", "left", 1)
			m := openNotes(t, dir)
			if when == "before the answer" {
				m, _ = press(t, m, 'd')
			}
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if when == "before the answer" {
				m, _ = press(t, m, 'y')
			} else {
				m, _ = press(t, m, 'd')
			}
			checkScreen(t, m, "Can't delete gone", "no longer there", "1 note", "left")
			if exists(filepath.Join(stateHome, "chantier")) || m.farewell() != "" {
				t.Errorf("it kept something, and says %q", m.farewell())
			}
		})
	}
}

func TestSaysWhyASkillCannotBeDeleted(t *testing.T) {
	dir, other := t.TempDir(), t.TempDir()
	t.Setenv(state.EnvVar, t.TempDir())
	path := putSkill(t, dir, "one", "One.")
	if err := os.Symlink(filepath.Join(dir, ".agents"), filepath.Join(other, ".agents")); err != nil {
		t.Fatal(err)
	}
	m, _ := press(t, openModel(t, other), 'd')
	m, _ = press(t, m, 'y')
	checkScreen(t, m, "Can't delete one", "symbolic link", "One.")
	if !exists(path) || m.farewell() != "" {
		t.Errorf("the skill is there: %v; it says %q", exists(path), m.farewell())
	}
}

func TestPrintsWhereDeletedSkillsAre(t *testing.T) {
	stateHome := filepath.Join(t.TempDir(), "a-long-path-with-hyphens", "that-does-not-fit-in-80-columns", "it's  not mine")
	t.Setenv(state.EnvVar, stateHome)
	dir := t.TempDir()
	putSkill(t, dir, "one", "One.")
	after := runKeys(t, dir, "One.", "dyaq")
	lines := strings.Split(after, "\n")
	copied := kept(t, stateHome)
	if !slices.Contains(lines, copied) {
		t.Errorf("no line is %q:\n%s", copied, after)
	}
	if !strings.Contains(after, "AGENTS.md is missing") {
		t.Errorf("it no longer says that AGENTS.md is missing:\n%s", after)
	}
	if got := runKeys(t, dir, "No skills", "q"); got != "" {
		t.Errorf("with nothing deleted, it printed %q", got)
	}
}

func TestPrintsWhereDeletedNotesAre(t *testing.T) {
	stateHome := filepath.Join(t.TempDir(), "a-long-path-with-hyphens", "that-does-not-fit-in-80-columns")
	t.Setenv(state.EnvVar, stateHome)
	dir := t.TempDir()
	putSkill(t, dir, "one", "One.")
	putNote(t, dir, "a.md", "note", 1)
	after := runKeys(t, dir, "One.", "dy\tdyq")
	found, err := filepath.Glob(filepath.Join(stateHome, "chantier/backups/*/*"))
	if err != nil || len(found) != 2 {
		t.Fatalf("backups/ holds %q, %v, want the skill and the note", found, err)
	}
	lines := strings.Split(after, "\n")
	for _, path := range found {
		if !slices.Contains(lines, path) {
			t.Errorf("no line is %q:\n%s", path, after)
		}
	}
}

func TestPrintsOnlySafePaths(t *testing.T) {
	for path, want := range map[string]string{
		"/b/20261225-1/it's  mine":  "/b/20261225-1/it's  mine",
		"/b/20261225-1/\x1b[31mred": "/b/20261225-1",
		"/b/20261225-1/a\nb":        "/b/20261225-1",
		"/b/20261225-1/\x9b1m":      "/b/20261225-1",
	} {
		if got := copyPath(path); got != want {
			t.Errorf("the copy at %q is shown at %q, want %q", path, got, want)
		}
	}
}
