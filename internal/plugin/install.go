package plugin

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/chocs-cat/chantier/internal/harness"
	"github.com/chocs-cat/chantier/internal/manifest"
	"github.com/chocs-cat/chantier/internal/scaffold"
)

// Covered returns the harnesses that chantier installs the plugin into when none
// is named: those enabled in the chantier directory dir whose command is on the
// PATH, or, without a chantier directory, each supported one on the PATH. It is
// an error when there is none.
func Covered(dir string) ([]string, error) {
	if err := scaffold.CheckPlace(dir); err != nil {
		return nil, err
	}
	names, which := harness.Names(), "chantier supports"
	if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
		m, err := manifest.Read(dir)
		if err != nil {
			return nil, err
		}
		names, which = m.Harnesses, "is enabled in "+filepath.Join(dir, manifest.Name)
	}
	found := harness.Found(names)
	if len(found) == 0 {
		return nil, fmt.Errorf("no harness that %s has its command on the PATH", which)
	}
	return found, nil
}

// Installed says what installing the plugin did in one harness.
type Installed struct {
	// Before is the state it was in, and Version what it has now.
	Before  Status
	Version string
	// Err says why the harness doesn't have this chantier's plugin.
	Err error
}

// Install gives each of the harnesses this chantier's plugin, turned on,
// whatever it had before (DEC-44). A failure in one doesn't stop the others. The
// error is for what stops all of them, before any is changed.
func Install(ctx context.Context, version string, names []string) ([]Installed, error) {
	folder, err := Folder()
	if err != nil {
		return nil, err
	}
	results := make([]Installed, len(names))
	if len(harness.Found(names)) > 0 {
		// The folder comes first: without it, Codex can't list its plugins. That
		// already gives Claude Code the new files, if it had the old ones.
		had := versionIn(folder)
		if err := write(folder, version); err != nil {
			return nil, err
		}
		for i, name := range names {
			results[i] = install(ctx, name, folder, version, had)
		}
		return results, nil
	}
	for i, name := range names {
		results[i] = install(ctx, name, folder, version, "")
	}
	return results, nil
}

func install(ctx context.Context, name, folder, version, had string) Installed {
	command, ok := harness.Find(name)
	if !ok {
		return Installed{Before: Status{Harness: name}, Err: errors.New("its command isn't on the PATH")}
	}
	done := Installed{Before: look(ctx, name, folder), Version: version}
	if done.Before.Err != nil && !done.Before.Replaceable {
		done.Err = done.Before.Err
		return done
	}
	if name == harness.ClaudeCode && done.Before.Installed && done.Before.Elsewhere == "" && had != "" {
		done.Before.Version = had
	}
	for _, args := range steps(done.Before, folder) {
		if _, done.Err = run(ctx, installLimit, command, args...); done.Err != nil {
			return done
		}
	}

	// Its word that it worked isn't enough: a setting of the user's, or of an
	// organization, can still keep the plugin off or lead somewhere else.
	switch now := look(ctx, name, folder); {
	case now.Err != nil:
		done.Err = now.Err
	case !now.Installed:
		done.Err = errors.New("it doesn't list the plugin after installing it")
	case now.Elsewhere != "":
		done.Err = fmt.Errorf("it still has the plugin from %s", now.Elsewhere)
	case now.Off:
		done.Err = errors.New("the plugin is installed, and still turned off")
	case now.Version != version:
		done.Err = fmt.Errorf("it still has version %s of the plugin", now.Version)
	}
	return done
}

// steps returns the arguments of the harness's commands that install the plugin
// from chantier's folder over what is there, as the spec's "Installing it"
// section lists them. Each installs it again when it is there already, and all
// but Antigravity's turn it on.
func steps(before Status, folder string) [][]string {
	switch before.Harness {
	case harness.ClaudeCode:
		return [][]string{
			{"plugin", "marketplace", "add", folder},
			{"plugin", "install", id},
		}
	case harness.Codex:
		var all [][]string
		if before.Elsewhere != "" {
			all = append(all, []string{"plugin", "marketplace", "remove", Name})
		}
		return append(
			all,
			[]string{"plugin", "marketplace", "add", folder},
			[]string{"plugin", "add", id},
		)
	default:
		all := [][]string{{"plugin", "install", folder}}
		if before.Off {
			all = append(all, []string{"plugin", "enable", Name})
		}
		return all
	}
}
