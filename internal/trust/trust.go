// Package trust reads whether each harness trusts the chantier directory, from
// the file the harness records that in, as the spec's "Checking it" section
// lists them. It never changes those files, and says nothing of what else is in
// them (DEC-26).
package trust

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"

	"github.com/chocs-cat/chantier/internal/harness"
)

// Trusted reports whether the harness trusts the chantier directory dir, an
// absolute path. An entry for dir with its symbolic links resolved counts, and
// one for a folder above doesn't. The error says why there is no telling,
// quoting nothing from the file but the names of the settings it looks at.
func Trusted(harnessName, dir string) (bool, error) {
	paths := []string{dir}
	if resolved, err := filepath.EvalSymlinks(dir); err == nil && resolved != dir {
		paths = append(paths, resolved)
	}
	switch harnessName {
	case harness.ClaudeCode:
		return claudeCode(paths)
	case harness.Codex:
		return codex(paths)
	case harness.Antigravity:
		return antigravity(paths)
	}
	return false, fmt.Errorf("chantier doesn't know the harness %s", harnessName)
}

func claudeCode(paths []string) (bool, error) {
	file, err := configFile("CLAUDE_CONFIG_DIR", "", ".claude.json")
	if err != nil {
		return false, err
	}
	root, err := readTable(file, json.Unmarshal)
	if err != nil {
		return false, err
	}
	return anyEntry(file, root, paths, "hasTrustDialogAccepted", func(v any) (trusted, ok bool) {
		trusted, ok = v.(bool)
		return trusted, ok
	})
}

func codex(paths []string) (bool, error) {
	file, err := configFile("CODEX_HOME", ".codex", "config.toml")
	if err != nil {
		return false, err
	}
	root, err := readTable(file, toml.Unmarshal)
	if err != nil {
		return false, err
	}
	return anyEntry(file, root, paths, "trust_level", func(v any) (trusted, ok bool) {
		level, ok := v.(string)
		return level == "trusted", ok
	})
}

func antigravity(paths []string) (bool, error) {
	file, err := configFile("", ".gemini/antigravity-cli", "settings.json")
	if err != nil {
		return false, err
	}
	root, err := readTable(file, json.Unmarshal)
	if err != nil {
		return false, err
	}
	const key = "trustedWorkspaces"
	value, ok := root[key]
	if !ok {
		return false, nil
	}
	list, ok := value.([]any)
	if !ok {
		return false, unexpected(file, key)
	}
	for _, entry := range list {
		for _, path := range paths {
			if entry == path {
				return true, nil
			}
		}
	}
	return false, nil
}

// configFile returns the path of a harness's file: in the directory the
// environment variable names, or else in the given one of the home directory.
func configFile(variable, folder, name string) (string, error) {
	if variable != "" {
		if dir := os.Getenv(variable); dir != "" {
			return filepath.Join(dir, name), nil
		}
	}
	userHome, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(userHome, filepath.FromSlash(folder), name), nil
}

// readTable reads a file that holds a table. What the parser says is left out
// of the error, since it may quote the file.
func readTable(file string, unmarshal func([]byte, any) error) (map[string]any, error) {
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("there is no %s, so it may not be installed, or not used yet", file)
	}
	if err != nil {
		return nil, err
	}
	var root map[string]any
	if err := unmarshal(data, &root); err != nil || root == nil {
		return nil, fmt.Errorf("%s isn't in the format chantier knows", file)
	}
	return root, nil
}

// anyEntry reports whether projects."<path>".<key> says that the directory is
// trusted for one of the paths. An entry that isn't there doesn't.
func anyEntry(file string, root map[string]any, paths []string, key string, read func(any) (trusted, ok bool)) (bool, error) {
	value, ok := root["projects"]
	if !ok {
		return false, nil
	}
	projects, ok := value.(map[string]any)
	if !ok {
		return false, unexpected(file, "projects")
	}
	var unknown error
	for _, path := range paths {
		value, ok := projects[path]
		if !ok {
			continue
		}
		project, ok := value.(map[string]any)
		if !ok {
			unknown = unexpected(file, "projects")
			continue
		}
		value, ok = project[key]
		if !ok {
			continue
		}
		trusted, ok := read(value)
		if !ok {
			unknown = unexpected(file, key)
		} else if trusted {
			return true, nil
		}
	}
	return false, unknown
}

func unexpected(file, key string) error {
	return fmt.Errorf("%s in %s isn't in the format chantier knows", key, file)
}
