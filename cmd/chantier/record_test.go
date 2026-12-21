package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chocs-cat/chantier/internal/home"
	"github.com/chocs-cat/chantier/internal/sessions"
	"github.com/chocs-cat/chantier/internal/state"
)

// setState points the user's home and state directories at temporary ones and
// returns both, the state directory as chantier names it.
func setState(t *testing.T) (userHome, stateDir string) {
	t.Helper()
	userHome = t.TempDir()
	t.Setenv("HOME", userHome)
	t.Setenv(home.EnvVar, "")
	base := t.TempDir()
	t.Setenv(state.EnvVar, base)
	return userHome, filepath.Join(base, "chantier")
}

// record runs the hook command and checks that it stays silent.
func record(t *testing.T, input string, args ...string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := run(args, strings.NewReader(input), &stdout, &stderr); code != 0 {
		t.Errorf("run(%q) = %d, want 0", args, code)
	}
	if stdout.Len() != 0 || stderr.Len() != 0 {
		t.Errorf("run(%q) printed %q and %q, want nothing", args, stdout.String(), stderr.String())
	}
}

// read returns the file's content, or nothing when it doesn't exist.
func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(data)
}

func TestRecordIndexesASession(t *testing.T) {
	tests := []struct {
		name    string
		harness string
		input   string
		want    string // the index line, with HOME and STARTED to fill in
	}{
		{
			name:    "claude code",
			harness: "claude-code",
			input: `{"session_id":"c1","transcript_path":"/t/c1.jsonl","cwd":"/elsewhere","hook_event_name":"SessionStart",
				"source":"startup","model":"claude-opus-5-5","agent_type":"reviewer","session_title":"Fix the build"}`,
			want: `{"harness":"claude-code","id":"c1","dir":"HOME/.chantier","started":"STARTED","transcript":"/t/c1.jsonl","title":"Fix the build"}`,
		},
		{
			name:    "claude code fork",
			harness: "claude-code",
			input:   `{"session_id":"c2","transcript_path":"/t/c2.jsonl","source":"fork"}`,
			want:    `{"harness":"claude-code","id":"c2","dir":"HOME/.chantier","started":"STARTED","transcript":"/t/c2.jsonl"}`,
		},
		{
			name:    "codex",
			harness: "codex",
			input: `{"session_id":"x1","transcript_path":null,"cwd":"/elsewhere","hook_event_name":"SessionStart",
				"model":"gpt","permission_mode":"default","source":"startup"}`,
			want: `{"harness":"codex","id":"x1","dir":"HOME/.chantier","started":"STARTED"}`,
		},
		{
			name:    "antigravity",
			harness: "antigravity",
			input: `{"conversationId":"a1","rootConversationId":"a1","workspacePaths":["/elsewhere"],
				"transcriptPath":"~/.gemini/a1.jsonl"}`,
			want: `{"harness":"antigravity","id":"a1","dir":"HOME/.chantier","started":"STARTED","transcript":"HOME/.gemini/a1.jsonl"}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			userHome, stateDir := setState(t)
			before := time.Now().Truncate(time.Second)
			record(t, tt.input, "sessions", "record", tt.harness)
			record(t, tt.input, "sessions", "record", tt.harness)

			got := read(t, filepath.Join(stateDir, sessions.IndexName))
			var entry struct{ Started string }
			if err := json.Unmarshal([]byte(got), &entry); err != nil {
				t.Fatalf("index holds %q, want one line: %v", got, err)
			}
			at, err := time.Parse(time.RFC3339, entry.Started)
			if err != nil || at.Before(before) || at.After(time.Now()) {
				t.Errorf("started is %q, want the current time in RFC 3339", entry.Started)
			}
			want := strings.NewReplacer("HOME", userHome, "STARTED", entry.Started).Replace(tt.want) + "\n"
			if got != want {
				t.Errorf("index holds\n%swant\n%s", got, want)
			}
			if log := read(t, filepath.Join(stateDir, state.LogName)); log != "" {
				t.Errorf("log holds %q, want nothing", log)
			}
		})
	}
}

func TestRecordUsesTheDirOption(t *testing.T) {
	_, stateDir := setState(t)
	t.Setenv(home.EnvVar, "relative") // --dir wins, so this doesn't matter
	record(t, `{"session_id":"x1"}`, "--dir", "/srv/chantier", "sessions", "record", "codex")
	if got := read(t, filepath.Join(stateDir, sessions.IndexName)); !strings.Contains(got, `"dir":"/srv/chantier"`) {
		t.Errorf("index holds %q, want the directory --dir names", got)
	}
}

func TestRecordSkipsSessionsThatArentNew(t *testing.T) {
	tests := []struct{ name, harness, input string }{
		{"claude code resume", "claude-code", `{"session_id":"s","source":"resume"}`},
		{"claude code compact", "claude-code", `{"session_id":"s","source":"compact"}`},
		{"claude code subagent", "claude-code", `{"session_id":"s","source":"startup","agent_id":"sub"}`},
		{"codex resume", "codex", `{"session_id":"s","source":"resume"}`},
		{"codex compact", "codex", `{"session_id":"s","source":"compact"}`},
		{"antigravity subagent", "antigravity", `{"conversationId":"s","rootConversationId":"root"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, stateDir := setState(t)
			record(t, tt.input, "sessions", "record", tt.harness)
			for _, name := range []string{sessions.IndexName, state.LogName} {
				if got := read(t, filepath.Join(stateDir, name)); got != "" {
					t.Errorf("%s holds %q, want nothing", name, got)
				}
			}
		})
	}
}

func TestRecordLogsProblemsSilently(t *testing.T) {
	const valid = `{"session_id":"s","source":"startup"}`
	tests := []struct {
		name  string
		input string
		env   string // CHANTIER_HOME
		args  []string
		want  string // in the log
	}{
		{name: "empty input", args: []string{"codex"}, want: "EOF"},
		{name: "malformed input", input: `{"session_id":`, args: []string{"codex"}, want: "hook input"},
		{name: "no id", input: `{"source":"startup"}`, args: []string{"codex"}, want: "no session id"},
		{name: "unknown harness", input: valid, args: []string{"nope"}, want: "nope"},
		{name: "no harness", input: valid, want: "harness"},
		{name: "relative CHANTIER_HOME", input: valid, env: "relative", args: []string{"codex"}, want: home.EnvVar},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, stateDir := setState(t)
			t.Setenv(home.EnvVar, tt.env)
			record(t, tt.input, append([]string{"sessions", "record"}, tt.args...)...)

			log := read(t, filepath.Join(stateDir, state.LogName))
			if strings.Count(log, "\n") != 1 || !strings.Contains(log, tt.want) {
				t.Errorf("log holds %q, want one line about %q", log, tt.want)
			}
			if got := read(t, filepath.Join(stateDir, sessions.IndexName)); got != "" {
				t.Errorf("index holds %q, want nothing", got)
			}
		})
	}
}

func TestRecordWithoutAStateDirectory(t *testing.T) {
	setState(t)
	// A file where the state directory's parent should be fails for any user,
	// root included.
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(state.EnvVar, blocked)
	record(t, `{"session_id":"s"}`, "sessions", "record", "codex")
}
