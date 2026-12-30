package plugin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chocs-cat/chantier/internal/harness"
	"github.com/chocs-cat/chantier/internal/shell"
	"github.com/chocs-cat/chantier/internal/state"
)

// standIn is a harness's command that logs how it is called, prints the files
// markets and plugins of its own folder as its lists, and changes the second to
// installed, then enabled, as the harness would on the commands of those names.
// It fails on the call that is in the file fail, and hangs on the one in hang.
const standIn = `#!/bin/sh
cd "$FAKE/$NAME.d" || exit 9
echo "$NAME $*" >>../log
echo "$OLDPWD" >>../from
read -r typed && echo "$NAME read $typed" >>../log
if [ -f hang ] && [ "$*" = "$(/bin/cat hang)" ]; then exec /bin/sleep 60; fi
if [ -f fail ] && [ "$*" = "$(/bin/cat fail)" ]; then
	echo 'Doing it…'
	printf '\033[31mError\033[0m: the reason\n- on two lines\n' >&2
	exit 3
fi
case "$*" in
"plugin marketplace list"*) /bin/cat markets ;;
"plugin list"*) /bin/cat plugins ;;
"plugin install "* | "plugin add "*) if [ -f installed ]; then /bin/mv installed plugins; fi ;;
"plugin enable "*) /bin/mv enabled plugins ;;
esac
`

// commandNames are the harnesses' commands.
var commandNames = map[string]string{
	harness.ClaudeCode: "claude", harness.Codex: "codex", harness.Antigravity: "agy",
}

// fake is a home where the only harnesses are stand-ins.
type fake struct {
	t            *testing.T
	root, folder string
}

// newFake sets up a home with a stand-in for each of the harnesses, and nothing
// else on the PATH.
func newFake(t *testing.T, names ...string) fake {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := fake{t, root, filepath.Join(root, "home", ".local", "share", "chantier", "plugin")}
	for _, dir := range []string{"home", "bin"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv(dataVar, "")
	t.Setenv(state.EnvVar, "")
	t.Setenv("PATH", filepath.Join(root, "bin"))
	t.Setenv("FAKE", root)
	for _, name := range names {
		path := filepath.Join(root, "bin", commandNames[name])
		script := strings.Replace(standIn, "\n", "\nNAME="+shell.Quote(commandNames[name])+"\n", 1)
		put(t, path, script)
		if err := os.Chmod(path, 0o700); err != nil {
			t.Fatal(err)
		}
		f.set(name, "markets", "[]")
		f.set(name, "plugins", list0[name])
	}
	return f
}

// list0 is each harness's list without the plugin.
var list0 = map[string]string{
	harness.ClaudeCode:  "[]",
	harness.Codex:       `{"installed": [], "available": []}`,
	harness.Antigravity: "[]",
}

// set writes one of the stand-in's files, with {{folder}} for chantier's folder.
func (f fake) set(name, file, content string) {
	f.t.Helper()
	put(f.t, filepath.Join(f.root, commandNames[name]+".d", file), strings.ReplaceAll(content, "{{folder}}", f.folder))
}

// captured returns a list that a real harness printed, from testdata, with the
// version and the source in place of the ones it had.
func captured(t *testing.T, file, version, source string, off bool) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("testdata", file))
	if err != nil {
		t.Fatal(err)
	}
	enabled := "true"
	if off {
		enabled = "false"
	}
	return strings.NewReplacer("{{version}}", version, "{{source}}", source, `"{{enabled}}"`, enabled).Replace(string(content))
}

// copies makes the stand-in for Antigravity keep the plugin as the real one does:
// a copy of what the folder holds when it is installed.
func (f fake) copies() {
	f.t.Helper()
	path := filepath.Join(f.root, "bin", "agy")
	put(f.t, path, `#!/bin/sh
cd "$FAKE/agy.d" || exit 9
case "$*" in
"plugin list"*) /bin/cat plugins ;;
"plugin install "*)
	while read -r line; do case $line in '"version"'*) version=${line#*: \"}; version=${version%\",} ;; esac; done <"$3/plugin.json"
	echo "[{\"name\": \"chantier\", \"enabled\": true, \"version\": \"$version\"}]" >plugins ;;
esac
`)
	if err := os.Chmod(path, 0o700); err != nil {
		f.t.Fatal(err)
	}
}

// calls returns the commands the stand-ins were called with, but for those that
// list.
func (f fake) calls() []string {
	f.t.Helper()
	var calls []string
	for _, call := range f.lines("log") {
		if !strings.Contains(call, " list ") {
			calls = append(calls, strings.ReplaceAll(call, f.folder, "<folder>"))
		}
	}
	return calls
}

func (f fake) lines(file string) []string {
	f.t.Helper()
	content, err := os.ReadFile(filepath.Join(f.root, file))
	if err != nil && !os.IsNotExist(err) {
		f.t.Fatal(err)
	}
	if len(content) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(content), "\n"), "\n")
}
