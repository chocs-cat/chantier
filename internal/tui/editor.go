package tui

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/chocs-cat/chantier/internal/sessions"
)

// editor returns the user's editor, a shell command: $VISUAL, then $EDITOR,
// then vi (DEC-34). A blank variable counts as unset: with nothing before it,
// the shell would run the file itself.
func editor() string {
	for _, name := range []string{"VISUAL", "EDITOR"} {
		if value := strings.TrimSpace(os.Getenv(name)); value != "" {
			return value
		}
	}
	return "vi"
}

// editorCommand returns the command that opens the file at path in the user's
// editor. The path reaches the shell as an argument, never as code.
func editorCommand(path string) *exec.Cmd {
	return exec.Command("/bin/sh", "-c", editor()+` "$@"`, "sh", path)
}

// editedMsg says that the editor exited, or why it couldn't start.
type editedMsg struct{ err error }

// edit hands the terminal to the editor until it exits.
func edit(path string) tea.Cmd {
	return tea.ExecProcess(editorCommand(path), func(err error) tea.Msg { return editedMsg{err} })
}

// editorProblem says what went wrong with the editor. What it printed itself
// went by when the TUI took the screen back.
func editorProblem(err error) string {
	reason := err.Error()
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		switch exit.ExitCode() {
		case 126:
			reason = "it can't be run"
		case 127:
			reason = "there is no such command"
		}
	}
	return sessions.OneLine(fmt.Sprintf("The editor `%s` failed: %s", editor(), reason))
}
