package plugin

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/chocs-cat/chantier/internal/harness"
	"github.com/chocs-cat/chantier/internal/sessions"
)

// id is the plugin's, in the harnesses that name a plugin's marketplace.
const id = Name + "@" + Name

// How long a harness's command can take. They are replaced in tests.
var (
	listLimit    = 30 * time.Second
	installLimit = 2 * time.Minute
)

// maxReason is how much of a harness's own error is passed on, in characters.
const maxReason = 400

// Status is the plugin's state in one harness.
type Status struct {
	Harness string
	// Found says whether the harness's command is on the PATH. The rest says
	// something only then.
	Found     bool
	Installed bool
	// Version is the one sessions get, and empty when the harness doesn't say.
	Version string
	Off     bool
	// Elsewhere is where the plugin, or only a marketplace of its name, comes
	// from when that isn't chantier's folder. It is empty when the harness
	// doesn't say: Antigravity never does.
	Elsewhere string
	// Err says why the harness can't tell the state, or can't load the plugin.
	Err error

	// Replaceable says that installing the plugin gets past Err.
	Replaceable bool
}

// Look returns the plugin's state in each supported harness, asking all of them
// at once. It changes nothing.
func Look(ctx context.Context) ([]Status, error) {
	folder, err := Folder()
	if err != nil {
		return nil, err
	}
	return lookAt(ctx, harness.Names(), folder), nil
}

// lookAt returns the plugin's state in each of the harnesses, in their order.
func lookAt(ctx context.Context, names []string, folder string) []Status {
	all := make([]Status, len(names))
	done := make(chan struct{})
	for i, name := range names {
		go func() {
			all[i] = look(ctx, name, folder)
			done <- struct{}{}
		}()
	}
	for range names {
		<-done
	}
	return all
}

func look(ctx context.Context, name, folder string) Status {
	s := Status{Harness: name}
	command, ok := harness.Find(name)
	if !ok {
		return s
	}
	s.Found = true
	switch name {
	case harness.ClaudeCode:
		s.askClaudeCode(ctx, command, folder)
	case harness.Codex:
		s.askCodex(ctx, command, folder)
	case harness.Antigravity:
		s.askAntigravity(ctx, command)
	}
	return s
}

func (s *Status) askClaudeCode(ctx context.Context, command, folder string) {
	var markets []struct{ Name, Repo, URL, Path string }
	if s.Err = list(ctx, &markets, command, "plugin", "marketplace", "list", "--json"); s.Err != nil {
		return
	}
	var plugins []struct {
		ID, Scope, Version, ReadFromFolder, FolderVersion string
		Enabled                                           *bool
		Errors                                            []string
	}
	if s.Err = list(ctx, &plugins, command, "plugin", "list", "--json"); s.Err != nil {
		return
	}
	for _, m := range markets {
		if m.Name == Name {
			s.from(cmp.Or(m.Path, m.Repo, m.URL), folder)
		}
	}
	for _, p := range plugins {
		if p.ID != id || cmp.Or(p.Scope, "user") != "user" {
			continue // one that only some project has
		}
		s.Installed = true
		s.Version = p.Version
		s.Off = p.Enabled != nil && !*p.Enabled
		if p.ReadFromFolder != "" {
			// Version is only what it was when the plugin was installed.
			s.Version = cmp.Or(p.FolderVersion, p.Version)
		}
		if len(p.Errors) > 0 {
			s.Err = fmt.Errorf("it can't load the plugin: %s", reason(strings.Join(p.Errors, "; ")))
			s.Replaceable = true
		}
	}
}

func (s *Status) askCodex(ctx context.Context, command, folder string) {
	type plugin struct {
		PluginID, Version string
		Enabled           *bool
		MarketplaceSource struct{ Source string }
	}
	var plugins struct{ Installed, Available *[]plugin }
	// Of chantier's marketplace alone: listing them all can download catalogs
	// for minutes, and fails when any of them is broken.
	s.Err = list(ctx, &plugins, command, "plugin", "list", "--marketplace", Name, "--available", "--json")
	if s.Err == nil && plugins.Installed == nil {
		s.Err = errors.New("its list of plugins isn't what chantier expects")
	}
	if s.Err != nil {
		// Codex then has a marketplace whose folder is gone, and doesn't say
		// whether it has the plugin.
		s.Replaceable = strings.Contains(s.Err.Error(), "`"+Name+"` at ")
		return
	}
	isPlugin := func(p plugin) bool { return p.PluginID == id }
	if i := slices.IndexFunc(*plugins.Installed, isPlugin); i >= 0 {
		p := (*plugins.Installed)[i]
		s.Installed = true
		s.Version = p.Version
		s.Off = p.Enabled != nil && !*p.Enabled
		s.from(p.MarketplaceSource.Source, folder)
	} else if plugins.Available != nil {
		if i := slices.IndexFunc(*plugins.Available, isPlugin); i >= 0 {
			s.from((*plugins.Available)[i].MarketplaceSource.Source, folder)
		}
	}
}

func (s *Status) askAntigravity(ctx context.Context, command string) {
	var plugins []struct {
		Name, Version string
		Enabled       *bool
	}
	if s.Err = list(ctx, &plugins, command, "plugin", "list", "--json"); s.Err != nil {
		return
	}
	for _, p := range plugins {
		if p.Name == Name {
			s.Installed = true
			s.Version = p.Version
			s.Off = p.Enabled != nil && !*p.Enabled
		}
	}
}

// from notes where the plugin's marketplace is, unless that is chantier's
// folder, by whatever path.
func (s *Status) from(source, folder string) {
	if source == "" || filepath.Clean(source) == folder {
		return
	}
	a, errA := os.Stat(source)
	b, errB := os.Stat(folder)
	if errA == nil && errB == nil && os.SameFile(a, b) {
		return
	}
	if u, err := url.Parse(source); err == nil && u.User != nil {
		u.User = nil // which can be a token
		source = u.String()
	}
	s.Elsewhere = sessions.OneLine(source)
}

// list runs a harness's command that prints JSON, and reads it into v.
func list(ctx context.Context, v any, command string, args ...string) error {
	out, err := run(ctx, listLimit, command, args...)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(out, v); err != nil {
		return fmt.Errorf("`%s` didn't print what chantier expects", line(command, args))
	}
	return nil
}

// run runs a harness's command and returns what it printed on standard output.
// It runs from the home directory, where no project's settings come into it, and
// has nothing to read, so it can't wait for an answer.
//
// Its output goes to files, not pipes: a process that it leaves running can hold
// a pipe open long after it, and a command that outlives chantier must still be
// able to write.
func run(ctx context.Context, limit time.Duration, command string, args ...string) ([]byte, error) {
	userHome, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, command, args...)
	cmd.Dir = userHome
	stdout, err := newOutput()
	if err != nil {
		return nil, err
	}
	defer stdout.close()
	stderr, err := newOutput()
	if err != nil {
		return nil, err
	}
	defer stderr.close()
	cmd.Stdout, cmd.Stderr = stdout.file, stderr.file
	err = cmd.Run()
	var exit *exec.ExitError
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return nil, fmt.Errorf("`%s` took longer than %s", line(command, args), limit)
	case errors.As(err, &exit):
		why := cmp.Or(reason(stderr.text()), reason(stdout.text()), exit.Error())
		return nil, fmt.Errorf("`%s` failed: %s", line(command, args), why)
	case err != nil:
		return nil, fmt.Errorf("`%s` failed: %w", line(command, args), err)
	}
	return []byte(stdout.text()), nil
}

// output is a temporary file that a command prints to.
type output struct{ file *os.File }

func newOutput() (output, error) {
	file, err := os.CreateTemp("", "chantier-*")
	if err != nil {
		return output{}, fmt.Errorf("keep what a harness prints: %w", err)
	}
	_ = os.Remove(file.Name()) // it lasts for as long as it is open
	return output{file}, nil
}

// text is what was printed so far. It leaves the file's offset alone, which is
// also that of whatever still prints.
func (o output) text() string {
	info, err := o.file.Stat()
	if err != nil {
		return ""
	}
	content, _ := io.ReadAll(io.NewSectionReader(o.file, 0, info.Size()))
	return string(content)
}

func (o output) close() { _ = o.file.Close() }

// line is a harness's command as the user would type it.
func line(command string, args []string) string {
	return filepath.Base(command) + " " + strings.Join(args, " ")
}

// reason is what a harness printed, on one line that isn't too long.
func reason(printed string) string {
	printed = sessions.OneLine(printed)
	if runes := []rune(printed); len(runes) > maxReason {
		printed = string(runes[:maxReason-1]) + "…"
	}
	return printed
}
