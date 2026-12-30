package tui

import (
	"slices"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/chocs-cat/chantier/internal/notes"
	"github.com/chocs-cat/chantier/internal/sessions"
	"github.com/chocs-cat/chantier/internal/skills"
)

// The tabs, by their index in the model.
const (
	skillsTab = iota
	notesTab
	tabCount
)

var tabNames = [tabCount]string{"Skills", "Notes"}

// tab is a list of files with a screen of its own.
type tab struct {
	list list.Model
	// failure says why the files can't be read, or is empty.
	failure string
	// keep is the path of the item to select again once the filter has gone over
	// items that were read again.
	keep string
}

// fileItem is an item of a tab's list.
type fileItem interface {
	list.DefaultItem
	// file is the path that tells the item from the others.
	file() string
}

// item is a skill in the list.
type item struct{ skills.Skill }

func (i item) FilterValue() string { return i.Name }
func (i item) Title() string       { return i.Name }
func (i item) file() string        { return i.Path }

func (i item) Description() string {
	if i.Problem != "" {
		return "problem: " + i.Problem
	}
	return i.Skill.Description
}

// noteItem is a note in the list.
type noteItem struct{ notes.Entry }

func (i noteItem) FilterValue() string { return i.Entry.Title }
func (i noteItem) Title() string       { return i.Entry.Title }
func (i noteItem) file() string        { return i.Path }

func (i noteItem) Description() string {
	if i.Problem != "" {
		return "problem: " + i.Problem
	}
	added := i.Added.Local().Format("2006-01-02 15:04")
	if i.From == "" {
		return added
	}
	return added + "  " + i.From
}

// newTab returns an empty tab whose items are called this. The short help has
// the first keys only, so that it fits in 80 columns.
func newTab(dir, singular, plural string, shortKeys, otherKeys []key.Binding) tab {
	l := list.New(nil, list.NewDefaultDelegate(), 0, 0)
	l.Title = "chantier: " + sessions.OneLine(dir)
	l.SetStatusBarItemName(singular, plural)
	// Not esc too, as by default: it also leaves the filter.
	l.KeyMap.Quit = key.NewBinding(key.WithKeys("q"), key.WithHelp("q", "quit"))
	// Not d too, as by default: it deletes.
	l.KeyMap.NextPage.SetKeys("right", "l", "pgdown", "f")
	l.KeyMap.CursorUp.SetHelp("↑", "up")
	l.KeyMap.CursorDown.SetHelp("↓", "down")
	l.KeyMap.Filter.SetHelp("/", "find")
	l.AdditionalShortHelpKeys = func() []key.Binding { return shortKeys }
	l.AdditionalFullHelpKeys = func() []key.Binding { return slices.Concat(shortKeys, otherKeys) }
	return tab{list: l}
}

// show puts the items in the list, with the one at path selected, or the same
// one as before when path is empty.
func (t *tab) show(items []list.Item, err error, path string) tea.Cmd {
	if before, ok := t.list.SelectedItem().(fileItem); ok && path == "" {
		path = before.file()
	}
	t.failure = ""
	if err != nil {
		t.failure = err.Error()
	}
	cmd := t.list.SetItems(items)
	if t.list.IsFiltered() {
		t.keep = path // what matches the filter comes in a message
	} else {
		t.selectFile(path)
	}
	return cmd
}

// selectFile selects the item at path or, when it is gone, the one that took its
// place.
func (t *tab) selectFile(path string) {
	visible := t.list.VisibleItems()
	index := slices.IndexFunc(visible, func(i list.Item) bool { return i.(fileItem).file() == path })
	if index < 0 {
		index = max(0, min(t.list.Index(), len(visible)-1))
	}
	t.list.Select(index)
}

// update passes the message to the list.
func (t *tab) update(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	t.list, cmd = t.list.Update(msg)
	if _, ok := msg.(list.FilterMatchesMsg); ok && t.keep != "" {
		t.selectFile(t.keep)
		t.keep = ""
	}
	return cmd
}

func (t *tab) setColors(isDark bool) {
	delegate := list.NewDefaultDelegate()
	delegate.Styles = list.NewDefaultItemStyles(isDark)
	t.list.SetDelegate(delegate)
	t.list.Styles = list.DefaultStyles(isDark)
	t.list.Help.Styles = help.DefaultStyles(isDark)
}

// matchesMsg is what matches the filter of one tab's list. The list's own
// message doesn't say whose it is, and another tab may be open once it comes.
type matchesMsg struct {
	tab     int
	matches list.FilterMatchesMsg
}

// from makes the command of a tab's list say which tab its matches are for.
func from(index int, cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	return func() tea.Msg {
		switch msg := cmd().(type) {
		case list.FilterMatchesMsg:
			return matchesMsg{index, msg}
		case tea.BatchMsg:
			cmds := make([]tea.Cmd, len(msg))
			for i, cmd := range msg {
				cmds[i] = from(index, cmd)
			}
			return tea.BatchMsg(cmds)
		default:
			return msg
		}
	}
}

// tabBar is the line that names the tabs. The open one is in brackets, for a
// terminal without colors.
func (m model) tabBar() string {
	hint := m.tab().list.Styles.NoItems
	var names strings.Builder
	for i, name := range tabNames {
		if i == m.open {
			names.WriteString(lipgloss.NewStyle().Bold(true).Render("[" + name + "]"))
		} else {
			names.WriteString(hint.Render(" " + name + " "))
		}
		names.WriteString(" ")
	}
	names.WriteString(hint.Render(" tab: switch"))
	return lipgloss.NewStyle().MaxWidth(m.width).Render("  " + names.String())
}
