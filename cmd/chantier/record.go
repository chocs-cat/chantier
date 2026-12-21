package main

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/chocs-cat/chantier/internal/home"
	"github.com/chocs-cat/chantier/internal/sessions"
	"github.com/chocs-cat/chantier/internal/state"
)

// indexWait bounds how long the session hook waits for the index: the harness
// holds the user's first prompt until the hook returns.
const indexWait = 2 * time.Second

// recordSession is `chantier sessions record <harness>`, the hook harnesses
// run when a session starts. It never prints or fails, since either would
// reach the user's session: a problem goes to chantier's log, when that can
// be written.
func recordSession(dirFlag string, args []string, stdin io.Reader) {
	if err := indexSession(dirFlag, args, stdin); err != nil {
		_ = state.Log(fmt.Sprintf("sessions record %q: %v", args, err))
	}
}

func indexSession(dirFlag string, args []string, stdin io.Reader) error {
	if len(args) != 1 {
		return errors.New("want one argument, the harness")
	}
	entry, index, err := sessions.FromHook(args[0], stdin)
	if err != nil || !index {
		return err
	}
	entry.Started = time.Now().UTC().Truncate(time.Second)
	if entry.Dir, err = home.Dir(dirFlag); err != nil {
		return err
	}
	stateDir, err := state.Dir()
	if err != nil {
		return err
	}
	return sessions.Add(filepath.Join(stateDir, sessions.IndexName), entry, indexWait)
}
