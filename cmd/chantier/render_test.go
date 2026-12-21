package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/chocs-cat/chantier/internal/manifest"
)

const (
	recordFile = "render.json"
	lockFile   = "render.lock"
)

// renderDir returns a chantier directory with the manifest, and chantier's
// state directory.
func renderDir(t *testing.T, content string) (dir, stateDir string) {
	t.Helper()
	_, stateDir = setState(t)
	if err := os.Mkdir(stateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	dir = t.TempDir()
	put(t, filepath.Join(dir, manifest.Name), content)
	return dir, stateDir
}

// put writes a file, and the directories it is in.
func put(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func remove(t *testing.T, path string) {
	t.Helper()
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
}

func symlink(t *testing.T, target, path string) {
	t.Helper()
	remove(t, path)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
}

// renderIn runs `chantier render`, checks its exit status and returns what it
// printed.
func renderIn(t *testing.T, status int, dir string, args ...string) (stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	args = append([]string{"--dir", dir, "render"}, args...)
	if code := run(args, strings.NewReader(""), &out, &errOut); code != status {
		t.Fatalf("run(%q) = %d, want %d; it printed %q and %q", args, code, status, out.String(), errOut.String())
	}
	if status == 0 && errOut.Len() != 0 {
		t.Errorf("run(%q) printed %q on stderr, want nothing", args, errOut.String())
	}
	return out.String(), errOut.String()
}

// tree returns everything in the directories, by path: a file's mode and
// content, a symbolic link's target. The lock, which is empty, is left out.
func tree(t *testing.T, dirs ...string) map[string]string {
	t.Helper()
	all := map[string]string{}
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || filepath.Base(path) == lockFile {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			value := info.Mode().String()
			switch {
			case info.Mode().IsRegular():
				value += " " + info.ModTime().String() + "\n" + read(t, path)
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
	}
	return all
}

func checkUnchanged(t *testing.T, before, after map[string]string) {
	t.Helper()
	for _, path := range slices.Sorted(maps.Keys(after)) {
		if before[path] != after[path] {
			t.Errorf("%s was\n%s\nand is\n%s", path, before[path], after[path])
		}
	}
	for path := range before {
		if _, ok := after[path]; !ok {
			t.Errorf("%s is gone", path)
		}
	}
}

func contains(t *testing.T, what, got string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("%s is %q, which should contain %q", what, got, want)
		}
	}
}

// oneServer renders two files of Claude Code's, and no other.
const oneServer = `
spec = 1
harnesses.enabled = ["claude-code"]
[mcp.servers.x]
command = "x"
`

func TestRenderWritesTheFiles(t *testing.T) {
	dir, stateDir := renderDir(t, `
spec = 1
[mcp.servers.local]
command = "local"
env = { TOKEN = { env = "TEST_TOKEN" } }
[mcp.servers.web]
url = "https://example.com"
bearer = { env = "TEST_TOKEN" }
`)
	t.Setenv("TEST_TOKEN", "s3cr3t")
	stdout, _ := renderIn(t, 0, dir)

	names := []string{".agents/hooks.json", ".agents/mcp_config.json", ".claude/settings.json", ".codex/config.toml", ".mcp.json"}
	var entries []string
	for _, name := range names {
		content := read(t, filepath.Join(dir, name))
		if content == "" {
			t.Errorf("%s wasn't written", name)
		}
		entries = append(entries, fmt.Sprintf("    %q: \"sha256:%x\"", name, sha256.Sum256([]byte(content))))
		contains(t, "the output", stdout, "wrote "+filepath.Join(dir, name)+"\n")
	}
	contains(t, "the output", stdout, "skipped the MCP server web for antigravity")
	want := fmt.Sprintf("{\n  %q: {\n%s\n  }\n}\n", dir, strings.Join(entries, ",\n"))
	if got := read(t, filepath.Join(stateDir, recordFile)); got != want {
		t.Errorf("the record holds\n%s\nwant\n%s", got, want)
	}

	before := tree(t, dir, stateDir)
	for path, value := range before {
		if strings.Contains(value+stdout, "s3cr3t") {
			t.Errorf("the secret is in %s or in the output", path)
		}
		if strings.HasPrefix(path, stateDir+"/") && !strings.HasPrefix(value, "-rw------- ") {
			t.Errorf("%s has mode %.10s, want only the user to read it", path, value)
		}
	}

	stdout, _ = renderIn(t, 0, dir)
	contains(t, "the output", stdout, "nothing to change\n", "skipped the MCP server web")
	checkUnchanged(t, before, tree(t, dir, stateDir))
}

// Each case starts from a directory rendered with oneServer, changes
// something, and renders again.
func TestRenderOwnership(t *testing.T) {
	const (
		servers  = ".mcp.json"
		settings = ".claude/settings.json"
	)
	renamed := strings.ReplaceAll(oneServer, `"x"`, `"y"`)
	noServer, _, _ := strings.Cut(oneServer, "[mcp")
	noHarness := "spec = 1\nharnesses.enabled = []"
	withCodex := strings.ReplaceAll(oneServer, `["claude-code"]`, `["claude-code", "codex"]`)

	tests := []struct {
		name     string
		manifest string // for the second render
		change   func(t *testing.T, dir string)
		// The files the second render writes and removes, or that stop it.
		written, removed, conflicts []string
		// What the message about the conflicts says.
		why string
	}{
		{name: "recorded and unchanged", manifest: renamed, written: []string{servers}},
		{name: "recorded but missing", manifest: oneServer, written: []string{servers}, change: func(t *testing.T, dir string) {
			remove(t, filepath.Join(dir, servers))
		}},
		{name: "last server removed", manifest: noServer, removed: []string{servers}},
		{name: "harness dropped", manifest: noHarness, removed: []string{settings, servers}},
		{name: "missing and no longer called for", manifest: noServer, change: func(t *testing.T, dir string) {
			remove(t, filepath.Join(dir, servers))
		}},
		{name: "already what it should be", manifest: renamed, change: func(t *testing.T, dir string) {
			path := filepath.Join(dir, servers)
			put(t, path, strings.ReplaceAll(read(t, path), `"command": "x"`, `"command": "y"`))
		}},
		{name: "edited", manifest: oneServer, conflicts: []string{servers}, why: "changed since", change: func(t *testing.T, dir string) {
			put(t, filepath.Join(dir, servers), "{}")
		}},
		{name: "edited, and the manifest changed", manifest: renamed, conflicts: []string{servers}, why: "changed since", change: func(t *testing.T, dir string) {
			put(t, filepath.Join(dir, servers), "{}")
		}},
		{name: "edited and no longer called for", manifest: noHarness, conflicts: []string{servers}, why: "changed since", change: func(t *testing.T, dir string) {
			put(t, filepath.Join(dir, servers), "{}")
		}},
		{name: "never written by chantier", manifest: withCodex, conflicts: []string{".codex/config.toml"}, why: "didn't write", change: func(t *testing.T, dir string) {
			put(t, filepath.Join(dir, ".codex/config.toml"), "mine = true")
		}},
		{name: "several", manifest: withCodex, conflicts: []string{settings, servers, ".codex/config.toml"}, why: "--force", change: func(t *testing.T, dir string) {
			put(t, filepath.Join(dir, ".codex/config.toml"), "mine = true")
			put(t, filepath.Join(dir, servers), "{}")
			put(t, filepath.Join(dir, settings), "{}")
		}},
		{name: "never written and not called for", manifest: oneServer, change: func(t *testing.T, dir string) {
			put(t, filepath.Join(dir, ".codex/config.toml"), "mine = true")
			symlink(t, "/nowhere", filepath.Join(dir, ".agents/hooks.json"))
		}},
		{name: "link to what it should be", manifest: oneServer, conflicts: []string{servers}, why: "symbolic link", change: func(t *testing.T, dir string) {
			path := filepath.Join(dir, servers)
			put(t, filepath.Join(dir, "elsewhere"), read(t, path))
			symlink(t, "elsewhere", path)
		}},
		{name: "link to nothing", manifest: withCodex, conflicts: []string{".codex/config.toml"}, why: "symbolic link", change: func(t *testing.T, dir string) {
			symlink(t, filepath.Join(dir, "elsewhere"), filepath.Join(dir, ".codex/config.toml"))
		}},
		{name: "link no longer called for", manifest: noServer, conflicts: []string{servers}, why: "symbolic link", change: func(t *testing.T, dir string) {
			symlink(t, "elsewhere", filepath.Join(dir, servers))
		}},
		{name: "directory", manifest: oneServer, conflicts: []string{servers}, why: "directory", change: func(t *testing.T, dir string) {
			remove(t, filepath.Join(dir, servers))
			put(t, filepath.Join(dir, servers, "file"), "")
		}},
		{name: "folder that is a link", manifest: withCodex, conflicts: []string{".codex/config.toml"}, why: ".codex, is a symbolic link", change: func(t *testing.T, dir string) {
			put(t, filepath.Join(dir, "elsewhere", "file"), "")
			symlink(t, "elsewhere", filepath.Join(dir, ".codex"))
		}},
		{name: "folder that is a file", manifest: withCodex, conflicts: []string{".codex/config.toml"}, why: ".codex is in the place", change: func(t *testing.T, dir string) {
			put(t, filepath.Join(dir, ".codex"), "")
		}},
		{name: "folder replaced and no longer called for", manifest: noHarness, removed: []string{servers}, change: func(t *testing.T, dir string) {
			remove(t, filepath.Join(dir, ".claude"))
			put(t, filepath.Join(dir, ".claude"), "")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir, stateDir := renderDir(t, oneServer)
			renderIn(t, 0, dir)
			put(t, filepath.Join(dir, manifest.Name), tt.manifest)
			if tt.change != nil {
				tt.change(t, dir)
			}
			before := tree(t, dir, stateDir)
			// Whatever the render is about to do, doctor says.
			named := doctorNames(t, dir)
			if len(tt.conflicts) == 0 {
				slices.Sort(named)
				if want := slices.Sorted(slices.Values(slices.Concat(tt.written, tt.removed))); !slices.Equal(named, want) {
					t.Errorf("doctor names the rendered files %q, want %q", named, want)
				}
			}
			// With files in the way, it also names those the render would get to
			// after them.
			for _, name := range tt.conflicts {
				if !slices.Contains(named, name) {
					t.Errorf("doctor names the rendered files %q, want %s too", named, name)
				}
			}
			checkUnchanged(t, before, tree(t, dir, stateDir))

			if len(tt.conflicts) > 0 {
				stdout, stderr := renderIn(t, 1, dir)
				if stdout != "" {
					t.Errorf("printed %q on stdout, want nothing", stdout)
				}
				contains(t, "stderr", stderr, tt.why, "--force")
				for _, name := range tt.conflicts {
					contains(t, "stderr", stderr, "\n  "+filepath.Join(dir, name)+": ")
				}
				if got := strings.Count(stderr, "\n  "); got != len(tt.conflicts) {
					t.Errorf("stderr names %d files, want %d: %q", got, len(tt.conflicts), stderr)
				}
				checkUnchanged(t, before, tree(t, dir, stateDir))
				return
			}

			stdout, _ := renderIn(t, 0, dir)
			var want string
			for _, name := range tt.written {
				want += "wrote " + filepath.Join(dir, name) + "\n"
			}
			for _, name := range tt.removed {
				want += "removed " + filepath.Join(dir, name) + "\n"
				if _, err := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(err) {
					t.Errorf("%s is still there", name)
				}
			}
			if want == "" {
				want = "nothing to change\n"
			}
			if stdout != want {
				t.Errorf("printed %q, want %q", stdout, want)
			}
			// Every file it didn't name is as it was.
			after := tree(t, dir)
			for path, value := range before {
				name, _ := filepath.Rel(dir, path)
				if !strings.HasPrefix(path, dir+"/") || slices.Contains(tt.written, name) || slices.Contains(tt.removed, name) {
					continue
				}
				if strings.HasPrefix(value, "-") && after[path] != value {
					t.Errorf("%s was changed", name)
				}
			}
			if named := doctorNames(t, dir); len(named) > 0 {
				t.Errorf("after the render, doctor still names %q", named)
			}
			// The record is right too: nothing is left to do.
			if stdout, _ := renderIn(t, 0, dir); stdout != "nothing to change\n" {
				t.Errorf("a second render printed %q", stdout)
			}
		})
	}
}

// Once chantier has taken its file away, one put there is the user's.
func TestRenderLeavesAFileThatReplacedItsOwn(t *testing.T) {
	dir, stateDir := renderDir(t, oneServer)
	renderIn(t, 0, dir)
	put(t, filepath.Join(dir, manifest.Name), "spec = 1\nharnesses.enabled = []")
	renderIn(t, 0, dir)
	if got := read(t, filepath.Join(stateDir, recordFile)); got != "{}\n" {
		t.Errorf("the record holds %q, want no entry", got)
	}

	put(t, filepath.Join(dir, ".mcp.json"), "mine")
	before := tree(t, dir, stateDir)
	renderIn(t, 0, dir)
	checkUnchanged(t, before, tree(t, dir, stateDir))
}

// A render can stop after any change, leaving some files as the new manifest
// has them, each with its entry in the record or not yet. From every such
// state, the next render finishes the work.
func TestRenderFinishesAnInterruptedOne(t *testing.T) {
	const (
		before = "spec = 1\nharnesses.enabled = [\"claude-code\"]\nmcp.servers.x.command = \"x\""
		after  = "spec = 1\nharnesses.enabled = [\"claude-code\", \"codex\"]\nharnesses.claude-code.settings.a = 1"
	)
	names := []string{".claude/settings.json", ".mcp.json", ".codex/config.toml"} // rewritten, removed, new
	dir, stateDir := renderDir(t, before)
	entry := func(name string) string {
		for line := range strings.Lines(read(t, filepath.Join(stateDir, recordFile))) {
			if strings.Contains(line, fmt.Sprintf("%q: \"", name)) {
				return strings.TrimRight(line, ",\n")
			}
		}
		return ""
	}
	// By name, the content and the record's entry, empty when there is none.
	type side map[string][2]string
	capture := func() side {
		s := side{}
		for _, name := range names {
			s[name] = [2]string{read(t, filepath.Join(dir, name)), entry(name)}
		}
		return s
	}
	renderIn(t, 0, dir)
	old := capture()
	put(t, filepath.Join(dir, manifest.Name), after)
	renderIn(t, 0, dir)
	done := capture()

	for state := range 27 {
		var entries []string
		for i, name := range names {
			content, entry := old[name][0], old[name][1]
			switch state / []int{1, 3, 9}[i] % 3 {
			case 1: // changed, and not recorded yet
				content = done[name][0]
			case 2:
				content, entry = done[name][0], done[name][1]
			}
			if content == "" {
				remove(t, filepath.Join(dir, name))
			} else {
				put(t, filepath.Join(dir, name), content)
			}
			if entry != "" {
				entries = append(entries, entry)
			}
		}
		put(t, filepath.Join(stateDir, recordFile), fmt.Sprintf("{\n%q: {\n%s\n}}", dir, strings.Join(entries, ",\n")))

		renderIn(t, 0, dir)
		if got := capture(); !maps.Equal(got, done) {
			t.Errorf("from state %d, the files and entries are %q, want %q", state, got, done)
		}
	}
}

// A render that fails part of the way says what it did, and has recorded it:
// the files are chantier's even when the manifest changes before the next one.
func TestRenderAfterAFailure(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can write anywhere")
	}
	dir, _ := renderDir(t, "spec = 1\nharnesses.enabled = [\"claude-code\", \"codex\"]")
	codex, settings := filepath.Join(dir, ".codex"), filepath.Join(dir, ".claude/settings.json")
	if err := os.Mkdir(codex, 0o500); err != nil {
		t.Fatal(err)
	}
	stdout, stderr := renderIn(t, 1, dir)
	if want := "wrote " + settings + "\n"; stdout != want {
		t.Errorf("printed %q, want %q", stdout, want)
	}
	contains(t, "stderr", stderr, codex)

	if err := os.Chmod(codex, 0o700); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(dir, manifest.Name), "spec = 1\nharnesses.claude-code.settings.a = 1")
	stdout, _ = renderIn(t, 0, dir)
	contains(t, "the output", stdout, "wrote "+settings, "wrote "+filepath.Join(codex, "config.toml"))
	if left, err := filepath.Glob(filepath.Join(dir, ".*", "*.tmp")); err != nil || len(left) > 0 {
		t.Errorf("left %q behind", left)
	}
}

func TestRenderAtOnce(t *testing.T) {
	first, stateDir := renderDir(t, oneServer)
	dirs := []string{first}
	for range 3 {
		dir := t.TempDir()
		put(t, filepath.Join(dir, manifest.Name), oneServer)
		dirs = append(dirs, dir)
	}

	var wg sync.WaitGroup
	for i := range 3 * len(dirs) {
		wg.Go(func() {
			var out, errOut bytes.Buffer
			if code := run([]string{"--dir", dirs[i%len(dirs)], "render"}, strings.NewReader(""), &out, &errOut); code != 0 {
				t.Errorf("render = %d: %s", code, errOut.String())
			}
		})
	}
	wg.Wait()

	record := read(t, filepath.Join(stateDir, recordFile))
	for _, dir := range dirs {
		contains(t, "the record", record, fmt.Sprintf("%q: {", dir))
	}
	for _, dir := range dirs {
		if stdout, _ := renderIn(t, 0, dir); stdout != "nothing to change\n" {
			t.Errorf("a later render printed %q", stdout)
		}
	}
}

func TestRenderStopsOnAnUnreadableRecord(t *testing.T) {
	for _, content := range []string{
		"", "{", "null", "[]", `{"/d": []}`, `{"/d": {".mcp.json": "abc"}}`,
		`{"/d": {"../x": "sha256:` + strings.Repeat("0", 64) + `"}}`,
	} {
		dir, stateDir := renderDir(t, oneServer)
		put(t, filepath.Join(stateDir, recordFile), content)
		before := tree(t, dir, stateDir)
		_, stderr := renderIn(t, 1, dir)
		contains(t, "stderr", stderr, filepath.Join(stateDir, recordFile))
		checkUnchanged(t, before, tree(t, dir, stateDir))
	}
}

func TestRenderFailures(t *testing.T) {
	t.Run("manifest", func(t *testing.T) {
		dir, stateDir := renderDir(t, oneServer+"only = [\"nope\"]")
		before := tree(t, dir)
		_, stderr := renderIn(t, 1, dir)
		contains(t, "stderr", stderr, filepath.Join(dir, manifest.Name), "mcp.servers.x.only")
		checkUnchanged(t, before, tree(t, dir))
		if got := read(t, filepath.Join(stateDir, recordFile)); got != "" {
			t.Errorf("the record holds %q, want none", got)
		}
	})
	t.Run("copied table", func(t *testing.T) {
		dir, _ := renderDir(t, "spec = 1\nharnesses.claude-code.settings.day = 2026-12-21")
		_, stderr := renderIn(t, 1, dir)
		contains(t, "stderr", stderr, filepath.Join(dir, manifest.Name), "harnesses.claude-code.settings.day")
	})
	t.Run("arguments", func(t *testing.T) {
		dir, stateDir := renderDir(t, oneServer)
		before := tree(t, dir)
		_, stderr := renderIn(t, 2, dir, "codex")
		contains(t, "stderr", stderr, `"codex"`)
		renderIn(t, 2, dir, "--nope")
		checkUnchanged(t, before, tree(t, dir))
		if _, err := os.Lstat(filepath.Join(stateDir, recordFile)); !os.IsNotExist(err) {
			t.Error("there is a record")
		}
	})
}

// backups returns the copies a forced render said it made, by the file each
// is of, and checks that only the user can read them.
func backups(t *testing.T, stdout, stateDir string) map[string]string {
	t.Helper()
	copies := map[string]string{}
	for line := range strings.Lines(stdout) {
		rest, ok := strings.CutPrefix(line, "copied ")
		if !ok {
			continue
		}
		from, to, _ := strings.Cut(strings.TrimSuffix(rest, "\n"), " to ")
		if !strings.HasPrefix(to, filepath.Join(stateDir, "backups")+"/") {
			t.Errorf("%s was copied to %s, want it in %s", from, to, stateDir)
		}
		info, err := os.Lstat(to)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode() != 0o600 {
			t.Errorf("%s has mode %v, want 0600", to, info.Mode())
		}
		copies[from] = read(t, to)
	}
	return copies
}

func TestForceKeepsACopy(t *testing.T) {
	const codexToo = `
spec = 1
harnesses.enabled = ["claude-code", "codex"]
`
	dir, stateDir := renderDir(t, oneServer)
	renderIn(t, 0, dir)
	var (
		settings  = filepath.Join(dir, ".claude/settings.json") // edited
		servers   = filepath.Join(dir, ".mcp.json")             // edited, and to be removed
		config    = filepath.Join(dir, ".codex/config.toml")    // a link to a file of the user's
		elsewhere = filepath.Join(t.TempDir(), "config.toml")
	)
	put(t, filepath.Join(dir, manifest.Name), codexToo)
	put(t, settings, "edited \x00\xff\r\n")
	put(t, servers, "edited too")
	put(t, elsewhere, "mine = true")
	symlink(t, elsewhere, config)
	for _, path := range []string{settings, elsewhere} {
		if err := os.Chmod(path, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	target := tree(t, filepath.Dir(elsewhere))

	stdout, _ := renderIn(t, 0, dir, "--force")
	want := map[string]string{settings: "edited \x00\xff\r\n", servers: "edited too", config: "mine = true"}
	first := backups(t, stdout, stateDir)
	if !maps.Equal(first, want) {
		t.Errorf("copied %q, want %q", first, want)
	}
	contains(t, "the output", stdout, "wrote "+settings, "wrote "+config, "removed "+servers)
	checkUnchanged(t, target, tree(t, filepath.Dir(elsewhere)))
	if info, err := os.Lstat(config); err != nil || !info.Mode().IsRegular() {
		t.Errorf("%s is still a link: %v, %v", config, info, err)
	}

	// They are chantier's now, and there is nothing left to copy.
	before := tree(t, dir, stateDir)
	for _, args := range [][]string{nil, {"--force"}} {
		if stdout, _ := renderIn(t, 0, dir, args...); stdout != "nothing to change\n" {
			t.Errorf("the next render printed %q", stdout)
		}
	}
	checkUnchanged(t, before, tree(t, dir, stateDir))

	// Forcing again right away, for the same file, keeps the first copy.
	put(t, settings, "edited again")
	stdout, _ = renderIn(t, 0, dir, "--force")
	if got, want := backups(t, stdout, stateDir), map[string]string{settings: "edited again"}; !maps.Equal(got, want) {
		t.Errorf("copied %q, want %q", got, want)
	}
	after := tree(t, stateDir)
	for path, value := range before {
		if strings.HasPrefix(path, filepath.Join(stateDir, "backups")+"/") && after[path] != value {
			t.Errorf("the backup %s was changed", path)
		}
	}
}

func TestForceMakesNoBackupWhenNothingIsInTheWay(t *testing.T) {
	dir, stateDir := renderDir(t, oneServer)
	stdout, _ := renderIn(t, 0, dir, "--force")
	contains(t, "the output", stdout, "wrote "+filepath.Join(dir, ".mcp.json"))
	put(t, filepath.Join(dir, manifest.Name), strings.ReplaceAll(oneServer, `"x"`, `"y"`))
	renderIn(t, 0, dir, "--force")
	if _, err := os.Lstat(filepath.Join(stateDir, "backups")); !os.IsNotExist(err) {
		t.Errorf("there is a backups directory: %v", err)
	}
}

// What a forced render can't copy or replace stops it before any change, even
// when it could replace another file in the way.
func TestForceStops(t *testing.T) {
	tests := []struct {
		name   string
		change func(t *testing.T, dir, stateDir string)
		want   string // on stderr
	}{
		{"failing backup", func(t *testing.T, _, stateDir string) {
			put(t, filepath.Join(stateDir, "backups"), "")
		}, "backup"},
		{"directory", func(t *testing.T, dir, _ string) {
			put(t, filepath.Join(dir, ".mcp.json", "file"), "")
		}, ".mcp.json: it is a directory"},
		{"link to a directory", func(t *testing.T, dir, _ string) {
			symlink(t, dir, filepath.Join(dir, ".mcp.json"))
		}, ".mcp.json: it is a symbolic link to something"},
		{"link to nothing", func(t *testing.T, dir, _ string) {
			symlink(t, "nowhere", filepath.Join(dir, ".mcp.json"))
		}, ".mcp.json: it is a symbolic link that leads nowhere"},
		{"folder that is a link", func(t *testing.T, dir, _ string) {
			if err := os.Rename(filepath.Join(dir, ".claude"), filepath.Join(dir, "elsewhere")); err != nil {
				t.Fatal(err)
			}
			symlink(t, "elsewhere", filepath.Join(dir, ".claude"))
		}, ".claude, is a symbolic link"},
		{"unreadable file", func(t *testing.T, dir, _ string) {
			path := filepath.Join(dir, ".mcp.json")
			put(t, path, "mine")
			if err := os.Chmod(path, 0); err != nil {
				t.Fatal(err)
			}
			if _, err := os.ReadFile(path); err == nil {
				t.Skip("root can read anything")
			}
			t.Cleanup(func() { _ = os.Chmod(path, 0o600) })
		}, ".mcp.json: it can't be read"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir, stateDir := renderDir(t, oneServer)
			put(t, filepath.Join(dir, ".claude/settings.json"), "mine")
			tt.change(t, dir, stateDir)
			unreadable := tt.name == "unreadable file" // by the test too
			var before map[string]string
			if !unreadable {
				before = tree(t, dir, stateDir)
			}
			_, stderr := renderIn(t, 1, dir, "--force")
			contains(t, "stderr", stderr, tt.want)
			if !unreadable {
				checkUnchanged(t, before, tree(t, dir, stateDir))
			} else if got := read(t, filepath.Join(dir, ".claude/settings.json")); got != "mine" {
				t.Errorf("the other file in the way holds %q, want it untouched", got)
			}
		})
	}

	// The second of two copies fails: the first file is left alone too.
	t.Run("unreadable file", func(t *testing.T) {
		if os.Getuid() == 0 {
			t.Skip("root can read anything")
		}
		dir, _ := renderDir(t, oneServer)
		put(t, filepath.Join(dir, ".claude/settings.json"), "mine")
		secret := filepath.Join(t.TempDir(), "secret")
		put(t, secret, "")
		if err := os.Chmod(secret, 0); err != nil {
			t.Fatal(err)
		}
		symlink(t, secret, filepath.Join(dir, ".mcp.json"))
		before := tree(t, dir)
		_, stderr := renderIn(t, 1, dir, "--force")
		contains(t, "stderr", stderr, "back up "+filepath.Join(dir, ".mcp.json"))
		checkUnchanged(t, before, tree(t, dir))
	})
}
