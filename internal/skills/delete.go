package skills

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

// Folder is the skill's folder, or the link to it, in .agents/skills. Unlike
// Name, it tells two skills apart. It isn't for printing.
func (s Skill) Folder() string { return filepath.Dir(s.Path) }

// FolderName is the name of the skill's folder, as it can be printed.
func (s Skill) FolderName() string { return folderName(filepath.Base(s.Folder())) }

// Link returns the path the skill leads to when it is a symbolic link, or an
// empty one when it is a folder. It isn't for printing.
func (s Skill) Link() (string, error) {
	info, err := os.Lstat(s.Folder())
	if err != nil || info.Mode()&fs.ModeSymlink == 0 {
		return "", err
	}
	target, err := os.Readlink(s.Folder())
	if err != nil || filepath.IsAbs(target) {
		return target, err
	}
	// A relative link starts from the folder it is really in, which isn't
	// .agents/skills when that is a link too.
	parent, err := filepath.EvalSymlinks(filepath.Dir(s.Folder()))
	if err != nil {
		return "", err
	}
	return filepath.Join(parent, target), nil
}

// Deleted says where a deleted skill is. Neither path is for printing.
type Deleted struct {
	// Copy is where the whole skill is kept, or empty for a link.
	Copy string
	// Link is where the link led, or empty for a folder.
	Link string
}

// Delete deletes a skill of the chantier directory dir, as the spec's "Deleting
// a skill" section describes: its folder moves to backups/ (DEC-37), and of a
// link only the link goes. When it fails the skill is as it was, unless the
// result has a Copy: the skill is whole there, and only removing it failed. The
// text of an error is safe to print in a terminal.
func Delete(dir string, skill Skill) (Deleted, error) {
	deleted, err := remove(dir, skill)
	if err != nil {
		err = errors.New(sessions.OneLine(err.Error()))
	}
	return deleted, err
}

func remove(dir string, skill Skill) (Deleted, error) {
	if err := checkAgents(dir); err != nil {
		return Deleted{}, err
	}
	folder := skill.Folder()
	target, err := skill.Link()
	if err != nil {
		return Deleted{}, err
	}
	if target != "" {
		if err := os.Remove(folder); err != nil {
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
	kept := filepath.Join(into, filepath.Base(folder))
	err = rename(folder, kept)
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

	if err := copyFolder(folder, kept); err != nil {
		err = fmt.Errorf("it can't be copied to backups/: %w", err)
		if cleanErr := os.RemoveAll(into); cleanErr != nil {
			err = fmt.Errorf("%w; part of a copy is left in %s", err, into)
		}
		return Deleted{}, err
	}
	if err := os.RemoveAll(folder); err != nil {
		return Deleted{Copy: kept}, err
	}
	return Deleted{Copy: kept}, nil
}

// copyFolder copies the folder at from to a new one at to, with every file's
// mode, and links as links. It fails on what it can't copy, such as a pipe.
func copyFolder(from, to string) error {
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
