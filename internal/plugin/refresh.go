package plugin

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/chocs-cat/chantier/internal/harness"
	"github.com/chocs-cat/chantier/internal/manifest"
	"github.com/chocs-cat/chantier/internal/sessions"
)

// Found says how the plugin is in the harnesses that the TUI looks after, as the
// spec's "Offering and refreshing it" section describes, once the older ones are
// refreshed.
type Found struct {
	// Missing are the harnesses to offer the plugin in.
	Missing []string
	// Refreshed are those that had an older one, and how that went.
	Refreshed []Installed
	// Failed are those that can't say how the plugin is, or can't load it.
	Failed []Status
}

// Refresh looks for the plugin in the harnesses enabled in the chantier
// directory dir whose command is on the PATH, and brings an older one up to
// date. It does nothing when there is none, or when the manifest can't be read.
// The error is for what stops the refresh in all of them.
//
// Once ctx is done, it returns as soon as no command that installs runs.
func Refresh(ctx context.Context, version, dir string) (Found, error) {
	m, err := manifest.Read(dir)
	if err != nil {
		return Found{}, nil // `chantier doctor` reports it
	}
	names := harness.Found(m.Harnesses)
	if len(names) == 0 {
		return Found{}, nil
	}
	folder, err := Folder()
	if err != nil {
		return Found{}, err
	}

	all := lookAt(ctx, names, folder)
	var found Found
	for _, s := range all {
		if s.Err != nil && !s.Off {
			found.Failed = append(found.Failed, s)
		}
	}
	missing, older := sortOut(all, folder, version)
	if m.OfferPlugin {
		found.Missing = missing
	}
	if len(older) == 0 {
		return found, ctx.Err()
	}

	unlock, err := lock(ctx)
	if err != nil {
		return found, err
	}
	defer unlock()
	// Another chantier may have been at it until now.
	if _, older = sortOut(lookAt(ctx, older, folder), folder, version); len(older) > 0 {
		found.Refreshed, err = installLocked(ctx, folder, version, older)
	}
	return found, cmp.Or(err, ctx.Err())
}

// Add installs the plugin in those of the harnesses that still lack it, once the
// user accepted the offer. A failure in one doesn't stop the others. The error is
// for what stops all of them.
func Add(ctx context.Context, version string, names []string) ([]Installed, error) {
	folder, err := Folder()
	if err != nil {
		return nil, err
	}
	unlock, err := lock(ctx)
	if err != nil {
		return nil, err
	}
	defer unlock()
	// The user can take a while to answer, and another chantier be faster.
	if there := versionIn(folder); there != noVersion && isNewer(there, version) {
		return nil, fmt.Errorf("its folder now has %s, from another chantier, which this one, %s, doesn't replace", sessions.OneLine(there), version)
	}
	all := lookAt(ctx, names, folder)
	missing, _ := sortOut(all, folder, version)
	var results []Installed
	for _, s := range all {
		if s.Err != nil {
			results = append(results, Installed{Before: s, Err: s.Err})
		}
	}
	installed, err := installLocked(ctx, folder, version, missing)
	return append(results, installed...), cmp.Or(err, ctx.Err())
}

// sortOut returns the harnesses that lack the plugin, and those that have an
// older one than this version. A harness is in neither when chantier leaves it
// alone, and all of them are when the folder they share holds a newer version.
func sortOut(all []Status, folder, version string) (missing, older []string) {
	if there := versionIn(folder); there != noVersion && isNewer(there, version) {
		return nil, nil
	}
	for _, s := range all {
		switch {
		case !s.Found || s.Err != nil || s.Off || s.Elsewhere != "":
		case !s.Installed:
			missing = append(missing, s.Harness)
		case s.Version != version && !isNewer(s.Version, version):
			older = append(older, s.Harness)
		}
	}
	return missing, older
}

// isNewer says whether the version there is newer than chantier's own. One that
// can't be compared counts as newer, so a development build, whose version isn't
// a release's, finds any other newer.
func isNewer(there, own string) bool {
	if there == own {
		return false
	}
	a, errA := release(there)
	b, errB := release(own)
	if errA != nil || errB != nil {
		return true
	}
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

// release returns the three numbers of a release's version.
func release(version string) (numbers [3]uint64, err error) {
	parts := strings.Split(version, ".")
	if len(parts) != len(numbers) {
		return numbers, errors.New("not three numbers")
	}
	for i, part := range parts {
		if numbers[i], err = strconv.ParseUint(part, 10, 64); err != nil {
			return numbers, err
		}
	}
	return numbers, nil
}
