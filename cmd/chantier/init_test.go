package main

import (
	"bytes"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/chocs-cat/chantier/internal/home"
	"github.com/chocs-cat/chantier/internal/manifest"
)

// initHome sets up a home and a state directory for a test, away from the
// machine's git configuration, and returns the default chantier directory,
// which doesn't exist yet, and the state directory.
func initHome(t *testing.T) (dir, stateDir string) {
	t.Helper()
	userHome, stateDir := setState(t)
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	return home.In(userHome), stateDir
}

// initIn runs `chantier init`, checks its exit status and returns what it
// printed.
func initIn(t *testing.T, status int, args ...string) (stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	if code := run(args, strings.NewReader(""), &out, &errOut); code != status {
		t.Fatalf("run(%q) = %d, want %d; it printed %q and %q", args, code, status, out.String(), errOut.String())
	}
	return out.String(), errOut.String()
}

// harnessNames are how the trust instructions call the harnesses.
var harnessNames = []string{"Claude Code: ", "Codex: ", "Antigravity: "}

func TestInit(t *testing.T) {
	dir, stateDir := initHome(t)
	stdout, stderr := initIn(t, 0, "init")
	if stderr != "" {
		t.Errorf("printed %q on stderr, want nothing", stderr)
	}
	var want strings.Builder
	want.WriteString("created " + dir + "\n")
	for _, name := range []string{".git", ".gitignore", "AGENTS.md", "CLAUDE.md", ".agents/skills", ".claude/skills", "chantier.toml"} {
		want.WriteString("created " + filepath.Join(dir, name) + "\n")
	}
	for _, name := range []string{".claude/settings.json", ".codex/config.toml", ".agents/hooks.json"} {
		want.WriteString("wrote " + filepath.Join(dir, name) + "\n")
	}
	did, instructions, _ := strings.Cut(stdout, "\n\n")
	if did+"\n" != want.String() {
		t.Errorf("printed\n%s\nwant\n%s", did, want.String())
	}
	contains(t, "the instructions", instructions, harnessNames...)
	contains(t, "the instructions", instructions, dir, "trusting the\nfolder", "MCP servers", "/hooks")

	// Now there is nothing left to do, for either command.
	before := tree(t, dir, stateDir)
	again, stderr := initIn(t, 0, "init")
	if want := "nothing to change\n\n" + instructions; again != want || stderr != "" {
		t.Errorf("a second run printed %q and %q, want %q", again, stderr, want)
	}
	if stdout, _ := renderIn(t, 0, dir); stdout != "nothing to change\n" {
		t.Errorf("a render printed %q, want nothing to change", stdout)
	}
	checkUnchanged(t, before, tree(t, dir, stateDir))
}

func TestInitWhere(t *testing.T) {
	_, _ = initHome(t)
	fromEnv := filepath.Join(t.TempDir(), "env")
	fromOption := filepath.Join(t.TempDir(), "option")
	t.Setenv(home.EnvVar, fromEnv)
	initIn(t, 0, "--dir", fromOption, "init")
	if read(t, filepath.Join(fromOption, manifest.Name)) == "" {
		t.Error("--dir has no manifest")
	}
	if _, err := os.Lstat(fromEnv); !os.IsNotExist(err) {
		t.Errorf("%s is there, although --dir was given", home.EnvVar)
	}
	initIn(t, 0, "init")
	if read(t, filepath.Join(fromEnv, manifest.Name)) == "" {
		t.Errorf("%s has no manifest", home.EnvVar)
	}
}

func TestInitWithFilesInTheWay(t *testing.T) {
	dir, _ := initHome(t)
	settings := filepath.Join(dir, ".claude/settings.json")
	put(t, settings, "{}")
	stdout, stderr := initIn(t, 1, "init")
	contains(t, "stderr", stderr, settings)
	contains(t, "stdout", stdout, "created "+filepath.Join(dir, manifest.Name))
	if strings.Contains(stdout, harnessNames[0]) {
		t.Errorf("printed the instructions %q after a failure", stdout)
	}
	if got := read(t, settings); got != "{}" {
		t.Errorf("%s holds %q, want it untouched", settings, got)
	}
	if got := read(t, filepath.Join(dir, ".codex/config.toml")); got != "" {
		t.Errorf("another file was rendered: %q", got)
	}

	// The way out it named works, in the order it is printed, and ends with
	// the instructions.
	commands := printedCommands(stderr)
	if want := []string{"chantier render --force", "chantier init"}; !slices.Equal(commands, want) {
		t.Fatalf("stderr names the commands %q, want %q", commands, want)
	}
	runInShell(t, commands[0])
	contains(t, "the last command's output", runInShell(t, commands[1]), harnessNames...)
}

func TestInitWithAnotherManifest(t *testing.T) {
	t.Run("a harness left out", func(t *testing.T) {
		dir, _ := initHome(t)
		put(t, filepath.Join(dir, manifest.Name), oneServer)
		stdout, _ := initIn(t, 0, "init")
		contains(t, "the output", stdout, "wrote "+filepath.Join(dir, ".mcp.json"), harnessNames[0])
		for _, name := range harnessNames[1:] {
			if strings.Contains(stdout, name) {
				t.Errorf("printed %q, which has instructions for %s", stdout, name)
			}
		}
		for _, name := range []string{".codex", ".agents/hooks.json"} {
			if _, err := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(err) {
				t.Errorf("%s is there, for a harness that isn't enabled", name)
			}
		}
	})
	t.Run("an error", func(t *testing.T) {
		dir, _ := initHome(t)
		put(t, filepath.Join(dir, manifest.Name), "spec = 1\nnope = 1\n")
		stdout, stderr := initIn(t, 1, "init")
		contains(t, "stderr", stderr, filepath.Join(dir, manifest.Name), "nope")
		contains(t, "stdout", stdout, "created "+filepath.Join(dir, "AGENTS.md"))
	})
}

func TestInitNamesProblemsAndGoesOn(t *testing.T) {
	dir, _ := initHome(t)
	claude := filepath.Join(dir, "CLAUDE.md")
	put(t, claude, "mine")
	stdout, stderr := initIn(t, 0, "init")
	contains(t, "stderr", stderr, claude, "doesn't import AGENTS.md")
	contains(t, "stdout", stdout, harnessNames...)
	if got := read(t, claude); got != "mine" {
		t.Errorf("%s holds %q, want it untouched", claude, got)
	}
}

func TestInitRefusals(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		prepare func(t *testing.T, dir string)
		args    []string
		want    string
	}{
		{"an argument", 2, nil, []string{"here"}, `"here"`},
		{"an unknown option", 2, nil, []string{"--force"}, "force"},
		{"a linked folder", 1, func(t *testing.T, dir string) { symlink(t, t.TempDir(), dir+"/.claude") }, nil, ".claude is a symbolic link"},
		{"no git", 1, func(t *testing.T, _ string) { t.Setenv("PATH", t.TempDir()) }, nil, "git"},
		{"a path that can't be rendered", 1, nil, nil, "${"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir, stateDir := initHome(t)
			args := append([]string{"init"}, test.args...)
			if test.want == "${" {
				dir = filepath.Join(t.TempDir(), "${HOME}")
				args = append([]string{"--dir", dir}, args...)
			}
			if test.prepare != nil {
				test.prepare(t, dir)
			}
			// The home and the state directory's parent, where anything new
			// would show.
			parents := []string{filepath.Dir(dir), filepath.Dir(stateDir)}
			before := tree(t, parents...)
			stdout, stderr := initIn(t, test.status, args...)
			contains(t, "stderr", stderr, test.want)
			if stdout != "" {
				t.Errorf("printed %q on stdout, want nothing", stdout)
			}
			after := tree(t, parents...)
			if !maps.Equal(before, after) {
				t.Errorf("the disk was %q and is %q", slices.Sorted(maps.Keys(before)), slices.Sorted(maps.Keys(after)))
			}
		})
	}
}

func TestInitHelp(t *testing.T) {
	dir, _ := initHome(t)
	initIn(t, 0, "init", "--help")
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Errorf("--help created %s", dir)
	}
}
