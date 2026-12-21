// Package manifest reads chantier.toml, as the spec's "chantier.toml" section
// defines it.
//
// The reader decodes the file into plain maps and checks those itself, rather
// than decoding into structs: an error must name the key at fault and never
// quote a value where a user may have pasted a secret (DEC-5).
package manifest

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/chocs-cat/chantier/internal/harness"
)

// Name is the manifest's file name in the chantier directory.
const Name = "chantier.toml"

// specVersion is the spec version this chantier follows.
const specVersion = 1

// Manifest is a valid chantier.toml, with the defaults applied.
type Manifest struct {
	// Harnesses are the enabled harnesses, each once.
	Harnesses []string
	// Settings holds, by harness, the table copied into that harness's own
	// settings file. What is in it is not checked.
	Settings map[string]map[string]any
	// RecordSessions says whether to index the sessions started here.
	RecordSessions bool
	// Servers are the MCP servers, by name.
	Servers map[string]Server
}

// Server is an MCP server. It has either a Command or a URL.
type Server struct {
	Command string
	Args    []string
	Env     map[string]Value
	// Cwd is the absolute path of the directory the command runs in, or empty
	// when the manifest doesn't give one.
	Cwd string

	URL     string
	Headers map[string]Value
	// Bearer names the environment variable that holds the bearer token.
	Bearer string

	// Only lists the harnesses that get the server: the enabled ones unless
	// the manifest says otherwise, and then possibly some that aren't enabled.
	Only []string
}

// Value is the value of an environment variable or a header: plain text, or,
// when Ref is not empty, the name of the environment variable that holds it.
type Value struct {
	Plain string
	Ref   string
}

// settingsTable names the table under [harnesses.<name>] that is copied into
// the harness's settings file.
var settingsTable = map[string]string{
	harness.ClaudeCode:  "settings",
	harness.Codex:       "config",
	harness.Antigravity: "hooks",
}

// SettingsKey returns the full name of the table copied into the harness's
// settings file, to name it in errors.
func SettingsKey(name string) toml.Key {
	return toml.Key{"harnesses", name, settingsTable[name]}
}

var (
	serverName   = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	variableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

const variableRule = "use only letters, digits and underscores, and don't start with a digit"

// Read reads and checks the manifest of the chantier directory dir, an
// absolute path. An error names the file and what is wrong in it.
func Read(dir string) (*Manifest, error) {
	path := filepath.Join(dir, Name)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read the manifest: %w", err)
	}
	var root map[string]any
	if _, err := toml.Decode(string(data), &root); err != nil {
		return nil, fmt.Errorf("%s: %w", path, syntaxError(err))
	}
	m, err := parse(table{values: root}, dir)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return m, nil
}

// syntaxError says where the TOML is invalid. Most of the library's messages
// quote the text they stumble on, which may be a secret missing its quotes,
// so only those about a repeated key, which quote nothing else, are kept.
func syntaxError(err error) error {
	var parseErr toml.ParseError
	if !errors.As(err, &parseErr) {
		return errors.New("invalid TOML")
	}
	message := "invalid TOML"
	if strings.HasPrefix(parseErr.Message, "Key '") {
		message += ": " + parseErr.Message
	} else if parseErr.LastKey != "" {
		message += ", at or after the key " + parseErr.LastKey
	}
	return fmt.Errorf("line %d: %s", parseErr.Position.Line, message)
}

func parse(root table, dir string) (*Manifest, error) {
	// The version comes first: the other keys mean something only under it.
	if err := checkSpec(root); err != nil {
		return nil, err
	}
	if err := root.allow("spec", "harnesses", "sessions", "mcp"); err != nil {
		return nil, err
	}

	m := &Manifest{RecordSessions: true}
	if err := m.parseHarnesses(root); err != nil {
		return nil, err
	}

	sessions, err := root.table("sessions")
	if err != nil {
		return nil, err
	}
	if err := sessions.allow("record"); err != nil {
		return nil, err
	}
	if v, ok := sessions.values["record"]; ok {
		if m.RecordSessions, ok = v.(bool); !ok {
			return nil, sessions.errorf("record", "must be true or false")
		}
	}

	if err := m.parseServers(root, dir); err != nil {
		return nil, err
	}
	return m, nil
}

func checkSpec(root table) error {
	v, ok := root.values["spec"]
	if !ok {
		return fmt.Errorf("spec is missing: add spec = %d", specVersion)
	}
	version, ok := v.(int64)
	if !ok {
		return root.errorf("spec", "must be a whole number, such as %d", specVersion)
	}
	if version != specVersion {
		return root.errorf("spec", "is %d, but this chantier only knows version %d", version, specVersion)
	}
	return nil
}

// parseHarnesses reads [harnesses]: the enabled list, beside a table for each
// harness (DEC-15).
func (m *Manifest) parseHarnesses(root table) error {
	harnesses, err := root.table("harnesses")
	if err != nil {
		return err
	}
	if err := harnesses.allow(append(harness.Names(), "enabled")...); err != nil {
		return err
	}
	if m.Harnesses, err = harnesses.harnessList("enabled", harness.Names()); err != nil {
		return err
	}

	m.Settings = map[string]map[string]any{}
	for _, name := range harness.Names() {
		own, err := harnesses.table(name)
		if err != nil {
			return err
		}
		key := settingsTable[name]
		if err := own.allow(key); err != nil {
			return err
		}
		settings, err := own.table(key)
		if err != nil {
			return err
		}
		if settings.values != nil {
			m.Settings[name] = settings.values
		}
	}
	return nil
}

func (m *Manifest) parseServers(root table, dir string) error {
	mcp, err := root.table("mcp")
	if err != nil {
		return err
	}
	if err := mcp.allow("servers"); err != nil {
		return err
	}
	servers, err := mcp.table("servers")
	if err != nil {
		return err
	}

	// Codex is the one harness whose copied table can declare servers too.
	codexServers, _ := m.Settings[harness.Codex]["mcp_servers"].(map[string]any)
	m.Servers = map[string]Server{}
	for _, name := range servers.names() {
		if !serverName.MatchString(name) {
			return servers.errorf(name, "is not a valid server name: use only letters, digits, hyphens and underscores")
		}
		if _, ok := codexServers[name]; ok {
			return servers.errorf(name, "is also declared in harnesses.codex.config.mcp_servers: keep one of them")
		}
		server, err := servers.table(name)
		if err != nil {
			return err
		}
		if m.Servers[name], err = parseServer(server, dir, m.Harnesses); err != nil {
			return err
		}
	}
	return nil
}

func parseServer(t table, dir string, enabled []string) (Server, error) {
	commandKeys := []string{"command", "args", "env", "cwd"}
	urlKeys := []string{"url", "headers", "bearer"}
	if err := t.allow(slices.Concat(commandKeys, urlKeys, []string{"only"})...); err != nil {
		return Server{}, err
	}

	_, hasCommand := t.values["command"]
	_, hasURL := t.values["url"]
	switch {
	case hasCommand && hasURL:
		return Server{}, fmt.Errorf("%s has both a command and a url: keep one", t.path)
	case !hasCommand && !hasURL:
		return Server{}, fmt.Errorf("%s needs a command or a url", t.path)
	}
	kind, otherKeys := "command", urlKeys
	if hasURL {
		kind, otherKeys = "url", commandKeys
	}
	for _, key := range otherKeys {
		if _, ok := t.values[key]; ok {
			return Server{}, t.errorf(key, "can't be used in a server with a %s", kind)
		}
	}

	var server Server
	var err error
	if server.Only, err = t.harnessList("only", enabled); err != nil {
		return Server{}, err
	}
	if hasCommand {
		err = server.parseCommand(t, dir)
	} else {
		err = server.parseURL(t)
	}
	return server, err
}

func (s *Server) parseCommand(t table, dir string) error {
	var err error
	if s.Command, err = t.required("command"); err != nil {
		return err
	}
	if s.Args, err = t.strings("args"); err != nil {
		return err
	}
	for _, arg := range s.Args {
		if err := checkString(t.key("args"), arg); err != nil {
			return err
		}
	}
	if s.Env, err = t.valueTable("env"); err != nil {
		return err
	}
	env := table{path: t.key("env")}
	for _, name := range slices.Sorted(maps.Keys(s.Env)) {
		if !variableName.MatchString(name) {
			return env.errorf(name, "is not a valid variable name: %s", variableRule)
		}
	}
	if _, ok := t.values["cwd"]; !ok {
		return nil
	}
	if s.Cwd, err = t.string("cwd"); err != nil {
		return err
	}
	if !filepath.IsAbs(s.Cwd) {
		s.Cwd = filepath.Join(dir, s.Cwd)
	}
	return nil
}

func (s *Server) parseURL(t table) error {
	var err error
	if s.URL, err = t.required("url"); err != nil {
		return err
	}
	if s.Headers, err = t.valueTable("headers"); err != nil {
		return err
	}
	bearer, ok := t.values["bearer"]
	if !ok {
		return nil
	}
	reference, ok := bearer.(map[string]any)
	if !ok {
		return t.errorf("bearer", `must be a reference to an environment variable, { env = "NAME" }, never the token itself`)
	}
	if s.Bearer, err = parseReference(table{path: t.key("bearer"), values: reference}); err != nil {
		return err
	}
	for name := range s.Headers {
		if strings.EqualFold(name, "Authorization") {
			return t.errorf("bearer", "can't be combined with an Authorization header: keep one")
		}
	}
	return nil
}

// parseReference returns the variable name in { env = "NAME" }. Its errors
// don't quote the name: someone may have put the secret itself there.
func parseReference(t table) (string, error) {
	if err := t.allow("env"); err != nil {
		return "", err
	}
	name, ok := t.values["env"].(string)
	if !ok {
		return "", fmt.Errorf(`%s must name an environment variable, as in { env = "NAME" }`, t.path)
	}
	if !variableName.MatchString(name) {
		return "", t.errorf("env", "is not a valid variable name: %s", variableRule)
	}
	return name, nil
}
