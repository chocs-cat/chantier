// Package tui is chantier's terminal interface, as the spec's "The TUI" section
// describes it.
package tui

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/chocs-cat/chantier/internal/home"
	"github.com/chocs-cat/chantier/internal/notes"
	"github.com/chocs-cat/chantier/internal/skills"
	"github.com/chocs-cat/chantier/internal/trash"
)

// Run shows the TUI for the chantier directory dir, an absolute path, until the
// user quits, then prints what the user still has to do. version is this
// chantier's, for its plugin. Both streams are the terminal.
func Run(dir, version string, stdin io.Reader, stdout io.Writer) error {
	return run(dir, version, stdin, stdout)
}

func run(dir, version string, stdin io.Reader, stdout io.Writer, options ...tea.ProgramOption) error {
	options = append(options, tea.WithInput(stdin), tea.WithOutput(stdout))
	first := newModel(dir, version)
	last, err := tea.NewProgram(first, options...).Run()
	// Also after an error: only this says where what was deleted is.
	if m, ok := last.(model); ok {
		if _, printErr := io.WriteString(stdout, m.farewell()); err == nil {
			err = printErr
		}
	}
	first.jobs.finish(stdout)
	return err
}

// The keys the TUI adds to the list's.
var (
	openKey         = key.NewBinding(key.WithKeys("enter"), key.WithHelp("↵", "open"))
	instructionsKey = key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "AGENTS.md"))
	newKey          = key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "new"))
	deleteKey       = key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "delete"))
	sessionKey      = key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "session"))
	claudeKey       = key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "CLAUDE.md"))
	tabKey          = key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "other tab"))
)

type model struct {
	dir string
	// version is this chantier's.
	version string
	tabs    [tabCount]tab
	// open is the index of the tab on the screen.
	open int
	// edit opens a file in the user's editor and ends in an editedMsg. It is a
	// field for the tests, which have no terminal to hand over.
	edit func(path string) tea.Cmd
	// exec hands the terminal to a harness until it exits. It is a field for the
	// same reason.
	exec func(*exec.Cmd, tea.ExecCallback) tea.Cmd
	// form is the new skill the user is typing in, or nil.
	form *form
	// doomed is what to delete once the user confirms, or nil.
	doomed *doomed
	// choice is the choice of a harness to start a session in, or nil.
	choice *choice
	// deleted says where what was deleted so far is.
	deleted []trash.Deleted
	// notice is shown under the list until the next key.
	notice string
	// jobs is what works on the plugin meanwhile, and reports the lines it has
	// for the user that aren't in the notice yet.
	jobs    *jobs
	reports []string
	// broken are the harnesses that can't load the plugin they have.
	broken []string
	offer  offer
	// away says that the terminal is an editor's or a harness's, or is about to
	// be.
	away bool
	// missing names the files the user wanted to open that weren't there.
	missing []string
	// created is the path of a new skill, to select once the skills are read
	// again.
	created string
	// ready is set once the files have been read, so that the first screen
	// doesn't say there are none.
	ready         bool
	isDark        bool
	width, height int
}

// filesMsg holds the skills and the notes as they are on disk.
type filesMsg struct {
	skills    []skills.Skill
	skillsErr error
	notes     []notes.Entry
	notesErr  error
}

func newModel(dir, version string) model {
	common := []key.Binding{instructionsKey, claudeKey, tabKey}
	return model{
		dir:     dir,
		version: version,
		jobs:    newJobs(),
		tabs: [tabCount]tab{
			skillsTab: newTab(dir, "skill", "skills", []key.Binding{openKey, newKey, deleteKey}, common),
			notesTab:  newTab(dir, "note", "notes", []key.Binding{openKey, sessionKey, deleteKey}, common),
		},
		edit:   edit,
		exec:   tea.ExecProcess,
		isDark: true,
	}
}

// tab returns the open tab.
func (m *model) tab() *tab { return &m.tabs[m.open] }

func (m model) Init() tea.Cmd {
	return tea.Batch(m.reload, tea.RequestBackgroundColor, m.refreshPlugin())
}

func (m model) read() filesMsg {
	var msg filesMsg
	msg.skills, msg.skillsErr = skills.List(m.dir)
	msg.notes, msg.notesErr = notes.List(m.dir)
	return msg
}

// reload is read as a command.
func (m model) reload() tea.Msg { return m.read() }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := m.update(msg)
	m = next.(model)
	if len(m.reports) > 0 && m.idle() {
		m.notify(strings.TrimPrefix(m.notice+"\n"+strings.Join(m.reports, "\n"), "\n"))
		m.reports = nil
	}
	if pause := m.settleOffer(msg); pause != nil {
		cmd = tea.Batch(cmd, pause)
	}
	return m, cmd
}

func (m model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layOut()
		return m, nil
	case tea.BackgroundColorMsg:
		m.setColors(msg.IsDark())
		return m, nil
	case filesMsg:
		return m, m.show(msg)
	case matchesMsg:
		return m, from(msg.tab, m.tabs[msg.tab].update(msg.matches))
	case addedMsg:
		m.showAdded(msg)
		return m, nil
	case pausedMsg:
		m.offer.ready = m.offer.shown && msg.pause == m.offer.pauses
		return m, nil
	case editedMsg:
		m.away = false
		if msg.err != nil {
			m.notify(editorProblem(msg.err))
		}
		// Also when it failed: it may have saved something before that.
		return m, m.reload
	case startedMsg:
		m.away = false
		if msg.err != nil {
			m.notify(sessionProblem(msg))
		}
		return m, m.reload
	case refreshedMsg:
		m.showRefreshed(msg)
		return m, nil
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
		if m.choice != nil {
			return m.updateChoice(msg)
		}
		m.notify("")
		if m.typesFilter() {
			break // the keys are the filter's text
		}
		if cmd, ok := m.answerOffer(msg); ok {
			return m, cmd
		}
		switch {
		case key.Matches(msg, openKey):
			switch selected := m.tab().list.SelectedItem().(type) {
			case item:
				return m, m.openEditor(selected.Path)
			case noteItem:
				return m, m.editNote(selected.Entry)
			}
			return m, nil
		case key.Matches(msg, tabKey):
			m.open = (m.open + 1) % tabCount
			// Other sessions add and delete notes meanwhile.
			return m, m.show(m.read())
		case key.Matches(msg, newKey) && m.open == skillsTab:
			m.form = newForm(m.isDark)
			m.layOut()
			return m, nil
		case key.Matches(msg, deleteKey):
			return m, m.askToDelete()
		case key.Matches(msg, sessionKey):
			if selected, ok := m.tab().list.SelectedItem().(noteItem); ok {
				return m, m.askForHarness(selected.Entry)
			}
			return m, nil
		case key.Matches(msg, instructionsKey):
			return m, m.editInstructions("AGENTS.md")
		case key.Matches(msg, claudeKey):
			return m, m.editInstructions("CLAUDE.md")
		}
	}
	var formCmd tea.Cmd
	if m.form != nil {
		formCmd = m.form.update(msg) // such as the clipboard's text
	}
	return m, tea.Batch(formCmd, from(m.open, m.tab().update(msg)))
}

// typesFilter says whether the keys are the text of the open list's filter.
func (m model) typesFilter() bool { return m.tabs[m.open].list.FilterState() == list.Filtering }

// openEditor hands the terminal to the editor.
func (m *model) openEditor(path string) tea.Cmd {
	m.away = true
	return m.edit(path)
}

// editNote opens the note unless it is gone or can't be opened.
func (m *model) editNote(note notes.Entry) tea.Cmd {
	if err := note.CheckFile(); err != nil {
		m.notify("Can't open " + note.Title + ": " + err.Error() + ".")
		return m.show(m.read())
	}
	return m.openEditor(note.Path)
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
	return m.openEditor(filepath.Join(m.dir, name))
}

// lacks says whether nothing has this name in the chantier directory.
func (m model) lacks(name string) bool {
	_, err := os.Lstat(filepath.Join(m.dir, name))
	return errors.Is(err, fs.ErrNotExist)
}

// farewell returns what to print once the TUI has left the screen, or nothing.
func (m model) farewell() string {
	parts := []string{m.whereabouts(), m.advice(), m.repair(), m.unanswered()}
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

// footer is what goes under the list: the notice, then the offer.
func (m model) footer() string {
	var parts []string
	if m.notice != "" {
		parts = append(parts, m.message(m.notice))
	}
	if m.offer.shown {
		parts = append(parts, m.offerView())
	}
	return strings.Join(parts, "\n")
}

// layOut gives each list the screen, less the lines of the tab bar and the
// footer.
func (m *model) layOut() {
	height := m.height - 1
	if footer := m.footer(); footer != "" {
		height -= lipgloss.Height(footer)
	}
	for i := range m.tabs {
		m.tabs[i].list.SetSize(m.width, max(height, 0))
	}
	if m.form != nil {
		m.form.setWidth(m.width)
	}
}

// show puts the files in the lists, with the same ones selected as before.
func (m *model) show(msg filesMsg) tea.Cmd {
	m.ready = true
	skillItems := make([]list.Item, len(msg.skills))
	for i, skill := range msg.skills {
		skillItems[i] = item{skill}
	}
	noteItems := make([]list.Item, len(msg.notes))
	for i, note := range msg.notes {
		noteItems[i] = noteItem{note}
	}
	created := m.created
	m.created = ""
	return tea.Batch(
		from(skillsTab, m.tabs[skillsTab].show(skillItems, msg.skillsErr, created)),
		from(notesTab, m.tabs[notesTab].show(noteItems, msg.notesErr, "")),
	)
}

func (m *model) setColors(isDark bool) {
	m.isDark = isDark
	if m.form != nil {
		m.form.setColors(isDark)
	}
	for i := range m.tabs {
		m.tabs[i].setColors(isDark)
	}
}

func (m model) View() tea.View {
	view := tea.NewView("")
	view.AltScreen = true
	open := m.tab()
	switch {
	case !m.ready || m.width == 0:
	case m.form != nil:
		view.SetContent(m.page(m.formView(), open.list.Help.ShortHelpView(formKeys)))
	case m.doomed != nil:
		view.SetContent(m.page(m.message(m.doomed.question), open.list.Help.ShortHelpView(confirmKeys)))
	case m.choice != nil:
		view.SetContent(m.page(m.choiceView(), open.list.Help.ShortHelpView(choiceKeys)))
	case open.failure != "":
		text := m.message(open.failure)
		if footer := m.footer(); footer != "" {
			text += "\n\n" + footer
		}
		view.SetContent(lipgloss.JoinVertical(lipgloss.Left, m.tabBar(), m.page(text, open.list.Help.View(open.list))))
	default:
		parts := []string{m.tabBar(), open.list.View()}
		if footer := m.footer(); footer != "" {
			parts = append(parts, footer)
		}
		view.SetContent(lipgloss.JoinVertical(lipgloss.Left, parts...))
	}
	return view
}

// page lays out a screen without the list.
func (m model) page(content, help string) string {
	open := m.tab().list
	return lipgloss.JoinVertical(
		lipgloss.Left,
		open.Styles.TitleBar.Render(open.Styles.Title.Render(open.Title)),
		content,
		open.Styles.HelpStyle.Render(help),
	)
}

// message lays out a text of chantier's own over the width of the screen, in
// line with the list.
func (m model) message(text string) string {
	return lipgloss.NewStyle().Width(m.width).Padding(0, 2).Bold(true).Render(text)
}
