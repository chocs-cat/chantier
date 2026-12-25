// Package tui is chantier's terminal interface, as the spec's "The TUI" section
// describes it.
package tui

import (
	"io"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/chocs-cat/chantier/internal/sessions"
	"github.com/chocs-cat/chantier/internal/skills"
)

// Run shows the TUI for the chantier directory dir, an absolute path, until the
// user quits. Both streams are the terminal.
func Run(dir string, stdin io.Reader, stdout io.Writer) error {
	_, err := tea.NewProgram(newModel(dir), tea.WithInput(stdin), tea.WithOutput(stdout)).Run()
	return err
}

type model struct {
	dir  string
	list list.Model
	// failure says why the skills can't be read, or is empty.
	failure string
	// ready is set once the skills have been read, so that the first screen
	// doesn't say there are none.
	ready         bool
	width, height int
}

// item is a skill in the list.
type item struct{ skills.Skill }

func (i item) FilterValue() string { return i.Name }
func (i item) Title() string       { return i.Name }

func (i item) Description() string {
	if i.Problem != "" {
		return "problem: " + i.Problem
	}
	return i.Skill.Description
}

// skillsMsg holds the skills as they are on disk.
type skillsMsg struct {
	skills []skills.Skill
	err    error
}

func newModel(dir string) model {
	l := list.New(nil, list.NewDefaultDelegate(), 0, 0)
	l.Title = "chantier: " + sessions.OneLine(dir)
	l.SetStatusBarItemName("skill", "skills")
	// Not esc too, as by default: it also leaves the filter.
	l.KeyMap.Quit = key.NewBinding(key.WithKeys("q"), key.WithHelp("q", "quit"))
	return model{dir: dir, list: l}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(m.readSkills, tea.RequestBackgroundColor)
}

func (m model) readSkills() tea.Msg {
	found, err := skills.List(m.dir)
	return skillsMsg{found, err}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.list.SetSize(m.width, m.height)
		return m, nil
	case tea.BackgroundColorMsg:
		m.setColors(msg.IsDark())
		return m, nil
	case skillsMsg:
		return m, m.show(msg)
	}
	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

// show puts the skills in the list.
func (m *model) show(msg skillsMsg) tea.Cmd {
	m.ready = true
	m.failure = ""
	if msg.err != nil {
		m.failure = msg.err.Error()
	}
	items := make([]list.Item, len(msg.skills))
	for i, skill := range msg.skills {
		items[i] = item{skill}
	}
	return m.list.SetItems(items)
}

func (m *model) setColors(isDark bool) {
	delegate := list.NewDefaultDelegate()
	delegate.Styles = list.NewDefaultItemStyles(isDark)
	m.list.SetDelegate(delegate)
	m.list.Styles = list.DefaultStyles(isDark)
	m.list.Help.Styles = help.DefaultStyles(isDark)
}

func (m model) View() tea.View {
	view := tea.NewView("")
	view.AltScreen = true
	switch {
	case !m.ready || m.width == 0:
	case m.failure != "":
		view.SetContent(lipgloss.JoinVertical(
			lipgloss.Left,
			m.list.Styles.TitleBar.Render(m.list.Styles.Title.Render(m.list.Title)),
			m.message(m.failure),
			m.list.Styles.HelpStyle.Render(m.list.Help.View(m.list)),
		))
	default:
		view.SetContent(m.list.View())
	}
	return view
}

// message lays out a text of chantier's own over the width of the screen, in
// line with the list.
func (m model) message(text string) string {
	return lipgloss.NewStyle().Width(m.width).Padding(0, 2).Bold(true).Render(text)
}
