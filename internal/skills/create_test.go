package skills

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// tree returns what is under root: each path with its mode, and its content or
// where it leads.
func tree(t *testing.T, root string) []string {
	t.Helper()
	var found []string
	err := filepath.WalkDir(root, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		var content string
		switch {
		case info.Mode()&fs.ModeSymlink != 0:
			content, err = os.Readlink(path)
		case info.Mode().IsRegular():
			var read []byte
			read, err = os.ReadFile(path)
			content = string(read)
		}
		name, _ := filepath.Rel(root, path)
		found = append(found, name+" "+info.Mode().String()+" "+content)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func checkSame(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s is\n%s\nwant\n%s", what, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestCreateHoldsToTheStandard(t *testing.T) {
	tests := []struct {
		what, name, description string
		want                    string // part of the refusal
	}{
		{"one letter", "a", "x", ""},
		{"the longest", strings.Repeat("a", 64), strings.Repeat("é", 1024), ""},
		{"all kinds", "a-1-b", "x", ""},
		{"no name", "", "x", "needs a name"},
		{"a name too long", strings.Repeat("a", 65), "x", "65 characters"},
		{"a capital", "Review", "x", "'R'"},
		{"a space", "my skill", "x", "' '"},
		{"an accent", "é", "x", "'é'"},
		{"a path", "../x", "x", "'.'"},
		{"a control character", "a\x1b", "x", `'\x1b'`},
		{"a hyphen first", "-a", "x", "hyphen"},
		{"a hyphen last", "a-", "x", "hyphen"},
		{"two hyphens", "a--b", "x", "hyphens"},
		{"no description", "a", "", "needs a description"},
		{"a blank description", "a", " \u202e ", "needs a description"},
		{"a description too long", "a", strings.Repeat("é", 1025), "1025 characters"},
	}
	for _, test := range tests {
		t.Run(test.what, func(t *testing.T) {
			dir := t.TempDir()
			_, err := Create(dir, test.name, test.description)
			if test.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("the error is %v, want %q in it", err, test.want)
			}
			checkPrintable(t, err.Error())
			if got := tree(t, dir); len(got) != 1 {
				t.Errorf("a refusal left %q", got)
			}
		})
	}
}

func TestCreateReadsBackAsTyped(t *testing.T) {
	for name, description := range map[string]string{
		"123":        `Say "it's: done" # now`,
		"true":       "true",
		"null":       "# not a comment",
		"1e3":        "---",
		"2026-12-25": "123",
		"no":         `C:\new "\u00e9" \`,
		"accents":    "Déjà vu, 日本語 and 🎉: ça marche",
		"signs":      "- [a, b] {c: d} & *e !f |g >h %i @j `k`",
		"long":       strings.TrimSpace(strings.Repeat("word: ", 170)),
	} {
		dir := t.TempDir()
		path, err := Create(dir, name, description)
		if err != nil {
			t.Fatal(err)
		}
		want := []Skill{{Name: name, Description: description, Path: path}}
		if got := list(t, dir); !slices.Equal(got, want) {
			t.Errorf("listed %+v, want %+v", got, want)
		}
	}
}

func TestCreateRefusesATakenName(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, ".agents/skills")
	put(t, filepath.Join(folder, "skill/SKILL.md"), skillFile("other", "Mine."))
	put(t, filepath.Join(folder, "file"), "mine")
	link(t, "nowhere", filepath.Join(folder, "dead-link"))
	if err := os.Mkdir(filepath.Join(folder, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	before := tree(t, dir)
	for _, name := range []string{"skill", "file", "dead-link", "empty"} {
		if _, err := Create(dir, name, "x"); !errors.Is(err, ErrTaken) {
			t.Errorf("%s: the error is %v, want ErrTaken", name, err)
		}
	}
	checkSame(t, "the directory", tree(t, dir), before)
}

func TestCreateUsesALinkedSkillsFolder(t *testing.T) {
	dir, elsewhere := t.TempDir(), t.TempDir()
	link(t, elsewhere, filepath.Join(dir, ".agents/skills"))
	if _, err := Create(dir, "new", "x"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(elsewhere, "new/SKILL.md")); err != nil {
		t.Error(err)
	}
}

// unusable puts something in the way of .agents/skills that stops creating and
// deleting.
var unusable = map[string]func(t *testing.T, dir string){
	"a linked .agents":      func(t *testing.T, dir string) { link(t, t.TempDir(), filepath.Join(dir, ".agents")) },
	"a dead .agents":        func(t *testing.T, dir string) { link(t, "\x1b[31mgone", filepath.Join(dir, ".agents")) },
	"a file for .agents":    func(t *testing.T, dir string) { put(t, filepath.Join(dir, ".agents"), "") },
	"a file for the skills": func(t *testing.T, dir string) { put(t, filepath.Join(dir, ".agents/skills"), "") },
	"a dead skills link":    func(t *testing.T, dir string) { link(t, "gone", filepath.Join(dir, ".agents/skills")) },
}

func TestCreateStopsWithoutAFolderForSkills(t *testing.T) {
	for name, prepare := range unusable {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "\x1b[31mred")
			prepare(t, dir)
			before := tree(t, dir)
			_, err := Create(dir, "new", "x")
			if err == nil || !strings.Contains(err.Error(), ".agents") {
				t.Fatalf("the error is %v, want one that names the folder", err)
			}
			checkPrintable(t, err.Error())
			checkSame(t, "the directory", tree(t, dir), before)
		})
	}
}

func TestCreateLeavesNothingWhenItFails(t *testing.T) {
	folder := t.TempDir()
	path := filepath.Join(folder, "SKILL.md")
	// A folder in the file's place fails the last step.
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeWhole(path, []byte("x")); err == nil {
		t.Fatal("it wrote a file over a folder")
	}
	if got := tree(t, folder); len(got) != 2 {
		t.Errorf("it left %q", got)
	}

	dir := t.TempDir()
	defer func(old func(string, []byte) error) { write = old }(write)
	write = func(string, []byte) error { return errors.New("the disk is full") }
	if _, err := Create(dir, "new", "x"); err == nil || !strings.Contains(err.Error(), "disk is full") {
		t.Errorf("the error is %v, want the disk's", err)
	}
	if got := list(t, dir); len(got) != 0 {
		t.Errorf("it left %+v", got)
	}
	write = writeWhole
	if _, err := Create(dir, "new", "x"); err != nil {
		t.Errorf("the name stays taken: %v", err)
	}
}
