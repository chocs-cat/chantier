// Package notes keeps notes in a chantier directory, as the spec's "Notes"
// section describes.
package notes

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/chocs-cat/chantier/internal/frontmatter"
	"github.com/chocs-cat/chantier/internal/home"
	"github.com/chocs-cat/chantier/internal/scaffold"
	"github.com/chocs-cat/chantier/internal/sessions"
)

// MaxSubject is the longest a subject can be, in characters.
const MaxSubject = 200

// folderName is the folder of the chantier directory that holds the notes.
const folderName = "notes"

// maxSlug is how many bytes of a file's name come from the subject. A file
// system may allow only 255 in a whole name, and a subject can have 800.
const maxSlug = 60

// rename is replaced in tests, to fail.
var rename = os.Rename

// Note is a note to keep.
type Note struct {
	Subject string    `yaml:"subject"`
	Created time.Time `yaml:"created"`
	// Dir is the absolute path of the directory it is added from.
	Dir string `yaml:"dir"`
	// Harness and Session are both empty when chantier can't tell them.
	Harness string `yaml:"harness,omitempty"`
	Session string `yaml:"session,omitempty"`
	// Body is the note itself.
	Body string `yaml:"-"`
}

// Add keeps the note in the chantier directory dir, an absolute path, and
// returns the path of its file, which no other note had. When it fails, it
// leaves no part of the note.
func Add(dir string, note Note) (string, error) {
	if err := Check(dir, note.Subject); err != nil {
		return "", err
	}
	if strings.TrimSpace(note.Body) == "" {
		return "", errors.New("the note is empty")
	}
	folder, err := makeFolder(dir)
	if err != nil {
		return "", err
	}
	note.Created = note.Created.Truncate(time.Second)
	content, err := frontmatter.Join(note, note.Body)
	if err != nil {
		return "", err
	}
	path, err := create(folder, note.Created.Format(time.DateOnly)+"-"+slug(note.Subject), content)
	if err != nil {
		return "", fmt.Errorf("the note can't be written: %w", err)
	}
	return path, nil
}

// Check says why no note with this subject can be kept in the chantier directory
// dir, before there is a note to lose. It creates nothing.
func Check(dir, subject string) error {
	if err := checkSubject(subject); err != nil {
		return err
	}
	if err := scaffold.CheckPlace(dir); err != nil {
		return err
	}
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return noDirectory(dir)
	}
	return scaffold.CheckPlace(filepath.Join(dir, folderName)) // a folder, or a link to one
}

func noDirectory(dir string) error {
	return fmt.Errorf("there is no chantier directory at %s: run `%s` to create it", dir, home.Command(dir, "init"))
}

func checkSubject(subject string) error {
	switch length := utf8.RuneCountInString(subject); {
	case !utf8.ValidString(subject):
		return errors.New("the subject isn't valid text")
	case strings.ContainsAny(subject, "\n\r\v\f\u0085\u2028\u2029"):
		return errors.New("the subject has a line break, and must be one line")
	case sessions.OneLine(subject) == "": // it would be shown as nothing
		return errors.New("the note needs a subject")
	case length > MaxSubject:
		return fmt.Errorf("the subject has %d characters, and can have %d at most", length, MaxSubject)
	}
	return nil
}

// makeFolder returns the folder of the notes, and creates it when only it is
// missing. Like a note, it is readable only by the user: a file's name says
// what the note is about.
func makeFolder(dir string) (string, error) {
	path := filepath.Join(dir, folderName)
	err := os.Mkdir(path, 0o700)
	if errors.Is(err, fs.ErrNotExist) {
		return "", noDirectory(dir)
	}
	if err != nil && !errors.Is(err, fs.ErrExist) {
		return "", err
	}
	return path, scaffold.CheckPlace(path)
}

// create writes the content to a new file in the folder, named after name, and
// returns its path. The file is there with all of the content or not at all, and
// never takes another's place.
//
// Neither a rename, which replaces what it finds, nor a hard link, which not
// every file system has, does both. So the temporary file has a name that
// follows from the final one, and only one process can create it: until its
// rename, no other can be writing the same note.
func create(folder, name string, content []byte) (string, error) {
	for n := 1; ; n++ {
		numbered := name
		if n > 1 {
			numbered += "-" + strconv.Itoa(n)
		}
		path := filepath.Join(folder, numbered+".md")
		temp := filepath.Join(folder, ".chantier-"+numbered+".tmp") // .gitignore covers it
		file, err := os.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			continue // being written, or left by a run that was cut short
		}
		if err != nil {
			return "", err
		}
		err = fill(file, content, path)
		if err == nil {
			err = rename(temp, path)
		}
		if err == nil {
			return path, nil
		}
		_ = os.Remove(temp)
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
	}
}

// fill writes the content to the file and closes it, then checks, last, that
// nothing is at path, a link that leads nowhere included. The error is
// fs.ErrExist when something is.
func fill(file *os.File, content []byte, path string) error {
	_, err := file.Write(content)
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	_, err = os.Lstat(path)
	switch {
	case err == nil:
		return fs.ErrExist
	case errors.Is(err, fs.ErrNotExist):
		return nil
	}
	return err
}

// slug returns the letters and digits of the subject in lowercase, with one
// hyphen for whatever is between them: a name that is safe in any folder.
func slug(subject string) string {
	var b strings.Builder
	gap := false
	for _, r := range strings.ToLower(subject) {
		inWord := unicode.IsLetter(r) || unicode.IsDigit(r) ||
			unicode.IsMark(r) && b.Len() > 0 && !gap // an accent on its own
		if !inWord {
			gap = b.Len() > 0
			continue
		}
		size := utf8.RuneLen(r)
		if gap {
			size++
		}
		if b.Len()+size > maxSlug {
			break
		}
		if gap {
			b.WriteByte('-')
			gap = false
		}
		b.WriteRune(r)
	}
	if b.Len() == 0 {
		return "note"
	}
	return b.String()
}
