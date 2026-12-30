package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/chocs-cat/chantier/internal/harness"
	"github.com/chocs-cat/chantier/internal/home"
	"github.com/chocs-cat/chantier/internal/plugin"
)

// installPlugin is `chantier plugin install`, returning its exit status.
func installPlugin(dirFlag string, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("chantier plugin install", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		_, _ = fmt.Fprintf(stderr, "Usage: chantier plugin install [<harness>…]\nThe harnesses are %s.\n", strings.Join(harness.Names(), ", "))
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	var names []string
	for _, name := range flags.Args() {
		if !slices.Contains(harness.Names(), name) {
			_, _ = fmt.Fprintf(stderr, "chantier: %q isn't a harness chantier knows: use %s\n", name, strings.Join(harness.Names(), ", "))
			return 2
		}
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		dir, err := home.Dir(dirFlag)
		if err == nil {
			names, err = plugin.Covered(dir)
		}
		if err != nil {
			printError(stderr, err)
			return 1
		}
	}

	results, err := plugin.Install(context.Background(), versionString(), names)
	if err != nil {
		printError(stderr, err)
		return 1
	}
	status, installed := 0, false
	for _, r := range results {
		title := harnessTexts[r.Before.Harness].title
		if r.Err != nil {
			printError(stderr, fmt.Errorf("%s: %w", title, r.Err))
			status = 1
			continue
		}
		installed = true
		if _, err := fmt.Fprintf(stdout, "%s: %s\n", title, whatInstallDid(r)); err != nil {
			printError(stderr, err)
			return 1
		}
	}
	if installed {
		if _, err := fmt.Fprintln(stdout, "Sessions you start from now on have it."); err != nil {
			printError(stderr, err)
			return 1
		}
	}
	return status
}

// whatInstallDid says what is there now, and what was replaced or turned on
// (DEC-44).
func whatInstallDid(r plugin.Installed) string {
	did, before := "installed "+r.Version, r.Before
	switch {
	case before.Installed && before.Version == r.Version && before.Elsewhere == "":
		did += " again"
	case before.Installed && before.Version != "":
		did += " in place of " + before.Version
	case before.Installed:
		did += " in place of another version"
	}
	if before.Elsewhere != "" {
		if before.Installed {
			did += " from " + before.Elsewhere
		} else {
			did += ", and replaced the marketplace of the same name from " + before.Elsewhere
		}
	}
	if before.Off {
		did += ", and turned it on"
	}
	return did
}
