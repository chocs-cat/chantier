package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/klauspost/compress/zstd"
)

// The records below are made up, in the shape harnesses write them: Claude
// Code 2.1.356, and Codex 0.179.0 (codex-rs/rollout in openai/codex).

func claudeUser(content, fields string) string {
	return `{"parentUuid":null,"isSidechain":false,` + fields + `"type":"user","message":{"role":"user","content":` + content + `},"uuid":"u1","sessionId":"s"}` + "\n"
}

func claudeTitle(title string) string {
	return `{"type":"ai-title","aiTitle":"` + title + `","sessionId":"s"}` + "\n"
}

func claudeName(name string) string {
	return `{"type":"custom-title","customTitle":"` + name + `","sessionId":"s"}` + "\n"
}

const (
	typed = `"promptSource":"typed","origin":{"kind":"human"},`

	claudeOpening = `{"type":"mode","mode":"normal","sessionId":"s"}` + "\n"
	claudeAnswer  = `{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"the \"user\" asked"}]}}` + "\n"

	// What Codex sends the model before the user's message, as user messages.
	codexOpening = `{"timestamp":"2026-12-21T09:00:00.000Z","type":"session_meta","payload":{"id":"s","cwd":"/d","originator":"codex_cli","cli_version":"0.179.0","source":"cli"}}
{"timestamp":"2026-12-21T09:00:00.100Z","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"# AGENTS.md instructions"},{"type":"input_text","text":"<environment_context>\n</environment_context>"}]}}
{"timestamp":"2026-12-21T09:00:00.200Z","type":"event_msg","payload":{"type":"task_started","turn_id":"t"}}
`
)

func codexMessage(text string) string {
	return `{"timestamp":"2026-12-21T09:00:01.000Z","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"` + text + `"}]}}
{"timestamp":"2026-12-21T09:00:01.100Z","type":"event_msg","payload":{"type":"user_message","message":"` + text + `","images":[],"local_images":[],"text_elements":[]}}
`
}

func compress(t *testing.T, content string) string {
	t.Helper()
	encoder, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoder.EncodeAll([]byte(content), nil))
}

// listed indexes a session with this transcript, and returns the title and
// prompt that --json gives it. It checks that the list shows the same text,
// and that listing changed no file.
func listed(t *testing.T, harness, indexTitle, file, content string) (title, prompt string) {
	t.Helper()
	dir, index := listHome(t)
	transcripts := t.TempDir()
	put(t, filepath.Join(transcripts, file), content)
	fields := map[string]string{"harness": harness, "transcript": filepath.Join(transcripts, "s.jsonl")}
	if indexTitle != "" {
		fields["title"] = indexTitle
	}
	put(t, index, indexLine(t, dir, "s", fields))
	before := tree(t, transcripts, filepath.Dir(index))

	objects := listJSON(t, "sessions")
	if len(objects) != 1 {
		t.Fatalf("listed %v, want one session", objects)
	}
	title, hasTitle := objects[0]["title"].(string)
	prompt, hasPrompt := objects[0]["prompt"].(string)
	if hasTitle && hasPrompt || hasTitle && title == "" || hasPrompt && prompt == "" {
		t.Errorf("printed %v, want a title or a prompt, and no empty one", objects[0])
	}
	stdout, _ := list(t, 0, "sessions")
	if strings.Count(stdout, "\n") != 1 || !strings.Contains(stdout, string([]rune(title + prompt)[:min(50, len([]rune(title+prompt)))])) {
		t.Errorf("printed %q, want one line with %q", stdout, title+prompt)
	}
	checkUnchanged(t, before, tree(t, transcripts, filepath.Dir(index)))
	return title, prompt
}

func TestSessionsReadsTranscripts(t *testing.T) {
	const claude, codex = "claude-code", "codex"
	long := strings.Repeat("x", 3<<20)
	tests := []struct {
		name, harness string
		indexTitle    string
		content       string
		title, prompt string
	}{
		{
			name: "latest automatic title", harness: claude, indexTitle: "From the index",
			content: claudeUser(`"hello"`, typed) + claudeTitle("First") + claudeAnswer + claudeTitle("Second"), title: "Second",
		},
		{
			name: "the user's name wins", harness: claude,
			content: claudeTitle("First") + claudeName("Old") + claudeName("Mine") + claudeTitle("Second"), title: "Mine",
		},
		{
			name: "a name taken back", harness: claude,
			content: claudeName("Mine") + claudeTitle("Second") + claudeName(""), title: "Second",
		},
		{
			name: "index title over a message", harness: claude, indexTitle: "From the index",
			content: claudeUser(`"hello"`, typed), title: "From the index",
		},
		{
			name: "first message", harness: claude,
			content: claudeOpening + claudeUser(`"compare\nthe two"`, typed) + claudeAnswer + claudeUser(`"later"`, typed),
			prompt:  "compare the two",
		},
		{
			name: "message in blocks", harness: claude,
			content: claudeUser(`[{"type":"image","source":{"data":"eA=="}},{"type":"text","text":"<ide_opened_file>a.go</ide_opened_file>"},{"type":"text","text":"what is this?"}]`, ""),
			prompt:  "what is this?",
		},
		{
			name: "text Claude Code added", harness: claude,
			content: claudeUser(`"caveat"`, `"isMeta":true,`) +
				claudeUser(`"<command-name>/clear</command-name>\n<command-message>clear</command-message>\n<command-args></command-args>"`, "") +
				claudeUser(`"<command-message>go</command-message>\n<command-name>/go</command-name>"`, typed) +
				claudeUser(`"<local-command-stdout>done</local-command-stdout>"`, "") +
				claudeUser(`"<bash-input>ls</bash-input>"`, "") +
				claudeUser(`"This session is being continued"`, `"isCompactSummary":true,`) +
				claudeUser(`"the agent is done"`, `"origin":{"kind":"task-notification"},`) +
				claudeUser(`[{"type":"tool_result","tool_use_id":"t","content":"output"}]`, "") +
				claudeUser(`[{"type":"text","text":"[Request interrupted by user]"}]`, "") +
				strings.Replace(claudeUser(`"from a subagent"`, ""), `"isSidechain":false`, `"isSidechain":true`, 1) +
				claudeUser(`"<system-reminder>\nbe brief\n</system-reminder>\nmine <b>too</b>"`, typed),
			prompt: "mine <b>too</b>",
		},
		{
			name: "pasted text", harness: claude,
			content: claudeUser(`"<pasted_content id=\"a1\">the log</pasted_content id=\"a1\"> why?"`, typed), prompt: "the log why?",
		},
		{
			name: "only text Claude Code added", harness: claude,
			content: claudeUser(`"<command-name>/exit</command-name>"`, "") + claudeUser(`"<bash-stdout>cut"`, ""),
		},
		{
			name: "title after a very long line", harness: claude,
			content: claudeUser(`"hello"`, typed) + claudeUser(`"`+long+`"`, typed) + claudeTitle("After"), title: "After",
		},
		{
			name: "damaged lines", harness: claude,
			content: "\x00\xff\n{\"type\":\"user\"\n" + `{"type":"user","message":"new shape"}` + "\n" + `{"type":"ai-title","aiTitle":7}` + "\n" + claudeTitle("Kept") + `{"type":"ai-title","aiTi`, title: "Kept",
		},
		{name: "title that would act on the terminal", harness: claude, content: claudeTitle(`Fix\nthe \u001b[31mred\u001b[0m\u0007 build`), title: "Fix the red build"},
		{name: "blank title", harness: claude, content: claudeUser(`"hello"`, typed) + claudeTitle(` \u001b[0m`), prompt: "hello"},
		{name: "long message", harness: claude, content: claudeUser(`"`+strings.Repeat("é", 500)+`"`, typed), prompt: strings.Repeat("é", 200)},
		{name: "empty", harness: claude},
		{name: "empty codex", harness: codex},

		{name: "codex", harness: codex, content: codexOpening + codexMessage(`which repos\nuse \u001b[1mGo\u001b[0m?`) + codexMessage("later"), prompt: "which repos use Go?"},
		{name: "codex index title", harness: codex, indexTitle: "From the index", content: codexOpening + codexMessage("hello"), title: "From the index"},
		{
			name: "codex newer events", harness: codex,
			content: codexOpening +
				`{"timestamp":"t","type":"event_msg","payload":{"type":"item_completed","thread_id":"s","turn_id":"t","item":{"type":"AgentMessage","id":"i","content":[{"type":"Text","text":"an answer"}]}}}` + "\n" +
				`{"timestamp":"t","type":"event_msg","payload":{"type":"item_completed","thread_id":"s","turn_id":"t","item":{"type":"UserMessage","id":"i","content":[{"type":"local_image","path":"/i.png"},{"type":"text","text":"what is this?","text_elements":[]}]}}}` + "\n",
			prompt: "what is this?",
		},
		{
			name: "codex from an editor", harness: codex,
			content: codexOpening + codexMessage(`# Context from my IDE setup:\n\n## Open tabs:\n- a.go\n\n## My request for Codex:\nexplain this`), prompt: "explain this",
		},
		{name: "codex without a message", harness: codex, content: codexOpening},

		{name: "antigravity", harness: "antigravity", content: `{"type":"USER_INPUT","content":"hello"}` + "\n"},
		{name: "a harness from a later version", harness: "other", indexTitle: "From the index", content: "?", title: "From the index"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			title, prompt := listed(t, tt.harness, tt.indexTitle, "s.jsonl", tt.content)
			if title != tt.title || prompt != tt.prompt {
				t.Errorf("title is %q and prompt %q, want %q and %q", title, prompt, tt.title, tt.prompt)
			}
			if tt.harness != codex {
				return
			}
			title, prompt = listed(t, tt.harness, tt.indexTitle, "s.jsonl.zst", compress(t, tt.content))
			if title != tt.title || prompt != tt.prompt {
				t.Errorf("compressed, title is %q and prompt %q, want %q and %q", title, prompt, tt.title, tt.prompt)
			}
		})
	}
}

func TestSessionsWithUnreadableTranscripts(t *testing.T) {
	dir, index := listHome(t)
	transcripts := t.TempDir()
	var lines string
	add := func(id string) string {
		path := filepath.Join(transcripts, id)
		lines += indexLine(t, dir, id, map[string]string{"harness": "codex", "transcript": path})
		return path
	}
	if err := os.Mkdir(add("directory"), 0o700); err != nil {
		t.Fatal(err)
	}
	// Opening it would hang the test: nothing writes to it.
	if err := syscall.Mkfifo(add("pipe"), 0o600); err != nil {
		t.Fatal(err)
	}
	put(t, add("not-zstd")+".zst", codexOpening+codexMessage("hello"))
	whole := compress(t, codexOpening+strings.Repeat(codexMessage("hello"), 1000))
	put(t, add("cut-short")+".zst", whole[:len(whole)/2])
	unreadable := add("no-permission")
	put(t, unreadable, codexOpening)
	if err := os.Chmod(unreadable, 0); err != nil {
		t.Fatal(err)
	}
	put(t, index, lines)

	if got, want := ids(listJSON(t, "sessions")), "no-permission cut-short not-zstd pipe directory"; got != want {
		t.Errorf("listed %q, want %q", got, want)
	}
}
