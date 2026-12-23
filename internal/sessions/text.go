package sessions

import (
	"regexp"
	"strings"
	"unicode"
)

// escapes matches terminal escape sequences whole, so that what follows the
// escape character isn't left behind as text.
var escapes = regexp.MustCompile(`(?:\x1b\[|\x{9b})[0-?]*[ -/]*[@-~]` + // control sequences: colors, cursor
	`|(?:\x1b[\]PX^_]|[\x{90}\x{98}\x{9d}-\x{9f}])[^\x07\x1b\x{9c}]*(?:\x07|\x1b\\|\x{9c})?` + // strings: titles, links
	`|\x1b[ -/]*[0-~]`)

// pastedTags matches the tags Claude Code puts around text the user pasted.
var pastedTags = regexp.MustCompile(`</?pasted_content[^<>]*>`)

// OneLine returns s as one line that is safe to print in a terminal: without
// escape sequences, control characters or those that reorder text, and with
// each run of white space as one space.
func OneLine(s string) string {
	s = strings.Map(func(r rune) rune {
		if !unicode.IsSpace(r) && (unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r)) {
			return -1
		}
		return r
	}, escapes.ReplaceAllString(s, ""))
	return strings.Join(strings.Fields(s), " ")
}
