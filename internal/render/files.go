// Package render writes the files harnesses read from chantier.toml, as the
// spec's "Rendering" section defines it.
package render

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/chocs-cat/chantier/internal/harness"
	"github.com/chocs-cat/chantier/internal/manifest"
	"github.com/chocs-cat/chantier/internal/shell"
)

// File is a rendered file: its path in the chantier directory, with /
// separators, and what it holds.
type File struct {
	Path    string
	Content []byte
}

// Skipped is a server left out of a harness's file, because the harness has no
// way to refer to the secret the server needs (DEC-5).
type Skipped struct {
	Server, Harness string
}

// CheckDir says whether files that name the chantier directory dir, an absolute
// path, can be rendered.
func CheckDir(dir string) error {
	if strings.Contains(dir, "${") {
		return fmt.Errorf(`the chantier directory's path, %s, contains "${", which Claude Code would expand in the files it reads: move the directory`, dir)
	}
	if !utf8.ValidString(dir) {
		return fmt.Errorf("the chantier directory's path, %q, isn't valid UTF-8, which the files naming it must be: move the directory", dir)
	}
	return nil
}

// Files returns the files the manifest calls for in the chantier directory
// dir, an absolute path, and the servers skipped. It writes nothing, and gives
// the same bytes for the same manifest. An error names the key at fault, and
// never a value: the copied tables may hold anything.
func Files(m *manifest.Manifest, dir string) ([]File, []Skipped, error) {
	if err := CheckDir(dir); err != nil {
		return nil, nil, err
	}

	r := renderer{m: m, dir: dir}
	for _, name := range harness.Names() {
		if !slices.Contains(m.Harnesses, name) {
			continue
		}
		var err error
		switch name {
		case harness.ClaudeCode:
			err = r.claudeCode()
		case harness.Codex:
			err = r.codex()
		case harness.Antigravity:
			err = r.antigravity()
		}
		if err != nil {
			return nil, nil, err
		}
	}
	return r.files, r.skipped, nil
}

// skips reports whether a server is left out of the harness's file, because
// the harness has no way to refer to the secret the server needs.
func skips(harnessName string, server manifest.Server) bool {
	if harnessName != harness.Antigravity || server.URL == "" {
		return false
	}
	_, refs := split(server.Headers)
	return len(refs) > 0 || server.Bearer != ""
}

// Reference is an environment variable a rendered server refers to.
type Reference struct {
	Variable, Server string
}

// Servers returns, by enabled harness, the sorted names of the servers the
// harness gets, and the ones skipped.
func Servers(m *manifest.Manifest) (map[string][]string, []Skipped) {
	got := map[string][]string{}
	var skipped []Skipped
	for _, name := range harness.Names() {
		if !slices.Contains(m.Harnesses, name) {
			continue
		}
		for _, serverName := range slices.Sorted(maps.Keys(m.Servers)) {
			server := m.Servers[serverName]
			switch {
			case !slices.Contains(server.Only, name):
			case skips(name, server):
				skipped = append(skipped, Skipped{Server: serverName, Harness: name})
			default:
				got[name] = append(got[name], serverName)
			}
		}
	}
	return got, skipped
}

// References returns the variables that the servers rendered for at least one
// harness refer to, by server, each once.
func References(m *manifest.Manifest) []Reference {
	rendered := map[string]bool{}
	got, _ := Servers(m)
	for _, names := range got {
		for _, name := range names {
			rendered[name] = true
		}
	}
	var all []Reference
	for _, name := range slices.Sorted(maps.Keys(rendered)) {
		server := m.Servers[name]
		variables := map[string]bool{}
		for _, values := range []map[string]manifest.Value{server.Env, server.Headers} {
			for _, value := range values {
				if value.Ref != "" {
					variables[value.Ref] = true
				}
			}
		}
		if server.Bearer != "" {
			variables[server.Bearer] = true
		}
		for _, variable := range slices.Sorted(maps.Keys(variables)) {
			all = append(all, Reference{Variable: variable, Server: name})
		}
	}
	return all
}

type renderer struct {
	m       *manifest.Manifest
	dir     string
	files   []File
	skipped []Skipped
}

// command is a command server, as every harness but Codex spells it, and the
// start of how Codex does. Values are plain: a reference is written in the
// harness's own form.
type command struct {
	Command string            `json:"command" toml:"command"`
	Args    []string          `json:"args,omitempty" toml:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty" toml:"env,omitempty"`
	Cwd     string            `json:"cwd,omitempty" toml:"cwd,omitempty"`
}

// launcher returns the command that has chantier start the server, with the
// variables and in the directory the harness can't give it.
func (r *renderer) launcher(name string) command {
	return command{Command: "chantier", Args: []string{"--dir", r.dir, "mcp", "exec", name}}
}

// servers returns the harness's servers, by name.
func (r *renderer) servers(harnessName string) map[string]manifest.Server {
	servers := map[string]manifest.Server{}
	for name, server := range r.m.Servers {
		if slices.Contains(server.Only, harnessName) {
			servers[name] = server
		}
	}
	return servers
}

func (r *renderer) claudeCode() error {
	settings, err := r.withSessionHook(harness.ClaudeCode)
	if err != nil {
		return err
	}
	if err := r.addJSON(".claude/settings.json", settings, len(settings)); err != nil {
		return err
	}

	type remote struct {
		// Claude Code skips a URL server without its type.
		Type    string            `json:"type"`
		URL     string            `json:"url"`
		Headers map[string]string `json:"headers,omitempty"`
	}
	servers := map[string]any{}
	for name, server := range r.servers(harness.ClaudeCode) {
		switch {
		case server.URL != "":
			headers := expanded(server.Headers)
			if server.Bearer != "" {
				headers["Authorization"] = "Bearer " + expansion(server.Bearer)
			}
			servers[name] = remote{Type: "http", URL: server.URL, Headers: headers}
		case server.Cwd != "":
			servers[name] = r.launcher(name)
		default:
			servers[name] = command{Command: server.Command, Args: server.Args, Env: expanded(server.Env)}
		}
	}
	return r.addServersJSON(".mcp.json", servers)
}

// expansion is how Claude Code refers to an environment variable.
func expansion(variable string) string {
	return "${" + variable + "}"
}

func expanded(values map[string]manifest.Value) map[string]string {
	all := make(map[string]string, len(values))
	for name, value := range values {
		all[name] = value.Plain
		if value.Ref != "" {
			all[name] = expansion(value.Ref)
		}
	}
	return all
}

func (r *renderer) codex() error {
	config, err := r.withSessionHook(harness.Codex)
	if err != nil {
		return err
	}

	type local struct {
		command
		// EnvVars are the variables Codex passes on from its own environment.
		EnvVars []string `toml:"env_vars,omitempty"`
	}
	type remote struct {
		URL         string            `toml:"url"`
		Bearer      string            `toml:"bearer_token_env_var,omitempty"`
		Headers     map[string]string `toml:"http_headers,omitempty"`
		HeadersFrom map[string]string `toml:"env_http_headers,omitempty"`
	}
	servers := map[string]any{}
	for name, server := range r.servers(harness.Codex) {
		if server.URL != "" {
			plain, refs := split(server.Headers)
			servers[name] = remote{URL: server.URL, Bearer: server.Bearer, Headers: plain, HeadersFrom: refs}
			continue
		}
		plain, refs := split(server.Env)
		entry := local{
			command: command{Command: server.Command, Args: server.Args, Env: plain, Cwd: server.Cwd},
			EnvVars: slices.Compact(slices.Sorted(maps.Values(refs))),
		}
		for variable, ref := range refs {
			if variable != ref {
				// Codex passes a variable on only under its own name.
				entry.command = r.launcher(name)
				break
			}
		}
		servers[name] = entry
	}

	if len(servers) > 0 {
		key := manifest.SettingsKey(harness.Codex)
		own, err := subtable(config, key, "mcp_servers")
		if err != nil {
			return err
		}
		maps.Copy(own, servers)
		config["mcp_servers"] = own
	}
	if len(config) == 0 {
		return nil
	}
	content, err := encodeTOML(config)
	if err != nil {
		return fmt.Errorf("write %s as TOML: %w", manifest.SettingsKey(harness.Codex), err)
	}
	r.files = append(r.files, File{Path: ".codex/config.toml", Content: content})
	return nil
}

// split separates plain values from references, which it returns by the name
// of the variable each refers to.
func split(values map[string]manifest.Value) (plain, refs map[string]string) {
	plain, refs = map[string]string{}, map[string]string{}
	for name, value := range values {
		if value.Ref != "" {
			refs[name] = value.Ref
		} else {
			plain[name] = value.Plain
		}
	}
	return plain, refs
}

func (r *renderer) antigravity() error {
	hooks, err := r.withSessionHook(harness.Antigravity)
	if err != nil {
		return err
	}
	if err := r.addJSON(".agents/hooks.json", hooks, len(hooks)); err != nil {
		return err
	}

	type remote struct {
		URL     string            `json:"serverUrl"`
		Headers map[string]string `json:"headers,omitempty"`
	}
	servers := map[string]any{}
	all := r.servers(harness.Antigravity)
	for _, name := range slices.Sorted(maps.Keys(all)) {
		server := all[name]
		isURL := server.URL != ""
		values := server.Env
		if isURL {
			values = server.Headers
		}
		plain, refs := split(values)
		switch {
		case skips(harness.Antigravity, server):
			r.skipped = append(r.skipped, Skipped{Server: name, Harness: harness.Antigravity})
		case isURL:
			servers[name] = remote{URL: server.URL, Headers: plain}
		case len(refs) > 0:
			servers[name] = r.launcher(name)
		default:
			servers[name] = command{Command: server.Command, Args: server.Args, Env: plain, Cwd: server.Cwd}
		}
	}
	return r.addServersJSON(".agents/mcp_config.json", servers)
}

func (r *renderer) addServersJSON(path string, servers map[string]any) error {
	return r.addJSON(path, map[string]any{"mcpServers": servers}, len(servers))
}

// addJSON adds a JSON file, unless it would hold nothing.
func (r *renderer) addJSON(path string, value any, entries int) error {
	if entries == 0 {
		return nil
	}
	content, err := encodeJSON(value)
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	r.files = append(r.files, File{Path: path, Content: content})
	return nil
}

// hookTimeout is how long, in seconds, a harness lets the session hook run.
// The hook gives up on a locked index well before. Changing it, or anything
// else in the hook, makes Codex ask its user to review the hook again (DEC-19).
const hookTimeout = 10

// hookName names chantier's hook in Antigravity's file.
const hookName = "chantier"

// withSessionHook returns a copy of the table the user declares for the
// harness's settings file, with chantier's session hook after the user's own
// when sessions are recorded (DEC-8).
func (r *renderer) withSessionHook(name string) (map[string]any, error) {
	key := manifest.SettingsKey(name)
	settings := map[string]any{}
	maps.Copy(settings, r.m.Settings[name])
	if name != harness.Codex {
		if err := checkJSON(key, settings); err != nil {
			return nil, err
		}
	}
	if _, ok := settings[hookName]; ok && name == harness.Antigravity {
		return nil, fmt.Errorf("%s has the name of chantier's own hook: rename it", key.String()+"."+hookName)
	}
	if !r.m.RecordSessions {
		return settings, nil
	}

	handler := map[string]any{
		"type":    "command",
		"command": fmt.Sprintf("chantier --dir %s sessions record %s", shell.Quote(r.dir), name),
		"timeout": hookTimeout,
	}
	if name == harness.Antigravity {
		settings[hookName] = map[string]any{"SessionStart": []any{handler}}
		return settings, nil
	}

	hooks, err := subtable(settings, key, "hooks")
	if err != nil {
		return nil, err
	}
	group := map[string]any{"hooks": []map[string]any{handler}}
	// A list of tables has one of two types, by how the manifest spells it.
	switch groups := hooks["SessionStart"].(type) {
	case nil:
		hooks["SessionStart"] = []map[string]any{group}
	case []map[string]any:
		hooks["SessionStart"] = append(slices.Clone(groups), group)
	case []any:
		hooks["SessionStart"] = append(slices.Clone(groups), group)
	default:
		return nil, fmt.Errorf("%s.hooks.SessionStart must be a list, for chantier to add its session hook to it", key)
	}
	settings["hooks"] = hooks
	return settings, nil
}

// subtable returns a copy of the table name in parent, whose full name is key,
// for chantier to add entries to: an empty one when parent has none.
func subtable(parent map[string]any, key fmt.Stringer, name string) (map[string]any, error) {
	copied := map[string]any{}
	switch own := parent[name].(type) {
	case nil:
	case map[string]any:
		maps.Copy(copied, own)
	default:
		return nil, fmt.Errorf("%s.%s must be a table, for chantier to add its own entries to it", key, name)
	}
	return copied, nil
}
