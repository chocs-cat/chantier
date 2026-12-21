package main

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/chocs-cat/chantier/internal/home"
	"github.com/chocs-cat/chantier/internal/manifest"
	"github.com/chocs-cat/chantier/internal/shell"
)

// The commands chantier tells the user to run work as they are, copied into a
// shell somewhere else.

// printedCommands returns the chantier commands in the text, in order.
func printedCommands(text string) []string {
	var commands []string
	for _, match := range regexp.MustCompile("`(chantier [^`]*)`").FindAllStringSubmatch(text, -1) {
		commands = append(commands, match[1])
	}
	return commands
}

// runInShell runs the command in a shell, in another directory and without
// CHANTIER_HOME, and returns what it printed on standard output.
func runInShell(t *testing.T, command string) string {
	t.Helper()
	return runInShellAt(t, t.TempDir(), command)
}

func runInShellAt(t *testing.T, cwd, command string) string {
	t.Helper()
	// Go there with cd, as a user does, so PWD is the path as it was given.
	command = "cd " + shell.Quote(cwd) + " && " + command
	bin := t.TempDir()
	symlink(t, os.Args[0], filepath.Join(bin, "chantier"))
	cmd := chantier(t, []string{
		home.EnvVar + "=",
		"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"GORACE=atexit_sleep_ms=0", // or each process waits a second to exit
	})
	cmd.Path, cmd.Args = "/bin/sh", []string{"sh", "-c", command}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s: %v, stderr %q", command, err, stderr.String())
	}
	return string(out)
}

func TestPrintedCommandsNameTheDirectory(t *testing.T) {
	const settings = ".claude/settings.json"
	// Each prepares a directory for a command to print others about.
	tests := []struct {
		name    string
		command string
		status  int
		prepare func(t *testing.T, dir string)
		want    []string // the commands printed, without --dir
	}{
		{"render", "render", 1, func(t *testing.T, dir string) {
			put(t, filepath.Join(dir, manifest.Name), "spec = 1\n")
			put(t, filepath.Join(dir, settings), "{}")
		}, []string{"render --force"}},
		{"init", "init", 1, func(t *testing.T, dir string) {
			put(t, filepath.Join(dir, settings), "{}")
		}, []string{"render --force", "init"}},
		{"doctor, with files in the way", "doctor", 1, func(t *testing.T, dir string) {
			initIn(t, 0, "--dir", dir, "init")
			put(t, filepath.Join(dir, settings), "{}")
		}, []string{"render --force"}},
		{"init, with entries that don't work", "init", 0, func(t *testing.T, dir string) {
			put(t, filepath.Join(dir, ".git/x"), "")
			put(t, filepath.Join(dir, ".claude/skills/x"), "")
		}, []string{"init", "init"}},
	}
	// Each says where the directory is, and returns it with the arguments that
	// go before the command.
	places := []struct {
		name  string
		short bool // the commands go without --dir
		set   func(t *testing.T, standard, other string) (dir string, args []string)
	}{
		{"the default", true, func(_ *testing.T, standard, _ string) (string, []string) { return standard, nil }},
		{"--dir with the default", true, func(_ *testing.T, standard, _ string) (string, []string) {
			return standard, []string{"--dir", standard}
		}},
		{"--dir", false, func(_ *testing.T, _, other string) (string, []string) { return other, []string{"--dir", other} }},
		{"CHANTIER_HOME", false, func(t *testing.T, _, other string) (string, []string) {
			t.Setenv(home.EnvVar, other)
			return other, nil
		}},
		{"--dir with the default, away from CHANTIER_HOME", false, func(t *testing.T, standard, other string) (string, []string) {
			t.Setenv(home.EnvVar, other)
			return standard, []string{"--dir", standard}
		}},
	}
	for _, test := range tests {
		for _, place := range places {
			t.Run(test.name+"/"+place.name, func(t *testing.T) {
				standard, _ := initHome(t)
				other := filepath.Join(t.TempDir(), "it's a $HOME; dir")
				dir, args := place.set(t, standard, other)
				test.prepare(t, dir)
				stdout, stderr := initIn(t, test.status, append(args, test.command)...)
				if test.command == "doctor" {
					stderr = stdout // where it prints what it finds
				}

				var want []string
				for _, command := range test.want {
					if !place.short {
						command = "--dir " + shell.Quote(dir) + " " + command
					}
					want = append(want, "chantier "+command)
				}
				commands := printedCommands(stderr)
				if !slices.Equal(commands, want) {
					t.Fatalf("stderr names the commands %q, want %q: %s", commands, want, stderr)
				}
				if test.status == 0 {
					// What the messages say to do before running it.
					remove(t, filepath.Join(dir, ".git"))
					remove(t, filepath.Join(dir, ".claude/skills"))
				}
				var out strings.Builder
				for _, command := range commands {
					out.WriteString(runInShell(t, command))
				}
				changed := filepath.Join(dir, settings)
				if test.status == 0 {
					changed = filepath.Join(dir, ".claude/skills")
				}
				contains(t, "the commands' output", out.String(), " "+changed)
				if dir != standard {
					if _, err := os.Lstat(standard); !os.IsNotExist(err) {
						t.Errorf("the commands made something of %s", standard)
					}
				} else if _, err := os.Lstat(other); !os.IsNotExist(err) {
					t.Errorf("the commands made something of %s", other)
				}
			})
		}
	}
}

// With files --force doesn't replace among those in the way, the steps still
// work in the order they are printed.
func TestInitAdviceOrder(t *testing.T) {
	dir, _ := initHome(t)
	put(t, filepath.Join(dir, ".claude/settings.json"), "{}")
	put(t, filepath.Join(dir, ".codex/config.toml/x"), "")
	_, stderr := initIn(t, 1, "init")
	move, force := strings.Index(stderr, "move the others away"), strings.Index(stderr, "render --force`")
	if move < 0 || force < move {
		t.Errorf("stderr is %q, want it to say to move files away before the forced render", stderr)
	}
}

// The files chantier writes name commands that work from the directory,
// wherever it is.
func TestCommandsInStarterFiles(t *testing.T) {
	standard, _ := initHome(t)
	dir := filepath.Join(t.TempDir(), "moved here")
	initIn(t, 0, "--dir", dir, "init")
	settings := filepath.Join(dir, ".claude/settings.json")
	for _, name := range []string{"AGENTS.md", manifest.Name} {
		commands := printedCommands(read(t, filepath.Join(dir, name)))
		if len(commands) != 1 {
			t.Fatalf("%s names the commands %q, want one", name, commands)
		}
		remove(t, settings)
		runInShellAt(t, dir, commands[0])
		if read(t, settings) == "" {
			t.Errorf("%s's command, %s, didn't render %s", name, commands[0], dir)
		}
	}
	header, _, _ := strings.Cut(read(t, filepath.Join(dir, ".codex/config.toml")), "\n")
	if !strings.Contains(header, manifest.Name) || strings.Contains(header, "chantier render") {
		t.Errorf("the rendered file starts with %q, want the file to change and no command", header)
	}
	if _, err := os.Lstat(standard); !os.IsNotExist(err) {
		t.Errorf("the commands made something of %s", standard)
	}
}

// A harness starts its shells at the directory's real path, so the command in
// the starter files has to work there when chantier's own path is a link.
func TestStarterCommandWhereTheLinkLeads(t *testing.T) {
	for _, name := range []string{"~/.chantier", home.EnvVar} {
		t.Run(name, func(t *testing.T) {
			link, stateDir := initHome(t)
			setting := ""
			if name == home.EnvVar {
				link = filepath.Join(t.TempDir(), "link")
				t.Setenv(home.EnvVar, link)
				setting = home.EnvVar + "=" + shell.Quote(link) + " "
			}
			target, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			symlink(t, target, link)
			initIn(t, 0, "init")
			commands := printedCommands(read(t, filepath.Join(target, "AGENTS.md")))
			if len(commands) != 1 {
				t.Fatalf("AGENTS.md names the commands %q, want one", commands)
			}

			before := tree(t, target, stateDir)
			for _, command := range []string{commands[0], "chantier render"} {
				runInShellAt(t, target, setting+command)
				if after := tree(t, target, stateDir); !maps.Equal(after, before) {
					t.Errorf("%s changed the directory or the state: %v, want %v", command, after, before)
				}
			}
		})
	}
}
