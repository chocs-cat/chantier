// Command chantier manages the chantier directory. It opens the TUI,
// or prints where the directory is, creates it, renders the files harnesses
// read there, checks that it works, lists and resumes the sessions started
// there, keeps notes, installs chantier's agent plugin and says where it is, records sessions for the
// harnesses' session hooks, and launches MCP servers for them.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"

	"github.com/chocs-cat/chantier/internal/home"
)

// version is set at release build time with -ldflags "-X main.version=…".
// Builds without it (go install, go build) take it from the module's build
// info instead.
var version = ""

// versionString returns the version to report, without a leading "v".
func versionString() string {
	v := version
	if v == "" {
		if info, ok := debug.ReadBuildInfo(); ok {
			v = info.Main.Version
		}
	}
	if v == "" || v == "(devel)" {
		return "devel"
	}
	return strings.TrimPrefix(v, "v")
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run is the command's body, returning its exit status.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("chantier", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dir := flags.String("dir", "", "use this chantier directory instead of $"+home.EnvVar+" or ~/"+home.DirName)
	showVersion := flags.Bool("version", false, "print chantier's version and exit")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	if *showVersion {
		if _, err := fmt.Fprintln(stdout, "chantier", versionString()); err != nil {
			_, _ = fmt.Fprintln(stderr, "chantier:", err)
			return 1
		}
		return 0
	}

	command := flags.Args()
	switch {
	case len(command) == 0:
		return open(*dir, stdin, stdout, stderr)
	case command[0] == "init":
		return initialize(*dir, command[1:], stdout, stderr)
	case command[0] == "render":
		return renderFiles(*dir, command[1:], stdout, stderr)
	case command[0] == "doctor":
		return diagnose(*dir, command[1:], stdout, stderr)
	case len(command) >= 2 && command[0] == "sessions" && command[1] == "record":
		recordSession(*dir, command[2:], stdin)
		return 0
	case len(command) >= 2 && command[0] == "sessions" && command[1] == "resume":
		return resumeSession(*dir, command[2:], stderr)
	case command[0] == "sessions" && (len(command) == 1 || strings.HasPrefix(command[1], "-")):
		return listSessions(*dir, command[1:], stdout, stderr)
	case len(command) >= 2 && command[0] == "notes" && command[1] == "add":
		return addNote(*dir, command[2:], stdin, stdout, stderr)
	case command[0] == "plugin" && (len(command) == 1 || strings.HasPrefix(command[1], "-")):
		return showPlugin(*dir, command[1:], stdout, stderr)
	case len(command) >= 2 && command[0] == "plugin" && command[1] == "install":
		return installPlugin(*dir, command[2:], stdout, stderr)
	case len(command) == 3 && command[0] == "mcp" && command[1] == "exec":
		if err := launchServer(*dir, command[2]); err != nil {
			_, _ = fmt.Fprintln(stderr, "chantier:", err)
			return 1
		}
		return 0
	case len(command) >= 2 && command[0] == "mcp" && command[1] == "exec":
		_, _ = fmt.Fprintln(stderr, "chantier: mcp exec takes one argument, the MCP server's name")
		return 2
	default:
		_, _ = fmt.Fprintf(stderr, "chantier: unknown command %q\n", strings.Join(command, " "))
		return 2
	}
}
