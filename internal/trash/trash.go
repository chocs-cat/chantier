// Package trash deletes a skill or a note, as the spec's "Deleting a skill"
// section describes, keeping what it deletes.
package trash

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"

	"github.com/chocs-cat/chantier/internal/sessions"
	"github.com/chocs-cat/chantier/internal/state"
)

// rename is replaced in tests, to fail as it does between file systems.
var rename = os.Rename

// Link returns the path that what is at path leads to when it is a symbolic
// link, or an empty one when it is something else. It isn't for printing.
func Link(path string) (string, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", errors.New("it is no longer there")
	}
	if err != nil || info.Mode()&fs.ModeSymlink == 0 {
		return "", err
	}
	target, err := os.Readlink(path)
	if err != nil || filepath.IsAbs(target) {
		return target, err
	}
	// A relative link starts from the folder it is really in, which isn't the
	// one in the path when that is a link too.
	parent, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return "", err
	}
	return filepath.Join(parent, target), nil
}

// Deleted says where what was deleted is. Neither path is for printing.
type Deleted struct {
	// Copy is where all of it is kept, or empty for a link.
	Copy string
	// Link is where the link led, or empty for anything else.
	Link string
}

// Delete deletes the folder, file or link at path: a folder or a file moves to
// backups/ (DEC-37, DEC-41), and of a link only the link goes. When it fails,
// what is at path is as it was, unless the result has a Copy: that one is whole,
// and only removing the original failed. The text of an error is safe to print
// in a terminal.
func Delete(path string) (Deleted, error) {
	deleted, err := remove(path)
	if err != nil {
		err = errors.New(sessions.OneLine(err.Error()))
	}
	return deleted, err
}

func remove(path string) (Deleted, error) {
	target, err := Link(path)
	if err != nil {
		return Deleted{}, err
	}
	if target != "" {
		if err := os.Remove(path); err != nil {
			return Deleted{}, err
		}
		return Deleted{Link: target}, nil
	}

	stateDir, err := state.Dir()
	if err != nil {
		return Deleted{}, err
	}
	into, err := state.NewBackup(stateDir)
	if err != nil {
		return Deleted{}, err
	}
	kept := filepath.Join(into, filepath.Base(path))
	err = rename(path, kept)
	if err == nil {
		return Deleted{Copy: kept}, nil
	}
	if !errors.Is(err, syscall.EXDEV) {
		_ = os.Remove(into)
		if linkError, ok := errors.AsType[*os.LinkError](err); ok {
			err = linkError.Err // it names both paths
		}
		return Deleted{}, fmt.Errorf("it can't be moved to backups/: %w", err)
	}

	if err := copyUnchanged(path, kept); err != nil {
		err = fmt.Errorf("it can't be copied to backups/: %w", err)
		if cleanErr := os.RemoveAll(into); cleanErr != nil {
			err = fmt.Errorf("%w; part of a copy is left in %s", err, into)
		}
		return Deleted{}, err
	}
	if err := os.RemoveAll(path); err != nil {
		return Deleted{Copy: kept}, err
	}
	return Deleted{Copy: kept}, nil
}

// copyUnchanged copies what is at from to a new place, and fails when it is a
// file that something else wrote to meanwhile: other sessions edit notes, and
// the original is removed next.
func copyUnchanged(from, to string) error {
	before, err := os.Lstat(from)
	if err != nil {
		return err
	}
	if err := copyTree(from, to); err != nil || before.IsDir() {
		return err
	}
	after, err := os.Lstat(from)
	if err != nil {
		return err
	}
	if !unchanged(before, after) {
		return errors.New("it changed meanwhile")
	}
	return nil
}

func unchanged(before, after fs.FileInfo) bool {
	return os.SameFile(before, after) && before.ModTime().Equal(after.ModTime()) && before.Size() == after.Size()
}

// copyTree copies the folder or the file at from to a new one at to, with every
// file's mode, and links as links. It fails on what it can't copy, such as a
// pipe.
func copyTree(from, to string) error {
	type folder struct {
		path string
		mode fs.FileMode
	}
	var folders []folder
	err := filepath.WalkDir(from, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		target := filepath.Join(to, name)
		info, err := entry.Info()
		if err != nil {
			return err
		}
		switch mode := info.Mode(); {
		case mode.IsDir():
			folders = append(folders, folder{target, mode})
			return os.Mkdir(target, 0o700)
		case mode&fs.ModeSymlink != 0:
			leadsTo, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(leadsTo, target)
		case mode.IsRegular():
			return copyFile(path, target, mode)
		}
		return fmt.Errorf("%s isn't a file, a folder or a link", path)
	})
	if err != nil {
		return err
	}
	// Last, and from the inside out: nothing can be added to a read-only one.
	for _, folder := range slices.Backward(folders) {
		if err := os.Chmod(folder.path, permissions(folder.mode)); err != nil {
			return err
		}
	}
	return nil
}

// copyFile copies a file to a new one with this mode, and returns once it is on
// disk, since the original is removed next.
func copyFile(from, to string, mode fs.FileMode) (err error) {
	source, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { _ = source.Close() }()
	target, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, state.FileMode)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := target.Close(); err == nil {
			err = closeErr
		}
	}()
	if _, err := io.Copy(target, source); err != nil {
		return err
	}
	if err := target.Chmod(permissions(mode)); err != nil {
		return err
	}
	return target.Sync()
}

// permissions returns the part of a mode that Chmod sets.
func permissions(mode fs.FileMode) fs.FileMode {
	return mode & (fs.ModePerm | fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky)
}
