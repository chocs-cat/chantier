package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/chocs-cat/chantier/internal/home"
	"github.com/chocs-cat/chantier/internal/manifest"
)

// launchServer is `chantier mcp exec <name>`, the launcher harness files call
// for a server whose secrets the harness can't refer to (DEC-5).
//
// The server replaces the chantier process instead of running under it, so it
// has the launcher's standard streams and exit status, and a harness that
// stops the launcher stops the server, even with a signal no process can pass
// on. It returns only when the server could not be started. That is always
// the case on Windows, which can't replace a process and which chantier isn't
// released for.
func launchServer(dirFlag, name string) error {
	dir, err := home.Dir(dirFlag)
	if err != nil {
		return err
	}
	m, err := manifest.Read(dir)
	if err != nil {
		return err
	}
	server, ok := m.Servers[name]
	if !ok {
		return fmt.Errorf("%s has no MCP server named %q", filepath.Join(dir, manifest.Name), name)
	}
	if server.Command == "" {
		return fmt.Errorf("MCP server %q is reached at a URL: it has no command to run", name)
	}
	if err := start(server); err != nil {
		return fmt.Errorf("start MCP server %q: %w", name, err)
	}
	return nil
}

func start(server manifest.Server) error {
	env, err := resolve(server.Env)
	if err != nil {
		return err
	}
	if server.Cwd != "" {
		if err := os.Chdir(server.Cwd); err != nil {
			return err
		}
		// A program may take its directory from PWD, which otherwise still
		// names the harness's.
		if _, ok := env["PWD"]; !ok {
			env["PWD"] = server.Cwd
		}
	}
	// Set in this process, since the command is looked up on the PATH the
	// server gets.
	for name, value := range env {
		if err := os.Setenv(name, value); err != nil {
			return fmt.Errorf("set %s: %w", name, err)
		}
	}
	return replaceProcess(append([]string{server.Command}, server.Args...))
}

// replaceProcess runs the command, looked up on the PATH, in place of this
// process. It returns only when that failed.
func replaceProcess(command []string) error {
	path, err := exec.LookPath(command[0])
	if err != nil {
		return err
	}
	if err := syscall.Exec(path, command, os.Environ()); err != nil {
		return fmt.Errorf("run %s: %w", path, err)
	}
	return nil
}

// resolve returns the server's variables with each reference replaced by the
// value of the variable it names, or an error naming every one that isn't
// set.
func resolve(values map[string]manifest.Value) (map[string]string, error) {
	env := make(map[string]string, len(values))
	var unset []string
	for name, value := range values {
		if value.Ref == "" {
			env[name] = value.Plain
			continue
		}
		var ok bool
		if env[name], ok = os.LookupEnv(value.Ref); !ok {
			unset = append(unset, value.Ref)
		}
	}
	if len(unset) > 0 {
		slices.Sort(unset)
		return nil, fmt.Errorf("not set in the environment: %s", strings.Join(slices.Compact(unset), ", "))
	}
	return env, nil
}
