package render

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/chocs-cat/chantier/internal/flock"
	"github.com/chocs-cat/chantier/internal/manifest"
	"github.com/chocs-cat/chantier/internal/state"
)

// lockWait bounds how long a render waits for the others to finish.
const lockWait = 30 * time.Second

// Result says what a render did. Its paths are absolute.
type Result struct {
	// Harnesses are the ones the manifest enables.
	Harnesses []string
	Backups   []Backup
	Written   []string
	Removed   []string
	Skipped   []Skipped
}

// Conflict is a file in the way of a rendered one, and why it isn't
// chantier's to change.
type Conflict struct {
	Path   string
	Reason string
	// Fixed says that not even a forced render replaces it.
	Fixed bool
}

// ConflictError is returned by a render stopped by files in the way. It has
// changed nothing.
type ConflictError struct {
	Conflicts []Conflict
}

func (e *ConflictError) Error() string {
	var b strings.Builder
	b.WriteString("nothing was rendered, because of files in the way:")
	for _, c := range e.Conflicts {
		fmt.Fprintf(&b, "\n  %s: %s", c.Path, c.Reason)
	}
	return b.String()
}

// Run renders the chantier directory dir, an absolute path, with the record in
// stateDir. When force is set it replaces files in the way, after copying them
// to the state directory (DEC-12). When it fails after it started writing, the
// result says what it did, and running it again finishes the work.
func Run(dir, stateDir string, force bool) (result Result, err error) {
	// Renders take turns, whichever directory each is for (DEC-18).
	lock, err := os.OpenFile(filepath.Join(stateDir, lockName), os.O_RDWR|os.O_CREATE, state.FileMode)
	if err != nil {
		return Result{}, fmt.Errorf("open the render lock: %w", err)
	}
	defer func() { _ = lock.Close() }()
	if err := flock.Lock(lock, lockWait); err != nil {
		return Result{}, fmt.Errorf("lock %s: %w", lock.Name(), err)
	}

	// Read under the lock, so of two renders at once the last to write has
	// the latest manifest.
	m, err := manifest.Read(dir)
	if err != nil {
		return Result{}, err
	}
	files, skipped, err := Files(m, dir)
	if err != nil {
		return Result{}, fmt.Errorf("%s: %w", filepath.Join(dir, manifest.Name), err)
	}
	recordPath := filepath.Join(stateDir, recordName)
	rec, err := readRecord(recordPath)
	if err != nil {
		return Result{}, err
	}

	p := newPlan(dir, files, rec[dir], force)
	if len(p.conflicts) > 0 {
		return Result{}, &ConflictError{Conflicts: p.conflicts}
	}

	result.Harnesses, result.Skipped = m.Harnesses, skipped
	// Every copy comes before the first change.
	if result.Backups, err = backUp(dir, stateDir, p.backup); err != nil {
		return result, err
	}
	own := p.recorded
	// save brings the record in step after each change, so a render cut short
	// leaves at most one file it doesn't know as chantier's, and that one
	// holds what the next render would write.
	save := func() error {
		if maps.Equal(own, rec[dir]) {
			return nil
		}
		rec[dir] = maps.Clone(own)
		if len(own) == 0 {
			delete(rec, dir)
		}
		return rec.write(recordPath)
	}
	for _, f := range p.write {
		target := filepath.Join(dir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return result, err
		}
		if err := replaceFile(target, f.Content); err != nil {
			return result, err
		}
		result.Written = append(result.Written, target)
		own[f.Path] = hash(f.Content)
		if err := save(); err != nil {
			return result, err
		}
	}
	for _, name := range p.remove {
		target := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.Remove(target); err != nil {
			return result, err
		}
		result.Removed = append(result.Removed, target)
		delete(own, name)
		if err := save(); err != nil {
			return result, err
		}
	}
	return result, save()
}

// plan is what a render has to do, decided before it changes anything.
type plan struct {
	conflicts []Conflict
	backup    []string // the files in the way that a forced render replaces
	write     []File
	remove    []string
	missing   []string // those of write that aren't there now
	// recorded holds the directory's entries in the record as they should be
	// before the first change: with the files that already hold what they
	// should, and without those that are gone.
	recorded map[string]string
}

// newPlan compares the files the manifest calls for, and those recorded
// before, with what is in the directory.
func newPlan(dir string, files []File, recorded map[string]string, force bool) *plan {
	p := &plan{recorded: map[string]string{}}
	maps.Copy(p.recorded, recorded)

	called := map[string]bool{}
	for _, f := range files {
		called[f.Path] = true
		found := inspect(dir, f.Path)
		sum, known := recorded[f.Path]
		switch {
		case found.badFolder != "":
			p.conflict(dir, f.Path, found.badFolder, true)
		case found.missing:
			p.write = append(p.write, f)
			p.missing = append(p.missing, f.Path)
		case found.regular && bytes.Equal(found.content, f.Content):
			p.recorded[f.Path] = hash(f.Content)
		case found.regular && known && hash(found.content) == sum:
			p.write = append(p.write, f)
		case force && !found.fixed:
			p.backup = append(p.backup, f.Path)
			p.write = append(p.write, f)
		default:
			p.conflict(dir, f.Path, found.reason(known), found.fixed)
		}
	}

	for _, name := range slices.Sorted(maps.Keys(recorded)) {
		if called[name] {
			continue
		}
		found := inspect(dir, name)
		switch {
		case found.missing:
			delete(p.recorded, name)
		case found.badFolder != "":
			p.conflict(dir, name, found.badFolder, true)
		case found.regular && hash(found.content) == recorded[name]:
			p.remove = append(p.remove, name)
		case force && !found.fixed:
			p.backup = append(p.backup, name)
			p.remove = append(p.remove, name)
		default:
			p.conflict(dir, name, found.reason(true), found.fixed)
		}
	}
	return p
}

func (p *plan) conflict(dir, name, reason string, fixed bool) {
	p.conflicts = append(p.conflicts, Conflict{
		Path: filepath.Join(dir, filepath.FromSlash(name)), Reason: reason, Fixed: fixed,
	})
}

// found is what is in a rendered file's place.
type found struct {
	missing bool
	// badFolder says why the file's folder isn't one to write in, when it
	// isn't: writing there would change files somewhere else (DEC-17).
	badFolder string
	regular   bool
	content   []byte // of a regular file
	other     string // what it is when it isn't a regular file
	fixed     bool   // not even a forced render replaces it
}

func (f found) reason(recorded bool) string {
	switch {
	case !f.regular:
		return f.other
	case recorded:
		return "it was changed since chantier wrote it"
	default:
		return "chantier didn't write it"
	}
}

// unreadable is what is at a path that can't be looked at. No render replaces
// it, since it can't be copied first.
func unreadable(err error) found {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		err = pathErr.Err // the conflict names the path
	}
	return found{other: fmt.Sprintf("it can't be read (%v)", err), fixed: true}
}

func inspect(dir, name string) found {
	var f found
	for folder := path.Dir(name); folder != "."; folder = path.Dir(folder) {
		info, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(folder)))
		switch {
		case isMissing(err):
		case err != nil:
			return unreadable(err)
		case info.Mode()&fs.ModeSymlink != 0:
			f.badFolder = fmt.Sprintf("the folder it goes in, %s, is a symbolic link", folder)
		case !info.IsDir():
			f.badFolder = fmt.Sprintf("%s is in the place of the folder it goes in", folder)
		}
	}

	target := filepath.Join(dir, filepath.FromSlash(name))
	info, err := os.Lstat(target)
	switch {
	case isMissing(err):
		f.missing = true
	case err != nil:
		return unreadable(err)
	case info.Mode().IsRegular():
		f.regular = true
		if f.content, err = os.ReadFile(target); err != nil {
			return unreadable(err)
		}
	case info.Mode()&fs.ModeSymlink != 0:
		f.other = "it is a symbolic link"
		// Only a file can be copied before the link is replaced (DEC-17).
		if to, err := os.Stat(target); err != nil {
			f.other, f.fixed = "it is a symbolic link that leads nowhere", true
		} else if !to.Mode().IsRegular() {
			f.other, f.fixed = "it is a symbolic link to something other than a file", true
		}
	case info.IsDir():
		f.other, f.fixed = "it is a directory", true
	default:
		f.other, f.fixed = "it isn't a regular file", true
	}
	return f
}

// isMissing reports whether nothing is at a path, be it for a file in the
// place of one of its folders.
func isMissing(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}
