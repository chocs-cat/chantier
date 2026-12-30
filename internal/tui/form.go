package tui

import (
	"errors"
	"fmt"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/chocs-cat/chantier/internal/skills"
)

// The form's keys.
var (
	nextKey   = key.NewBinding(key.WithKeys("enter"), key.WithHelp("↵", "next, then create"))
	switchKey = key.NewBinding(key.WithKeys("tab", "shift+tab", "up", "down"), key.WithHelp("tab", "other field"))
	giveUpKey = key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "give up"))
	formKeys  = []key.Binding{nextKey, switchKey, giveUpKey}
)

// form is where the user types a new skill's name and description. The fields
// have no limit of their own: they would cut a long text without a word.
type form struct {
	name, description textinput.Model
	// problem says why the skill can't be created as it is, or is empty.
	problem string
}

func newForm(isDark bool) *form {
	f := &form{name: textinput.New(), description: textinput.New()}
	f.setColors(isDark)
	f.focus(&f.name)
	return f
}

func (f *form) setColors(isDark bool) {
	styles := textinput.DefaultStyles(isDark)
	styles.Cursor.Blink = false
	f.name.SetStyles(styles)
	f.description.SetStyles(styles)
}

func (f *form) setWidth(width int) {
	for _, field := range []*textinput.Model{&f.name, &f.description} {
		// Less the margins, the prompt and the cursor after the text.
		field.SetWidth(max(width-4-lipgloss.Width(field.Prompt)-1, 1))
	}
}

func (f *form) focus(field *textinput.Model) {
	f.name.Blur()
	f.description.Blur()
	field.Focus() // its command only makes the cursor blink
}

// update passes the message to the field that has the focus.
func (f *form) update(msg tea.Msg) tea.Cmd {
	var nameCmd, descriptionCmd tea.Cmd
	f.name, nameCmd = f.name.Update(msg)
	f.description, descriptionCmd = f.description.Update(msg)
	return tea.Batch(nameCmd, descriptionCmd)
}

// updateForm acts on what the user types or pastes in the form.
func (m model) updateForm(msg tea.Msg) (tea.Model, tea.Cmd) {
	f := m.form
	if press, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case key.Matches(press, m.tab().list.KeyMap.ForceQuit):
			return m, tea.Quit
		case key.Matches(press, giveUpKey):
			m.form = nil
			return m, nil
		case key.Matches(press, switchKey):
			if f.name.Focused() {
				f.focus(&f.description)
			} else {
				f.focus(&f.name)
			}
			return m, nil
		case key.Matches(press, nextKey):
			return m.submit()
		}
	}
	f.problem = ""
	return m, f.update(msg)
}

// submit goes on to the description or, from there, creates the skill and opens
// it in the editor (DEC-36). A refusal goes to the field to correct, with what
// the user typed still there.
func (m model) submit() (tea.Model, tea.Cmd) {
	f := m.form
	refuse := func(field *textinput.Model, err error) (tea.Model, tea.Cmd) {
		f.problem = err.Error()
		f.focus(field)
		return m, nil
	}
	name, description := f.name.Value(), f.description.Value()
	if err := skills.CheckName(name); err != nil {
		return refuse(&f.name, err)
	}
	if f.name.Focused() {
		f.problem = ""
		f.focus(&f.description)
		return m, nil
	}
	if err := skills.CheckDescription(description); err != nil {
		return refuse(&f.description, err)
	}
	path, err := skills.Create(m.dir, name, description)
	if errors.Is(err, skills.ErrTaken) {
		return refuse(&f.name, err)
	}
	if err != nil {
		return refuse(&f.description, err)
	}
	m.form = nil
	m.created = path
	m.tab().list.ResetFilter() // it could hide the new skill
	return m, m.openEditor(path)
}

func (m model) formView() string {
	margin := lipgloss.NewStyle().Width(m.width).Padding(0, 2)
	hint := m.tab().list.Styles.NoItems.Width(m.width).Padding(0, 2)
	parts := []string{
		m.message("New skill"),
		"",
		margin.Render("Name"),
		margin.Render(m.form.name.View()),
		hint.Render(fmt.Sprintf("Up to %d lowercase letters, digits and hyphens.", skills.MaxName)),
		"",
		margin.Render("Description"),
		margin.Render(m.form.description.View()),
		hint.Render(fmt.Sprintf("What it does and when to use it. Up to %d characters.", skills.MaxDescription)),
	}
	if m.form.problem != "" {
		parts = append(parts, "", m.message("Can't create it yet: "+m.form.problem+"."))
	}
	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}
