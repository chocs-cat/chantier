package skills

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"unicode"
)

func put(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func link(t *testing.T, target, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
}

func skillFile(name, description string) string {
	return "---\nname: " + name + "\ndescription: " + description + "\n---\n\nDo it.\n"
}

func list(t *testing.T, dir string) []Skill {
	t.Helper()
	found, err := List(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, skill := range found {
		checkPrintable(t, skill.Name, skill.Description, skill.Problem)
	}
	return found
}

func checkPrintable(t *testing.T, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if strings.ContainsFunc(text, unicode.IsControl) {
			t.Errorf("%q holds a control character", text)
		}
	}
}

func TestListFoldersAndLinks(t *testing.T) {
	dir, elsewhere := t.TempDir(), t.TempDir()
	folder := filepath.Join(dir, ".agents/skills")
	put(t, filepath.Join(folder, "real/SKILL.md"), skillFile("real", "A folder."))
	put(t, filepath.Join(elsewhere, "target/SKILL.md"), skillFile("linked", "A link."))
	link(t, filepath.Join(elsewhere, "target"), filepath.Join(folder, "a-link"))
	// None of these is a skill.
	put(t, filepath.Join(folder, "README.md"), "a file")
	link(t, filepath.Join(folder, "README.md"), filepath.Join(folder, "file-link"))
	link(t, filepath.Join(elsewhere, "gone"), filepath.Join(folder, "dead-link"))

	want := []Skill{
		{Name: "linked", Description: "A link.", Path: filepath.Join(folder, "a-link/SKILL.md")},
		{Name: "real", Description: "A folder.", Path: filepath.Join(folder, "real/SKILL.md")},
	}
	if got := list(t, dir); !slices.Equal(got, want) {
		t.Errorf("listed %+v, want %+v", got, want)
	}

	for _, name := range []string{".agents", ".agents/skills"} {
		t.Run("behind a linked "+name, func(t *testing.T) {
			other := t.TempDir()
			link(t, filepath.Join(dir, name), filepath.Join(other, name))
			if got := list(t, other); len(got) != 2 || got[0].Name != "linked" || got[1].Name != "real" {
				t.Errorf("listed %+v, want both skills", got)
			}
		})
	}
}

func TestListReadsFrontMatter(t *testing.T) {
	tests := []struct {
		name, content            string
		wantName, wantDesc, want string // want is part of the problem
	}{
		{"quoted", "---\nname: \"a: b\"\ndescription: 'It''s #1'\n---\n", "a: b", "It's #1", ""},
		{"several lines", "---\nname: x\ndescription: >\n  One\n  two.\n\n  Three.\nlicense: MIT\n---\n", "x", "One two. Three.", ""},
		{"Windows lines", "\ufeff---\r\nname: x\r\ndescription: y\r\n---\r\n", "x", "y", ""},
		{"no text after it", "---\nname: x\ndescription: y\n---", "x", "y", ""},
		{"control characters", "---\nname: \"\\e[31mred\\a\"\ndescription: \"a\\u009b1mb\\0\\u202ec\\td\"\n---\n", "red", "abc d", ""},
		{"no name", "---\ndescription: y\n---\n", "folder", "", "no name"},
		{"no description", "---\nname: x\ndescription:\n---\n", "folder", "", "no description"},
		{"nothing to show", "---\nname: \"\\e\"\ndescription: y\n---\n", "folder", "", "no name"},
		{"neither", "---\n---\nname: x\ndescription: y\n", "folder", "", "no name and no description"},
		{"no front matter", "# A skill\n\n---\nname: x\ndescription: y\n---\n", "folder", "", "front matter"},
		{"never closed", "---\nname: x\ndescription: y\n", "folder", "", "front matter"},
		{"an empty file", "", "folder", "", "front matter"},
		// The line is the file's.
		{"not YAML", "---\nname: x\ndescription: Use it: now\n---\n", "folder", "", "line 3"},
		{"a control character in the YAML", "---\nname: x\ndescription: *\x1b[31m\n---\n", "folder", "", "can't be read"},
		{"a list", "---\nname: x\ndescription: [y]\n---\n", "folder", "", "line 3"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			put(t, filepath.Join(dir, ".agents/skills/folder/SKILL.md"), test.content)
			got := list(t, dir)
			if len(got) != 1 {
				t.Fatalf("listed %+v, want one skill", got)
			}
			if got[0].Name != test.wantName || got[0].Description != test.wantDesc {
				t.Errorf("listed %q, %q, want %q, %q", got[0].Name, got[0].Description, test.wantName, test.wantDesc)
			}
			if (got[0].Problem == "") != (test.want == "") || !strings.Contains(got[0].Problem, test.want) {
				t.Errorf("the problem is %q, want %q in it", got[0].Problem, test.want)
			}
		})
	}
}

func TestListBrokenSkills(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, ".agents/skills")
	for _, name := range []string{"1-missing", "2-dead", "4-pipe", "5-\x1b[31mred\n", "6"} {
		if err := os.MkdirAll(filepath.Join(folder, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	link(t, "nowhere", filepath.Join(folder, "2-dead/SKILL.md"))
	put(t, filepath.Join(folder, "3-folder/SKILL.md/file"), "")
	if err := syscall.Mkfifo(filepath.Join(folder, "4-pipe/SKILL.md"), 0o600); err != nil {
		t.Fatal(err)
	}
	link(t, "SKILL.md", filepath.Join(folder, "6/SKILL.md"))

	want := []struct{ name, problem string }{
		{"1-missing", "is missing"},
		{"2-dead", "is missing"},
		{"3-folder", "isn't a file"},
		{"4-pipe", "isn't a file"},
		{"5-red", "is missing"},
		{"6", "can't be read"},
	}
	got := list(t, dir)
	if len(got) != len(want) {
		t.Fatalf("listed %+v, want %d skills", got, len(want))
	}
	for i, want := range want {
		if got[i].Name != want.name || !strings.Contains(got[i].Problem, want.problem) {
			t.Errorf("listed %q with the problem %q, want %q with %q", got[i].Name, got[i].Problem, want.name, want.problem)
		}
	}
}

func TestListWithoutSkills(t *testing.T) {
	for _, missing := range []string{".agents", ".agents/skills"} {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, missing)), 0o755); err != nil {
			t.Fatal(err)
		}
		if got := list(t, dir); len(got) != 0 {
			t.Errorf("without %s, listed %+v, want nothing", missing, got)
		}
	}
}

func TestListFails(t *testing.T) {
	for name, prepare := range map[string]func(t *testing.T, dir string){
		"a file":             func(t *testing.T, dir string) { put(t, filepath.Join(dir, ".agents/skills"), "") },
		"a file for .agents": func(t *testing.T, dir string) { put(t, filepath.Join(dir, ".agents"), "") },
		"a dead link":        func(t *testing.T, dir string) { link(t, "\x1b[31mgone", filepath.Join(dir, ".agents/skills")) },
		"a dead .agents":     func(t *testing.T, dir string) { link(t, "gone", filepath.Join(dir, ".agents")) },
	} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "\x1b[31mred")
			prepare(t, dir)
			got, err := List(dir)
			if err == nil {
				t.Fatalf("listed %+v, want an error", got)
			}
			checkPrintable(t, err.Error())
			if !strings.Contains(err.Error(), ".agents") {
				t.Errorf("the error %q doesn't name the folder", err)
			}
		})
	}
}
