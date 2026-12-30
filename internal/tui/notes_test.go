package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// putNote writes a note added on this day of December 2026.
func putNote(t *testing.T, dir, name, subject string, day int) string {
	t.Helper()
	path := filepath.Join(dir, "notes", name)
	put(t, path, fmt.Sprintf("---\nsubject: %s\ncreated: 2026-12-%02dT12:00:00Z\ndir: /work/%s\n---\nText.\n", subject, day, subject))
	return path
}

// openNotes returns the model with the notes tab on the screen.
func openNotes(t *testing.T, dir string) model {
	t.Helper()
	m, cmd := press(t, openModel(t, dir), tea.KeyTab)
	return finish(t, m, cmd)
}

func TestShowsTheNotes(t *testing.T) {
	dir := t.TempDir()
	putSkill(t, dir, "review", "Review a change.")
	putNote(t, dir, "a.md", "older", 1)
	putNote(t, dir, "b.md", "newer", 2)
	put(t, filepath.Join(dir, "notes/broken.md"), "---\nsubject: [\n---\n")
	m := openNotes(t, dir)
	checkScreen(t, m, "[Notes]", "3 notes", "newer", "2026-12-02", "/work/newer", "older", "broken.md", "problem: its front matter")
	checkGone(t, m, "review")
	if screen := m.View().Content; strings.Index(screen, "/work/newer") > strings.Index(screen, "/work/older") {
		t.Error("the older note comes first")
	}
	m, _ = press(t, m, tea.KeyTab)
	checkScreen(t, m, "[Skills]", "1 skill", "Review a change.")
	checkGone(t, m, "newer")
}

func TestTheTabsFitTheScreen(t *testing.T) {
	dir := t.TempDir()
	for i := range 20 {
		putSkill(t, dir, fmt.Sprintf("s%d", i), "One.")
		putNote(t, dir, fmt.Sprintf("n%d.md", i), "note", 1)
	}
	for name, m := range map[string]model{"skills": openModel(t, dir), "notes": openNotes(t, dir)} {
		m, _ = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
		if got := strings.Count(m.View().Content, "\n") + 1; got != 24 {
			t.Errorf("the %s take %d lines on a screen of 24", name, got)
		}
		checkScreen(t, m, "? more") // the end of the help
	}
}

func TestShowsNoNotesOrWhyTheyCannotBeRead(t *testing.T) {
	dir := t.TempDir()
	checkScreen(t, openNotes(t, dir), "No notes")
	put(t, filepath.Join(dir, "notes"), "a file")
	putSkill(t, dir, "review", "Review a change.")
	m := openNotes(t, dir)
	checkScreen(t, m, "the notes can't be read", "isn't a directory", "[Notes]", "quit")
	checkGone(t, m, "No notes")
	m, _ = press(t, m, tea.KeyTab)
	checkScreen(t, m, "Review a change.")
}

func TestOpensANoteAndReadsThemAgain(t *testing.T) {
	dir := t.TempDir()
	putNote(t, dir, "a.md", "one", 2)
	second := putNote(t, dir, "b.md", "two", 1)
	log := standIn(t, t.TempDir(), "editor", "printf -- '---\\nsubject: three\\n---\\n' >\"${1%/*}/c.md\"")
	t.Setenv("VISUAL", strings.TrimSuffix(log, ".log"))
	m := withEditor(openNotes(t, dir))
	m, _ = press(t, m, 'j')
	m, cmd := press(t, m, tea.KeyEnter)
	m = finish(t, m, cmd)
	checkArgs(t, log, second)
	checkScreen(t, m, "3 notes", "three")
	// The same note is still selected, one line further down.
	if got := m.tab().list.SelectedItem().(noteItem).Path; got != second {
		t.Errorf("%s is selected, want %s", got, second)
	}
}

// An editor would start an empty file there.
func TestOpensNoNoteThatIsGone(t *testing.T) {
	dir := t.TempDir()
	path := putNote(t, dir, "a.md", "gone", 2)
	putNote(t, dir, "b.md", "left", 1)
	m := openNotes(t, dir)
	m.edit = func(path string) tea.Cmd {
		t.Errorf("opened %s", path)
		return nil
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	m, cmd := press(t, m, tea.KeyEnter)
	m = finish(t, m, cmd)
	checkScreen(t, m, "Can't open gone", "no longer there", "1 note", "left")
}

func TestReadsTheNotesAgainWhenTheTabOpens(t *testing.T) {
	dir := t.TempDir()
	m := openModel(t, dir)
	putNote(t, dir, "a.md", "meanwhile", 1)
	m, _ = press(t, m, tea.KeyTab)
	checkScreen(t, m, "1 note", "meanwhile")
}

func TestTheNotesTabLeavesSkillsAlone(t *testing.T) {
	dir := t.TempDir()
	putSkill(t, dir, "review", "Review a change.")
	put(t, filepath.Join(dir, "AGENTS.md"), "")
	m := openNotes(t, dir) // without notes, so nothing is selected
	var opened []string
	m.edit = func(path string) tea.Cmd {
		opened = append(opened, filepath.Base(path))
		return nil
	}
	for _, code := range []rune{tea.KeyEnter, 'n', 'd', 'y', 'a'} {
		m, _ = press(t, m, code)
		checkScreen(t, m, "[Notes]", "No notes")
	}
	if strings.Join(opened, " ") != "AGENTS.md" {
		t.Errorf("opened %q, want only AGENTS.md", opened)
	}
}

// While the user types a filter, tab accepts it, as the list has it.
func TestTabAcceptsAFilter(t *testing.T) {
	dir := t.TempDir()
	putSkill(t, dir, "abc", "One.")
	m := openModel(t, dir)
	for _, code := range []rune{'/', 'a', tea.KeyTab} {
		m, _ = press(t, m, code)
	}
	checkScreen(t, m, "[Skills]")
	if m.tab().list.SettingFilter() {
		t.Error("the filter isn't accepted")
	}
}

// What matches a filter comes in a message, when the other tab can be open.
func TestEachTabHasItsFilter(t *testing.T) {
	dir := t.TempDir()
	putSkill(t, dir, "abc", "One.")
	putSkill(t, dir, "xyz", "Two.")
	putNote(t, dir, "a.md", "note", 1)
	m := openModel(t, dir)
	m.tab().list.SetFilterText("x")
	m, cmd := press(t, m, tea.KeyTab)
	if cmd == nil {
		t.Fatal("the skills aren't filtered again")
	}
	m = finish(t, m, cmd)
	checkScreen(t, m, "[Notes]", "1 note", "/work/note")
	checkGone(t, m, "xyz")
	m, cmd = press(t, m, tea.KeyTab)
	m = finish(t, m, cmd)
	checkScreen(t, m, "[Skills]", "Two.", "1 filtered")
	checkGone(t, m, "One.")
}
