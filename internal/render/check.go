package render

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/chocs-cat/chantier/internal/manifest"
)

// Status is what a render would find and do. Its paths are absolute, except in
// Files.
type Status struct {
	// Manifest is nil when it can't be read.
	Manifest    *manifest.Manifest
	ManifestErr error
	RecordErr   error
	// Files are the rendered files, those chantier wrote that are still there
	// and those the manifest calls for, as paths in the chantier directory.
	Files []string

	// What the next render would do. They are empty after an error, since
	// there is no telling then.
	Conflicts []Conflict // what stops it
	Missing   []string   // what it would write anew
	Outdated  []string   // what it would rewrite
	Unneeded  []string   // what it would remove
}

// Check returns what a render of the chantier directory dir, an absolute path,
// would find with the record in stateDir. It decides that as Run does, but
// changes nothing, takes no lock and doesn't need stateDir to exist. While a
// render is running, it may find a part of its work.
func Check(dir, stateDir string) Status {
	var s Status
	rec, err := readRecord(filepath.Join(stateDir, recordName))
	s.RecordErr = err
	absolute := func(name string) string { return filepath.Join(dir, filepath.FromSlash(name)) }
	for name := range rec[dir] {
		if _, err := os.Lstat(absolute(name)); err == nil {
			s.Files = append(s.Files, name)
		}
	}

	var files []File
	s.Manifest, s.ManifestErr = manifest.Read(dir)
	if s.ManifestErr == nil {
		if files, _, err = Files(s.Manifest, dir); err != nil {
			s.ManifestErr = fmt.Errorf("%s: %w", filepath.Join(dir, manifest.Name), err)
		}
	}
	for _, f := range files {
		s.Files = append(s.Files, f.Path)
	}
	slices.Sort(s.Files)
	s.Files = slices.Compact(s.Files)
	if s.ManifestErr != nil || s.RecordErr != nil {
		return s
	}

	p := newPlan(dir, files, rec[dir], false)
	s.Conflicts = p.conflicts
	for _, f := range p.write {
		if slices.Contains(p.missing, f.Path) {
			s.Missing = append(s.Missing, absolute(f.Path))
		} else {
			s.Outdated = append(s.Outdated, absolute(f.Path))
		}
	}
	for _, name := range p.remove {
		s.Unneeded = append(s.Unneeded, absolute(name))
	}
	return s
}
