package skills

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/chocs-cat/chantier/internal/state"
)

// deleting returns a chantier directory with a skill that has something of
// everything, and a neighbor, and the state directory, which has a backup.
func deleting(t *testing.T) (dir, folder, stateDir string) {
	t.Helper()
	dir, stateHome := t.TempDir(), t.TempDir()
	t.Setenv(state.EnvVar, stateHome)
	stateDir = filepath.Join(stateHome, "chantier")
	put(t, filepath.Join(stateDir, "backups/earlier/full/SKILL.md"), "earlier")
	skillsFolder := filepath.Join(dir, ".agents/skills")
	put(t, filepath.Join(skillsFolder, "other/SKILL.md"), skillFile("full", "Has the same name."))
	folder = filepath.Join(skillsFolder, "full")
	put(t, filepath.Join(folder, "SKILL.md"), skillFile("full", "Has it all."))
	put(t, filepath.Join(folder, ".hidden/file"), "hidden")
	put(t, filepath.Join(folder, "scripts/run.sh"), "#!/bin/sh\n")
	put(t, filepath.Join(folder, "read-only/file"), "x")
	link(t, "scripts/run.sh", filepath.Join(folder, "inner"))
	link(t, "scripts", filepath.Join(folder, "inner-folder"))
	link(t, "../nowhere", filepath.Join(folder, "dead"))
	for name, mode := range map[string]os.FileMode{
		"scripts/run.sh": 0o755, ".hidden/file": 0o600, ".hidden": 0o700, "read-only/file": 0o444, "scripts": 0o775,
	} {
		if err := os.Chmod(filepath.Join(folder, name), mode); err != nil {
			t.Fatal(err)
		}
	}
	return dir, folder, stateDir
}

// find returns the skill in the folder.
func find(t *testing.T, dir, folder string) Skill {
	t.Helper()
	found := list(t, dir)
	i := slices.IndexFunc(found, func(skill Skill) bool { return skill.Folder() == folder })
	if i < 0 {
		t.Fatalf("%s isn't in %+v", folder, found)
	}
	return found[i]
}

// betweenFileSystems makes a rename fail as it does there.
func betweenFileSystems(t *testing.T) {
	t.Helper()
	t.Cleanup(func() { rename = os.Rename })
	rename = func(from, to string) error {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: syscall.EXDEV}
	}
}

// writable lets the test's cleanup remove what is in the folder.
func writable(t *testing.T, folder string) {
	t.Helper()
	t.Cleanup(func() { _ = os.Chmod(folder, 0o755) })
}

func checkMissing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("%s is still there (%v)", path, err)
	}
}

func TestDeleteKeepsTheWholeSkill(t *testing.T) {
	for name, prepare := range map[string]func(*testing.T){
		"in one step":          func(*testing.T) {},
		"between file systems": betweenFileSystems,
	} {
		t.Run(name, func(t *testing.T) {
			dir, folder, stateDir := deleting(t)
			want, earlier := tree(t, folder), tree(t, filepath.Join(stateDir, "backups/earlier"))
			prepare(t)
			deleted, err := Delete(dir, find(t, dir, folder))
			if err != nil {
				t.Fatal(err)
			}
			if deleted.Link != "" || filepath.Dir(filepath.Dir(deleted.Copy)) != filepath.Join(stateDir, "backups") {
				t.Fatalf("deleted %+v, want a copy in a new folder in backups/", deleted)
			}
			checkSame(t, "the copy", tree(t, deleted.Copy), want)
			checkSame(t, "the earlier backup", tree(t, filepath.Join(stateDir, "backups/earlier")), earlier)
			if info, err := os.Stat(filepath.Dir(deleted.Copy)); err != nil || info.Mode().Perm() != 0o700 {
				t.Errorf("others can reach the copy: %v, %v", info.Mode(), err)
			}
			checkMissing(t, folder)
			if got := list(t, dir); len(got) != 1 || got[0].Description != "Has the same name." {
				t.Errorf("left %+v, want only the other skill", got)
			}
		})
	}
}

func TestDeleteKeepsReadOnlyFolders(t *testing.T) {
	_, folder, _ := deleting(t)
	inner := filepath.Join(folder, "read-only")
	if err := os.Chmod(inner, 0o555); err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(t.TempDir(), "copy")
	writable(t, inner)
	writable(t, filepath.Join(to, "read-only"))
	if err := copyFolder(folder, to); err != nil {
		t.Fatal(err)
	}
	checkSame(t, "the copy", tree(t, to), tree(t, folder))
}

func TestDeleteFails(t *testing.T) {
	notRoot(t)
	for name, prepare := range map[string]func(t *testing.T, folder, stateDir string){
		"nowhere to copy to": func(t *testing.T, _, stateDir string) {
			writable(t, filepath.Join(stateDir, "backups"))
			if err := os.Chmod(filepath.Join(stateDir, "backups"), 0o500); err != nil {
				t.Fatal(err)
			}
		},
		"a refused rename": func(t *testing.T, _, _ string) {
			t.Cleanup(func() { rename = os.Rename })
			rename = func(from, to string) error {
				return &os.LinkError{Op: "rename", Old: from, New: to, Err: syscall.EACCES}
			}
		},
		"a file that can't be copied": func(t *testing.T, folder, _ string) {
			betweenFileSystems(t)
			if err := os.Chmod(filepath.Join(folder, "scripts/run.sh"), 0); err != nil {
				t.Fatal(err)
			}
		},
		"a pipe": func(t *testing.T, folder, _ string) {
			betweenFileSystems(t)
			if err := syscall.Mkfifo(filepath.Join(folder, "zz\x1b[31m"), 0o600); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir, folder, stateDir := deleting(t)
			skill := find(t, dir, folder)
			prepare(t, folder, stateDir)
			unlocked := func() []string { // the tree, with the unreadable file readable
				path := filepath.Join(folder, "scripts/run.sh")
				info, err := os.Stat(path)
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = os.Chmod(path, info.Mode()) }()
				if err := os.Chmod(path, 0o755); err != nil {
					t.Fatal(err)
				}
				return tree(t, dir)
			}
			before := unlocked()
			deleted, err := Delete(dir, skill)
			if err == nil || deleted != (Deleted{}) {
				t.Fatalf("deleted %+v, %v, want an error and nothing deleted", deleted, err)
			}
			checkPrintable(t, err.Error())
			checkSame(t, "the directory", unlocked(), before)
			if entries, err := os.ReadDir(filepath.Join(stateDir, "backups")); err != nil || len(entries) != 1 {
				t.Errorf("backups/ holds %v, %v, want only the earlier one", entries, err)
			}
		})
	}
}

// notRoot skips the test for root, whom no file mode stops.
func notRoot(t *testing.T) {
	t.Helper()
	if os.Getuid() == 0 {
		t.Skip("root can read and write everything")
	}
}

func TestDeleteSaysWhereTheCopyIsWhenRemovingFails(t *testing.T) {
	notRoot(t)
	dir, folder, _ := deleting(t)
	betweenFileSystems(t)
	want := tree(t, folder)
	skill := find(t, dir, folder)
	parent := filepath.Dir(folder)
	writable(t, parent)
	if err := os.Chmod(parent, 0o555); err != nil {
		t.Fatal(err)
	}
	deleted, err := Delete(dir, skill)
	if err == nil || deleted.Copy == "" {
		t.Fatalf("deleted %+v, %v, want both a copy and an error", deleted, err)
	}
	checkSame(t, "the copy", tree(t, deleted.Copy), want)
}

func TestDeleteRemovesOnlyALink(t *testing.T) {
	dir, folder, stateDir := deleting(t)
	elsewhere, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// .agents/skills is a link too, so a relative link starts from elsewhere.
	if err := os.Rename(filepath.Dir(folder), filepath.Join(elsewhere, "skills")); err != nil {
		t.Fatal(err)
	}
	link(t, filepath.Join(elsewhere, "skills"), filepath.Dir(folder))
	target := filepath.Join(elsewhere, "target")
	put(t, filepath.Join(target, "SKILL.md"), "broken")
	link(t, target, filepath.Join(elsewhere, "skills/absolute"))
	link(t, "../target", filepath.Join(elsewhere, "skills/relative"))
	want := tree(t, target)

	for _, name := range []string{"absolute", "relative"} {
		path := filepath.Join(filepath.Dir(folder), name)
		deleted, err := Delete(dir, find(t, dir, path))
		if err != nil || deleted != (Deleted{Link: target}) {
			t.Errorf("%s: deleted %+v, %v, want the link to %s", name, deleted, err, target)
		}
		checkMissing(t, path)
	}
	checkSame(t, "what the links led to", tree(t, target), want)

	// A folder behind the linked .agents/skills moves as any other.
	if _, err := Delete(dir, find(t, dir, folder)); err != nil {
		t.Fatal(err)
	}
	checkMissing(t, filepath.Join(elsewhere, "skills/full"))
	if entries, err := os.ReadDir(filepath.Join(stateDir, "backups")); err != nil || len(entries) != 2 {
		t.Errorf("backups/ holds %v, %v, want the earlier one and the folder", entries, err)
	}
}

func TestDeleteStopsAtALinkedAgents(t *testing.T) {
	dir, _, stateDir := deleting(t)
	other := t.TempDir()
	link(t, filepath.Join(dir, ".agents"), filepath.Join(other, ".agents"))
	before, backups := tree(t, dir), tree(t, stateDir)
	_, err := Delete(other, find(t, other, filepath.Join(other, ".agents/skills/full")))
	if err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Errorf("the error is %v, want one about the link", err)
	}
	checkSame(t, "the directory", tree(t, dir), before)
	checkSame(t, "the state directory", tree(t, stateDir), backups)
}
