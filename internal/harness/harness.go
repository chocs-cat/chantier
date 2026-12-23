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

// ResumeCommand returns the command that resumes a session of the harness, as
// the spec's "Sessions" section lists them, or false when the harness isn't a
// supported one.
func ResumeCommand(name, id string) ([]string, bool) {
	switch name {
	case ClaudeCode:
		return []string{"claude", "--resume", id}, true
	case Codex:
		return []string{"codex", "resume", id}, true
	case Antigravity:
		return []string{"agy", "-r", id}, true
	default:
		return nil, false
	}
}
