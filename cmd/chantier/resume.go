package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/chocs-cat/chantier/internal/harness"
	"github.com/chocs-cat/chantier/internal/home"
	"github.com/chocs-cat/chantier/internal/sessions"
)

// resumeSession is `chantier sessions resume <id>`, returning its exit status.
func resumeSession(dirFlag string, args []string, stderr io.Writer) int {
	flags := flag.NewFlagSet("chantier sessions resume", flag.ContinueOnError)
	flags.SetOutput(stderr)
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	// An empty id would be the start of every session's.
	if flags.NArg() != 1 || flags.Arg(0) == "" {
		_, _ = fmt.Fprintln(stderr, "chantier: sessions resume takes one argument, the session's id or the start of it")
		return 2
	}
	if err := resume(dirFlag, flags.Arg(0)); err != nil {
		printError(stderr, err)
		return 1
	}
	return 0
}

// resume hands the terminal over to the session's harness, which replaces the
// chantier process: it gets the terminal's signals, and its exit status is the
// command's. It returns only when the harness could not be started.
func resume(dirFlag, id string) error {
	dir, err := home.Dir(dirFlag)
	if err != nil {
		return err
	}
	session, err := findSession(dir, id)
	if err != nil {
		return err
	}
	name, shownID := sessions.OneLine(session.Harness), sessions.OneLine(session.ID)
	command, ok := harness.ResumeCommand(session.Harness, session.ID)
	if !ok {
		return fmt.Errorf("session %s belongs to %q, a harness this version of chantier doesn't know", shownID, name)
	}
	if err := takeOver(dir, command); err != nil {
		return fmt.Errorf("resume the %s session %s: %w", name, shownID, err)
	}
	return nil
}

// takeOver replaces this process with the command, run in dir.
func takeOver(dir string, command []string) error {
	if err := os.Chdir(dir); err != nil {
		return err
	}
	// A program may take its directory from PWD, which otherwise still names
	// the one chantier was started from.
	if err := os.Setenv("PWD", dir); err != nil {
		return err
	}
	return replaceProcess(command)
}

// findSession returns the one session of the directory that id means, or an
// error that lists the ones it could mean.
func findSession(dir, id string) (sessions.Session, error) {
	index, err := indexPath()
	if err != nil {
		return sessions.Session{}, err
	}
	found, err := sessions.Find(index, dir, id)
	if err != nil {
		return sessions.Session{}, err
	}
	switch len(found) {
	case 0:
		return sessions.Session{}, fmt.Errorf("no session in %s has an id that is or starts with %q: `%s` lists them",
			dir, id, home.Command(dir, "sessions --all"))
	case 1:
		return found[0], nil
	default:
		return sessions.Session{}, fmt.Errorf("%d sessions match %q, so give more of the id:\n%s",
			len(found), id, strings.TrimSuffix(sessionLines(found), "\n"))
	}
}
