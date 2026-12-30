package manifest

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"

	"github.com/BurntSushi/toml"
)

// OfferSetting is what StopOffering adds to chantier.toml, as the user would
// type it.
const OfferSetting = "[plugin]\noffer = false"

// StopOffering saves in the chantier directory's manifest that the TUI doesn't
// offer the plugin (DEC-43). It only adds lines, and replaces the file in one
// step, where a symbolic link leads to. When it can't, the file is as it was,
// and the error says what to put in it.
func StopOffering(dir string) error {
	if err := stopOffering(dir); err != nil {
		return fmt.Errorf("%w: its [plugin] table has to say offer = false", err)
	}
	return nil
}

func stopOffering(dir string) error {
	m, err := Read(dir)
	if err != nil {
		return err
	}
	if !m.OfferPlugin {
		return nil
	}
	path, err := filepath.EvalSymlinks(filepath.Join(dir, Name))
	if err != nil {
		return err
	}
	// Replacing a file doesn't need the permission to write to it, but the user
	// can have taken that away on purpose.
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	_ = f.Close()
	if err != nil {
		return err
	}
	old, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	content, ok := withoutOffer(old)
	if !ok {
		return fmt.Errorf("chantier can't add a line to %s safely", filepath.Join(dir, Name))
	}
	return replace(path, content, info.Mode().Perm())
}

// pluginHeader is a line that starts the [plugin] table, unless it is part of a
// string.
var pluginHeader = regexp.MustCompile(`(?m)^[ \t]*\[[ \t]*(?:plugin|"plugin"|'plugin')[ \t]*\][ \t]*(?:#[^\r\n]*)?\r?$`)

// withoutOffer returns the manifest with offer = false added, or false when no
// place for it gives the same manifest but for that.
func withoutOffer(old []byte) ([]byte, bool) {
	var want map[string]any
	if err := toml.Unmarshal(old, &want); err != nil {
		return nil, false
	}
	newline := "\n"
	if i := bytes.IndexByte(old, '\n'); i > 0 && old[i-1] == '\r' {
		newline = "\r\n"
	}
	setting := "offer = false" + newline

	var tries [][]byte
	insert := func(at int, text string) {
		if at > 0 && old[at-1] != '\n' {
			text = newline + text
		}
		tries = append(tries, bytes.Join([][]byte{old[:at], old[at:]}, []byte(text)))
	}
	switch own := want["plugin"].(type) {
	case nil:
		want["plugin"] = map[string]any{"offer": false}
		insert(len(old), newline+"[plugin]"+newline+setting)
	case map[string]any:
		if _, ok := own["offer"]; ok {
			return nil, false
		}
		own["offer"] = false
		for _, header := range pluginHeader.FindAllIndex(old, -1) {
			insert(min(header[1]+1, len(old)), setting)
		}
	}
	for _, content := range tries {
		var got map[string]any
		if err := toml.Unmarshal(content, &got); err == nil && reflect.DeepEqual(got, want) {
			return content, true
		}
	}
	return nil, false
}

// replace gives the file at path, which isn't a link, the content in one step.
func replace(path string, content []byte, mode os.FileMode) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".chantier-*.tmp")
	if err != nil {
		return err
	}
	_, err = temp.Write(content)
	err = errors.Join(err, temp.Chmod(mode), temp.Sync(), temp.Close())
	if err == nil {
		err = os.Rename(temp.Name(), path)
	}
	if err != nil {
		_ = os.Remove(temp.Name())
	}
	return err
}
