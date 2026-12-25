// Package scaffold creates what is missing of a chantier directory, as the
// spec's "Creating it" section defines it. It never changes what is there
// (DEC-20).
package scaffold

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/chocs-cat/chantier/internal/home"
	"github.com/chocs-cat/chantier/internal/manifest"
	"github.com/chocs-cat/chantier/internal/render"
)

//go:embed starter
var starters embed.FS

const (
	instructionsName = "AGENTS.md"
	claudeName       = "CLAUDE.md"
	gitignoreName    = ".gitignore"
	repositoryName   = ".git"
	skillsName       = ".agents/skills"
	claudeSkillsName = ".claude/skills"
	// claudeSkillsTarget is relative, so the directory can be moved.
	claudeSkillsTarget = "../.agents/skills"
)

// tempPattern names the temporary files and folders made in the chantier
// directory: the ones .gitignore covers.
const tempPattern = ".chantier-*.tmp"

// Result says what Create did.
type Result struct {
	// Created holds the absolute paths of what was missing, in the order it
	// was created.
	Created []string
	// Problems says what was already there and keeps the directory from
	// working as the spec describes, one sentence each.
	Problems []string
}

// Scaffold is a chantier directory that can be created or completed.
type Scaffold struct {
	dir string
	// git is the git command, or empty when there is none that works.
	git string
}

// Check returns the first thing that would stop Create in dir, an absolute
// path. It changes nothing.
func Check(dir string) (*Scaffold, error) {
	s, stops := find(dir)
	if len(stops) > 0 {
		return nil, stops[0].err
	}
	return s, nil
}

// stop is something that stops Create before it creates anything.
type stop struct {
	err error
	// fix says what to do about it, unless the error does.
	fix string
	// name is the entry of the layout it is about, or empty for the directory.
	name string
}

// find returns the scaffold for dir with everything that would stop Create.
func find(dir string) (*Scaffold, []stop) {
	s := &Scaffold{dir: dir}
	var stops []stop
	again := "run `" + home.Command(dir, "init") + "`"
	if err := render.CheckDir(dir); err != nil {
		stops = append(stops, stop{err: err})
	}
	if err := CheckPlace(dir); err != nil {
		stops = append(stops, stop{err: err, fix: "move it away and " + again})
	}

	// Nothing is written through a linked folder (DEC-17).
	for _, name := range []string{".agents", ".claude"} {
		path := filepath.Join(dir, name)
		info, err := os.Lstat(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case errors.Is(err, syscall.ENOTDIR): // dir isn't a directory: said already
		case err != nil:
			stops = append(stops, stop{err: err, name: name})
		case info.Mode()&fs.ModeSymlink != 0:
			err := fmt.Errorf("%s is a symbolic link: chantier writes only in a real folder", path)
			stops = append(stops, stop{err: err, fix: "replace it with a folder that holds what it leads to, then " + again, name: name})
		case !info.IsDir():
			stops = append(stops, stop{err: fmt.Errorf("%s isn't a directory", path), fix: "move it away and " + again, name: name})
		}
	}

	var err error
	if s.git, err = findGit(); err != nil && !exists(s.path(repositoryName)) {
		err = fmt.Errorf("the chantier directory is a git repository, and git is needed to create it: %w", err)
		stops = append(stops, stop{err: err, fix: "install git, then " + again, name: repositoryName})
	}
	return s, stops
}

// CheckPlace checks that dir, an absolute path, is a directory, a link to one,
// or missing. It looks at dir itself before what it leads to: the other way
// round, a directory another init creates in between would pass for a link that
// leads nowhere.
func CheckPlace(dir string) error {
	info, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		info, err = os.Stat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%s is a symbolic link that leads nowhere", dir)
		}
		if err != nil {
			return err
		}
	}
	if !info.IsDir() {
		return fmt.Errorf("%s isn't a directory", dir)
	}
	return nil
}

// Create creates what is missing. When it fails, the result says what it
// created before that, and running it again finishes the work.
func (s *Scaffold) Create() (Result, error) {
	var r Result
	steps := []struct {
		name   string
		create func(path string) error
		// problem says what is wrong with an entry that was already there, or
		// returns nothing.
		problem func(path string) string
	}{
		{"", func(path string) error { return os.MkdirAll(path, 0o755) }, nil},
		{repositoryName, s.createRepository, s.repositoryProblem},
		{gitignoreName, func(path string) error { return createFile(path, gitignore()) }, s.gitignoreProblem},
		{instructionsName, createStarter, s.instructionsProblem},
		{claudeName, createStarter, s.claudeProblem},
		{skillsName, createFolder, s.skillsProblem},
		{claudeSkillsName, createSkillsLink, s.claudeSkillsProblem},
		{manifest.Name, createStarter, nil}, // the render reads it
	}
	for _, step := range steps {
		path := s.path(step.name)
		if !exists(path) {
			err := step.create(path)
			if err == nil {
				r.Created = append(r.Created, path)
				continue
			}
			// Another init may have created it since.
			if !errors.Is(err, fs.ErrExist) {
				return r, fmt.Errorf("create %s: %w", path, err)
			}
		}
		if step.problem == nil {
			continue
		}
		if problem := step.problem(path); problem != "" {
			r.Problems = append(r.Problems, problem)
		}
	}
	return r, nil
}

func (s *Scaffold) path(name string) string {
	return filepath.Join(s.dir, filepath.FromSlash(name))
}

// exists reports whether anything is at path, a symbolic link that leads
// nowhere included. When it can't tell, it says yes, so nothing is created
// there.
func exists(path string) bool {
	_, err := os.Lstat(path)
	return !errors.Is(err, fs.ErrNotExist)
}

func createStarter(path string) error {
	content, err := starters.ReadFile("starter/" + filepath.Base(path))
	if err != nil {
		return err
	}
	return createFile(path, content)
}

// createFile creates a file that holds all of the content from the moment it
// is there. It fails with fs.ErrExist when anything is at path already: unlike
// a rename, a hard link never replaces what it finds.
func createFile(path string, content []byte) error {
	temp, err := os.CreateTemp(filepath.Dir(path), tempPattern)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(temp.Name()) }()
	_, err = temp.Write(content)
	if err == nil {
		err = temp.Sync()
	}
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Link(temp.Name(), path)
}

// createFolder creates a folder and the one it is in.
func createFolder(path string) error {
	if err := createParent(path); err != nil {
		return err
	}
	return os.Mkdir(path, 0o755)
}

func createSkillsLink(path string) error {
	if err := createParent(path); err != nil {
		return err
	}
	return os.Symlink(filepath.FromSlash(claudeSkillsTarget), path)
}

func createParent(path string) error {
	err := os.Mkdir(filepath.Dir(path), 0o755)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	return err
}
