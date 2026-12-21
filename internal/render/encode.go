package render

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/chocs-cat/chantier/internal/manifest"
)

// checkJSON returns an error naming the first key whose value JSON can't hold.
func checkJSON(key toml.Key, value any) error {
	switch v := value.(type) {
	case time.Time:
		return fmt.Errorf("%s is a date or a time, which JSON doesn't have: use a string", key)
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("%s is infinity or not a number, which JSON doesn't have", key)
		}
	case map[string]any:
		for _, name := range slices.Sorted(maps.Keys(v)) {
			if err := checkJSON(append(slices.Clone(key), name), v[name]); err != nil {
				return err
			}
		}
	case []map[string]any:
		for _, item := range v {
			if err := checkJSON(key, item); err != nil {
				return err
			}
		}
	case []any:
		for _, item := range v {
			if err := checkJSON(key, item); err != nil {
				return err
			}
		}
	}
	return nil
}

func encodeJSON(value any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(value); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func encodeTOML(value map[string]any) ([]byte, error) {
	var b bytes.Buffer
	fmt.Fprintf(&b, "# Written by chantier from %s: change that file, then run chantier render.\n\n", manifest.Name)
	enc := toml.NewEncoder(&b)
	enc.Indent = ""
	if err := enc.Encode(withLocalTimes(value)); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// literal is a value already written as TOML.
type literal string

// MarshalTOML returns the value as it is.
func (l literal) MarshalTOML() ([]byte, error) { return []byte(l), nil }

// withLocalTimes returns a copy of a decoded TOML value in which dates and
// times without an offset are already written out. The library would shift them
// by this machine's offset from UTC. It marks them, when it reads them, by the
// name of their location.
func withLocalTimes(value any) any {
	switch v := value.(type) {
	case time.Time:
		switch v.Location().String() {
		case "datetime-local":
			return literal(v.Format("2006-01-02T15:04:05.999999999"))
		case "date-local":
			return literal(v.Format("2006-01-02"))
		case "time-local":
			return literal(v.Format("15:04:05.999999999"))
		}
	case map[string]any:
		copied := make(map[string]any, len(v))
		for name, item := range v {
			copied[name] = withLocalTimes(item)
		}
		return copied
	case []map[string]any:
		copied := make([]any, len(v))
		for i, item := range v {
			copied[i] = withLocalTimes(item)
		}
		return copied
	case []any:
		copied := make([]any, len(v))
		for i, item := range v {
			copied[i] = withLocalTimes(item)
		}
		return copied
	}
	return value
}
