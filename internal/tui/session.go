package tui

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/chocs-cat/chantier/internal/manifest"
	"github.com/chocs-cat/chantier/internal/notes"
	"github.com/chocs-cat/chantier/internal/pickup"
	"github.com/chocs-cat/chantier/internal/sessions"
)

// The keys of the choice of a harness.
var (
	previousKey = key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑", "up"))
	followKey   = key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓", "down"))
	startKey    = key.NewBinding(key.WithKeys("enter"), key.WithHelp("↵", "start"))
	cancelKey   = key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back"))
	choiceKeys  = []key.Binding{previousKey, followKey, startKey, cancelKey}
)

// maxShown is how much of a text chantier didn't write goes in a message, in
// columns, so that the message fits a screen of 80 by 24.
const maxShown = 400

// choice is where the user chooses the harness to start a session in.
type choice struct {
	note      notes.Entry
	harnesses []string // at least one
	selected  int
}

// startedMsg says that the harness exited, or why it couldn't start.
type startedMsg struct {
	harness string
	err     error
}

// askForHarness asks which harness to start a session from the note in, unless
// there is none or the note is gone.
func (m *model) askForHarness(note notes.Entry) tea.Cmd {
	if err := note.CheckFile(); err != nil {
		return m.refuseSession(note, err)
	}
	harnesses, err := pickup.Harnesses(m.dir)
	switch {
	case err != nil:
		// The title has the directory, and a long path would hide the rest.
		reason := strings.ReplaceAll(err.Error(), filepath.Join(m.dir, manifest.Name), manifest.Name)
		m.notify("Can't start a session: " + shorten(reason))
	case len(harnesses) == 0:
		m.notify("Can't start a session: no harness enabled in chantier.toml has its command on the PATH.")
	default:
		m.choice = &choice{note: note, harnesses: harnesses}
	}
	return nil
}

// updateChoice acts on a key while the user chooses a harness.
func (m model) updateChoice(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	c := *m.choice
	switch {
	case key.Matches(msg, m.tab().list.KeyMap.ForceQuit):
		return m, tea.Quit
	case key.Matches(msg, cancelKey):
		m.choice = nil
		return m, nil
	case key.Matches(msg, previousKey):
		c.selected = max(c.selected-1, 0)
	case key.Matches(msg, followKey):
		c.selected = min(c.selected+1, len(c.harnesses)-1)
	case key.Matches(msg, startKey):
		m.choice = nil
		return m, m.startSession(c.harnesses[c.selected], c.note)
	}
	m.choice = &c
	return m, nil
}

// startSession hands the terminal to the harness, on the note as it is now.
func (m *model) startSession(name string, listed notes.Entry) tea.Cmd {
	note, err := listed.Current()
	if err != nil {
		return m.refuseSession(listed, err)
	}
	cmd, err := pickup.Command(m.dir, name, note)
	if err != nil {
		return m.refuseSession(note, err)
	}
	m.away = true
	return m.exec(cmd, func(err error) tea.Msg { return startedMsg{name, err} })
}

func (m *model) refuseSession(note notes.Entry, err error) tea.Cmd {
	m.notify("Can't start a session from " + shorten(note.Title) + ": " + shorten(err.Error()) + ".")
	return m.show(m.read())
}

// sessionProblem says that the harness couldn't start, or how it ended: what it
// printed itself went by when the TUI took the screen back.
func sessionProblem(msg startedMsg) string {
	if exit, ok := errors.AsType[*exec.ExitError](msg.err); ok {
		return msg.harness + " ended with " + shorten(exit.Error()) + "."
	}
	return "Can't start " + msg.harness + ": " + shorten(msg.err.Error())
}

// shorten returns the text as one line that is safe for a terminal, and cut
// when it is long.
func shorten(text string) string {
	return ansi.Truncate(sessions.OneLine(text), maxShown, "…")
}

func (m model) choiceView() string {
	names := make([]string, len(m.choice.harnesses))
	for i, name := range m.choice.harnesses {
		names[i] = "  " + name
		if i == m.choice.selected {
			names[i] = lipgloss.NewStyle().Bold(true).Render("> " + name)
		}
	}
	return lipgloss.JoinVertical(
		lipgloss.Left,
		m.message("Start a session from "+shorten(m.choice.note.Title)+" in:"),
		"",
		lipgloss.NewStyle().Padding(0, 2).Render(strings.Join(names, "\n")),
	)
}
