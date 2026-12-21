package main

import (
	"bytes"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/chocs-cat/chantier/internal/flock"
	"github.com/chocs-cat/chantier/internal/home"
	"github.com/chocs-cat/chantier/internal/manifest"
	"github.com/chocs-cat/chantier/internal/shell"
)

// doctorHome is initHome with chantier on the PATH, and no harness's own files.
func doctorHome(t *testing.T) (dir, stateDir string) {
	t.Helper()
	dir, stateDir = initHome(t)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	bin := t.TempDir()
	symlink(t, os.Args[0], filepath.Join(bin, "chantier"))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir, stateDir
}

// doctorIn runs `chantier doctor`, checks its exit status, and returns the
// problems and the notes it printed, a problem's further lines included.
func doctorIn(t *testing.T, status int, args ...string) (problems, notes []string) {
	t.Helper()
	stdout, stderr := initIn(t, status, append(args, "doctor")...)
	if stderr != "" {
		t.Errorf("printed %q on stderr, want nothing", stderr)
	}
	return split(stdout)
}

func split(stdout string) (problems, notes []string) {
	list := &notes
	for line := range strings.Lines(stdout) {
		if text, ok := strings.CutPrefix(line, "problem: "); ok {
			list = &problems
			problems = append(problems, text)
		} else if text, ok := strings.CutPrefix(line, "note: "); ok {
			list = &notes
			notes = append(notes, text)
		} else if len(*list) > 0 {
			(*list)[len(*list)-1] += line
		}
	}
	return problems, notes
}

// doctorNames returns the rendered files that doctor says aren't as they should
// be, relative to dir.
func doctorNames(t *testing.T, dir string) []string {
	t.Helper()
	var out, errOut bytes.Buffer
	run([]string{"--dir", dir, "doctor"}, strings.NewReader(""), &out, &errOut)
	problems, _ := split(out.String())
	var names []string
	for _, problem := range problems {
		if !strings.HasPrefix(problem, "the rendered files") {
			continue
		}
		for line := range strings.Lines(problem) {
			if rest, ok := strings.CutPrefix(line, "  "+dir+"/"); ok {
				name, _, _ := strings.Cut(rest, ": ")
				names = append(names, name)
			}
		}
	}
	return names
}

func TestDoctorAfterInit(t *testing.T) {
	dir, stateDir := doctorHome(t)
	initIn(t, 0, "init")
	before := tree(t, filepath.Dir(dir), stateDir)
	stdout, _ := initIn(t, 0, "doctor")
	if problems, _ := split(stdout); len(problems) > 0 {
		t.Errorf("found the problems %q, want none", problems)
	}
	contains(t, "the output", stdout, "no problem found in "+dir)
	checkUnchanged(t, before, tree(t, filepath.Dir(dir), stateDir))
}

// Each case breaks one thing in a directory that init made.
func TestDoctorNamesWhatIsBroken(t *testing.T) {
	path := func(name string) func(string) string {
		return func(dir string) string { return filepath.Join(dir, name) }
	}
	gone := func(name string) func(*testing.T, string) {
		return func(t *testing.T, dir string) { remove(t, filepath.Join(dir, name)) }
	}
	content := func(name, text string) func(*testing.T, string) {
		return func(t *testing.T, dir string) { put(t, filepath.Join(dir, name), text) }
	}
	linked := func(name string) func(*testing.T, string) {
		return func(t *testing.T, dir string) {
			if err := os.Rename(filepath.Join(dir, name), filepath.Join(dir, "elsewhere")); err != nil {
				t.Fatal(err)
			}
			symlink(t, "elsewhere", filepath.Join(dir, name))
		}
	}
	unlink := func(name string) func(*testing.T, string) {
		return func(t *testing.T, dir string) {
			remove(t, filepath.Join(dir, name))
			if err := os.Rename(filepath.Join(dir, "elsewhere"), filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
		}
	}
	tests := []struct {
		name   string
		change func(t *testing.T, dir string)
		what   func(dir string) string // what the problem names
		says   string
		// byHand is what the problem says to do besides running the command it
		// prints, if any.
		byHand func(t *testing.T, dir string)
		// also is set when more than one problem comes of it.
		also bool
	}{
		{name: "no directory", change: gone(""), what: path(""), says: "no chantier directory"},
		{name: "a file for a directory", change: func(t *testing.T, dir string) {
			remove(t, dir)
			put(t, dir, "")
		}, what: path(""), says: "isn't a directory", byHand: gone("")},
		{name: "a directory that leads nowhere", change: func(t *testing.T, dir string) {
			symlink(t, "nowhere", dir)
		}, what: path(""), says: "leads nowhere", byHand: gone("")},
		{name: "no manifest", change: gone(manifest.Name), what: path(manifest.Name), says: "missing"},
		{name: "a manifest that leads nowhere", change: func(t *testing.T, dir string) {
			symlink(t, "nowhere", filepath.Join(dir, manifest.Name))
		}, what: path(manifest.Name), says: "leads nowhere", byHand: gone(manifest.Name)},
		{name: "no repository", change: gone(".git"), what: path(".git"), says: "missing"},
		{name: "not a repository", change: func(t *testing.T, dir string) {
			remove(t, filepath.Join(dir, ".git"))
			put(t, filepath.Join(dir, ".git/x"), "")
		}, what: path(".git"), says: "isn't a git repository", byHand: gone(".git")},
		{name: "no .gitignore", change: gone(".gitignore"), what: path(".gitignore"), says: "missing"},
		{
			name: "a .gitignore that misses a file", change: content(".gitignore", strings.ReplaceAll(starterIgnore, "/.mcp.json\n", "")),
			what: path(".gitignore"), says: "add /.mcp.json", byHand: content(".gitignore", starterIgnore),
		},
		{name: "no CLAUDE.md", change: gone("CLAUDE.md"), what: path("CLAUDE.md"), says: "missing"},
		{
			name: "a CLAUDE.md without the import", change: content("CLAUDE.md", "mine"),
			what: path("CLAUDE.md"), says: "@AGENTS.md", byHand: content("CLAUDE.md", "@AGENTS.md\nmine"),
		},
		{name: "a folder for AGENTS.md", change: func(t *testing.T, dir string) {
			remove(t, filepath.Join(dir, "AGENTS.md"))
			put(t, filepath.Join(dir, "AGENTS.md/x"), "")
		}, what: path("AGENTS.md"), says: "isn't a file", byHand: gone("AGENTS.md")},
		{name: "no skills for Claude Code", change: gone(".claude/skills"), what: path(".claude/skills"), says: "missing"},
		{name: "other skills for Claude Code", change: func(t *testing.T, dir string) {
			remove(t, filepath.Join(dir, ".claude/skills"))
			put(t, filepath.Join(dir, ".claude/skills/x"), "")
		}, what: path(".claude/skills"), says: "doesn't lead to", byHand: gone(".claude/skills")},
		{name: "a file for the skills", change: func(t *testing.T, dir string) {
			remove(t, filepath.Join(dir, ".agents/skills"))
			put(t, filepath.Join(dir, ".agents/skills"), "")
		}, what: path(".agents/skills"), says: "isn't a folder", byHand: gone(".agents/skills")},
		{name: "a linked .claude", change: linked(".claude"), what: path(".claude"), says: "symbolic link", byHand: unlink(".claude"), also: true},
		{name: "a linked .agents", change: linked(".agents"), what: path(".agents"), says: "symbolic link", byHand: unlink(".agents"), also: true},

		{name: "an error in the manifest", change: content(manifest.Name, "spec = 1\nnope = 1\n"), what: path(manifest.Name), says: "nope", byHand: content(manifest.Name, "spec = 1\n")},
		{
			name: "a table that can't be rendered", change: content(manifest.Name, "spec = 1\nharnesses.claude-code.settings.day = 2026-12-21\n"),
			what: path(manifest.Name), says: "settings.day", byHand: content(manifest.Name, "spec = 1\n"),
		},
		{name: "an error in the record", change: func(t *testing.T, _ string) {
			put(t, recordPath(), "{")
		}, what: func(string) string { return recordPath() }, says: "render record", byHand: func(t *testing.T, _ string) {
			remove(t, recordPath())
		}},
		{name: "a rendered file changed by hand", change: content(".claude/settings.json", "{}"), what: path(".claude/settings.json"), says: "changed since"},
		{name: "a rendered file missing", change: gone(".codex/config.toml"), what: path(".codex/config.toml"), says: "missing"},
		{name: "a manifest changed since", change: content(manifest.Name, "spec = 1\nharnesses.codex.config.a = 1\n"), what: path(".codex/config.toml"), says: manifest.Name},
		{name: "a harness turned off since", change: content(manifest.Name, "spec = 1\nharnesses.enabled = ['claude-code', 'codex']\n"), what: path(".agents/hooks.json"), says: "no longer"},
		{name: "a folder for a rendered file", change: func(t *testing.T, dir string) {
			remove(t, filepath.Join(dir, ".codex/config.toml"))
			put(t, filepath.Join(dir, ".codex/config.toml/x"), "")
		}, what: path(".codex/config.toml"), says: "move the others away", byHand: gone(".codex/config.toml")},

		{name: "no chantier on the PATH", change: func(t *testing.T, _ string) {
			// Only git: the machine may have a chantier of its own.
			git, err := exec.LookPath("git")
			if err != nil {
				t.Fatal(err)
			}
			bin := t.TempDir()
			symlink(t, git, filepath.Join(bin, "git"))
			t.Setenv("PATH", bin)
		}, what: func(string) string { return "PATH of this shell" }, says: filepath.Dir(os.Args[0]), byHand: func(t *testing.T, _ string) {
			bin := t.TempDir()
			symlink(t, os.Args[0], filepath.Join(bin, "chantier"))
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir, stateDir := doctorHome(t)
			initIn(t, 0, "init")
			tt.change(t, dir)
			parents := []string{filepath.Dir(dir), filepath.Dir(stateDir)}
			before := tree(t, parents...)
			problems, _ := doctorIn(t, 1)
			checkUnchanged(t, before, tree(t, parents...))
			if len(problems) != 1 && !tt.also {
				t.Errorf("found %d problems, want one: %q", len(problems), problems)
			}
			contains(t, "the problem", problems[0], filepath.Clean(tt.what(dir)), tt.says)

			// Doing what it says fixes it.
			if tt.byHand != nil {
				tt.byHand(t, dir)
			}
			for _, command := range printedCommands(problems[0]) {
				runInShell(t, command)
			}
			if problems, _ := doctorIn(t, 0); len(problems) > 0 {
				t.Errorf("still finds %q", problems)
			}
		})
	}
}

const starterIgnore = `/.mcp.json
/.claude/settings.json
/.codex/config.toml
/.agents/hooks.json
/.agents/mcp_config.json
/.claude/settings.local.json
/.claude/worktrees/
/.claude/agent-memory-local/
.chantier-*.tmp
`

func recordPath() string {
	return filepath.Join(os.Getenv("XDG_STATE_HOME"), "chantier", recordFile)
}

func TestDoctorLeavesOptionalEntriesAlone(t *testing.T) {
	tests := []struct {
		name   string
		change func(t *testing.T, dir string)
	}{
		{"no instructions and no skills", func(t *testing.T, dir string) {
			for _, name := range []string{"AGENTS.md", "CLAUDE.md", ".agents/skills", ".claude/skills"} {
				remove(t, filepath.Join(dir, name))
			}
		}},
		{"no Claude Code", func(t *testing.T, dir string) {
			put(t, filepath.Join(dir, manifest.Name), "spec = 1\nharnesses.enabled = ['codex']\n")
			renderIn(t, 0, dir)
			remove(t, filepath.Join(dir, "CLAUDE.md"))
			remove(t, filepath.Join(dir, ".claude"))
		}},
		{"nothing rendered, so nothing to ignore", func(t *testing.T, dir string) {
			put(t, filepath.Join(dir, manifest.Name), "spec = 1\nharnesses.enabled = []\n")
			renderIn(t, 0, dir)
			remove(t, filepath.Join(dir, ".gitignore"))
		}},
		{"files ignored another way", func(t *testing.T, dir string) {
			remove(t, filepath.Join(dir, ".gitignore"))
			put(t, filepath.Join(dir, ".git/info/exclude"), starterIgnore)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir, _ := doctorHome(t)
			initIn(t, 0, "init")
			tt.change(t, dir)
			doctorIn(t, 0)
		})
	}
}

func TestDoctorNamesEverythingAtOnce(t *testing.T) {
	dir, stateDir := doctorHome(t)
	initIn(t, 0, "init")
	put(t, filepath.Join(dir, manifest.Name), "spec = \"s3cr3t")
	put(t, filepath.Join(stateDir, recordFile), "[]")
	put(t, filepath.Join(dir, "CLAUDE.md"), "mine")
	remove(t, filepath.Join(dir, ".gitignore"))
	remove(t, filepath.Join(dir, ".claude/skills"))
	put(t, filepath.Join(dir, ".claude/skills/x"), "")
	git := t.TempDir() // the PATH has nothing else
	t.Setenv("PATH", git)
	remove(t, filepath.Join(dir, ".git"))

	stdout, _ := initIn(t, 1, "doctor")
	problems, notes := split(stdout)
	for _, want := range []string{
		"install git", "chantier.toml: line 1", recordFile, "CLAUDE.md doesn't import", ".claude/skills doesn't lead", "no chantier on the PATH",
	} {
		if !slices.ContainsFunc(problems, func(problem string) bool { return strings.Contains(problem, want) }) {
			t.Errorf("no problem says %q: %q", want, problems)
		}
	}
	contains(t, "the notes", strings.Join(notes, ""), "weren't checked")
	if strings.Contains(stdout, "s3cr3t") {
		t.Errorf("the output quotes the manifest: %q", stdout)
	}
}

func TestDoctorChecksVariables(t *testing.T) {
	dir, _ := doctorHome(t)
	put(t, filepath.Join(dir, manifest.Name), `
spec = 1
harnesses.enabled = ["claude-code", "antigravity"]
[mcp.servers.local]
command = "x"
env = { RENAMED = { env = "TEST_UNSET_ENV" }, SET = { env = "TEST_SET" }, EMPTY = { env = "TEST_EMPTY" }, PLAIN = "plain" }
[mcp.servers.web]
url = "https://example.com"
headers = { X = { env = "TEST_UNSET_HEADER" } }
bearer = { env = "TEST_UNSET_BEARER" }
[mcp.servers.skipped]
url = "https://example.com"
bearer = { env = "TEST_UNSET_SKIPPED" }
only = ["antigravity"]
[mcp.servers.elsewhere]
command = "x"
env = { X = { env = "TEST_UNSET_CODEX" } }
only = ["codex"]
`)
	t.Setenv("TEST_SET", "s3cr3t")
	t.Setenv("TEST_EMPTY", "")
	initIn(t, 0, "init")
	problems, notes := doctorIn(t, 1)
	want := [][2]string{{"TEST_UNSET_ENV", "local"}, {"TEST_UNSET_BEARER", "web"}, {"TEST_UNSET_HEADER", "web"}}
	if len(problems) != len(want) {
		t.Fatalf("found %q, want problems about %q", problems, want)
	}
	for i, problem := range problems {
		contains(t, "a problem", problem, want[i][0]+" isn't set", "this shell", "server "+want[i][1])
	}
	all := strings.Join(slices.Concat(problems, notes), "")
	contains(t, "the notes", strings.Join(notes, ""), "server web is left out for antigravity", "server skipped is left out for antigravity")
	if strings.Contains(all, "s3cr3t") {
		t.Errorf("the output has a variable's value: %q", all)
	}
}

// trustRecords are the files harnesses record trust in, by the harness's title,
// each with the content that trusts PATH, and one that says something else of
// it. OTHER stands for what no output may quote.
var trustRecords = []struct {
	title, harness, file      string
	variable, inVariable      string
	trusts, doesNot, noRecord string
	malformed                 []string
}{
	{
		"Claude Code", "claude-code", ".claude.json", "CLAUDE_CONFIG_DIR", ".claude.json",
		`{"token": "OTHER", "projects": {"PATH": {"hasTrustDialogAccepted": true}}}`,
		`{"token": "OTHER", "projects": {"PATH": {"hasTrustDialogAccepted": false}}}`,
		`{"token": "OTHER"}`,
		[]string{
			``, `null`, `[]`, `{"token": "OTHER`, `{"projects": "OTHER"}`, `{"projects": {"PATH": "OTHER"}}`,
			`{"projects": {"PATH": {"hasTrustDialogAccepted": "OTHER"}}}`,
		},
	},
	{
		"Codex", "codex", ".codex/config.toml", "CODEX_HOME", "config.toml",
		"token = 'OTHER'\n[projects.\"PATH\"]\ntrust_level = 'trusted'\n",
		"token = 'OTHER'\n[projects.\"PATH\"]\ntrust_level = 'untrusted'\n",
		"token = 'OTHER'\n",
		[]string{"token = OTHER", "projects = 'OTHER'", "projects.\"PATH\" = 'OTHER'", "projects.\"PATH\".trust_level = ['OTHER']"},
	},
	{
		"Antigravity", "antigravity", ".gemini/antigravity-cli/settings.json", "", "",
		`{"token": "OTHER", "trustedWorkspaces": ["/OTHER", "PATH"]}`,
		`{"token": "OTHER", "trustedWorkspaces": ["/OTHER"]}`,
		`{"token": "OTHER"}`,
		[]string{``, `{"token": OTHER}`, `{"trustedWorkspaces": "OTHER"}`, `{"trustedWorkspaces": {"PATH": "OTHER"}}`},
	},
}

func TestDoctorReadsTrust(t *testing.T) {
	const (
		fine = iota
		problem
		note
	)
	for _, r := range trustRecords {
		// check writes the record, with path for PATH, and checks what doctor
		// says of trust in the harness.
		check := func(t *testing.T, dir, file, content, path string, want int) {
			t.Helper()
			put(t, file, strings.ReplaceAll(content, "PATH", path))
			before := tree(t, filepath.Dir(file))
			status := 0
			if want == problem {
				status = 1
			}
			stdout, _ := initIn(t, status, "doctor")
			checkUnchanged(t, before, tree(t, filepath.Dir(file)))
			if strings.Contains(stdout, "OTHER") {
				t.Errorf("the output quotes the file: %q", stdout)
			}
			problems, notes := split(stdout)
			about := func(list []string) (found []string) {
				for _, text := range list {
					if strings.Contains(text, "trust") && strings.Contains(text, r.title) {
						found = append(found, text)
					}
				}
				return found
			}
			if got := about(problems); len(got) != len(problems) || (len(got) == 1) != (want == problem) {
				t.Errorf("with %q, the problems are %q", content, problems)
			} else if want == problem {
				contains(t, "the problem", got[0], "`cd "+shell.Quote(dir)+" && ")
			}
			if got := about(notes); (len(got) == 1) != (want == note) {
				t.Errorf("with %q, the notes about trust are %q", content, got)
			} else if want == note {
				contains(t, "the note", got[0], file)
			}
		}
		// start returns a chantier directory for the harness alone, and the
		// file it records trust in.
		start := func(t *testing.T) (dir, file string) {
			dir, _ = doctorHome(t)
			put(t, filepath.Join(dir, manifest.Name), "spec = 1\nharnesses.enabled = ['"+r.harness+"']\n")
			initIn(t, 0, "init")
			return dir, filepath.Join(filepath.Dir(dir), r.file)
		}
		t.Run(r.title, func(t *testing.T) {
			dir, file := start(t)
			check(t, dir, file, r.trusts, dir, fine)
			check(t, dir, file, r.doesNot, dir, problem)
			check(t, dir, file, r.noRecord, dir, problem)
			check(t, dir, file, r.trusts, filepath.Dir(dir), problem) // a parent
			for _, content := range r.malformed {
				check(t, dir, file, content, dir, note)
			}
			remove(t, file)
			_, notes := doctorIn(t, 0)
			contains(t, "the notes", strings.Join(notes, ""), "whether "+r.title+" trusts", file)
			for _, other := range trustRecords {
				if other.title != r.title && strings.Contains(strings.Join(notes, ""), other.title) {
					t.Errorf("the notes %q mention %s, which isn't enabled", notes, other.title)
				}
			}
		})
		t.Run(r.title+", through a link", func(t *testing.T) {
			link, _ := doctorHome(t)
			target, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			symlink(t, target, link)
			put(t, filepath.Join(target, manifest.Name), "spec = 1\nharnesses.enabled = ['"+r.harness+"']\n")
			initIn(t, 0, "init")
			file := filepath.Join(filepath.Dir(link), r.file)
			check(t, link, file, r.trusts, target, fine)
			check(t, link, file, r.trusts, link, fine)
		})
		if r.variable != "" {
			t.Run(r.title+", elsewhere", func(t *testing.T) {
				dir, file := start(t)
				put(t, file, strings.ReplaceAll(r.trusts, "PATH", dir))
				elsewhere := t.TempDir()
				t.Setenv(r.variable, elsewhere)
				check(t, dir, filepath.Join(elsewhere, r.inVariable), r.doesNot, dir, problem)
				check(t, dir, filepath.Join(elsewhere, r.inVariable), r.trusts, dir, fine)
			})
		}
	}
}

// Two approvals are always notes, where they apply.
func TestDoctorNotesApprovals(t *testing.T) {
	const review, approve = "reviewed its session hook in Codex", "approved the servers in .mcp.json"
	tests := []struct {
		manifest        string
		review, approve bool
	}{
		{"spec = 1\n", true, false},
		{"spec = 1\nsessions.record = false\n", false, false},
		{"spec = 1\nmcp.servers.x.command = 'x'\n", true, true},
		{"spec = 1\nmcp.servers.x = { command = 'x', only = ['codex'] }\n", true, false},
		{"spec = 1\nharnesses.enabled = ['antigravity']\nmcp.servers.x.command = 'x'\n", false, false},
	}
	for _, tt := range tests {
		dir, _ := doctorHome(t)
		put(t, filepath.Join(dir, manifest.Name), tt.manifest)
		initIn(t, 0, "init")
		_, notes := doctorIn(t, 0)
		all := strings.Join(notes, "")
		if got := strings.Contains(all, review); got != tt.review {
			t.Errorf("with %q, the note about Codex's hook is there: %v, want %v", tt.manifest, got, tt.review)
		}
		if got := strings.Contains(all, approve); got != tt.approve {
			t.Errorf("with %q, the note about Claude Code's servers is there: %v, want %v", tt.manifest, got, tt.approve)
		}
	}
}

func TestDoctorWithoutAStateDirectory(t *testing.T) {
	dir, stateDir := doctorHome(t)
	initIn(t, 0, "init")
	remove(t, stateDir)
	before := tree(t, dir, filepath.Dir(stateDir))
	// The files hold what a render would write, so it has nothing to do.
	doctorIn(t, 0)
	if after := tree(t, dir, filepath.Dir(stateDir)); !maps.Equal(before, after) {
		t.Errorf("the disk was %q and is %q", slices.Sorted(maps.Keys(before)), slices.Sorted(maps.Keys(after)))
	}
}

func TestDoctorDoesNotWaitForARender(t *testing.T) {
	_, stateDir := doctorHome(t)
	initIn(t, 0, "init")
	lock, err := os.Open(filepath.Join(stateDir, lockFile))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lock.Close() }()
	if err := flock.Lock(lock, 0); err != nil {
		t.Fatal(err)
	}
	// A render would wait for 30 seconds, then fail.
	doctorIn(t, 0)
}

// The directory is one, however it is named.
func TestDoctorWhereTheLinkLeads(t *testing.T) {
	for _, name := range []string{"~/.chantier", home.EnvVar} {
		t.Run(name, func(t *testing.T) {
			link, _ := doctorHome(t)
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
			for _, command := range []string{"chantier doctor", "chantier --dir . doctor"} {
				contains(t, command, runInShellAt(t, target, setting+command), "no problem found in "+link)
			}
		})
	}
}

func TestDoctorRefusals(t *testing.T) {
	doctorHome(t)
	for _, arg := range []string{"here", "--force"} {
		stdout, stderr := initIn(t, 2, "doctor", arg)
		contains(t, "stderr", stderr, strings.TrimLeft(arg, "-"))
		if stdout != "" {
			t.Errorf("printed %q on stdout, want nothing", stdout)
		}
	}
	t.Setenv(home.EnvVar, "relative")
	_, stderr := initIn(t, 1, "doctor")
	contains(t, "stderr", stderr, home.EnvVar)
}
