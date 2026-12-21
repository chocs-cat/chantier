package scaffold

import (
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/chocs-cat/chantier/internal/harness"
	"github.com/chocs-cat/chantier/internal/manifest"
	"github.com/chocs-cat/chantier/internal/render"
)

// entries are what the spec says is created, in a directory that exists.
var entries = []string{
	".git", ".gitignore", "AGENTS.md", "CLAUDE.md", ".agents/skills", ".claude/skills", "chantier.toml",
}

// plainGit keeps the machine's git configuration and environment out of a
// test.
func plainGit(t *testing.T) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
}

func create(t *testing.T, dir string) Result {
	t.Helper()
	s, err := Check(dir)
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Create()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// created returns what was created, relative to dir.
func created(t *testing.T, dir string, r Result) []string {
	t.Helper()
	var names []string
	for _, path := range r.Created {
		name, err := filepath.Rel(dir, path)
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, filepath.ToSlash(name))
	}
	return names
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func link(t *testing.T, target, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
}

// snapshot returns everything under dir, by path: a file's mode, time and
// content, a link's target.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	all := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		value := info.Mode().String()
		switch {
		case info.Mode().IsRegular():
			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			value += " " + info.ModTime().String() + "\n" + string(content)
		case info.Mode()&fs.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			value += " " + target
		}
		all[path] = value
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return all
}

// checkKept fails when something in before is gone or different.
func checkKept(t *testing.T, before, after map[string]string) {
	t.Helper()
	for path, value := range before {
		if after[path] != value {
			t.Errorf("%s was\n%s\nand is\n%s", path, value, after[path])
		}
	}
}

func checkNoTemporaryFiles(t *testing.T, dir string) {
	t.Helper()
	for path := range snapshot(t, dir) {
		if strings.HasSuffix(path, ".tmp") {
			t.Errorf("%s was left behind", path)
		}
	}
}

// git runs git in dir as a user would, and returns what it printed.
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	for _, variable := range os.Environ() {
		if !strings.HasPrefix(variable, "GIT_") || strings.HasPrefix(variable, "GIT_CONFIG_") {
			cmd.Env = append(cmd.Env, variable)
		}
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %q: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// checkOwnRepository checks that dir is the root of a repository of its own,
// with no commit.
func checkOwnRepository(t *testing.T, dir string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(git(t, dir, "rev-parse", "--show-toplevel"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	if root != want {
		t.Errorf("the repository's root is %s, want %s", root, want)
	}
	if got := git(t, dir, "rev-list", "--all", "--count"); got != "0" {
		t.Errorf("the repository has %s commits, want none", got)
	}
}

func TestCreateFromNothing(t *testing.T) {
	plainGit(t)
	dir := filepath.Join(t.TempDir(), "parent", "chantier")
	r := create(t, dir)

	want := append([]string{"."}, entries...)
	if got := created(t, dir, r); !slices.Equal(got, want) {
		t.Errorf("created %q, want %q", got, want)
	}
	if len(r.Problems) != 0 {
		t.Errorf("found the problems %q in a new directory", r.Problems)
	}
	checkOwnRepository(t, dir)
	checkNoTemporaryFiles(t, dir)

	m, err := manifest.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.Harnesses, harness.Names()) || !m.RecordSessions || len(m.Servers) != 0 {
		t.Errorf("the manifest has %+v, want every harness, sessions recorded and no server", m)
	}
	claude, err := os.ReadFile(filepath.Join(dir, "CLAUDE.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(claude), "@AGENTS.md\n") {
		t.Errorf("CLAUDE.md is %q, want it to start with the import", claude)
	}

	before := snapshot(t, dir)
	r = create(t, dir)
	if len(r.Created) != 0 || len(r.Problems) != 0 {
		t.Errorf("a second run did %+v, want nothing", r)
	}
	if after := snapshot(t, dir); !maps.Equal(before, after) {
		t.Errorf("a second run changed the directory from\n%v\nto\n%v", before, after)
	}
}

// The examples in the starter manifest work once they are uncommented.
func TestStarterManifestExamples(t *testing.T) {
	content, err := starters.ReadFile("starter/chantier.toml")
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for line := range strings.Lines(string(content)) {
		if rest, ok := strings.CutPrefix(line, "# "); ok && (rest[0] == '[' || strings.Contains(rest, " = ") && !strings.Contains(rest, "with {")) {
			line = rest
		}
		b.WriteString(line)
	}
	dir := t.TempDir()
	write(t, filepath.Join(dir, manifest.Name), b.String())
	m, err := manifest.Read(dir)
	if err != nil {
		t.Fatalf("%v in\n%s", err, b.String())
	}
	if len(m.Servers) != 2 || len(m.Settings) != 2 {
		t.Errorf("the examples declare %+v, want two servers and settings for two harnesses", m)
	}
}

func TestCreateOnlyWhatIsMissing(t *testing.T) {
	plainGit(t)
	for _, name := range entries {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			create(t, dir)
			if err := os.RemoveAll(filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
			before := snapshot(t, dir)
			// The folder the entry is in changes, but not its mode.
			r := create(t, dir)
			if got := created(t, dir, r); !slices.Equal(got, []string{name}) {
				t.Errorf("created %q, want only %s", got, name)
			}
			if len(r.Problems) != 0 {
				t.Errorf("found the problems %q", r.Problems)
			}
			checkKept(t, before, snapshot(t, dir))
			checkNoTemporaryFiles(t, dir)
		})
	}
}

func TestCreateKeepsWhatIsThere(t *testing.T) {
	const ownRules = ".mcp.json\nsettings.json\nsettings.local.json\nconfig.toml\nhooks.json\nmcp_config.json\nworktrees\nagent-memory-local\n*.tmp\n"
	tests := []struct {
		name    string
		prepare func(t *testing.T, dir string)
		kept    string
		problem string // part of the problem found, or empty when there is none
	}{
		{"instructions", func(t *testing.T, dir string) { write(t, dir+"/AGENTS.md", "mine") }, "AGENTS.md", ""},
		{"instructions that lead nowhere", func(t *testing.T, dir string) { link(t, "gone", dir+"/AGENTS.md") }, "AGENTS.md", "no instructions"},
		{"an import further down", func(t *testing.T, dir string) { write(t, dir+"/CLAUDE.md", "Hello.\nSee @./AGENTS.md first.") }, "CLAUDE.md", ""},
		{"no import", func(t *testing.T, dir string) { write(t, dir+"/CLAUDE.md", "Read AGENTS.md") }, "CLAUDE.md", "doesn't import AGENTS.md"},
		{"an import of another file", func(t *testing.T, dir string) { write(t, dir+"/CLAUDE.md", "@docs/AGENTS.md") }, "CLAUDE.md", "doesn't import AGENTS.md"},
		{"an import in code", func(t *testing.T, dir string) { write(t, dir+"/CLAUDE.md", "`@AGENTS.md`\n```\n @AGENTS.md\n```\n") }, "CLAUDE.md", "doesn't import AGENTS.md"},
		{"a link to the instructions", func(t *testing.T, dir string) { link(t, "AGENTS.md", dir+"/CLAUDE.md") }, "CLAUDE.md", ""},
		{"a CLAUDE.md that leads nowhere", func(t *testing.T, dir string) { link(t, "gone", dir+"/CLAUDE.md") }, "CLAUDE.md", "isn't a file"},
		{"a skill", func(t *testing.T, dir string) { write(t, dir+"/.agents/skills/a/SKILL.md", "mine") }, ".agents/skills", ""},
		{"linked skills", func(t *testing.T, dir string) { link(t, t.TempDir(), dir+"/.agents/skills") }, ".agents/skills", ""},
		{"skills that lead nowhere", func(t *testing.T, dir string) { link(t, "gone", dir+"/.agents/skills") }, ".agents/skills", "isn't a folder"},
		{"Claude Code's own skills", func(t *testing.T, dir string) { write(t, dir+"/.claude/skills/a/SKILL.md", "mine") }, ".claude/skills", "doesn't lead to .agents/skills"},
		{"Claude Code's skills elsewhere", func(t *testing.T, dir string) { link(t, t.TempDir(), dir+"/.claude/skills") }, ".claude/skills", "doesn't lead to .agents/skills"},
		{"Claude Code's skills nowhere", func(t *testing.T, dir string) { link(t, "gone", dir+"/.claude/skills") }, ".claude/skills", "doesn't lead to .agents/skills"},
		{"an absolute link to the skills", func(t *testing.T, dir string) { link(t, dir+"/.agents/skills", dir+"/.claude/skills") }, ".claude/skills", ""},
		{"other rules that ignore the same", func(t *testing.T, dir string) { write(t, dir+"/.gitignore", ownRules) }, ".gitignore", ""},
		{"an empty .gitignore", func(t *testing.T, dir string) { write(t, dir+"/.gitignore", "") }, ".gitignore", "add /.mcp.json, /.claude/settings.json, /.codex"},
		{"a .gitignore that misses one", func(t *testing.T, dir string) { write(t, dir+"/.gitignore", ownRules+"!hooks.json\n") }, ".gitignore", "add /.agents/hooks.json"},
		{"a .gitignore that leads nowhere", func(t *testing.T, dir string) { link(t, "gone", dir+"/.gitignore") }, ".gitignore", "doesn't ignore"},
		{"a manifest", func(t *testing.T, dir string) { write(t, dir+"/chantier.toml", "spec = 1") }, "chantier.toml", ""},
		{"a manifest that leads nowhere", func(t *testing.T, dir string) { link(t, "gone", dir+"/chantier.toml") }, "chantier.toml", ""},
		{"a repository", func(t *testing.T, dir string) { git(t, dir, "init", "-q") }, ".git", ""},
		{"a folder that isn't a repository", func(t *testing.T, dir string) { write(t, dir+"/.git/x", "") }, ".git", "isn't a git repository"},
		{"a repository that leads nowhere", func(t *testing.T, dir string) { link(t, "gone", dir+"/.git") }, ".git", "isn't a git repository"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			plainGit(t)
			dir := t.TempDir()
			test.prepare(t, dir)
			before := snapshot(t, dir)
			r := create(t, dir)

			var want []string
			for _, name := range entries {
				if name != test.kept {
					want = append(want, name)
				}
			}
			if got := created(t, dir, r); !slices.Equal(got, want) {
				t.Errorf("created %q, want %q", got, want)
			}
			checkKept(t, before, snapshot(t, dir))
			switch {
			case test.problem == "" && len(r.Problems) != 0:
				t.Errorf("found the problems %q, want none", r.Problems)
			case test.problem != "" && (len(r.Problems) != 1 || !strings.Contains(r.Problems[0], test.problem) || !strings.Contains(r.Problems[0], filepath.Join(dir, test.kept))):
				t.Errorf("found the problems %q, want one that names %s and says %q", r.Problems, test.kept, test.problem)
			}
		})
	}
}

func TestCheckStops(t *testing.T) {
	noGit := func(t *testing.T) { t.Setenv("PATH", t.TempDir()) }
	tests := []struct {
		name    string
		prepare func(t *testing.T, dir string)
		want    string
	}{
		{"a file in the directory's place", func(t *testing.T, dir string) { write(t, dir, "") }, "isn't a directory"},
		{"a directory that leads nowhere", func(t *testing.T, dir string) { link(t, "gone", dir) }, "leads nowhere"},
		{".agents is a link", func(t *testing.T, dir string) { link(t, t.TempDir(), dir+"/.agents") }, ".agents is a symbolic link"},
		{".claude leads nowhere", func(t *testing.T, dir string) { link(t, "gone", dir+"/.claude") }, ".claude is a symbolic link"},
		{".claude is a file", func(t *testing.T, dir string) { write(t, dir+"/.claude", "") }, ".claude isn't a directory"},
		{"no git", func(t *testing.T, _ string) { noGit(t) }, "git is needed"},
		{"a git that doesn't run", func(t *testing.T, _ string) { fakeGit(t, "echo no tools >&2; exit 1") }, "no tools"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			plainGit(t)
			parent := t.TempDir()
			dir := filepath.Join(parent, "chantier")
			test.prepare(t, dir)
			before := snapshot(t, parent)
			if _, err := Check(dir); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("Check() = %v, want an error saying %q", err, test.want)
			}
			if after := snapshot(t, parent); !maps.Equal(before, after) {
				t.Errorf("the disk was\n%v\nand is\n%v", before, after)
			}
		})
	}
}

// fakeGit makes git a script that runs the commands, for the test.
func fakeGit(t *testing.T, commands string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\n"+commands+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+"/usr/bin:/bin")
}

func TestCreateWithoutGitInARepository(t *testing.T) {
	plainGit(t)
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	t.Setenv("PATH", t.TempDir())
	r := create(t, dir)
	if got := created(t, dir, r); !slices.Equal(got, entries[1:]) || len(r.Problems) != 0 {
		t.Errorf("created %q with the problems %q, want %q and none", got, r.Problems, entries[1:])
	}
}

func TestCreateThroughALink(t *testing.T) {
	plainGit(t)
	target := t.TempDir()
	dir := filepath.Join(t.TempDir(), "chantier")
	link(t, target, dir)
	r := create(t, dir)
	if got := created(t, dir, r); !slices.Equal(got, entries) || len(r.Problems) != 0 {
		t.Errorf("created %q with the problems %q, want %q and none", got, r.Problems, entries)
	}
	checkOwnRepository(t, target)
}

// The repository is the directory's own whatever the environment and the
// user's git configuration say.
func TestCreateItsOwnRepository(t *testing.T) {
	plainGit(t)
	outer := t.TempDir()
	git(t, outer, "init", "-q")
	elsewhere := t.TempDir()
	templates := t.TempDir()
	write(t, templates+"/config", "[core]\n\tworktree = "+elsewhere+"\n")
	config := filepath.Join(t.TempDir(), "config")
	write(t, config, "[init]\n\ttemplateDir = "+templates+"\n")
	t.Setenv("GIT_CONFIG_GLOBAL", config)
	t.Setenv("GIT_DIR", elsewhere+"/repository")
	t.Setenv("GIT_WORK_TREE", elsewhere)
	t.Setenv("GIT_OBJECT_DIRECTORY", elsewhere+"/objects")
	t.Setenv("GIT_TEMPLATE_DIR", templates)
	before := snapshot(t, elsewhere)

	dir := filepath.Join(outer, "chantier")
	r := create(t, dir)
	// Again, now that the files are there to check.
	if again := create(t, dir); len(r.Problems)+len(again.Problems)+len(again.Created) != 0 {
		t.Errorf("found %q, then did %+v, want nothing", r.Problems, again)
	}
	checkOwnRepository(t, dir)
	if after := snapshot(t, elsewhere); !maps.Equal(before, after) {
		t.Errorf("another directory was\n%v\nand is\n%v", before, after)
	}
}

func TestGitignore(t *testing.T) {
	plainGit(t)
	dir := t.TempDir()
	create(t, dir)

	// Every file a render writes, taken from the render itself.
	path := filepath.Join(dir, manifest.Name)
	write(t, path, "spec = 1\nmcp.servers.x.command = \"x\"\n")
	m, err := manifest.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	files, _, err := render.Files(m, dir)
	if err != nil {
		t.Fatal(err)
	}
	ignored := []string{
		".claude/settings.local.json", ".claude/worktrees/x/file", ".claude/agent-memory-local/x/file", ".chantier-1.tmp",
	}
	for _, f := range files {
		ignored = append(ignored, f.Path, filepath.ToSlash(filepath.Join(filepath.Dir(f.Path), ".chantier-2.tmp")))
	}
	slices.Sort(ignored)
	ignored = slices.Compact(ignored)
	for _, name := range ignored {
		write(t, filepath.Join(dir, name), "x")
	}
	shown := []string{
		".agents/rules/x.md", ".agents/skills/x/SKILL.md", ".agents/skills/x/hooks.json", ".agents/workflows/x.md",
		".claude/agents/x.md", ".claude/commands/x.md", ".codex/x.md", "notes.txt", "sites/x/.mcp.json",
	}
	for _, name := range shown {
		write(t, filepath.Join(dir, name), "x")
	}
	shown = append(shown, ".claude/skills", ".gitignore", "AGENTS.md", "CLAUDE.md", "chantier.toml")
	slices.Sort(shown)

	if got := strings.Split(git(t, dir, "ls-files", "--others", "--exclude-standard"), "\n"); !slices.Equal(got, shown) {
		t.Errorf("git shows %q, want %q", got, shown)
	}
	if got := strings.Split(git(t, dir, "ls-files", "--others", "--ignored", "--exclude-standard"), "\n"); !slices.Equal(got, ignored) {
		t.Errorf("git ignores %q, want %q", got, ignored)
	}
}

// A run cut short can leave temporary files, and a repository half made in
// one of them, but nothing half made in its place.
func TestCreateAfterOneCutShort(t *testing.T) {
	plainGit(t)
	path := os.Getenv("PATH")
	dir := filepath.Join(t.TempDir(), "chantier")
	fakeGit(t, `[ "$1" = version ] && exit; for last; do :; done; mkdir "$last/.git"; echo cut short >&2; exit 1`)
	s, err := Check(dir)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := s.Create(); err == nil || !strings.Contains(err.Error(), "cut short") || !slices.Equal(r.Created, []string{dir}) {
		t.Errorf("Create() = %+v, %v, want only the directory and git's error", r, err)
	}
	if exists(filepath.Join(dir, ".git")) {
		t.Error("there is a repository that git didn't finish")
	}

	write(t, filepath.Join(dir, ".chantier-1.tmp"), "@AGE")
	write(t, filepath.Join(dir, ".chantier-2.tmp", ".git", "HEAD"), "")
	t.Setenv("PATH", path)
	r := create(t, dir)
	if got := created(t, dir, r); !slices.Equal(got, entries) || len(r.Problems) != 0 {
		t.Errorf("created %q with the problems %q, want %q and none", got, r.Problems, entries)
	}
	checkOwnRepository(t, dir)
}

func TestCreateFileNeverReplaces(t *testing.T) {
	dir := t.TempDir()
	write(t, dir+"/file", "mine")
	link(t, "gone", dir+"/link")
	before := snapshot(t, dir)
	for _, name := range []string{"file", "link"} {
		if err := createFile(filepath.Join(dir, name), []byte("new")); !os.IsExist(err) {
			t.Errorf("createFile(%s) = %v, want it to say something is there", name, err)
		}
	}
	if after := snapshot(t, dir); !maps.Equal(before, after) {
		t.Errorf("the files were\n%v\nand are\n%v", before, after)
	}
}

func TestCreateAtOnce(t *testing.T) {
	plainGit(t)
	dir := filepath.Join(t.TempDir(), "chantier")
	results := make([]Result, 8)
	var group sync.WaitGroup
	for i := range results {
		group.Go(func() {
			s, err := Check(dir)
			if err == nil {
				results[i], err = s.Create()
			}
			if err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()

	count := map[string]int{}
	for _, r := range results {
		for _, name := range created(t, dir, r) {
			count[name]++
		}
		if len(r.Problems) != 0 {
			t.Errorf("found the problems %q", r.Problems)
		}
	}
	for _, name := range entries {
		if count[name] != 1 {
			t.Errorf("%s was created %d times, want once", name, count[name])
		}
	}
	checkOwnRepository(t, dir)
	checkNoTemporaryFiles(t, dir)
}

// A directory that another init creates during the check doesn't stop this one.
func TestCheckPlaceWhileItIsCreated(t *testing.T) {
	parent := t.TempDir()
	for i := range 300 {
		dir := filepath.Join(parent, strconv.Itoa(i))
		made := make(chan error, 1)
		go func() { made <- os.Mkdir(dir, 0o700) }()
		for done := false; !done; {
			select {
			case err := <-made:
				if err != nil {
					t.Fatal(err)
				}
				done = true
			default:
			}
			if err := checkPlace(dir); err != nil {
				t.Fatalf("checkPlace() = %v while the directory was created", err)
			}
		}
	}
}
