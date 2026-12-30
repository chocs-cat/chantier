package tui

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/chocs-cat/chantier/internal/home"
)

// TestMain gives every test a home of its own and a PATH with nothing on it, so
// that none reaches a real harness or the plugin's folder.
func TestMain(m *testing.M) {
	offerPause = 0
	os.Exit(func() int {
		root, err := os.MkdirTemp("", "chantier-tui-*")
		if err != nil {
			panic(err)
		}
		defer func() { _ = os.RemoveAll(root) }()
		for name, value := range map[string]string{
			"HOME": root, "PATH": filepath.Join(root, "bin"),
			"XDG_DATA_HOME": "", "XDG_STATE_HOME": "", home.EnvVar: "",
		} {
			if err := os.Setenv(name, value); err != nil {
				panic(err)
			}
		}
		return m.Run()
	}())
}

func put(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func putSkill(t *testing.T, dir, name, description string) string {
	t.Helper()
	path := filepath.Join(dir, ".agents/skills", name, "SKILL.md")
	put(t, path, "---\nname: "+name+"\ndescription: "+description+"\n---\n")
	return path
}

// openModel returns the model as it is once the TUI is on the screen.
func openModel(t *testing.T, dir string) model {
	t.Helper()
	m := newModel(dir, "1.2.3")
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
	m, _ = send(t, m, m.read())
	return m
}

func send(t *testing.T, m model, msg tea.Msg) (model, tea.Cmd) {
	t.Helper()
	next, cmd := m.Update(msg)
	return next.(model), cmd
}

func press(t *testing.T, m model, code rune) (model, tea.Cmd) {
	t.Helper()
	msg := tea.KeyPressMsg{Code: code}
	if code > ' ' && code < tea.KeyExtended && code != tea.KeyBackspace {
		msg.Text = string(code)
	}
	return send(t, m, msg)
}

// checkScreen checks that the screen shows each text, wherever its lines break:
// that depends on the length of the temporary directory's path.
func checkScreen(t *testing.T, m model, wants ...string) {
	t.Helper()
	screen := ansi.Strip(m.View().Content)
	words := strings.Join(strings.Fields(screen), " ")
	for _, want := range wants {
		if !strings.Contains(screen, want) && !strings.Contains(words, want) {
			t.Errorf("the screen doesn't show %q:\n%s", want, screen)
		}
	}
}

func TestShowsTheSkills(t *testing.T) {
	dir := t.TempDir()
	putSkill(t, dir, "review", "Review a change.")
	put(t, filepath.Join(dir, ".agents/skills/broken/SKILL.md"), "")
	m := openModel(t, dir)
	checkScreen(t, m, "2 skills", "review", "Review a change.", "broken", "problem: SKILL.md")
}

func TestShowsNoSkills(t *testing.T) {
	checkScreen(t, openModel(t, t.TempDir()), "No skills")
}

func TestShowsWhyTheSkillsCannotBeRead(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, ".agents/skills"), "a file")
	m := openModel(t, dir)
	checkScreen(t, m, "can't be read", "quit")
	if strings.Contains(m.View().Content, "No skills") {
		t.Error("the screen says there are no skills")
	}
}

func TestQuits(t *testing.T) {
	m := openModel(t, t.TempDir())
	for _, msg := range []tea.KeyPressMsg{{Code: 'q', Text: "q"}, {Code: 'c', Mod: tea.ModCtrl}} {
		_, cmd := send(t, m, msg)
		if cmd == nil {
			t.Fatalf("%s does nothing", msg)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("%s doesn't quit", msg)
		}
	}
}

// withEditor makes the model run the editor where it is, without a terminal to
// hand over.
func withEditor(m model) model {
	m.edit = func(path string) tea.Cmd {
		return func() tea.Msg { return editedMsg{editorCommand(path).Run()} }
	}
	return m
}

// finish runs the command and those that follow it.
func finish(t *testing.T, m model, cmd tea.Cmd) model {
	t.Helper()
	for cmd != nil {
		m, cmd = send(t, m, cmd())
	}
	return m
}

func TestOpensFiles(t *testing.T) {
	dir := t.TempDir()
	first, second := putSkill(t, dir, "first", "One."), filepath.Join(dir, ".agents/skills/second/SKILL.md")
	if err := os.Mkdir(filepath.Dir(second), 0o755); err != nil {
		t.Fatal(err)
	}
	instructions, claude := filepath.Join(dir, "AGENTS.md"), filepath.Join(dir, "CLAUDE.md")
	put(t, instructions, "")
	put(t, claude, "")
	log := standIn(t, t.TempDir(), "editor", "")
	t.Setenv("VISUAL", "editor")
	t.Setenv("PATH", filepath.Dir(log))

	m := withEditor(openModel(t, dir))
	for _, step := range []struct {
		keys []rune
		want string
	}{
		{[]rune{tea.KeyEnter}, first},
		{[]rune{'j', tea.KeyEnter}, second}, // it has no SKILL.md yet
		{[]rune{'a'}, instructions},
		{[]rune{'c'}, claude},
	} {
		var cmd tea.Cmd
		for _, code := range step.keys {
			m, cmd = press(t, m, code)
		}
		m = finish(t, m, cmd)
		checkArgs(t, log, step.want)
	}
}

// The keys that open files are letters in a filter.
func TestTypesAFilter(t *testing.T) {
	dir := t.TempDir()
	putSkill(t, dir, "abc", "One.")
	m := openModel(t, dir)
	m.edit = func(path string) tea.Cmd {
		t.Errorf("opened %s", path)
		return nil
	}
	for _, code := range []rune{'/', 'a', 'c', tea.KeyEnter} {
		m, _ = press(t, m, code)
	}
	if got := m.tab().list.FilterValue(); got != "ac" {
		t.Errorf("the filter is %q, want %q", got, "ac")
	}
}

func TestReadsTheSkillsAgainAfterTheEditor(t *testing.T) {
	for name, exit := range map[string]string{"it worked": "0", "it failed": "3"} {
		for _, filter := range []string{"", "s"} {
			t.Run(name+" with the filter "+filter, func(t *testing.T) {
				dir := t.TempDir()
				putSkill(t, dir, "s1", "Old.")
				putSkill(t, dir, "s2", "Old.")
				script := "/bin/mkdir -p \"${1%/*}/../s0\"\nprintf -- '---\\nname: s2\\ndescription: New.\\n---\\n' >\"$1\"\nexit " + exit
				log := standIn(t, t.TempDir(), "editor", script)
				t.Setenv("VISUAL", log[:len(log)-len(".log")])

				m := withEditor(openModel(t, dir))
				if filter != "" {
					m.tab().list.SetFilterText(filter)
				}
				m, _ = press(t, m, 'j')
				m, cmd := press(t, m, tea.KeyEnter)
				m = finish(t, m, cmd)
				checkScreen(t, m, "3 skills", "s0", "New.")
				if exit != "0" {
					checkScreen(t, m, "failed", "exit status "+exit)
				}
				// The same skill is still selected, one line further down.
				if got := m.tab().list.SelectedItem().(item).Name; got != "s2" {
					t.Errorf("%s is selected, want s2", got)
				}
			})
		}
	}
}

func TestReportsAnEditorThatCannotStart(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "AGENTS.md"), "")
	t.Setenv("VISUAL", "no-such-editor --wait")
	m, cmd := press(t, withEditor(openModel(t, dir)), 'a')
	m = finish(t, m, cmd)
	checkScreen(t, m, "no-such-editor --wait", "no such command", "No skills")
	// The next key puts it away.
	m, _ = press(t, m, 'j')
	if strings.Contains(m.View().Content, "no-such-editor") {
		t.Error("the message is still there after a key")
	}
}

// terminal holds back the keys until the screen shows the text ready.
type terminal struct {
	keys  io.Reader
	ready string
	shown chan struct{}
	out   bytes.Buffer
}

func (r *terminal) Read(p []byte) (int, error) {
	<-r.shown
	return r.keys.Read(p)
}

func (r *terminal) Write(p []byte) (int, error) {
	n, err := r.out.Write(p)
	select {
	case <-r.shown:
	default:
		if strings.Contains(ansi.Strip(r.out.String()), r.ready) {
			close(r.shown)
		}
	}
	return n, err
}

// runKeys runs the whole TUI on a screen of 80 columns, with these keys once it
// shows the text ready, and returns what is on the terminal once it has left
// the screen.
func runKeys(t *testing.T, dir, ready, keys string) string {
	t.Helper()
	term := &terminal{keys: strings.NewReader(keys), ready: ready, shown: make(chan struct{})}
	if err := run(dir, "1.2.3", term, term, tea.WithWindowSize(80, 24)); err != nil {
		t.Fatal(err)
	}
	_, after, found := strings.Cut(term.out.String(), ansi.ResetModeAltScreenSaveCursor)
	if !found {
		t.Fatalf("the TUI didn't leave the screen: %q", term.out.String())
	}
	return ansi.Strip(after)
}

func TestGivesTheInitCommandWhenAFileIsMissing(t *testing.T) {
	userHome := t.TempDir()
	t.Setenv("HOME", userHome)
	t.Setenv(home.EnvVar, "")
	usual := home.In(userHome)
	other := filepath.Join(userHome, "a-long-path-with-hyphens", "that-does-not-fit-in-80-columns", "it's  mine")
	for dir, command := range map[string]string{
		usual: "chantier init",
		other: "chantier --dir '" + strings.ReplaceAll(other, "'", `'\''`) + "' init",
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if got := home.Command(dir, "init"); got != command {
			t.Fatalf("the command is %q, want %q", got, command)
		}
		for keys, names := range map[string]string{
			"aq":   "AGENTS.md is",
			"cq":   "CLAUDE.md is",
			"acaq": "AGENTS.md and CLAUDE.md are",
		} {
			lines := strings.Split(runKeys(t, dir, "No skills", keys), "\n")
			if !slices.Contains(lines, command) {
				t.Errorf("after %s, no line is %q:\n%s", keys, command, strings.Join(lines, "\n"))
			}
			if text := strings.Join(lines, "\n"); !strings.Contains(text, names+" missing") {
				t.Errorf("after %s, it doesn't say that %s missing:\n%s", keys, names, text)
			}
		}
		if got := runKeys(t, dir, "No skills", "q"); strings.Contains(got, "init") {
			t.Errorf("without looking for a file, it printed %q", got)
		}
	}
}

func TestOpensNothingWhenAFileIsMissing(t *testing.T) {
	dir := t.TempDir()
	for code, name := range map[rune]string{'a': "AGENTS.md", 'c': "CLAUDE.md"} {
		m := openModel(t, dir)
		m, _ = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
		m, cmd := press(t, m, code)
		if cmd != nil {
			t.Errorf("%s: something runs", name)
		}
		checkScreen(t, m, name+" is missing", "chantier init")
		if _, err := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf("%s was created", name)
		}
		// Once the file is there, there is nothing left to do.
		put(t, filepath.Join(dir, name), "")
		if got := m.advice(); got != "" {
			t.Errorf("with %s created meanwhile, it still says %q", name, got)
		}
	}
}

func TestTheNoticeFitsTheScreen(t *testing.T) {
	m := openModel(t, t.TempDir())
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 40, Height: 20})
	m, _ = press(t, m, 'a')
	if got := strings.Count(m.View().Content, "\n") + 1; got > 20 {
		t.Errorf("the view has %d lines on a screen of 20", got)
	}
	checkScreen(t, m, "init")
}
