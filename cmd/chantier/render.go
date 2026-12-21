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
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() > 0 {
		_, _ = fmt.Fprintf(stderr, "chantier: render takes no argument, got %q\n", flags.Arg(0))
		return 2
	}

	result, err := runRender(dirFlag, *force)
	// Also when it failed: it may have changed files before that.
	if _, printErr := io.WriteString(stdout, renderReport(result, err == nil)); err == nil {
		err = printErr
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "chantier:", err)
		var conflict *render.ConflictError
		if errors.As(err, &conflict) {
			_, _ = fmt.Fprint(stderr, conflictAdvice(conflict.Conflicts))
		}
		return 1
	}
	return 0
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

func renderReport(result render.Result, finished bool) string {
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
	if finished && b.Len() == 0 {
		fmt.Fprintln(&b, "nothing to change")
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
