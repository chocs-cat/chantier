package main

import (
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/chocs-cat/chantier/internal/harness"
	"github.com/chocs-cat/chantier/internal/home"
	"github.com/chocs-cat/chantier/internal/render"
	"github.com/chocs-cat/chantier/internal/scaffold"
	"github.com/chocs-cat/chantier/internal/state"
)

// initialize is `chantier init`, returning its exit status.
func initialize(dirFlag string, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("chantier init", flag.ContinueOnError)
	flags.SetOutput(stderr)
	if status, ok := parseOptions(flags, args); !ok {
		return status
	}

	dir, err := home.Dir(dirFlag)
	if err != nil {
		printError(stderr, err)
		return 1
	}
	created, rendered, err := createAndRender(dir)
	// Also when it failed: what it did before that stays.
	var report strings.Builder
	for _, path := range created.Created {
		fmt.Fprintln(&report, "created", path)
	}
	if err == nil && len(created.Created)+len(rendered.Written)+len(rendered.Removed) == 0 {
		report.WriteString(nothingToChange)
	}
	report.WriteString(renderReport(rendered))
	if err == nil {
		report.WriteString(trustInstructions(dir, rendered.Harnesses))
	}
	for _, problem := range created.Problems {
		_, _ = fmt.Fprintln(stderr, "chantier:", problem)
	}
	if _, printErr := io.WriteString(stdout, report.String()); err == nil {
		err = printErr
	}
	if err != nil {
		printError(stderr, err)
		if advice := conflictAdvice(dir, err); advice != "" {
			_, _ = fmt.Fprintf(stderr, "%sThen run `%s` again: it says what to approve in each harness.\n", advice, home.Command(dir, "init"))
		}
		return 1
	}
	return 0
}

func createAndRender(dir string) (scaffold.Result, render.Result, error) {
	s, err := scaffold.Check(dir)
	if err != nil {
		return scaffold.Result{}, render.Result{}, err
	}
	// Before the first change to the directory, since the render needs it.
	stateDir, err := state.Dir()
	if err != nil {
		return scaffold.Result{}, render.Result{}, err
	}
	created, err := s.Create()
	if err != nil {
		return created, render.Result{}, err
	}
	rendered, err := render.Run(dir, stateDir, false)
	return created, rendered, err
}

// trustSteps say what the user has to approve in each harness before it uses what
// chantier rendered, as the spec's "Trust" section describes. A successful init
// always says it, since chantier can't always tell what is approved (DEC-22).
var trustSteps = map[string]string{
	harness.ClaudeCode: `Claude Code: start "claude" there and accept the question about trusting the
folder. When chantier.toml declares MCP servers, Claude Code also asks you to
approve them before it first uses them.
`,
	harness.Codex: `Codex: start "codex" there and trust the directory when it asks. Then type
/hooks, review chantier's session hook and trust it. Until you do, and again
whenever the hook changes, Codex doesn't run it and chantier doesn't index your
Codex sessions.
`,
	harness.Antigravity: `Antigravity: open the directory and trust it when Antigravity asks: at startup
in the command line, with the Trust button in the app. Until you do, it doesn't
load the MCP servers and hooks.
`,
}

func trustInstructions(dir string, enabled []string) string {
	var b strings.Builder
	for _, name := range harness.Names() {
		if !slices.Contains(enabled, name) {
			continue
		}
		if b.Len() == 0 {
			fmt.Fprintf(&b, "\nHarnesses ask you to approve what is in %s, unless you already have:\n", dir)
		}
		b.WriteString("\n" + trustSteps[name])
	}
	return b.String()
}
