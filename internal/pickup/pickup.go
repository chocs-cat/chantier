// Package pickup starts sessions from notes, as the spec's "Starting a session
// from a note" section describes (DEC-40).
package pickup

import (
	"fmt"
	"os/exec"

	"github.com/chocs-cat/chantier/internal/harness"
	"github.com/chocs-cat/chantier/internal/manifest"
	"github.com/chocs-cat/chantier/internal/notes"
)

// Harnesses returns the harnesses that a session can start in: those enabled in
// the chantier.toml of the chantier directory dir whose command is on the PATH.
func Harnesses(dir string) ([]string, error) {
	m, err := manifest.Read(dir)
	if err != nil {
		return nil, err
	}
	var found []string
	for _, name := range m.Harnesses {
		command, ok := harness.StartCommand(name, "")
		if !ok {
			continue
		}
		if _, err := exec.LookPath(command[0]); err == nil {
			found = append(found, name)
		}
	}
	return found, nil
}

// Command returns the command that starts a session of the harness in the
// chantier directory dir, an absolute path, on the note.
func Command(dir, name string, note notes.Entry) (*exec.Cmd, error) {
	args, ok := harness.StartCommand(name, message(note))
	if !ok {
		return nil, fmt.Errorf("%q is a harness this version of chantier doesn't know", name)
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir // PWD follows it, as cmd.Env isn't set
	return cmd, nil
}

// message is the first message of a session on the note. The subject comes
// early, since `chantier sessions` shows only the start of the message, but not
// first: a harness would read one like "-p" or "/clear" as an option or a
// command.
func message(note notes.Entry) string {
	return "Pick up my note: " + note.Title + "\n\nRead all of it first, in the file " + note.Path + ", then carry on from there."
}
