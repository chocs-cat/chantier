package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/chocs-cat/chantier/internal/harness"
	"github.com/chocs-cat/chantier/internal/home"
	"github.com/chocs-cat/chantier/internal/manifest"
	"github.com/chocs-cat/chantier/internal/render"
	"github.com/chocs-cat/chantier/internal/scaffold"
	"github.com/chocs-cat/chantier/internal/shell"
	"github.com/chocs-cat/chantier/internal/state"
	"github.com/chocs-cat/chantier/internal/trust"
)

// diagnose is `chantier doctor`, returning its exit status.
func diagnose(dirFlag string, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("chantier doctor", flag.ContinueOnError)
	flags.SetOutput(stderr)
	if status, ok := parseOptions(flags, args); !ok {
		return status
	}

	dir, err := home.Dir(dirFlag)
	if err != nil {
		printError(stderr, err)
		return 1
	}
	stateDir, err := state.Path()
	if err != nil {
		printError(stderr, err)
		return 1
	}
	found := examine(dir, stateDir)
	if _, err := io.WriteString(stdout, found.report(dir)); err != nil {
		printError(stderr, err)
		return 1
	}
	if len(found.problems) > 0 {
		return 1
	}
	return 0
}

// findings are what is wrong with a chantier directory, and what chantier
// can't tell or needs no fixing, as the spec's "Checking it" section defines
// them (DEC-25).
type findings struct {
	problems, notes []string
}

func (f *findings) problem(format string, args ...any) {
	f.problems = append(f.problems, fmt.Sprintf(format, args...))
}

func (f *findings) note(format string, args ...any) {
	f.notes = append(f.notes, fmt.Sprintf(format, args...))
}

func (f *findings) report(dir string) string {
	var b strings.Builder
	for _, problem := range f.problems {
		fmt.Fprintf(&b, "problem: %s\n", problem)
	}
	for _, note := range f.notes {
		fmt.Fprintf(&b, "note: %s\n", note)
	}
	switch n := len(f.problems); n {
	case 0:
		fmt.Fprintf(&b, "no problem found in %s\n", dir)
	case 1:
		fmt.Fprintf(&b, "1 problem to fix in %s\n", dir)
	default:
		fmt.Fprintf(&b, "%d problems to fix in %s\n", n, dir)
	}
	return b.String()
}

// examine checks everything, and changes nothing. Each check goes on whatever
// the others found.
func examine(dir, stateDir string) *findings {
	var f findings
	rendering := render.Check(dir, stateDir)
	m := rendering.Manifest
	claudeCode := m != nil && slices.Contains(m.Harnesses, harness.ClaudeCode)

	f.problems = scaffold.Inspect(dir, rendering.Files, claudeCode)
	f.checkRendering(dir, rendering)
	f.checkPath()
	if m == nil {
		f.note("the variables that MCP servers need, and trust, weren't checked: that takes a %s chantier can read", manifest.Name)
		return &f
	}
	f.checkServers(m)
	f.checkTrust(dir, m)
	return &f
}

func (f *findings) checkRendering(dir string, s render.Status) {
	run := "`" + home.Command(dir, "render") + "`"
	if s.RecordErr != nil {
		f.problem("%v. Without the record, chantier can't tell which files it wrote: move it away, then run %s", s.RecordErr, run)
	}
	if s.ManifestErr != nil {
		path := filepath.Join(dir, manifest.Name)
		info, dirErr := os.Stat(dir)
		_, entryErr := os.Lstat(path)
		switch {
		case dirErr != nil || !info.IsDir() || errors.Is(entryErr, fs.ErrNotExist):
			// The layout's problem.
		case s.Manifest != nil && render.CheckDir(dir) != nil:
			// The directory's path is what can't be rendered: the layout's too.
		case errors.Is(s.ManifestErr, fs.ErrNotExist):
			f.problem("%s is a symbolic link that leads nowhere: remove it and run `%s`, or make the file it leads to", path, home.Command(dir, "init"))
		default:
			f.problem("%v: correct it, then run %s", s.ManifestErr, run)
		}
	}

	// One problem for all the files, since one command fixes them together.
	var files strings.Builder
	for _, c := range s.Conflicts {
		fmt.Fprintf(&files, "  %s: %s\n", c.Path, c.Reason)
	}
	for _, group := range []struct {
		paths  []string
		reason string
	}{
		{s.Missing, "it is missing"},
		{s.Outdated, "it isn't what " + manifest.Name + " calls for now"},
		{s.Unneeded, manifest.Name + " no longer calls for it"},
	} {
		for _, path := range group.paths {
			fmt.Fprintf(&files, "  %s: %s\n", path, group.reason)
		}
	}
	if files.Len() == 0 {
		return
	}
	advice := wayPast(dir, s.Conflicts)
	replaceable := slices.ContainsFunc(s.Conflicts, func(c render.Conflict) bool { return !c.Fixed })
	switch {
	case len(s.Conflicts) == 0:
		advice = "Run " + run + "."
	case !replaceable:
		advice += "Then run " + run + "."
	}
	f.problem("the rendered files aren't as they should be:\n%s%s", files.String(), strings.TrimSpace(advice))
}

func (f *findings) checkPath() {
	if _, err := exec.LookPath("chantier"); err == nil {
		return
	}
	where := "the folder it is in"
	if self, err := os.Executable(); err == nil {
		where = filepath.Dir(self) + ", where this one is,"
	}
	f.problem("there is no chantier on the PATH of this shell, and the rendered files call it by name: add %s to the PATH that your harnesses start with", where)
}

func (f *findings) checkServers(m *manifest.Manifest) {
	for _, ref := range render.References(m) {
		// Never its value, whatever happens (DEC-5).
		if _, ok := os.LookupEnv(ref.Variable); !ok {
			f.problem("%s isn't set in the environment of this shell, and the MCP server %s needs it: set it in the environment that your harnesses start with", ref.Variable, ref.Server)
		}
	}
	_, skipped := render.Servers(m)
	for _, s := range skipped {
		f.note("the MCP server %s is left out for %s, %s", s.Server, s.Harness, whySkipped)
	}
}

// harnessTexts are what doctor says about a harness: its name, the command
// that starts it, how to trust the directory once it is started, and what its
// record leaves out.
var harnessTexts = map[string]struct{ title, command, accept, besides string }{
	harness.ClaudeCode: {"Claude Code", "claude", "accept the question about trusting the folder", ""},
	harness.Codex:      {"Codex", "codex", "trust the directory when it asks", ""},
	harness.Antigravity: {
		"Antigravity", "agy", "trust the directory when it asks",
		". That is the command line's record: the app keeps its own, which chantier doesn't read",
	},
}

// checkTrust reports a record that can't be read as a note, not a problem
// (DEC-26).
func (f *findings) checkTrust(dir string, m *manifest.Manifest) {
	servers, _ := render.Servers(m)
	for _, name := range harness.Names() {
		if !slices.Contains(m.Harnesses, name) {
			continue
		}
		text := harnessTexts[name]
		trusted, err := trust.Trusted(name, dir)
		switch {
		case err != nil:
			f.note("chantier can't tell whether %s trusts the directory: %v%s", text.title, err, text.besides)
		case !trusted:
			f.problem("%s doesn't trust the directory yet: run `cd %s && %s` and %s%s", text.title, shell.Quote(dir), text.command, text.accept, text.besides)
		}
		switch {
		case name == harness.Codex && m.RecordSessions:
			f.note("chantier can't tell whether you reviewed its session hook in Codex, which doesn't run it until you do: type /hooks there")
		case name == harness.ClaudeCode && len(servers[name]) > 0:
			f.note("chantier can't tell whether you approved the servers in .mcp.json in Claude Code, which asks before it first uses them: type /mcp there")
		}
	}
}
