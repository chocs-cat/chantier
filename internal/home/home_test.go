package home

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIn(t *testing.T) {
	got := In(filepath.FromSlash("/home/someone"))
	want := filepath.FromSlash("/home/someone/.chantier")
	if got != want {
		t.Errorf("In() = %q, want %q", got, want)
	}
}

// setHome points the user's home directory at a temporary one.
func setHome(t *testing.T) string {
	t.Helper()
	userHome := t.TempDir()
	t.Setenv("HOME", userHome)
	t.Setenv("USERPROFILE", userHome)
	return userHome
}

func TestDir(t *testing.T) {
	userHome := setHome(t)
	elsewhere := t.TempDir()

	tests := []struct {
		name     string
		env      string
		override string
		want     string
	}{
		{name: "default when unset", want: filepath.Join(userHome, DirName)},
		{name: "env absolute", env: elsewhere, want: elsewhere},
		{name: "env cleaned", env: elsewhere + string(filepath.Separator) + ".", want: elsewhere},
		{name: "override wins over env", env: filepath.Join(elsewhere, "env"), override: elsewhere, want: elsewhere},
		{name: "override wins over invalid env", env: "relative", override: elsewhere, want: elsewhere},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(EnvVar, tt.env)
			got, err := Dir(tt.override)
			if err != nil {
				t.Fatalf("Dir(%q) error: %v", tt.override, err)
			}
			if got != tt.want {
				t.Errorf("Dir(%q) = %q, want %q", tt.override, got, tt.want)
			}
		})
	}
}

func TestDirEmptyEnvMeansDefault(t *testing.T) {
	userHome := setHome(t)
	t.Setenv(EnvVar, "")

	got, err := Dir("")
	if err != nil {
		t.Fatalf("Dir() error: %v", err)
	}
	if want := filepath.Join(userHome, DirName); got != want {
		t.Errorf("Dir() = %q, want %q", got, want)
	}
}

func TestDirRelativeEnvIsAnError(t *testing.T) {
	setHome(t)
	t.Setenv(EnvVar, "some/where")

	_, err := Dir("")
	if err == nil {
		t.Fatal("Dir() with a relative CHANTIER_HOME returned no error")
	}
	if !strings.Contains(err.Error(), EnvVar) || !strings.Contains(err.Error(), "some/where") {
		t.Errorf("error %q should name %s and its value", err, EnvVar)
	}
}

func TestDirRelativeOverrideIsMadeAbsolute(t *testing.T) {
	setHome(t)
	cwd := t.TempDir()
	t.Chdir(cwd)

	got, err := Dir("sub")
	if err != nil {
		t.Fatalf("Dir(%q) error: %v", "sub", err)
	}
	// The temporary directory may sit behind a symlink (/var on macOS), so
	// compare against the directory as the process sees it.
	wantDir, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(wantDir, "sub"); got != want {
		t.Errorf("Dir(%q) = %q, want %q", "sub", got, want)
	}
}

// --dir gives way to the path chantier uses without it when both lead to the
// same directory, and only then.
func TestDirUsesTheUsualPath(t *testing.T) {
	userHome := setHome(t)
	standard := filepath.Join(userHome, DirName)
	base := t.TempDir()
	linked, other := filepath.Join(base, "linked"), filepath.Join(base, "other")
	for _, dir := range []string{linked, other} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	envLink, dangling := filepath.Join(base, "env"), filepath.Join(base, "dangling")
	missing := filepath.Join(base, "missing")
	for link, target := range map[string]string{standard: linked, envLink: linked, dangling: missing} {
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
	}

	tests := []struct {
		name     string
		env      string
		override string
		want     string
	}{
		{"~/.chantier", "", linked, standard},
		{"CHANTIER_HOME before ~/.chantier", envLink, linked, envLink},
		{"CHANTIER_HOME elsewhere", other, linked, standard},
		{"CHANTIER_HOME relative", "relative", linked, standard},
		{"CHANTIER_HOME dangling", dangling, linked, standard},
		{"neither", envLink, other, other},
		{"neither, CHANTIER_HOME relative", "relative", other, other},
		{"not there yet", envLink, missing, missing},
		{"not there yet, CHANTIER_HOME dangling", dangling, missing, missing},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(EnvVar, tt.env)
			got, err := Dir(tt.override)
			if err != nil {
				t.Fatalf("Dir(%q) error: %v", tt.override, err)
			}
			if got != tt.want {
				t.Errorf("Dir(%q) = %q, want %q", tt.override, got, tt.want)
			}
		})
	}
}
