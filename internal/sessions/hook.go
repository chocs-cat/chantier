package sessions

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// The harnesses chantier supports, by their names in chantier.toml.
const (
	ClaudeCode  = "claude-code"
	Codex       = "codex"
	Antigravity = "antigravity"
)

// FromHook reads what the harness hands its SessionStart hook and returns the
// session it describes, without its Dir and Started, and whether the session
// belongs in the index: a resumed or compacted session doesn't, and neither
// does a subagent's.
func FromHook(harness string, input io.Reader) (entry Entry, index bool, err error) {
	// The fields of every harness; none uses a name for something else.
	var hook struct {
		// Claude Code and Codex.
		SessionID      string `json:"session_id"`
		TranscriptPath string `json:"transcript_path"`
		Source         string `json:"source"`
		// Claude Code. It sends agent_type for a session started with --agent
		// too, so only agent_id marks a subagent.
		SessionTitle string `json:"session_title"`
		AgentID      string `json:"agent_id"`
		// Antigravity, which doesn't say how the session started.
		ConversationID     string `json:"conversationId"`
		RootConversationID string `json:"rootConversationId"`
		TranscriptPathAG   string `json:"transcriptPath"`
	}
	// Decode stops at the end of the object, so a harness that leaves standard
	// input open doesn't hold the hook up.
	if err := json.NewDecoder(input).Decode(&hook); err != nil {
		return Entry{}, false, fmt.Errorf("read the hook input: %w", err)
	}

	entry = Entry{Harness: harness, ID: hook.SessionID, Transcript: absolute(hook.TranscriptPath)}
	index = hook.Source != "resume" && hook.Source != "compact"
	switch harness {
	case ClaudeCode:
		entry.Title = hook.SessionTitle
		index = index && hook.AgentID == ""
	case Codex:
	case Antigravity:
		entry.ID = hook.ConversationID
		entry.Transcript = absolute(hook.TranscriptPathAG)
		index = hook.RootConversationID == "" || hook.RootConversationID == hook.ConversationID
	default:
		return Entry{}, false, fmt.Errorf("unknown harness %q", harness)
	}
	if entry.ID == "" {
		return Entry{}, false, errors.New("the hook input has no session id")
	}
	return entry, index, nil
}

// absolute returns the transcript's path with a leading ~/ expanded, or
// nothing when that doesn't give an absolute path: the index holds no other
// kind.
func absolute(path string) string {
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		userHome, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		path = filepath.Join(userHome, rest)
	}
	if !filepath.IsAbs(path) {
		return ""
	}
	return path
}
