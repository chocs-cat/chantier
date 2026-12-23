package sessions

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/klauspost/compress/zstd"

	"github.com/chocs-cat/chantier/internal/harness"
)

const (
	// maxPrompt is how many characters of the user's first message are kept.
	maxPrompt = 200
	// maxLine bounds the memory one line of a transcript takes. A longer one
	// is skipped.
	maxLine = 64 << 20
	// maxWindow bounds the memory a compressed transcript can ask for.
	maxWindow = 128 << 20
)

// transcript reads what a harness's transcript says about a session. The
// formats are private to the harnesses and change without notice, so whatever
// doesn't look as expected is skipped (DEC-27).
type transcript interface {
	// line reads one line, and returns false when no other is needed.
	line(line []byte) bool
	// title and prompt return what the lines said, or nothing.
	title() string
	prompt() string
}

// describe sets the session's title from its transcript, or else leaves the
// index's, or else sets Prompt. Both are one line of text.
func (s *Session) describe() {
	s.Title = OneLine(s.Title)
	var t transcript
	switch s.Harness {
	case harness.ClaudeCode:
		t = &claudeCode{}
	case harness.Codex:
		if s.Title != "" {
			return // Its transcripts have no title to prefer.
		}
		t = &codex{}
	default:
		// Antigravity documents where its transcripts are, not their format.
		return
	}
	if s.Transcript == "" {
		return
	}
	// A transcript that is damaged part-way still says what came before.
	_ = readTranscript(s.Transcript, t)

	if title := OneLine(t.title()); title != "" {
		s.Title = title
	}
	if s.Title == "" {
		s.Prompt = t.prompt()
	}
}

// readTranscript gives t the lines of the transcript at path, or of its
// compressed file when there is none at path.
func readTranscript(path string, t transcript) error {
	f, err := openRegular(path)
	compressed := errors.Is(err, fs.ErrNotExist)
	if compressed {
		f, err = openRegular(path + compressedSuffix)
	}
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	if !compressed {
		return eachLine(f, t.line)
	}
	decoder, err := zstd.NewReader(f, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxWindow(maxWindow))
	if err != nil {
		return err
	}
	defer decoder.Close()
	return eachLine(decoder, t.line)
}

// openRegular opens a file for reading, and nothing else: opening a named
// pipe, for one, would wait for a writer.
func openRegular(path string) (*os.File, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	return os.Open(path)
}

// eachLine calls use with each line until it returns false. The line is only
// valid during the call. Lines have no usual length: one holds a whole tool
// result or pasted image.
func eachLine(r io.Reader, use func([]byte) bool) error {
	reader := bufio.NewReaderSize(r, 64<<10)
	var line []byte
	tooLong := false
	for {
		part, err := reader.ReadSlice('\n')
		if tooLong = tooLong || len(line)+len(part) > maxLine; !tooLong {
			line = append(line, part...)
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if !tooLong && len(line) > 0 && !use(line) {
			return nil
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		line, tooLong = line[:0], false
	}
}

// claudeCode reads a Claude Code transcript, as seen in version 2.1.356.
type claudeCode struct {
	named, automatic, first string
}

func (c *claudeCode) title() string {
	// The user's name for the session wins over a later automatic title, which
	// Claude Code can write again after it (DEC-31).
	if OneLine(c.named) != "" {
		return c.named
	}
	return c.automatic
}

func (c *claudeCode) prompt() string { return c.first }

func (c *claudeCode) line(line []byte) bool {
	// Decoding every line would take most of the time a long transcript does.
	title := bytes.Contains(line, []byte(`-title"`))
	message := c.first == "" && bytes.Contains(line, []byte(`"user"`))
	if !title && !message {
		return true
	}
	var record struct {
		Type        string `json:"type"`
		CustomTitle string `json:"customTitle"`
		AITitle     string `json:"aiTitle"`
		// Set on what Claude Code adds in the user's place.
		IsMeta           bool `json:"isMeta"`
		IsSidechain      bool `json:"isSidechain"`
		IsCompactSummary bool `json:"isCompactSummary"`
		Origin           *struct {
			Kind string `json:"kind"`
		} `json:"origin"`
		Message struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(line, &record) != nil {
		return true
	}
	switch record.Type {
	case "custom-title":
		c.named = record.CustomTitle
	case "ai-title":
		c.automatic = record.AITitle
	case "user":
		added := record.IsMeta || record.IsSidechain || record.IsCompactSummary ||
			record.Origin != nil && record.Origin.Kind != "human"
		if c.first == "" && !added {
			c.first = firstText(record.Message.Content)
		}
	}
	return true
}

// firstText returns the start of what the user wrote in a message: a string,
// or blocks of which some are text.
func firstText(content json.RawMessage) string {
	var text string
	if json.Unmarshal(content, &text) == nil {
		return start(withoutAdded(text))
	}
	var blocks []textBlock
	if json.Unmarshal(content, &blocks) != nil {
		return ""
	}
	for i := range blocks {
		blocks[i].Text = withoutAdded(blocks[i].Text)
	}
	return start(joinText(blocks))
}

// textBlock is a part of a message. Both harnesses mark text the same way.
type textBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func joinText(blocks []textBlock) string {
	var texts []string
	for _, block := range blocks {
		if block.Type == "text" {
			texts = append(texts, block.Text)
		}
	}
	return strings.Join(texts, " ")
}

// addedTags start the elements Claude Code writes in a user message: slash
// and shell commands and their output, notifications, reminders, and what is
// open in the editor.
var addedTags = []string{
	"command-", "local-command-", "bash-", "task-notification", "system-reminder", "ide_",
}

// withoutAdded returns a message's text without what Claude Code added to it:
// the elements it starts with, the tags around what the user pasted, and the
// note that stands for an interruption.
func withoutAdded(text string) string {
	for {
		text = strings.TrimSpace(text)
		name, _, ok := strings.Cut(strings.TrimPrefix(text, "<"), ">")
		if !ok || !strings.HasPrefix(text, "<") || !hasAnyPrefix(name, addedTags) {
			break
		}
		name, _, _ = strings.Cut(name, " ")
		_, text, _ = strings.Cut(text, "</"+name+">")
	}
	if strings.HasPrefix(text, "[Request interrupted by user") {
		return ""
	}
	return pastedTags.ReplaceAllString(text, " ")
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(s, prefix) {
			return true
		}
	}
	return false
}

// codex reads a Codex transcript, as version 0.179.0 writes it
// (codex-rs/rollout in openai/codex). What the user wrote is in events: the
// messages sent to the model also hold AGENTS.md and the environment.
type codex struct {
	first string
}

func (*codex) title() string { return "" }

func (c *codex) prompt() string { return c.first }

// codexRequest marks where the user's text starts in a message that an editor
// put context before.
const codexRequest = "## My request for Codex:"

func (c *codex) line(line []byte) bool {
	if !bytes.Contains(line, []byte(`"event_msg"`)) {
		return true
	}
	var record struct {
		Type    string `json:"type"`
		Payload struct {
			Type string `json:"type"`
			// In a user_message event.
			Message string `json:"message"`
			// In an item_completed event, which newer sessions have instead.
			Item struct {
				Type    string      `json:"type"`
				Content []textBlock `json:"content"`
			} `json:"item"`
		} `json:"payload"`
	}
	if json.Unmarshal(line, &record) != nil || record.Type != "event_msg" {
		return true
	}
	var text string
	switch payload := record.Payload; {
	case payload.Type == "user_message":
		text = payload.Message
	case payload.Type == "item_completed" && payload.Item.Type == "UserMessage":
		text = joinText(payload.Item.Content)
	}
	if _, request, ok := strings.Cut(text, codexRequest); ok {
		text = request
	}
	c.first = start(text)
	return c.first == ""
}

// start returns the start of a message, as one line.
func start(text string) string {
	runes := []rune(OneLine(text))
	return strings.TrimSpace(string(runes[:min(len(runes), maxPrompt)]))
}
