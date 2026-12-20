package home

import (
	"path/filepath"
	"testing"
)

func TestIn(t *testing.T) {
	got := In(filepath.FromSlash("/home/someone"))
	want := filepath.FromSlash("/home/someone/.chantier")
	if got != want {
		t.Errorf("In() = %q, want %q", got, want)
	}
}

func TestDirUsesHome(t *testing.T) {
	userHome := t.TempDir()
	t.Setenv("HOME", userHome)
	t.Setenv("USERPROFILE", userHome)

	got, err := Dir()
	if err != nil {
		t.Fatalf("Dir() error: %v", err)
	}
	if want := filepath.Join(userHome, DirName); got != want {
		t.Errorf("Dir() = %q, want %q", got, want)
	}
}
