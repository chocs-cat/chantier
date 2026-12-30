package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/chocs-cat/chantier/internal/harness"
	"github.com/chocs-cat/chantier/internal/home"
	"github.com/chocs-cat/chantier/internal/notes"
)

// addNote is `chantier notes add`, returning its exit status. The agent plugin
// relies on what it prints: the path of the note's file and nothing else.
func addNote(dirFlag string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("chantier notes add", flag.ContinueOnError)
	flags.SetOutput(stderr)
	subject := flags.String("subject", "", "what the note on standard input is about, on one line")
	if status, ok := parseOptions(flags, args); !ok {
		return status
	}
	path, err := keepNote(dirFlag, *subject, stdin)
	if err != nil {
		printError(stderr, err)
		return 1
	}
	if _, err := fmt.Fprintln(stdout, path); err != nil {
		printError(stderr, fmt.Errorf("the note is in %s, but its path can't be printed: %w", path, err))
		return 1
	}
	return 0
}

func keepNote(dirFlag, subject string, stdin io.Reader) (string, error) {
	dir, err := home.Dir(dirFlag)
	if err != nil {
		return "", err
	}
	from, err := os.Getwd()
	if err != nil {
		return "", err
	}
	// Before reading: someone may be about to type the note.
	if err := notes.Check(dir, subject); err != nil {
		return "", err
	}
	body, err := io.ReadAll(stdin)
	if err != nil {
		return "", fmt.Errorf("read the note: %w", err)
	}
	name, session := harness.Session()
	return notes.Add(dir, notes.Note{
		Subject: subject,
		Created: time.Now(),
		Dir:     from,
		Harness: name,
		Session: session,
		Body:    string(body),
	})
}
