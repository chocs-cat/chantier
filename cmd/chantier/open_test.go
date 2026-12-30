package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chocs-cat/chantier/internal/home"
)

// opened says how `chantier` alone went.
type opened struct {
	stdout, stderr string
	// dirs are the directories the TUI was opened for.
	dirs []string
	// before is what was on stdout when the TUI opened.
	before string
}

// openIn runs `chantier` with nothing but options, the input typed, and each
// stream a terminal or not, and checks its exit status.
func openIn(t *testing.T, status int, in, out bool, typed string, args ...string) opened {
	t.Helper()
	var got opened
	var stdout, stderr bytes.Buffer
	stdin := strings.NewReader(typed)
	oldIsTerminal, oldRunTUI := isTerminal, runTUI
	defer func() { isTerminal, runTUI = oldIsTerminal, oldRunTUI }()
	isTerminal = func(stream any) bool {
		return in && stream == any(stdin) || out && stream == any(&stdout)
	}
	runTUI = func(dir, _ string, _ io.Reader, _ io.Writer) error {
		got.dirs = append(got.dirs, dir)
		got.before = stdout.String()
		return nil
	}
	if code := run(args, stdin, &stdout, &stderr); code != status {
		t.Fatalf("run(%q) = %d, want %d; it printed %q and %q", args, code, status, stdout.String(), stderr.String())
	}
	got.stdout, got.stderr = stdout.String(), stderr.String()
	return got
}

func (o opened) check(t *testing.T, dirs ...string) {
	t.Helper()
	if strings.Join(o.dirs, "\n") != strings.Join(dirs, "\n") {
		t.Errorf("the TUI opened for %q, want %q", o.dirs, dirs)
	}
}

func TestOpenPrintsThePathOutsideATerminal(t *testing.T) {
	for _, streams := range [][2]bool{{false, false}, {true, false}, {false, true}} {
		for _, exists := range []bool{true, false} {
			dir, stateDir := initHome(t)
			if exists {
				put(t, filepath.Join(dir, "AGENTS.md"), "")
			}
			parents := []string{filepath.Dir(dir), filepath.Dir(stateDir)}
			before := tree(t, parents...)
			got := openIn(t, 0, streams[0], streams[1], "y\n\n")
			got.check(t)
			if got.stdout != dir+"\n" || got.stderr != "" {
				t.Errorf("with terminals %v and the directory there %v, printed %q and %q, want only %q", streams, exists, got.stdout, got.stderr, dir)
			}
			checkUnchanged(t, before, tree(t, parents...))
		}
	}
}

func TestIsTerminal(t *testing.T) {
	null, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = null.Close() }()
	file, err := os.Create(filepath.Join(t.TempDir(), "file"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	for name, stream := range map[string]any{os.DevNull: null, "a file": file, "a buffer": &bytes.Buffer{}} {
		if isTerminal(stream) {
			t.Errorf("%s passes for a terminal", name)
		}
	}
}

func TestOpenAnIncompleteDirectory(t *testing.T) {
	dir, stateDir := initHome(t)
	put(t, filepath.Join(dir, "notes"), "mine")
	parents := []string{filepath.Dir(dir), filepath.Dir(stateDir)}
	before := tree(t, parents...)
	got := openIn(t, 0, true, true, "")
	got.check(t, dir)
	if got.stdout != "" || got.stderr != "" {
		t.Errorf("printed %q and %q, want nothing", got.stdout, got.stderr)
	}
	checkUnchanged(t, before, tree(t, parents...))
}

func TestOpenCreatesTheDirectory(t *testing.T) {
	dir, _ := initHome(t)
	got := openIn(t, 0, true, true, "y\n\n")
	got.check(t, dir)
	// All of it is there to read before the TUI takes the screen.
	contains(t, "the output before the TUI", got.before, dir, "created "+filepath.Join(dir, "AGENTS.md"),
		"wrote "+filepath.Join(dir, ".claude/settings.json"), "Press Enter")
	contains(t, "the output before the TUI", got.before, harnessNames...)
	if stdout, stderr := initIn(t, 0, "init"); !strings.HasPrefix(stdout, "nothing to change\n") || stderr != "" {
		t.Errorf("init after it printed %q and %q, want nothing left to do", stdout, stderr)
	}
}

// Once the directory exists, --dir can turn out to lead to ~/.chantier (DEC-24).
func TestOpenUsesTheUsualPathOfANewDirectory(t *testing.T) {
	dir, _ := initHome(t)
	link := filepath.Join(t.TempDir(), "home")
	symlink(t, filepath.Dir(dir), link)
	openIn(t, 0, true, true, "yes\n\n", "--dir", filepath.Join(link, home.DirName)).check(t, dir)
}

func TestOpenDeclined(t *testing.T) {
	// The input can end anywhere, so an answer counts once its line ends.
	for _, typed := range []string{"", "\n", "n\n", "no\n", "what\n", "y"} {
		dir, stateDir := initHome(t)
		parents := []string{filepath.Dir(dir), filepath.Dir(stateDir)}
		before := tree(t, parents...)
		got := openIn(t, 0, true, true, typed)
		got.check(t)
		contains(t, "the question", got.stdout, dir)
		if got.stderr != "" {
			t.Errorf("after %q, printed %q on stderr, want nothing", typed, got.stderr)
		}
		checkUnchanged(t, before, tree(t, parents...))
	}
}

func TestOpenWhenInitFails(t *testing.T) {
	dir, stateDir := initHome(t)
	t.Setenv("PATH", t.TempDir()) // no git
	parents := []string{filepath.Dir(dir), filepath.Dir(stateDir)}
	before := tree(t, parents...)
	_, want := initIn(t, 1, "init")
	got := openIn(t, 1, true, true, "y\n\n")
	got.check(t)
	if got.stderr != want {
		t.Errorf("printed %q on stderr, want what init says: %q", got.stderr, want)
	}
	checkUnchanged(t, before, tree(t, parents...))
}

func TestOpenRefusesWhatIsNoDirectory(t *testing.T) {
	for name, prepare := range map[string]func(dir string){
		"a file":      func(dir string) { put(t, dir, "mine") },
		"a dead link": func(dir string) { symlink(t, filepath.Join(filepath.Dir(dir), "gone"), dir) },
	} {
		t.Run(name, func(t *testing.T) {
			dir, _ := initHome(t)
			prepare(dir)
			before := tree(t, filepath.Dir(dir))
			got := openIn(t, 1, true, true, "y\n\n")
			got.check(t)
			contains(t, "stderr", got.stderr, dir)
			if got.stdout != "" {
				t.Errorf("printed %q on stdout, want nothing", got.stdout)
			}
			checkUnchanged(t, before, tree(t, filepath.Dir(dir)))
		})
	}
}

func TestOpenReportsAFailedTUI(t *testing.T) {
	dir, _ := initHome(t)
	put(t, filepath.Join(dir, "AGENTS.md"), "")
	oldIsTerminal, oldRunTUI := isTerminal, runTUI
	defer func() { isTerminal, runTUI = oldIsTerminal, oldRunTUI }()
	isTerminal = func(any) bool { return true }
	runTUI = func(string, string, io.Reader, io.Writer) error { return errors.New("no screen") }
	if _, stderr := initIn(t, 1); !strings.Contains(stderr, "no screen") {
		t.Errorf("printed %q on stderr, want the TUI's error", stderr)
	}
}
