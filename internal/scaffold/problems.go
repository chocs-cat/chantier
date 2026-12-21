package scaffold

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/chocs-cat/chantier/internal/home"
)

func (s *Scaffold) instructionsProblem(path string) string {
	if _, err := os.ReadFile(path); err != nil {
		return path + " isn't a file that can be read, so sessions get no instructions: move it away and run `" + home.Command(s.dir, "init") + "` again"
	}
	return ""
}

func (s *Scaffold) claudeProblem(path string) string {
	const effect = ", so Claude Code doesn't read the instructions there: "
	content, err := os.ReadFile(path)
	if err != nil {
		return path + " isn't a file that can be read" + effect + "replace it with one that starts with the line @AGENTS.md"
	}
	instructions := s.path(instructionsName)
	if sameFile(path, instructions) || s.imports(string(content), instructions) {
		return ""
	}
	return path + " doesn't import AGENTS.md" + effect + "start it with the line @AGENTS.md"
}

// notImported matches what Claude Code doesn't look for imports in: comments,
// code blocks and code spans.
var notImported = regexp.MustCompile("(?s)<!--.*?-->|```.*?(```|$)|~~~.*?(~~~|$)|`[^`\n]*`")

// imports reports whether a CLAUDE.md with this content imports the file
// target. Claude Code reads an import anywhere in the text, relative to the
// file, and takes ~ for the user's home directory.
func (s *Scaffold) imports(content, target string) bool {
	for _, word := range strings.Fields(notImported.ReplaceAllString(content, " ")) {
		name, ok := strings.CutPrefix(word, "@")
		if !ok {
			continue
		}
		if rest, ok := strings.CutPrefix(name, "~/"); ok {
			if userHome, err := os.UserHomeDir(); err == nil {
				name = filepath.Join(userHome, rest)
			}
		}
		if !filepath.IsAbs(name) {
			name = s.path(name)
		}
		if filepath.Clean(name) == target || sameFile(name, target) {
			return true
		}
	}
	return false
}

func (s *Scaffold) skillsProblem(path string) string {
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		return path + " isn't a folder, so no harness finds skills there: move it away and run `" + home.Command(s.dir, "init") + "` again"
	}
	return ""
}

func (s *Scaffold) claudeSkillsProblem(path string) string {
	if target, err := os.Readlink(path); err == nil && filepath.Clean(target) == filepath.FromSlash(claudeSkillsTarget) {
		return ""
	}
	if sameFile(path, s.path(skillsName)) {
		return ""
	}
	return path + " doesn't lead to .agents/skills, so Claude Code doesn't find the skills there: move what you want to keep to .agents/skills, remove it and run `" + home.Command(s.dir, "init") + "` again"
}

// sameFile reports whether both paths lead to the same file or folder.
func sameFile(a, b string) bool {
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}
