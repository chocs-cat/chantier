package skills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chocs-cat/chantier/internal/state"
)

func TestDelete(t *testing.T) {
	dir, stateHome := t.TempDir(), t.TempDir()
	t.Setenv(state.EnvVar, stateHome)
	folder := filepath.Join(dir, ".agents/skills/one")
	put(t, filepath.Join(folder, "SKILL.md"), skillFile("same", "One."))
	put(t, filepath.Join(dir, ".agents/skills/two/SKILL.md"), skillFile("same", "Two."))
	want := tree(t, folder)

	// Not through a linked .agents (DEC-17).
	other := t.TempDir()
	link(t, filepath.Join(dir, ".agents"), filepath.Join(other, ".agents"))
	if _, err := Delete(other, list(t, other)[0]); err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Errorf("the error is %v, want one about the link", err)
	}
	checkSame(t, "the skill", tree(t, folder), want)
	if _, err := os.Lstat(filepath.Join(stateHome, "chantier")); !os.IsNotExist(err) {
		t.Errorf("something was put in the state directory (%v)", err)
	}

	deleted, err := Delete(dir, list(t, dir)[0])
	if err != nil {
		t.Fatal(err)
	}
	checkSame(t, "the copy", tree(t, deleted.Copy), want)
	if left := list(t, dir); len(left) != 1 || left[0].Description != "Two." {
		t.Errorf("left %+v, want only the other skill", left)
	}
}
