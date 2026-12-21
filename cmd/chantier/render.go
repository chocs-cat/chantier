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

	dir, err := home.Dir(dirFlag)
	if err != nil {
		printError(stderr, err)
		return 1
	}
	result, err := runRender(dir, *force)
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
		_, _ = fmt.Fprint(stderr, conflictAdvice(dir, err))
		return 1
	}
	return 0
}

const nothingToChange = "nothing to change\n"

const whySkipped = "which can't read a header or a bearer token from the environment"

func printError(stderr io.Writer, err error) {
	_, _ = fmt.Fprintln(stderr, "chantier:", err)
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

func runRender(dir string, force bool) (render.Result, error) {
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
		fmt.Fprintf(&b, "skipped the MCP server %s for %s, %s\n", s.Server, s.Harness, whySkipped)
	}
	return b.String()
}

// conflictAdvice says how to get past the files in the way in the chantier
// directory dir, in the order to do it, when they are what stopped the render.
// Otherwise it returns nothing.
func conflictAdvice(dir string, err error) string {
	var conflict *render.ConflictError
	if !errors.As(err, &conflict) {
		return ""
	}
	return wayPast(dir, conflict.Conflicts)
}

func wayPast(dir string, conflicts []render.Conflict) string {
	var replaceable, fixed bool
	for _, c := range conflicts {
		if c.Fixed {
			fixed = true
		} else {
			replaceable = true
		}
	}
	var advice string
	if fixed {
		advice += "--force only replaces a file or a link to one, in a real folder: move the others away yourself.\n"
	}
	if replaceable {
		advice += fmt.Sprintf("Move what you want to keep to chantier.toml, then run `%s`: it replaces the files and keeps a copy of each.\n", home.Command(dir, "render --force"))
	}
	return advice
}
