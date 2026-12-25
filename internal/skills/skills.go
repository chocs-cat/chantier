// Package skills reads the skills of a chantier directory, as the spec's
// "Listing skills" section describes. It changes nothing.
package skills

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"go.yaml.in/yaml/v3"

	"github.com/chocs-cat/chantier/internal/sessions"
)

// fileName is the file, in a skill's folder, that holds the skill.
const fileName = "SKILL.md"

// Skill is a folder in .agents/skills. Name, Description and Problem are each
// one line that is safe to print in a terminal.
type Skill struct {
	// Name is the one its SKILL.md gives, or the folder's when there is a
	// problem.
	Name string
	// Description is empty when there is a problem.
	Description string
	// Problem says what is wrong with its SKILL.md, or is empty.
	Problem string
	// Path is where its SKILL.md is, or would be: for opening the file, not for
	// printing.
	Path string
}

// List returns the skills of the chantier directory dir, in the order of their
// folders' names. There are none when .agents/skills is missing. The text of an
// error is safe to print in a terminal.
func List(dir string) ([]Skill, error) {
	folder := filepath.Join(dir, ".agents", "skills")
	entries, err := os.ReadDir(folder)
	if errors.Is(err, fs.ErrNotExist) {
		for _, path := range []string{filepath.Dir(folder), folder} {
			if info, err := os.Lstat(path); err == nil && info.Mode()&fs.ModeSymlink != 0 {
				if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
					return nil, errors.New(sessions.OneLine(path + " is a symbolic link that leads nowhere"))
				}
			}
		}
		return nil, nil
	}
	if err != nil {
		return nil, errors.New(sessions.OneLine("the skills can't be read: " + err.Error()))
	}

	var found []Skill
	for _, entry := range entries {
		path := filepath.Join(folder, entry.Name())
		// Stat follows a link, which counts when it leads to a folder.
		if info, err := os.Stat(path); !entry.IsDir() && (err != nil || !info.IsDir()) {
			continue
		}
		skill := Skill{Path: filepath.Join(path, fileName)}
		if skill.Name, skill.Description, err = read(skill.Path); err != nil {
			skill.Name = folderName(entry.Name())
			skill.Problem = sessions.OneLine(err.Error())
		}
		found = append(found, skill)
	}
	return found, nil
}

// folderName returns a folder's name as it can be printed.
func folderName(name string) string {
	if shown := sessions.OneLine(name); shown != "" {
		return shown
	}
	return strconv.Quote(name)
}

// read returns the name and the description in a SKILL.md, each as one
// printable line, or an error that says what is wrong with the file.
func read(path string) (name, description string, err error) {
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", "", errors.New(fileName + " is missing")
	case err != nil:
		return "", "", unreadable(err)
	case !info.Mode().IsRegular():
		// Reading a pipe would wait for whatever writes to it.
		return "", "", errors.New(fileName + " isn't a file")
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return "", "", unreadable(err)
	}
	front, ok := frontMatter(content)
	if !ok {
		return "", "", errors.New(fileName + " doesn't start with front matter between two lines ---")
	}
	var fields struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
	}
	if err := yaml.Unmarshal(front, &fields); err != nil {
		return "", "", fmt.Errorf("the front matter of %s can't be read: %w", fileName, err)
	}
	name, description = sessions.OneLine(fields.Name), sessions.OneLine(fields.Description)
	switch {
	case name == "" && description == "":
		err = errors.New(fileName + " has no name and no description")
	case name == "":
		err = errors.New(fileName + " has no name")
	case description == "":
		err = errors.New(fileName + " has no description")
	}
	if err != nil {
		return "", "", err
	}
	return name, description, nil
}

// unreadable drops the path from an error about a SKILL.md, whose skill is
// named beside it.
func unreadable(err error) error {
	if pathError, ok := errors.AsType[*fs.PathError](err); ok {
		err = pathError.Err
	}
	return fmt.Errorf("%s can't be read: %w", fileName, err)
}

// frontMatter returns the YAML between a first line --- and the next one. The
// first line stays, so that the lines an error names are the file's.
func frontMatter(content []byte) ([]byte, bool) {
	content = bytes.TrimPrefix(content, []byte("\ufeff"))
	end := 0
	for line := range bytes.Lines(content) {
		isMark := string(bytes.TrimRight(line, " \t\r\n")) == "---"
		switch {
		case end == 0 && !isMark:
			return nil, false
		case end > 0 && isMark:
			return content[:end], true
		}
		end += len(line)
	}
	return nil, false
}
