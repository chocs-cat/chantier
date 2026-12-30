package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/charmbracelet/x/term"

	"github.com/chocs-cat/chantier/internal/home"
	"github.com/chocs-cat/chantier/internal/scaffold"
	"github.com/chocs-cat/chantier/internal/sessions"
	"github.com/chocs-cat/chantier/internal/tui"
)

// Replaced in tests, which have no terminal.
var (
	isTerminal = func(stream any) bool {
		file, ok := stream.(*os.File)
		return ok && term.IsTerminal(file.Fd())
	}
	runTUI = tui.Run
)

// open is `chantier` alone, returning its exit status: it opens the TUI in a
// terminal, and prints the chantier directory's path anywhere else, so that a
// script can use it (DEC-32).
func open(dirFlag string, stdin io.Reader, stdout, stderr io.Writer) int {
	dir, err := home.Dir(dirFlag)
	if err != nil {
		printError(stderr, err)
		return 1
	}
	if !isTerminal(stdin) || !isTerminal(stdout) {
		if _, err := fmt.Fprintln(stdout, dir); err != nil {
			printError(stderr, err)
			return 1
		}
		return 0
	}

	if err := scaffold.CheckPlace(dir); err != nil {
		printError(stderr, err)
		return 1
	}
	if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		if status, ok := offerToCreate(dirFlag, dir, stdin, stdout, stderr); !ok {
			return status
		}
		// The path can be another one now that the directory exists (DEC-24).
		if dir, err = home.Dir(dirFlag); err != nil {
			printError(stderr, err)
			return 1
		}
	}
	if err := runTUI(dir, versionString(), stdin, stdout); err != nil {
		printError(stderr, err)
		return 1
	}
	return 0
}

// offerToCreate asks whether to create the missing directory dir and, on a yes,
// does what `chantier init` does and waits until the user has read what that
// says (DEC-33). When the TUI shouldn't open, it returns false and the exit
// status.
func offerToCreate(dirFlag, dir string, stdin io.Reader, stdout, stderr io.Writer) (status int, ok bool) {
	// One reader for both answers, since it may read ahead.
	answers := bufio.NewReader(stdin)
	question := fmt.Sprintf("There is no chantier directory at %s.\nCreate it, as `chantier init` does? [y/N] ", sessions.OneLine(dir))
	answer, status, ok := ask(answers, question, stdout, stderr)
	if !ok {
		return status, false
	}
	if answer = strings.ToLower(strings.TrimSpace(answer)); answer != "y" && answer != "yes" {
		return 0, false
	}
	if status := initialize(dirFlag, nil, stdout, stderr); status != 0 {
		return status, false
	}
	_, status, ok = ask(answers, "\nPress Enter to open chantier. ", stdout, stderr)
	return status, ok
}

// ask prints the question and returns the line the user answers with. When the
// input ends instead, the user wants nothing more: it returns false and status
// 0.
func ask(answers *bufio.Reader, question string, stdout, stderr io.Writer) (answer string, status int, ok bool) {
	_, err := io.WriteString(stdout, question)
	if err == nil {
		answer, err = answers.ReadString('\n')
	}
	if errors.Is(err, io.EOF) {
		_, _ = fmt.Fprintln(stdout) // the cursor is still after the question
		return "", 0, false
	}
	if err != nil {
		printError(stderr, err)
		return "", 1, false
	}
	return answer, 0, true
}
