package plugin

import (
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// wantFiles is exactly what the folder holds.
var wantFiles = []string{
	".claude-plugin/marketplace.json",
	".claude-plugin/plugin.json",
	"plugin.json",
	"skills/note/SKILL.md",
}

func put(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// tree returns what is in the folder by path: a file's content, the target of a
// symbolic link, and nothing for a folder unless it is empty.
func tree(t *testing.T, folder string) map[string]string {
	t.Helper()
	all := map[string]string{}
	err := filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name, err := filepath.Rel(folder, path)
		if err != nil {
			return err
		}
		switch {
		case entry.IsDir():
			if inside, err := os.ReadDir(path); err != nil || len(inside) == 0 {
				all[name+"/"] = ""
			}
		case entry.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(path)
			all[name] = "-> " + target
			return err
		default:
			content, err := os.ReadFile(path)
			all[name] = string(content)
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func TestWrite(t *testing.T) {
	link := func(t *testing.T, target, path string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
	}
	tests := map[string]func(t *testing.T, folder, theirs string){
		"nothing there": func(*testing.T, string, string) {},
		"an older version with other files": func(t *testing.T, folder, _ string) {
			if err := write(folder, "0.0.1"); err != nil {
				t.Fatal(err)
			}
			put(t, filepath.Join(folder, "skills", "old", "SKILL.md"), "old")
			put(t, filepath.Join(folder, "skills", "note", "extra", "x"), "old")
			put(t, filepath.Join(folder, ".claude-plugin", ".chantier-1.tmp"), "cut short")
			put(t, filepath.Join(folder, "hooks.json"), "old")
		},
		"files and folders in each other's place": func(t *testing.T, folder, _ string) {
			put(t, filepath.Join(folder, "skills"), "a file")
			put(t, filepath.Join(folder, "plugin.json", "x"), "a folder")
		},
		"a file in the folder's place": func(t *testing.T, folder, _ string) { put(t, folder, "x") },
		"a link in the folder's place": func(t *testing.T, folder, theirs string) { link(t, theirs, folder) },
		"a link that leads nowhere":    func(t *testing.T, folder, theirs string) { link(t, theirs+"-gone", folder) },
		"links inside": func(t *testing.T, folder, theirs string) {
			link(t, theirs, filepath.Join(folder, "skills"))
			link(t, theirs, filepath.Join(folder, "theirs"))
			link(t, filepath.Join(theirs, "plugin.json"), filepath.Join(folder, "plugin.json"))
		},
	}
	for name, prepare := range tests {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			folder, theirs := filepath.Join(dir, "data", "chantier", "plugin"), filepath.Join(dir, "theirs")
			put(t, filepath.Join(theirs, "plugin.json"), "theirs")
			put(t, filepath.Join(theirs, "note", "SKILL.md"), "theirs")
			before := tree(t, theirs)
			prepare(t, folder, theirs)

			for range 2 { // the second finds everything in place
				if err := write(folder, "1.2.3"); err != nil {
					t.Fatal(err)
				}
				written := tree(t, folder)
				if got := slices.Sorted(maps.Keys(written)); !slices.Equal(got, wantFiles) {
					t.Fatalf("the folder holds %q, want %q", got, wantFiles)
				}
				want, err := files("1.2.3")
				if err != nil {
					t.Fatal(err)
				}
				for name, content := range want {
					if written[name] != string(content) {
						t.Errorf("%s holds %q, want %q", name, written[name], content)
					}
				}
			}
			if after := tree(t, theirs); !maps.Equal(before, after) {
				t.Errorf("what a link led to was %q, and is %q", before, after)
			}
			if got := versionIn(folder); got != "1.2.3" {
				t.Errorf("versionIn() = %q", got)
			}
		})
	}
}

// Until everything is in place the folder has the old version, so that the next
// chantier finishes what was cut short.
func TestWriteCutShort(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can remove anything")
	}
	folder := filepath.Join(t.TempDir(), "plugin")
	if err := write(folder, "0.0.1"); err != nil {
		t.Fatal(err)
	}
	stuck := filepath.Join(folder, "skills", "old")
	put(t, filepath.Join(stuck, "SKILL.md"), "old")
	if err := os.Chmod(stuck, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(stuck, 0o700) })
	if err := write(folder, "1.2.3"); err == nil {
		t.Fatal("it removed what can't be removed")
	}
	if got := versionIn(folder); got != "0.0.1" {
		t.Errorf("the folder has the version %q already", got)
	}
	if err := os.Chmod(stuck, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := write(folder, "1.2.3"); err != nil || versionIn(folder) != "1.2.3" || exists(stuck) {
		t.Errorf("writing it again gives %v and the version %q", err, versionIn(folder))
	}
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func TestManifests(t *testing.T) {
	for _, version := range []string{"0.7.0", "devel"} {
		all, err := files(version)
		if err != nil {
			t.Fatal(err)
		}
		for name, content := range all {
			if strings.Contains(string(content), versionMark) {
				t.Errorf("%s still has the mark for the version", name)
			}
			if filepath.Ext(name) != ".json" {
				continue
			}
			var manifest struct {
				Name, Version string
				Plugins       []struct{ Name, Source, Version string }
			}
			if err := json.Unmarshal(content, &manifest); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if manifest.Name != Name {
				t.Errorf("%s is named %q", name, manifest.Name)
			}
			if filepath.Base(name) == "marketplace.json" {
				if len(manifest.Plugins) != 1 || manifest.Plugins[0].Name != Name || manifest.Plugins[0].Source != "./" || manifest.Plugins[0].Version != "" {
					t.Errorf("%s lists %+v, want the plugin beside it, without a version to go stale", name, manifest.Plugins)
				}
			} else if manifest.Version != version {
				t.Errorf("%s has the version %q, want %q", name, manifest.Version, version)
			}
		}
	}
}

func TestFolder(t *testing.T) {
	t.Setenv("HOME", "/home/me")
	for value, want := range map[string]string{
		"":         "/home/me/.local/share/chantier/plugin",
		"relative": "/home/me/.local/share/chantier/plugin",
		"/data":    "/data/chantier/plugin",
	} {
		t.Setenv(dataVar, value)
		if got, err := Folder(); err != nil || got != want {
			t.Errorf("with %s=%q, Folder() = %q, %v, want %q", dataVar, value, got, err, want)
		}
	}
}

// The command the skill has the agent run passes on any subject and note as they
// are.
func TestSkillCommand(t *testing.T) {
	skill, err := embedded.ReadFile("files/skills/note/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	blocks := regexp.MustCompile("(?s)```sh\n(.*?)```").FindAllSubmatch(skill, -1)
	if len(blocks) != 1 {
		t.Fatalf("the skill has %d commands, want 1", len(blocks))
	}
	const (
		subject = `-it's "$HOME" \n $(id) ` + "`id`" + ` * é #1; \`
		note    = "# It's a \"note\"\n\n---\n$HOME $(id) `id` \\\n\\n !! é\n\ttab \n"
	)
	script := strings.NewReplacer("<the subject>\n", subject+"\n", "<the note>\n", note).Replace(string(blocks[0][1]))

	bin, out := t.TempDir(), t.TempDir()
	put(t, filepath.Join(bin, "chantier"), "#!/bin/sh\nprintf '%s\\n' \"$@\" >\"$OUT/args\"\n/bin/cat >\"$OUT/note\"\n")
	if err := os.Chmod(filepath.Join(bin, "chantier"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, shell := range []string{"sh", "bash", "zsh"} {
		path, err := exec.LookPath(shell)
		if err != nil {
			continue // not on every machine; sh is
		}
		cmd := exec.Command(path, "-c", script)
		cmd.Env = []string{"PATH=" + bin, "OUT=" + out}
		if printed, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v: %s", shell, err, printed)
		}
		got := tree(t, out)
		if want := "notes\nadd\n--subject\n" + subject + "\n"; got["args"] != want {
			t.Errorf("%s passed the arguments %q, want %q", shell, got["args"], want)
		}
		if got["note"] != note {
			t.Errorf("%s passed the note %q, want %q", shell, got["note"], note)
		}
	}
}
