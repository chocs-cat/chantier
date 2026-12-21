package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/chocs-cat/chantier/internal/home"
	"github.com/chocs-cat/chantier/internal/render"
	"github.com/chocs-cat/chantier/internal/state"
)

// renderFiles is `chantier render`, returning its exit status.
func renderFiles(dirFlag string, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("chantier render", flag.ContinueOnError)
	flags.SetOutput(stderr)
	force := flags.Bool("force", false, "replace files chantier didn't write, or that were changed since, and keep a copy of each")
	if status, ok := parseOptions(flags, args); !ok {
		return status
	}

	result, err := runRender(dirFlag, *force)
	// Also when it failed: it may have changed files before that.
	report := renderReport(result)
	if err == nil && len(result.Backups)+len(result.Written)+len(result.Removed) == 0 {
		report = nothingToChange + report
	}
	if _, printErr := io.WriteString(stdout, report); err == nil {
		err = printErr
	}
	if err != nil {
		printError(stderr, err)
		return 1
	}
	return 0
}

const nothingToChange = "nothing to change\n"

// printError prints the error, and how to get past files in the way when they
// are what stopped the render.
func printError(stderr io.Writer, err error) {
	_, _ = fmt.Fprintln(stderr, "chantier:", err)
	var conflict *render.ConflictError
	if errors.As(err, &conflict) {
		_, _ = fmt.Fprint(stderr, conflictAdvice(conflict.Conflicts))
	}
}

// parseOptions parses the options of a command that takes no argument. When
// the command shouldn't go on, it returns false and the exit status.
func parseOptions(flags *flag.FlagSet, args []string) (status int, ok bool) {
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0, false
		}
		return 2, false
	}
	if flags.NArg() > 0 {
		_, _ = fmt.Fprintf(flags.Output(), "%s takes no argument, got %q\n", flags.Name(), flags.Arg(0))
		return 2, false
	}
	return 0, true
}

func runRender(dirFlag string, force bool) (render.Result, error) {
	dir, err := home.Dir(dirFlag)
	if err != nil {
		return render.Result{}, err
	}
	stateDir, err := state.Dir()
	if err != nil {
		return render.Result{}, err
	}
	return render.Run(dir, stateDir, force)
}

func renderReport(result render.Result) string {
	var b strings.Builder
	for _, backup := range result.Backups {
		fmt.Fprintf(&b, "copied %s to %s\n", backup.Path, backup.Copy)
	}
	for _, path := range result.Written {
		fmt.Fprintln(&b, "wrote", path)
	}
	for _, path := range result.Removed {
		fmt.Fprintln(&b, "removed", path)
	}
	for _, s := range result.Skipped {
		fmt.Fprintf(&b, "skipped the MCP server %s for %s, which can't read a header or a bearer token from the environment\n", s.Server, s.Harness)
	}
	return b.String()
}

// conflictAdvice says how to get past the files in the way.
func conflictAdvice(conflicts []render.Conflict) string {
	var replaceable, fixed bool
	for _, c := range conflicts {
		if c.Fixed {
			fixed = true
		} else {
			replaceable = true
		}
	}
	var advice string
	if replaceable {
		advice += "Move what you want to keep to chantier.toml, then run `chantier render --force`: it replaces the files and keeps a copy of each.\n"
	}
	if fixed {
		advice += "--force only replaces a file or a link to one, in a real folder: move the others away yourself.\n"
	}
	return advice
}
