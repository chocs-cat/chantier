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
	"github.com/chocs-cat/chantier/internal/trash"
)

// The confirmation's keys. Enter isn't one: it opens a file in the list.
var (
	confirmKey  = key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "delete"))
	keepKey     = key.NewBinding(key.WithKeys("n", "esc"), key.WithHelp("n", "keep"))
	confirmKeys = []key.Binding{confirmKey, keepKey}
)

// doomed is the skill or the note the user is asked to confirm the deletion of.
type doomed struct {
	// name is what the list calls it, and question says what goes. Both are safe
	// for a terminal.
	name, question string
	remove         func() (trash.Deleted, error)
}

// askToDelete asks the user to confirm the deletion of the selected skill or
// note.
func (m *model) askToDelete() tea.Cmd {
	var (
		next                 doomed
		kind, what, at, path string // path isn't for printing
	)
	switch selected := m.tab().list.SelectedItem().(type) {
	case item:
		kind, what, at = "skill", "Its whole folder", ".agents/skills/"+selected.FolderName()
		path = selected.Folder()
		next.name = selected.Name
		next.remove = func() (trash.Deleted, error) { return skills.Delete(m.dir, selected.Skill) }
	case noteItem:
		kind, what, at = "note", "Its file", "notes/"+selected.FileName()
		path = selected.Path
		next.name = selected.Entry.Title
		next.remove = func() (trash.Deleted, error) { return trash.Delete(path) }
	default:
		return nil
	}
	link, err := trash.Link(path)
	if err != nil {
		m.notify("Can't delete " + next.name + ": " + sessions.OneLine(err.Error()))
		return m.show(m.read())
	}
	next.question = "Delete the " + kind + " " + next.name + "?\n\n"
	if link == "" {
		next.question += what + ", " + at + ", moves to backups/ in chantier's state directory."
	} else {
		next.question += "Only the link " + at + " goes. What it leads to stays: " + sessions.OneLine(link)
	}
	m.doomed = &next
	return nil
}

// updateDoomed acts on the user's answer. It deletes before it returns, so that
// quitting can't cut that short.
func (m model) updateDoomed(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.tab().list.KeyMap.ForceQuit):
		return m, tea.Quit
	case key.Matches(msg, keepKey):
		m.doomed = nil
	case key.Matches(msg, confirmKey):
		name := m.doomed.name
		deleted, err := m.doomed.remove()
		m.doomed = nil
		if deleted != (trash.Deleted{}) {
			m.deleted = append(m.deleted, deleted)
		}
		switch {
		case err != nil && deleted.Copy != "":
			m.notify("All of " + name + " was copied to backups/, but it can't be removed: " + err.Error() + ". Quit to get the copy's path.")
		case err != nil:
			m.notify("Can't delete " + name + ": " + err.Error())
		case deleted.Link != "":
			m.notify("Deleted " + name + ", a link that led to " + sessions.OneLine(deleted.Link))
		default:
			m.notify("Deleted " + name + ". Quit to get the path of the copy in backups/.")
		}
		return m, m.show(m.read())
	}
	return m, nil
}

// whereabouts returns where what was deleted since the TUI opened is, each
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
// the folder it is in when its own name can't be.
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
