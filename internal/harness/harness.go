// Package harness names the agent harnesses chantier supports.
package harness

// The harnesses, by their names in chantier.toml.
const (
	ClaudeCode  = "claude-code"
	Codex       = "codex"
	Antigravity = "antigravity"
)

// Names returns every supported harness, in the order the spec lists them.
func Names() []string {
	return []string{ClaudeCode, Codex, Antigravity}
}
