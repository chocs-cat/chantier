package tui

import (
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/chocs-cat/chantier/internal/sessions"
	"github.com/chocs-cat/chantier/internal/skills"
)

// The confirmation's keys. Enter isn't one: it opens a skill in the list.
var (
	confirmKey  = key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "delete"))
	keepKey     = key.NewBinding(key.WithKeys("n", "esc"), key.WithHelp("n", "keep"))
	confirmKeys = []key.Binding{confirmKey, keepKey}
)

// doomed is the skill the user is asked to confirm the deletion of.
type doomed struct {
	skill skills.Skill
	// question says what goes, as text that is safe for a terminal.
	question string
}

// askToDelete asks the user to confirm the deletion of the skill.
func (m *model) askToDelete(skill skills.Skill) {
	link, err := skill.Link()
	if err != nil {
		m.notify("Can't delete " + skill.Name + ": " + sessions.OneLine(err.Error()))
		return
	}
	folder := ".agents/skills/" + skill.FolderName()
	question := "Delete the skill " + skill.Name + "?\n\nIts whole folder, " + folder + ", moves to backups/ in chantier's state directory."
	if link != "" {
		question = "Delete the skill " + skill.Name + "?\n\nOnly the link " + folder + " goes. What it leads to stays: " + sessions.OneLine(link)
	}
	m.doomed = &doomed{skill, question}
}

// updateDoomed acts on the user's answer. It deletes the skill before it
// returns, so that quitting can't cut that short.
func (m model) updateDoomed(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.list.KeyMap.ForceQuit):
		return m, tea.Quit
	case key.Matches(msg, keepKey):
		m.doomed = nil
	case key.Matches(msg, confirmKey):
		skill := m.doomed.skill
		m.doomed = nil
		deleted, err := skills.Delete(m.dir, skill)
		if deleted != (skills.Deleted{}) {
			m.deleted = append(m.deleted, deleted)
		}
		switch {
		case err != nil && deleted.Copy != "":
			m.notify("All of " + skill.Name + " was copied to backups/, but it can't be removed: " + err.Error() + ". Quit to get the copy's path.")
		case err != nil:
			m.notify("Can't delete " + skill.Name + ": " + err.Error())
		case deleted.Link != "":
			m.notify("Deleted " + skill.Name + ", a link that led to " + sessions.OneLine(deleted.Link))
		default:
			m.notify("Deleted " + skill.Name + ". Quit to get the path of the copy in backups/.")
		}
		return m, m.show(m.readSkills())
	}
	return m, nil
}

// whereabouts returns where the skills deleted since the TUI opened are, each
// path on a line of its own so that it can be copied as it is, or nothing.
func (m model) whereabouts() string {
	var copies, links []string
	for _, deleted := range m.deleted {
		if deleted.Copy != "" {
			copies = append(copies, copyPath(deleted.Copy))
		} else {
			links = append(links, pathLine(deleted.Link))
		}
	}
	var parts []string
	if len(copies) > 0 {
		parts = append(parts, "What you deleted is kept in:\n\n"+strings.Join(copies, "\n")+"\n")
	}
	if len(links) > 0 {
		parts = append(parts, "The links you deleted led to:\n\n"+strings.Join(links, "\n")+"\n")
	}
	return strings.Join(parts, "\n")
}

// copyPath returns the path of a copy in backups/ as it can be printed: that of
// the folder it is in when the skill's own name can't be.
func copyPath(path string) string {
	if !printable(path) {
		path = filepath.Dir(path)
	}
	return pathLine(path)
}

// pathLine returns the path as it is, to be copied, or without what isn't safe
// to print in a terminal.
func pathLine(path string) string {
	if printable(path) {
		return path
	}
	return sessions.OneLine(path)
}

// printable reports whether the path can be printed as it is. sessions.OneLine
// would also join its spaces, and so give another path.
func printable(path string) bool {
	return utf8.ValidString(path) && !strings.ContainsFunc(path, func(r rune) bool {
		return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || r != ' ' && unicode.IsSpace(r)
	})
}
