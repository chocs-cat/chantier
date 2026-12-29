// Package frontmatter splits and joins Markdown files that start with YAML
// front matter: skills and notes.
package frontmatter

import (
	"bytes"

	"go.yaml.in/yaml/v3"
)

// Split returns the YAML between a first line --- and the next one, and what
// follows that line. The first line stays in the YAML, so that the lines an
// error names are the file's.
func Split(content []byte) (front, body []byte, ok bool) {
	content = bytes.TrimPrefix(content, []byte("\ufeff"))
	end := 0
	for line := range bytes.Lines(content) {
		isMark := string(bytes.TrimRight(line, " \t\r\n")) == "---"
		switch {
		case end == 0 && !isMark:
			return nil, nil, false
		case end > 0 && isMark:
			return content[:end], content[end+len(line):], true
		}
		end += len(line)
	}
	return nil, nil, false
}

// Join returns a file whose front matter holds the fields, a struct with yaml
// tags, followed by the body as it is. Encoding the fields as YAML quotes what
// would otherwise read back as something else.
func Join(fields any, body string) ([]byte, error) {
	front, err := yaml.Marshal(fields)
	if err != nil {
		return nil, err
	}
	return []byte("---\n" + string(front) + "---\n" + body), nil
}
