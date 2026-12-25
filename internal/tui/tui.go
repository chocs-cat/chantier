// Package tui is chantier's terminal interface, as the spec's "The TUI" section
// describes it.
package tui

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/chocs-cat/chantier/internal/home"
	"github.com/chocs-cat/chantier/internal/sessions"
	"github.com/chocs-cat/chantier/internal/skills"
)

// Run shows the TUI for the chantier directory dir, an absolute path, until the
// user quits, then prints what the user still has to do. Both streams are the
// terminal.
func Run(dir string, stdin io.Reader, stdout io.Writer) error {
	return run(dir, stdin, stdout)
}

func run(dir string, stdin io.Reader, stdout io.Writer, options ...tea.ProgramOption) error {
	options = append(options, tea.WithInput(stdin), tea.WithOutput(stdout))
	last, err := tea.NewProgram(newModel(dir), options...).Run()
	// Also after an error: only this says where a deleted skill is.
	if m, ok := last.(model); ok {
		if _, printErr := io.WriteString(stdout, m.farewell()); err == nil {
			err = printErr
		}
	}
	return err
}

// The keys the TUI adds to the list's.
var (
	openKey         = key.NewBinding(key.WithKeys("enter"), key.WithHelp("↵", "open"))
	instructionsKey = key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "AGENTS.md"))
	newKey          = key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "new"))
	deleteKey       = key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "delete"))
	claudeKey       = key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "CLAUDE.md"))
)

type model struct {
	dir  string
	list list.Model
	// edit opens a file in the user's editor and ends in an editedMsg. It is a
	// field for the tests, which have no terminal to hand over.
	edit func(path string) tea.Cmd
	// form is the new skill the user is typing in, or nil.
	form *form
	// doomed is the skill to delete once the user confirms, or nil.
	doomed *doomed
	// deleted says where the skills deleted so far are.
	deleted []skills.Deleted
	// notice is shown under the list until the next key.
	notice string
	// missing names the files the user wanted to open that weren't there.
	missing []string
	// keep is the path of the skill to select again once the filter has gone
	// over skills that were read again.
	keep string
	// created is the path of a new skill, to select once the skills are read
	// again.
	created string
	// failure says why the skills can't be read, or is empty.
	failure string
	// ready is set once the skills have been read, so that the first screen
	// doesn't say there are none.
	ready         bool
	isDark        bool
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
	// Not d too, as by default: it deletes.
	l.KeyMap.NextPage.SetKeys("right", "l", "pgdown", "f")
	// Short enough for all of the help to fit in 80 columns, with the keys for
	// the instructions only in the full one.
	l.KeyMap.CursorUp.SetHelp("↑", "up")
	l.KeyMap.CursorDown.SetHelp("↓", "down")
	l.KeyMap.Filter.SetHelp("/", "find")
	l.AdditionalShortHelpKeys = func() []key.Binding { return []key.Binding{openKey, newKey, deleteKey} }
	l.AdditionalFullHelpKeys = func() []key.Binding {
		return []key.Binding{openKey, newKey, deleteKey, instructionsKey, claudeKey}
	}
	return model{dir: dir, list: l, edit: edit, isDark: true}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(m.reload, tea.RequestBackgroundColor)
}

func (m model) readSkills() skillsMsg {
	found, err := skills.List(m.dir)
	return skillsMsg{found, err}
}

// reload is readSkills as a command.
func (m model) reload() tea.Msg { return m.readSkills() }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layOut()
		return m, nil
	case tea.BackgroundColorMsg:
		m.setColors(msg.IsDark())
		return m, nil
	case skillsMsg:
		return m, m.show(msg)
	case editedMsg:
		if msg.err != nil {
			m.notify(editorProblem(msg.err))
		}
		// Also when it failed: it may have saved something before that.
		return m, m.reload
	case tea.PasteMsg:
		if m.form != nil {
			return m.updateForm(msg)
		}
	case tea.KeyPressMsg:
		if m.form != nil {
			return m.updateForm(msg)
		}
		if m.doomed != nil {
			return m.updateDoomed(msg)
		}
		m.notify("")
		if m.list.FilterState() == list.Filtering {
			break // the keys are the filter's text
		}
		switch {
		case key.Matches(msg, openKey):
			if selected, ok := m.list.SelectedItem().(item); ok {
				return m, m.edit(selected.Path)
			}
			return m, nil
		case key.Matches(msg, newKey):
			m.form = newForm(m.isDark)
			m.layOut()
			return m, nil
		case key.Matches(msg, deleteKey):
			if selected, ok := m.list.SelectedItem().(item); ok {
				m.askToDelete(selected.Skill)
			}
			return m, nil
		case key.Matches(msg, instructionsKey):
			return m, m.editInstructions("AGENTS.md")
		case key.Matches(msg, claudeKey):
			return m, m.editInstructions("CLAUDE.md")
		}
	}
	var formCmd, cmd tea.Cmd
	if m.form != nil {
		formCmd = m.form.update(msg) // such as the clipboard's text
	}
	m.list, cmd = m.list.Update(msg)
	if _, ok := msg.(list.FilterMatchesMsg); ok && m.keep != "" {
		m.selectSkill(m.keep)
		m.keep = ""
	}
	return m, tea.Batch(formCmd, cmd)
}

// editInstructions opens the file with this name in the chantier directory.
// When it is missing it opens nothing: an empty one wouldn't hold what
// `chantier init` puts there. The command to run waits for advice, since the
// screen would break it into lines that can't be copied as one.
func (m *model) editInstructions(name string) tea.Cmd {
	if m.lacks(name) {
		if !slices.Contains(m.missing, name) {
			m.missing = append(m.missing, name)
		}
		m.notify(name + " is missing. Quit to get the `chantier init` command that creates it.")
		return nil
	}
	return m.edit(filepath.Join(m.dir, name))
}

// lacks says whether nothing has this name in the chantier directory.
func (m model) lacks(name string) bool {
	_, err := os.Lstat(filepath.Join(m.dir, name))
	return errors.Is(err, fs.ErrNotExist)
}

// farewell returns what to print once the TUI has left the screen, or nothing.
func (m model) farewell() string {
	parts := []string{m.whereabouts(), m.advice()}
	return strings.Join(slices.DeleteFunc(parts, func(part string) bool { return part == "" }), "\n")
}

// advice returns the command that creates the files the user found missing, on a
// line of its own so that it can be copied as it is (DEC-23). It is empty when
// none is missing anymore.
func (m model) advice() string {
	missing := slices.DeleteFunc(slices.Clone(m.missing), func(name string) bool { return !m.lacks(name) })
	if len(missing) == 0 {
		return ""
	}
	are, them := "is", "it"
	if len(missing) > 1 {
		are, them = "are", "them"
	}
	return strings.Join(missing, " and ") + " " + are + " missing. To create " + them + ", run:\n\n" +
		home.Command(m.dir, "init") + "\n"
}

// notify shows the text, which is safe for a terminal, under the list, or
// nothing when it is empty. The screen's width decides where its lines break,
// so it never holds a command to copy.
func (m *model) notify(text string) {
	m.notice = text
	m.layOut()
}

// layOut gives the list the screen, less the lines of the notice.
func (m *model) layOut() {
	height := m.height
	if m.notice != "" {
		height -= lipgloss.Height(m.message(m.notice))
	}
	m.list.SetSize(m.width, max(height, 0))
	if m.form != nil {
		m.form.setWidth(m.width)
	}
}

// show puts the skills in the list, with the same one selected as before.
func (m *model) show(msg skillsMsg) tea.Cmd {
	var selected string
	if before, ok := m.list.SelectedItem().(item); ok {
		selected = before.Path
	}
	if m.created != "" {
		selected, m.created = m.created, ""
	}
	m.ready = true
	m.failure = ""
	if msg.err != nil {
		m.failure = msg.err.Error()
	}
	items := make([]list.Item, len(msg.skills))
	for i, skill := range msg.skills {
		items[i] = item{skill}
	}
	cmd := m.list.SetItems(items)
	if m.list.IsFiltered() {
		m.keep = selected // what matches the filter comes in a message
	} else {
		m.selectSkill(selected)
	}
	return cmd
}

// selectSkill selects the skill whose SKILL.md is at path or, when it is gone,
// the one that took its place.
func (m *model) selectSkill(path string) {
	visible := m.list.VisibleItems()
	index := slices.IndexFunc(visible, func(i list.Item) bool { return i.(item).Path == path })
	if index < 0 {
		index = max(0, min(m.list.Index(), len(visible)-1))
	}
	m.list.Select(index)
}

func (m *model) setColors(isDark bool) {
	m.isDark = isDark
	if m.form != nil {
		m.form.setColors(isDark)
	}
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
	case m.form != nil:
		view.SetContent(m.page(m.formView(), m.list.Help.ShortHelpView(formKeys)))
	case m.doomed != nil:
		view.SetContent(m.page(m.message(m.doomed.question), m.list.Help.ShortHelpView(confirmKeys)))
	case m.failure != "":
		view.SetContent(m.page(m.message(strings.TrimSpace(m.failure+"\n\n"+m.notice)), m.list.Help.View(m.list)))
	case m.notice != "":
		view.SetContent(lipgloss.JoinVertical(lipgloss.Left, m.list.View(), m.message(m.notice)))
	default:
		view.SetContent(m.list.View())
	}
	return view
}

// page lays out a screen without the list.
func (m model) page(content, help string) string {
	return lipgloss.JoinVertical(
		lipgloss.Left,
		m.list.Styles.TitleBar.Render(m.list.Styles.Title.Render(m.list.Title)),
		content,
		m.list.Styles.HelpStyle.Render(help),
	)
}

// message lays out a text of chantier's own over the width of the screen, in
// line with the list.
func (m model) message(text string) string {
	return lipgloss.NewStyle().Width(m.width).Padding(0, 2).Bold(true).Render(text)
}
