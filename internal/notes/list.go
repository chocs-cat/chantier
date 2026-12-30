package notes

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/chocs-cat/chantier/internal/frontmatter"
	"github.com/chocs-cat/chantier/internal/scaffold"
	"github.com/chocs-cat/chantier/internal/sessions"
)

// Entry is a note in the list. Title, From and Problem are each one line that
// is safe to print in a terminal.
type Entry struct {
	// Title is the note's subject, or its file's name when it has none or there
	// is a problem.
	Title string
	// Added is when the note was added or, when it doesn't say, when its file
	// last changed.
	Added time.Time
	// From is the directory the note was added from, or empty.
	From string
	// Problem says why the note can't be read, or is empty.
	Problem string
	// Path is where its file is: for opening it, not for printing.
	Path string
}

// List returns the notes of the chantier directory dir, newest first. There are
// none when notes/ is missing. The text of an error is safe to print in a
// terminal.
func List(dir string) ([]Entry, error) {
	folder := filepath.Join(dir, folderName)
	if err := scaffold.CheckPlace(folder); err != nil {
		return nil, unlisted(err)
	}
	files, err := os.ReadDir(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, unlisted(err)
	}

	var found []Entry
	for _, file := range files {
		if filepath.Ext(file.Name()) != ".md" {
			continue
		}
		path := filepath.Join(folder, file.Name())
		info, statErr := os.Stat(path)
		if statErr == nil && info.IsDir() {
			continue
		}
		if statErr != nil {
			// What can still be told is about the link, unless the note was
			// deleted since the folder was read.
			if info, err = os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
				continue
			}
		}
		found = append(found, newEntry(path, info, statErr))
	}
	slices.SortStableFunc(found, func(a, b Entry) int {
		return cmp.Or(b.Added.Compare(a.Added), cmp.Compare(a.Path, b.Path))
	})
	return found, nil
}

// newEntry reads the note at path. It takes what os.Stat returned for it, with
// what is known of a link that can't be followed.
func newEntry(path string, info fs.FileInfo, statErr error) Entry {
	entry := Entry{Path: path}
	if info != nil {
		entry.Added = info.ModTime()
	}
	if err := entry.read(info, statErr); err != nil {
		entry.Problem = sessions.OneLine(err.Error())
	}
	if entry.Title == "" {
		entry.Title = entry.FileName()
	}
	return entry
}

// Current returns the note as its file is now, or CheckFile's error when it is
// gone or isn't a file.
func (e Entry) Current() (Entry, error) {
	if err := e.CheckFile(); err != nil {
		return Entry{}, err
	}
	info, err := os.Stat(e.Path)
	return newEntry(e.Path, info, err), nil
}

func unlisted(err error) error {
	return errors.New(sessions.OneLine("the notes can't be read: " + err.Error()))
}

// FileName is the name of the note's file, as it can be printed.
func (e Entry) FileName() string {
	name := filepath.Base(e.Path)
	if shown := sessions.OneLine(name); shown != "" {
		return shown
	}
	return strconv.Quote(name)
}

// read fills in what the note's front matter says. The error says why the note
// can't be read, and leaves the entry as it was.
func (e *Entry) read(info fs.FileInfo, statErr error) error {
	if err := readable(info, statErr); err != nil {
		return err
	}
	content, err := os.ReadFile(e.Path)
	if err != nil {
		return unreadable(err)
	}
	front, _, ok := frontmatter.Split(content)
	if !ok {
		return nil // written by hand, and all of it is the note
	}
	var fields Note
	if err := yaml.Unmarshal(front, &fields); err != nil {
		return fmt.Errorf("its front matter can't be read: %w", err)
	}
	e.Title, e.From = sessions.OneLine(fields.Subject), sessions.OneLine(fields.Dir)
	if !fields.Created.IsZero() {
		e.Added = fields.Created
	}
	return nil
}

// CheckFile says why the note can't be opened, nor a session started from
// it, or returns nil. Notes come and
// go while they are listed, and an editor given the path of one that is gone,
// or of a link that leads nowhere, would start an empty file there. The text of
// the error is safe to print in a terminal.
func (e Entry) CheckFile() error {
	if _, err := os.Lstat(e.Path); errors.Is(err, fs.ErrNotExist) {
		return errors.New("it is no longer there")
	}
	if err := readable(os.Stat(e.Path)); err != nil {
		return errors.New(sessions.OneLine(err.Error()))
	}
	return nil
}

// readable takes what os.Stat returned for a note that is there. Reading a pipe
// would wait for whatever writes to it.
func readable(info fs.FileInfo, err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return errors.New("it is a symbolic link that leads nowhere")
	case err != nil:
		return unreadable(err)
	case !info.Mode().IsRegular():
		return errors.New("it isn't a file")
	}
	return nil
}

// unreadable drops the path from an error about a note, which is named beside
// it.
func unreadable(err error) error {
	if pathError, ok := errors.AsType[*fs.PathError](err); ok {
		err = pathError.Err
	}
	return fmt.Errorf("it can't be read: %w", err)
}
