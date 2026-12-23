package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/chocs-cat/chantier/internal/home"
	"github.com/chocs-cat/chantier/internal/manifest"
)

// The launcher and `sessions resume` replace their own process, so their tests
// run them in a real one: the test binary, which acts as chantier when
// asChantier is set, as an MCP server when its first argument is helperArg, and
// as a harness when it is called by the name of a harness's command.
const (
	asChantier = "CHANTIER_TEST_AS_CHANTIER"
	helperArg  = "test-helper-server"
	helperExit = 7
)

func TestMain(m *testing.M) {
	switch {
	case len(os.Args) > 1 && os.Args[1] == helperArg:
		helper(os.Args[2:])
	case slices.Contains(harnessCommands, filepath.Base(os.Args[0])):
		helper(os.Args[1:])
	case os.Getenv(asChantier) != "":
		main()
	default:
		os.Exit(m.Run())
	}
}

// harnessCommands are the commands the tests of `sessions resume` stand in for.
var harnessCommands = []string{"claude", "codex", "agy"}

// started is the first line the helper prints.
type started struct {
	Command string
	Args    []string
	Env     []string
	Cwd     string
}

// helper says how it was started, copies its input to its output until the
// input ends, and exits with helperExit.
func helper(args []string) {
	cwd, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	if err := json.NewEncoder(os.Stdout).Encode(started{filepath.Base(os.Args[0]), args, os.Environ(), cwd}); err != nil {
		panic(err)
	}
	fmt.Fprintln(os.Stderr, "helper log")
	if _, err := io.Copy(os.Stdout, os.Stdin); err != nil {
		panic(err)
	}
	os.Exit(helperExit)
}

// chantierDir returns a chantier directory with the manifest, in which HELPER
// stands for the test binary.
func chantierDir(t *testing.T, content string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir()) // as the helper reports it
	if err != nil {
		t.Fatal(err)
	}
	content = strings.ReplaceAll(content, "HELPER", os.Args[0])
	if err := os.WriteFile(filepath.Join(dir, manifest.Name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// chantier returns a chantier process to start, killed if it is still running
// after a time no test should need.
func chantier(t *testing.T, env []string, args ...string) *exec.Cmd {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, os.Args[0], args...)
	cmd.Env = append(append(os.Environ(), asChantier+"=1"), env...)
	return cmd
}

func TestLaunchRunsTheServer(t *testing.T) {
	dir := chantierDir(t, `
spec = 1
[mcp.servers.helper]
command = "HELPER"
args = ["`+helperArg+`", "two words", "", "--flag=$X", "*"]
env = { PLAIN = "a b", RENAMED = { env = "TEST_SECRET" }, TEST_EMPTY = { env = "TEST_EMPTY" }, OVERRIDDEN = "new", SWAP_A = { env = "SWAP_B" }, SWAP_B = { env = "SWAP_A" } }
cwd = "work"
`)
	if err := os.Mkdir(filepath.Join(dir, "work"), 0o700); err != nil {
		t.Fatal(err)
	}
	input := "{\"jsonrpc\":\"2.0\"}\r\n\x00\xff no final newline"
	cmd := chantier(t, []string{
		"TEST_SECRET=s3cr3t", "TEST_EMPTY=", "OVERRIDDEN=old", "INHERITED=yes", "SWAP_A=a", "SWAP_B=b", "PWD=/stale",
	}, "--dir", dir, "mcp", "exec", "helper")
	cmd.Stdin = strings.NewReader(input)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	var exit *exec.ExitError
	if err := cmd.Run(); !errors.As(err, &exit) || exit.ExitCode() != helperExit {
		t.Errorf("Run() = %v, want the server's exit status, %d", err, helperExit)
	}
	first, rest, _ := strings.Cut(stdout.String(), "\n")
	if rest != input {
		t.Errorf("the server's output is %q, want %q", rest, input)
	}
	if got := stderr.String(); got != "helper log\n" {
		t.Errorf("stderr is %q, want only what the server wrote", got)
	}

	var got started
	if err := json.Unmarshal([]byte(first), &got); err != nil {
		t.Fatalf("the output starts with %q: %v", first, err)
	}
	if want := []string{"two words", "", "--flag=$X", "*"}; !slices.Equal(got.Args, want) {
		t.Errorf("arguments are %q, want %q", got.Args, want)
	}
	if want := filepath.Join(dir, "work"); got.Cwd != want {
		t.Errorf("working directory is %q, want %q", got.Cwd, want)
	}
	for _, want := range []string{
		"PLAIN=a b", "RENAMED=s3cr3t", "TEST_EMPTY=", "OVERRIDDEN=new", "INHERITED=yes", "SWAP_A=b", "SWAP_B=a",
		"PWD=" + filepath.Join(dir, "work"),
	} {
		name, _, _ := strings.Cut(want, "=")
		var set []string
		for _, v := range got.Env {
			if strings.HasPrefix(v, name+"=") {
				set = append(set, v)
			}
		}
		if !slices.Equal(set, []string{want}) {
			t.Errorf("the environment has %q, want %q once", set, want)
		}
	}
}

// Without cwd the server runs where the launcher does, and the command is
// looked up on the PATH the manifest gives the server.
func TestLaunchInTheCurrentDirectory(t *testing.T) {
	bin, cwd := t.TempDir(), t.TempDir()
	if err := os.Symlink(os.Args[0], filepath.Join(bin, "helper-on-path")); err != nil {
		t.Fatal(err)
	}
	dir := chantierDir(t, `
spec = 1
[mcp.servers.helper]
command = "helper-on-path"
args = ["`+helperArg+`"]
env = { PATH = "`+bin+`" }
`)
	cmd := chantier(t, []string{home.EnvVar + "=" + dir}, "mcp", "exec", "helper")
	cmd.Dir = cwd
	stdout, err := cmd.Output()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != helperExit {
		t.Fatalf("Output() error = %v, want exit status %d", err, helperExit)
	}
	var got started
	if err := json.Unmarshal(stdout, &got); err != nil {
		t.Fatal(err)
	}
	gotInfo, err := os.Stat(got.Cwd)
	if err != nil {
		t.Fatal(err)
	}
	if wantInfo, err := os.Stat(cwd); err != nil || !os.SameFile(gotInfo, wantInfo) {
		t.Errorf("working directory is %q, want %q", got.Cwd, cwd)
	}
}

// A PWD the manifest sets stays, even beside a cwd.
func TestLaunchKeepsTheManifestsPWD(t *testing.T) {
	dir := chantierDir(t, `
spec = 1
[mcp.servers.helper]
command = "HELPER"
args = ["`+helperArg+`"]
env = { PWD = "/from/the/manifest" }
cwd = "."
`)
	stdout, err := chantier(t, nil, "--dir", dir, "mcp", "exec", "helper").Output()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != helperExit {
		t.Fatalf("Output() error = %v, want exit status %d", err, helperExit)
	}
	var got started
	if err := json.Unmarshal(stdout, &got); err != nil {
		t.Fatal(err)
	}
	if got.Cwd != dir || !slices.Contains(got.Env, "PWD=/from/the/manifest") {
		t.Errorf("started in %q with %q, want %q and the manifest's PWD", got.Cwd, got.Env, dir)
	}
}

// Whatever a harness does to the process it started, no server is left: its
// output reaches its end only once every process holding it is gone.
func TestStoppingTheLauncherStopsTheServer(t *testing.T) {
	stops := map[string]func(*exec.Cmd, io.Closer) error{
		"closed input": func(_ *exec.Cmd, stdin io.Closer) error { return stdin.Close() },
		"SIGTERM":      func(cmd *exec.Cmd, _ io.Closer) error { return cmd.Process.Signal(syscall.SIGTERM) },
		"SIGINT":       func(cmd *exec.Cmd, _ io.Closer) error { return cmd.Process.Signal(syscall.SIGINT) },
		"SIGKILL":      func(cmd *exec.Cmd, _ io.Closer) error { return cmd.Process.Kill() },
	}
	for name, stop := range stops {
		t.Run(name, func(t *testing.T) {
			dir := chantierDir(t, "spec = 1\n[mcp.servers.helper]\ncommand = \"HELPER\"\nargs = [\""+helperArg+"\"]")
			cmd := chantier(t, nil, "--dir", dir, "mcp", "exec", "helper")
			stdin, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			// Not StdoutPipe, which the timeout would close: a server left
			// running must fail the test.
			stdout, serverOut, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = stdout.Close() }()
			cmd.Stdout = serverOut
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			_ = serverOut.Close()
			if err := stdout.SetReadDeadline(time.Now().Add(30 * time.Second)); err != nil {
				t.Fatal(err)
			}

			output := bufio.NewReader(stdout)
			if _, err := output.ReadString('\n'); err != nil {
				t.Fatalf("the server didn't start: %v", err)
			}
			if err := stop(cmd, stdin); err != nil {
				t.Fatal(err)
			}
			if _, err := io.Copy(io.Discard, output); err != nil {
				t.Errorf("the server is still running: %v", err)
			}
			_ = cmd.Wait() // its status depends on how it was stopped
		})
	}
}

func TestLaunchFailures(t *testing.T) {
	const servers = `
spec = 1
[mcp.servers.secrets]
command = "HELPER"
args = ["` + helperArg + `"]
env = { A = { env = "TEST_UNSET_B" }, B = { env = "TEST_UNSET_A" }, C = { env = "TEST_UNSET_A" }, D = { env = "TEST_SET" } }
[mcp.servers.missing]
command = "no-such-command"
[mcp.servers.elsewhere]
command = "HELPER"
args = ["` + helperArg + `"]
cwd = "no-such-directory"
[mcp.servers.web]
url = "https://example.com"
`
	tests := []struct {
		name    string
		content string
		args    []string
		status  int
		want    []string // on stderr
	}{
		{"unset variables", servers, []string{"secrets"}, 1, []string{`"secrets"`, "TEST_UNSET_A, TEST_UNSET_B\n"}},
		{"unknown command", servers, []string{"missing"}, 1, []string{`"missing"`, "no-such-command"}},
		{"missing cwd", servers, []string{"elsewhere"}, 1, []string{`"elsewhere"`, "no-such-directory"}},
		{"url server", servers, []string{"web"}, 1, []string{`"web"`, "URL"}},
		{"unknown server", servers, []string{"nope"}, 1, []string{`"nope"`, manifest.Name}},
		{"error elsewhere in the manifest", servers + "only = [\"nope\"]", []string{"secrets"}, 1, []string{manifest.Name, "mcp.servers.web.only"}},
		{"no name", servers, nil, 2, []string{"mcp exec"}},
		{"two names", servers, []string{"secrets", "web"}, 2, []string{"mcp exec"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := chantierDir(t, tt.content)
			cmd := chantier(t, []string{"TEST_SET=s3cr3t"}, append([]string{"--dir", dir, "mcp", "exec"}, tt.args...)...)
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			var exit *exec.ExitError
			if err := cmd.Run(); !errors.As(err, &exit) || exit.ExitCode() != tt.status {
				t.Errorf("Run() = %v, want exit status %d", err, tt.status)
			}
			// The helper prints as soon as it starts, so this also says that
			// it didn't.
			if stdout.Len() != 0 {
				t.Errorf("printed %q on stdout, want nothing", stdout.String())
			}
			for _, want := range tt.want {
				if !strings.Contains(stderr.String(), want) {
					t.Errorf("stderr %q should contain %q", stderr.String(), want)
				}
			}
			if strings.Contains(stderr.String(), "s3cr3t") {
				t.Errorf("stderr %q shows a secret", stderr.String())
			}
		})
	}
}
