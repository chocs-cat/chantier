// Package harness names the agent harnesses chantier supports.
package harness

import (
	"os"
	"os/exec"
)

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

// commands are what starts each harness.
var commands = map[string]string{
	ClaudeCode:  "claude",
	Codex:       "codex",
	Antigravity: "agy",
}

// titles are the harnesses' own names, for people.
var titles = map[string]string{
	ClaudeCode:  "Claude Code",
	Codex:       "Codex",
	Antigravity: "Antigravity",
}

// Title returns the name people know the harness by.
func Title(name string) string { return titles[name] }

// Find returns the path of the harness's command on the PATH, or false when it
// isn't there.
func Find(name string) (string, bool) {
	command, ok := commands[name]
	if !ok {
		return "", false
	}
	path, err := exec.LookPath(command)
	return path, err == nil
}

// Found returns those of the harnesses whose command is on the PATH.
func Found(names []string) []string {
	var found []string
	for _, name := range names {
		if _, ok := Find(name); ok {
			found = append(found, name)
		}
	}
	return found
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

// StartCommand returns the command that starts a session of the harness with
// this first message, as the spec's "Starting a session from a note" section
// lists them, or false when the harness isn't a supported one.
func StartCommand(name, message string) ([]string, bool) {
	switch name {
	case ClaudeCode:
		return []string{"claude", message}, true
	case Codex:
		return []string{"codex", message}, true
	case Antigravity:
		return []string{"agy", "-i", message}, true
	default:
		return nil, false
	}
}

// sessionVariables are the variables that the harnesses set, for the commands
// they run, to the id of the session.
var sessionVariables = map[string]string{
	ClaudeCode:  "CLAUDE_CODE_SESSION_ID",
	Codex:       "CODEX_THREAD_ID",
	Antigravity: "ANTIGRAVITY_CONVERSATION_ID",
}

// Session returns the harness that chantier is run from and the id of its
// session. Both are empty when there is none, or when several say so: one was
// started from another, and nothing tells which is the inner one.
func Session() (name, id string) {
	for harness, variable := range sessionVariables {
		value := os.Getenv(variable)
		switch {
		case value == "":
		case id != "":
			return "", ""
		default:
			name, id = harness, value
		}
	}
	return name, id
}
