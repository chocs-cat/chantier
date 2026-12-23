package main

import (
	"cmp"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/chocs-cat/chantier/internal/home"
	"github.com/chocs-cat/chantier/internal/sessions"
	"github.com/chocs-cat/chantier/internal/state"
)

// listSessions is `chantier sessions`, returning its exit status.
func listSessions(dirFlag string, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("chantier sessions", flag.ContinueOnError)
	flags.SetOutput(stderr)
	all := flags.Bool("all", false, "include the sessions that are gone: their harness deleted the transcript")
	asJSON := flags.Bool("json", false, "print the sessions as a JSON array")
	if status, ok := parseOptions(flags, args); !ok {
		return status
	}
	if err := printSessions(dirFlag, *all, *asJSON, stdout); err != nil {
		printError(stderr, err)
		return 1
	}
	return 0
}

func printSessions(dirFlag string, all, asJSON bool, stdout io.Writer) error {
	dir, err := home.Dir(dirFlag)
	if err != nil {
		return err
	}
	index, err := indexPath()
	if err != nil {
		return err
	}
	listed, hidden, err := sessions.List(index, dir, all)
	if err != nil {
		return err
	}
	if asJSON {
		if listed == nil {
			listed = []sessions.Session{} // [], not null
		}
		encoder := json.NewEncoder(stdout)
		encoder.SetEscapeHTML(false)
		encoder.SetIndent("", "  ")
		return encoder.Encode(listed)
	}
	_, err = io.WriteString(stdout, sessionTable(dir, listed, hidden))
	return err
}

// indexPath returns the session index's path, for a command that only reads it:
// unlike state.Dir, it doesn't create the state directory.
func indexPath() (string, error) {
	stateDir, err := state.Path()
	if err != nil {
		return "", err
	}
	return filepath.Join(stateDir, sessions.IndexName), nil
}

// maxText is how many characters of a title or message the table shows.
const maxText = 80

// sessionTable is the list for people: a line for each session, then what was
// left out.
func sessionTable(dir string, listed []sessions.Session, hidden int) string {
	var b strings.Builder
	b.WriteString(sessionLines(listed))
	if len(listed) == 0 {
		fmt.Fprintf(&b, "no sessions to list in %s\n", dir)
	}
	if hidden > 0 {
		count := "1 session is"
		if hidden > 1 {
			count = fmt.Sprintf("%d sessions are", hidden)
		}
		fmt.Fprintf(&b, "%s gone, with the transcript deleted: `%s` includes them\n", count, home.Command(dir, "sessions --all"))
	}
	return b.String()
}

// sessionLines describes each session on a line, safe to print in a terminal.
func sessionLines(listed []sessions.Session) string {
	var b strings.Builder
	table := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	for _, s := range listed {
		text := cmp.Or(s.Title, s.Prompt, "(no title)")
		if runes := []rune(text); len(runes) > maxText {
			text = strings.TrimSpace(string(runes[:maxText-1])) + "…"
		}
		if s.Gone {
			text = "(gone) " + text
		}
		// Writing to a strings.Builder can't fail.
		_, _ = fmt.Fprintf(table, "%s\t%s\t%s\t%s\n",
			s.Started.Local().Format("2006-01-02 15:04"), sessions.OneLine(s.Harness), sessions.OneLine(s.ID), text)
	}
	_ = table.Flush()
	return b.String()
}
