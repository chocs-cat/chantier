package manifest

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/chocs-cat/chantier/internal/harness"
)

// table is a table of the manifest and where it is, to name it in errors. One
// the manifest leaves out has nil values, and reads as an empty one.
type table struct {
	path   toml.Key
	values map[string]any
}

func (t table) key(name string) toml.Key {
	return append(slices.Clone(t.path), name)
}

// errorf returns an error that starts with the key's full name.
func (t table) errorf(name, format string, args ...any) error {
	return fmt.Errorf("%s %s", t.key(name), fmt.Sprintf(format, args...))
}

func (t table) names() []string {
	return slices.Sorted(maps.Keys(t.values))
}

// allow returns an error for a key that isn't one of the known ones (DEC-13).
func (t table) allow(known ...string) error {
	for _, name := range t.names() {
		if !slices.Contains(known, name) {
			return t.errorf(name, "is not a setting chantier knows: expected %s", strings.Join(known, ", "))
		}
	}
	return nil
}

func (t table) table(name string) (table, error) {
	v, ok := t.values[name]
	if !ok {
		return table{path: t.key(name)}, nil
	}
	values, ok := v.(map[string]any)
	if !ok {
		return table{}, t.errorf(name, "must be a table")
	}
	return table{path: t.key(name), values: values}, nil
}

// onlySwitch returns the one setting of the table name, which is true when the
// manifest leaves it out.
func (t table) onlySwitch(name, setting string) (bool, error) {
	own, err := t.table(name)
	if err != nil {
		return false, err
	}
	if err := own.allow(setting); err != nil {
		return false, err
	}
	v, ok := own.values[setting]
	if !ok {
		return true, nil
	}
	on, ok := v.(bool)
	if !ok {
		return false, own.errorf(setting, "must be true or false")
	}
	return on, nil
}

// string returns a string of a server's table.
func (t table) string(name string) (string, error) {
	s, ok := t.values[name].(string)
	if !ok {
		return "", t.errorf(name, "must be a string")
	}
	return s, checkString(t.key(name), s)
}

// required returns a string of a server's table that must not be empty.
func (t table) required(name string) (string, error) {
	s, err := t.string(name)
	if err == nil && s == "" {
		err = t.errorf(name, "is empty")
	}
	return s, err
}

func (t table) strings(name string) ([]string, error) {
	v, ok := t.values[name]
	if !ok {
		return nil, nil
	}
	items, ok := v.([]any)
	if !ok {
		return nil, t.errorf(name, "must be a list of strings")
	}
	list := make([]string, len(items))
	for i, item := range items {
		if list[i], ok = item.(string); !ok {
			return nil, t.errorf(name, "must be a list of strings")
		}
	}
	return list, nil
}

// harnessList returns a list of harnesses, each once, or a copy of fallback
// when the manifest leaves it out.
func (t table) harnessList(name string, fallback []string) ([]string, error) {
	if _, ok := t.values[name]; !ok {
		return slices.Clone(fallback), nil
	}
	listed, err := t.strings(name)
	if err != nil {
		return nil, err
	}
	list := []string{}
	for _, h := range listed {
		if !slices.Contains(harness.Names(), h) {
			return nil, t.errorf(name, "has an unknown harness, %q: expected %s", h, strings.Join(harness.Names(), ", "))
		}
		if !slices.Contains(list, h) {
			list = append(list, h)
		}
	}
	return list, nil
}

// valueTable reads a table of strings and environment references: a server's
// env or headers.
func (t table) valueTable(name string) (map[string]Value, error) {
	entries, err := t.table(name)
	if err != nil {
		return nil, err
	}
	values := make(map[string]Value, len(entries.values))
	for _, entry := range entries.names() {
		key := entries.key(entry)
		if err := checkString(key, entry); err != nil {
			return nil, err
		}
		switch v := entries.values[entry].(type) {
		case string:
			if err := checkString(key, v); err != nil {
				return nil, err
			}
			values[entry] = Value{Plain: v}
		case map[string]any:
			ref, err := parseReference(table{path: key, values: v})
			if err != nil {
				return nil, err
			}
			values[entry] = Value{Ref: ref}
		default:
			return nil, entries.errorf(entry, `must be a string or an environment reference, { env = "NAME" }`)
		}
	}
	return values, nil
}

// checkString refuses a string that harnesses would read differently: some
// expand ${NAME}, the others pass it on as it is.
func checkString(key toml.Key, s string) error {
	if strings.Contains(s, "${") {
		return fmt.Errorf(`%s contains "${", which only some harnesses expand: use an environment reference, { env = "NAME" }, in env, headers or bearer instead`, key)
	}
	return nil
}
