package skills

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/chocs-cat/chantier/internal/sessions"
)

// The Agent Skills standard's limits, in characters (DEC-35).
const (
	MaxName        = 64
	MaxDescription = 1024
)

// write is replaced in a test, to fail.
var write = writeWhole

// ErrTaken says that something in .agents/skills has a new skill's name.
var ErrTaken = errors.New("something in .agents/skills has this name already")

// CheckName returns why the Agent Skills standard doesn't allow a skill to have
// this name, or nil (DEC-35). The text is safe to print in a terminal.
func CheckName(name string) error {
	if name == "" {
		return errors.New("the skill needs a name")
	}
	for _, r := range name {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return fmt.Errorf("the name can't have %q in it, only lowercase letters (a to z), digits and hyphens", r)
		}
	}
	switch length := len(name); {
	case length > MaxName:
		return fmt.Errorf("the name has %d characters, and can have %d at most", length, MaxName)
	case strings.HasPrefix(name, "-") || strings.HasSuffix(name, "-"):
		return errors.New("the name can't start or end with a hyphen")
	case strings.Contains(name, "--"):
		return errors.New("the name can't have two hyphens in a row")
	}
	return nil
}

// CheckDescription returns why a new skill can't have this description, or nil.
// The text is safe to print in a terminal.
func CheckDescription(description string) error {
	switch length := utf8.RuneCountInString(description); {
	case sessions.OneLine(description) == "": // the list would call it missing
		return errors.New("the skill needs a description")
	case length > MaxDescription:
		return fmt.Errorf("the description has %d characters, and can have %d at most", length, MaxDescription)
	case !utf8.ValidString(description):
		return errors.New("the description isn't valid text")
	}
	return nil
}

// Create creates a skill in the chantier directory dir, as the spec's "Creating
// a skill" section describes, and returns the path of its SKILL.md. The error
// is ErrTaken when the name is taken. The text of any error is safe to print in
// a terminal.
func Create(dir, name, description string) (string, error) {
	if err := CheckName(name); err != nil {
		return "", err
	}
	if err := CheckDescription(description); err != nil {
		return "", err
	}
	path, err := create(dir, name, description)
	if err != nil && !errors.Is(err, ErrTaken) {
		err = errors.New(sessions.OneLine("the skill can't be created: " + err.Error()))
	}
	return path, err
}

func create(dir, name, description string) (string, error) {
	content, err := newFile(name, description)
	if err != nil {
		return "", err
	}
	if err := checkAgents(dir); err != nil {
		return "", err
	}
	parent := filepath.Join(dir, ".agents", "skills")
	if err := makeFolders(filepath.Dir(parent), parent); err != nil {
		return "", err
	}
	// Mkdir takes the name only when nothing has it, a dead link included.
	folder := filepath.Join(parent, name)
	if err := os.Mkdir(folder, 0o755); errors.Is(err, fs.ErrExist) {
		return "", ErrTaken
	} else if err != nil {
		return "", err
	}
	path := filepath.Join(folder, fileName)
	if err := write(path, content); err != nil {
		_ = os.Remove(folder) // only when empty
		return "", err
	}
	return path, nil
}

// newFile returns a SKILL.md with nothing but its front matter. Encoding it
// as YAML quotes what would otherwise read back as something else.
func newFile(name, description string) ([]byte, error) {
	front, err := yaml.Marshal(struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
	}{name, description})
	if err != nil {
		return nil, err
	}
	return []byte("---\n" + string(front) + "---\n\n"), nil
}

// checkAgents checks that nothing is created or deleted through a linked
// .agents (DEC-17). A missing one is fine.
func checkAgents(dir string) error {
	path := filepath.Join(dir, ".agents")
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return err
	case info.Mode()&fs.ModeSymlink != 0:
		return fmt.Errorf("%s is a symbolic link: chantier creates and deletes only in a real folder", path)
	case !info.IsDir():
		return fmt.Errorf("%s isn't a directory", path)
	}
	return nil
}

// makeFolders creates the folders that are missing, each in the one before it.
func makeFolders(paths ...string) error {
	for _, path := range paths {
		err := os.Mkdir(path, 0o755)
		if err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
		if info, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%s is a symbolic link that leads nowhere", path)
		} else if err != nil {
			return err
		} else if !info.IsDir() {
			return fmt.Errorf("%s isn't a directory", path)
		}
	}
	return nil
}

// writeWhole creates the file at path, in a folder nothing else writes to, with
// all of the content or not at all.
func writeWhole(path string, content []byte) error {
	temp := filepath.Join(filepath.Dir(path), ".chantier-new.tmp") // .gitignore covers it
	file, err := os.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = file.Write(content)
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(temp, path)
	}
	if err != nil {
		_ = os.Remove(temp)
	}
	return err
}
