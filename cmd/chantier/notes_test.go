package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"go.yaml.in/yaml/v3"

	"github.com/chocs-cat/chantier/internal/frontmatter"
	"github.com/chocs-cat/chantier/internal/home"
	"github.com/chocs-cat/chantier/internal/shell"
)

// sessionVariables are what harnesses set for the commands they run.
var sessionVariables = []string{"CLAUDE_CODE_SESSION_ID", "CODEX_THREAD_ID", "ANTIGRAVITY_CONVERSATION_ID"}

// noteHome sets up a home without a chantier directory, outside any session,
// and returns the default directory's path.
func noteHome(t *testing.T) string {
	t.Helper()
	dir, _ := initHome(t)
	for _, name := range sessionVariables {
		t.Setenv(name, "")
	}
	return dir
}

// noteIn runs the command with a note on standard input.
func noteIn(t *testing.T, status int, note string, args ...string) (stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	if code := run(args, strings.NewReader(note), &out, &errOut); code != status {
		t.Fatalf("run(%q) = %d, want %d; it printed %q and %q", args, code, status, out.String(), errOut.String())
	}
	return out.String(), errOut.String()
}

// noteFile returns the fields and the body of the note whose path was printed.
func noteFile(t *testing.T, stdout string) (map[string]any, string) {
	t.Helper()
	front, body, ok := frontmatter.Split([]byte(read(t, strings.TrimSuffix(stdout, "\n"))))
	if !ok {
		t.Fatalf("printed %q, which isn't the path of a note", stdout)
	}
	var fields map[string]any
	if err := yaml.Unmarshal(front, &fields); err != nil {
		t.Fatal(err)
	}
	return fields, string(body)
}

func TestNotesAdd(t *testing.T) {
	standard := noteHome(t)
	other := filepath.Join(t.TempDir(), "it's a $HOME; dir")
	leadsTo := t.TempDir()
	symlink(t, leadsTo, standard)
	if err := os.Mkdir(other, 0o700); err != nil {
		t.Fatal(err)
	}
	from := t.TempDir()
	t.Chdir(from)
	tests := []struct {
		name, env string
		args      []string
		want      string // the chantier directory in the path printed
	}{
		{"a linked default", "", nil, standard},
		{"--dir where the default leads", "", []string{"--dir", leadsTo}, standard},
		{"--dir", "", []string{"--dir", other}, other},
		{home.EnvVar, other, nil, other},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv(home.EnvVar, test.env)
			stdout, stderr := noteIn(t, 0, "Look here.\n", append(test.args, "notes", "add", "--subject", "A subject")...)
			if stderr != "" || strings.Count(stdout, "\n") != 1 || filepath.Dir(stdout) != filepath.Join(test.want, "notes") {
				t.Fatalf("printed %q and %q, want only a path in %s/notes", stdout, stderr, test.want)
			}
			fields, body := noteFile(t, stdout)
			if body != "Look here.\n" || fields["subject"] != "A subject" || fields["dir"] != from || fields["created"] == nil {
				t.Errorf("the note has %v and %q, want the subject, the directory %s, a time and the text", fields, body, from)
			}
		})
	}
}

func TestNotesAddSession(t *testing.T) {
	dir := noteHome(t)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		set     []string
		harness any
	}{
		{"none", nil, nil},
		{"claude code", sessionVariables[:1], "claude-code"},
		{"codex", sessionVariables[1:2], "codex"},
		{"antigravity", sessionVariables[2:], "antigravity"},
		{"two", sessionVariables[:2], nil},
		{"all", sessionVariables, nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			for _, name := range test.set {
				t.Setenv(name, "0123")
			}
			stdout, _ := noteIn(t, 0, "x", "notes", "add", "--subject", "x")
			fields, _ := noteFile(t, stdout)
			var session any
			if test.harness != nil {
				session = "0123"
			}
			if fields["harness"] != test.harness || fields["session"] != session {
				t.Errorf("the note has %v, want the harness %v and the session %v", fields, test.harness, session)
			}
			if _, has := fields["harness"]; has != (test.harness != nil) {
				t.Errorf("the note has %v, want no field for what chantier can't tell", fields)
			}
		})
	}
}

func TestNotesAddFails(t *testing.T) {
	dir := noteHome(t)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, note string
		args       []string
		status     int
		want       string
	}{
		{"no subject", "x", nil, 1, "subject"},
		{"an empty note", "", []string{"--subject", "x"}, 1, "empty"},
		{"an argument", "x", []string{"--subject", "two", "words"}, 2, "words"},
		{"an unknown option", "x", []string{"--title", "x"}, 2, "title"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			stdout, stderr := noteIn(t, test.status, test.note, append([]string{"notes", "add"}, test.args...)...)
			if stdout != "" {
				t.Errorf("printed %q on stdout, want nothing", stdout)
			}
			contains(t, "stderr", stderr, test.want)
		})
	}
	var stdout, stderr bytes.Buffer
	broken := iotest.ErrReader(errors.New("broken pipe"))
	if code := run([]string{"notes", "add", "--subject", "x"}, broken, &stdout, &stderr); code != 1 || stdout.Len() != 0 {
		t.Errorf("with a note that can't be read, run() = %d and printed %q", code, stdout.String())
	}
	if len(tree(t, dir)) != 1 {
		t.Errorf("it left %v in the chantier directory", tree(t, dir))
	}
}

// unread fails the test when the command reads the note.
type unread struct{ t *testing.T }

func (r unread) Read([]byte) (int, error) {
	r.t.Error("it read the note first")
	return 0, io.EOF
}

func TestNotesAddChecksBeforeReading(t *testing.T) {
	for name, test := range map[string]struct {
		subject string
		prepare func(dir string)
		want    string
	}{
		"a bad subject":         {"two\nlines", func(dir string) { put(t, filepath.Join(dir, "AGENTS.md"), "") }, "line break"},
		"no chantier directory": {"x", func(string) {}, "chantier init"},
		"notes that is a file":  {"x", func(dir string) { put(t, filepath.Join(dir, "notes"), "mine") }, "isn't a directory"},
		"notes that leads astray": {"x", func(dir string) {
			put(t, filepath.Join(dir, "AGENTS.md"), "")
			symlink(t, "gone", filepath.Join(dir, "notes"))
		}, "leads nowhere"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := noteHome(t)
			test.prepare(dir)
			before := tree(t, filepath.Dir(dir))
			var stdout, stderr bytes.Buffer
			if code := run([]string{"notes", "add", "--subject", test.subject}, unread{t}, &stdout, &stderr); code != 1 || stdout.Len() != 0 {
				t.Errorf("run() = %d and printed %q, want 1 and nothing", code, stdout.String())
			}
			contains(t, "stderr", stderr.String(), test.want)
			checkUnchanged(t, before, tree(t, filepath.Dir(dir)))
		})
	}
}

// Without a chantier directory the command creates nothing, and the command it
// names creates the directory it looked for (DEC-23).
func TestNotesAddWithoutADirectory(t *testing.T) {
	for _, place := range []string{"the default", "--dir", home.EnvVar} {
		t.Run(place, func(t *testing.T) {
			dir := noteHome(t)
			want := "chantier init"
			var args []string
			if place != "the default" {
				dir = filepath.Join(t.TempDir(), "it's a $HOME; dir")
				want = "chantier --dir " + shell.Quote(dir) + " init"
			}
			switch place {
			case "--dir":
				args = []string{"--dir", dir}
			case home.EnvVar:
				t.Setenv(home.EnvVar, dir)
			}
			stdout, stderr := noteIn(t, 1, "x", append(args, "notes", "add", "--subject", "x")...)
			if stdout != "" {
				t.Errorf("printed %q on stdout, want nothing", stdout)
			}
			if _, err := os.Lstat(dir); !os.IsNotExist(err) {
				t.Errorf("it made something of %s", dir)
			}
			commands := printedCommands(stderr)
			if len(commands) != 1 || commands[0] != want {
				t.Fatalf("stderr %q names the commands %q, want %q", stderr, commands, want)
			}
			runInShell(t, commands[0])
			noteIn(t, 0, "x", append(args, "notes", "add", "--subject", "x")...)
		})
	}
}
