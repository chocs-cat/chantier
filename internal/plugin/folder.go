// Package plugin is chantier's agent plugin, as the spec's "The plugin" section
// describes it: its files, which ship inside the command (DEC-42), and
// installing them into the harnesses.
package plugin

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// The folders are named one by one: embedding their parent would leave out
// .claude-plugin, as it does every name that starts with a dot.
//
//go:embed files/plugin.json files/.claude-plugin files/skills
var embedded embed.FS

const (
	// Name is the plugin's name, and that of the marketplace that holds it.
	Name = "chantier"

	// dataVar names the environment variable that moves the folder's parent.
	dataVar = "XDG_DATA_HOME"

	// manifestName is the manifest in the plugin's folder that says its version.
	// .claude-plugin/ has a copy, since Antigravity only reads this one and
	// Claude Code only that one.
	manifestName = "plugin.json"

	versionMark = "{{version}}"
)

// Folder returns the folder chantier keeps the plugin in, which may not exist
// yet. It is $XDG_DATA_HOME/chantier/plugin, or ~/.local/share/chantier/plugin
// when XDG_DATA_HOME is unset, empty or not an absolute path.
func Folder() (string, error) {
	base := os.Getenv(dataVar)
	if !filepath.IsAbs(base) {
		userHome, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("locate the plugin's folder: %w", err)
		}
		base = filepath.Join(userHome, ".local", "share")
	}
	return filepath.Join(base, "chantier", "plugin"), nil
}

// files returns the plugin's files, by their paths in the folder with "/"
// separators, for this version of chantier.
func files(version string) (map[string][]byte, error) {
	all := map[string][]byte{}
	err := fs.WalkDir(embedded, "files", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := embedded.ReadFile(name)
		if err != nil {
			return err
		}
		if path.Ext(name) == ".json" {
			content = bytes.ReplaceAll(content, []byte(versionMark), []byte(version))
		}
		all[strings.TrimPrefix(name, "files/")] = content
		return nil
	})
	return all, err
}

// write leaves the plugin's files in the folder, and nothing else. It never
// writes through a symbolic link, in the folder's place or inside it: that could
// lead into a checkout of someone's. Each file is replaced in one step, the
// manifests after the skills, so a harness that reads the folder meanwhile finds
// a plugin that works. The manifest that says the version comes last of all, so
// a run that is cut short leaves the old version, and the next one finishes it.
func write(folder, version string) error {
	want, err := files(version)
	if err != nil {
		return err
	}
	if err := makeReal(folder); err != nil {
		return fmt.Errorf("write the plugin: %w", err)
	}
	names := make([]string, 0, len(want))
	keep := map[string]bool{".": true}
	for name := range want {
		if name != manifestName {
			names = append(names, name)
		}
		for part := name; part != "."; part = path.Dir(part) {
			keep[part] = true
		}
	}
	slices.SortFunc(names, func(a, b string) int {
		if aSkill, bSkill := strings.HasPrefix(a, "skills/"), strings.HasPrefix(b, "skills/"); aSkill != bSkill {
			if aSkill {
				return -1
			}
			return 1
		}
		return strings.Compare(a, b)
	})
	for _, name := range names {
		if err := writeFile(folder, name, want[name]); err != nil {
			return fmt.Errorf("write the plugin: %w", err)
		}
	}
	if err := prune(folder, keep); err != nil {
		return err
	}
	if err := writeFile(folder, manifestName, want[manifestName]); err != nil {
		return fmt.Errorf("write the plugin: %w", err)
	}
	return nil
}

// makeReal makes path a real folder, in place of anything else that is there.
func makeReal(path string) error {
	info, err := os.Lstat(path)
	switch {
	case err == nil && info.IsDir():
		return nil
	case err == nil:
		if err := os.Remove(path); err != nil {
			return err
		}
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}
	return os.MkdirAll(path, 0o755)
}

func writeFile(folder, name string, content []byte) error {
	parent := folder
	for _, part := range strings.Split(path.Dir(name), "/") {
		parent = filepath.Join(parent, part)
		if err := makeReal(parent); err != nil {
			return err
		}
	}
	dest := filepath.Join(parent, path.Base(name))
	info, err := os.Lstat(dest)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return err
	case info.IsDir():
		if err := os.RemoveAll(dest); err != nil {
			return err
		}
	case info.Mode().IsRegular():
		if old, err := os.ReadFile(dest); err == nil && bytes.Equal(old, content) {
			return nil
		}
	}

	temp, err := os.CreateTemp(parent, ".chantier-*.tmp")
	if err != nil {
		return err
	}
	_, err = temp.Write(content)
	if err == nil {
		err = temp.Chmod(0o644)
	}
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(temp.Name(), dest)
	}
	if err != nil {
		_ = os.Remove(temp.Name())
	}
	return err
}

// prune removes everything in the folder but what to keep, by its path there:
// what another version had, or a run that was cut short left. Of a symbolic
// link, it removes only the link.
func prune(folder string, keep map[string]bool) error {
	err := filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name, err := filepath.Rel(folder, path)
		if err != nil || keep[filepath.ToSlash(name)] {
			return err
		}
		if err := os.RemoveAll(path); err != nil {
			return err
		}
		if entry.IsDir() {
			return fs.SkipDir
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("remove what isn't the plugin's from its folder: %w", err)
	}
	return nil
}

// noVersion is what versionIn returns when the folder has no manifest: chantier
// never put a whole plugin there.
const noVersion = ""

// unknownVersion is what it returns for a manifest that doesn't say.
const unknownVersion = "an unknown version"

// versionIn returns the version of the plugin in the folder.
func versionIn(folder string) string {
	content, err := os.ReadFile(filepath.Join(folder, manifestName))
	if errors.Is(err, fs.ErrNotExist) {
		return noVersion
	}
	var manifest struct {
		Version string `json:"version"`
	}
	if err != nil || json.Unmarshal(content, &manifest) != nil || manifest.Version == "" {
		return unknownVersion
	}
	return manifest.Version
}
