package scaffold

import (
	"os"
	"slices"
	"strings"

	"github.com/chocs-cat/chantier/internal/home"
	"github.com/chocs-cat/chantier/internal/manifest"
)

// Inspect says what is missing or wrong in the layout of the chantier
// directory dir, an absolute path, and how to fix it, one problem each. It
// changes nothing. What Create needs comes first, since the way out of the
// others is often to run it.
//
// rendered are the paths, in the directory, of the files chantier renders
// there. claudeCode says whether Claude Code is enabled: only it needs
// CLAUDE.md and .claude/skills.
func Inspect(dir string, rendered []string, claudeCode bool) []string {
	s, stops := find(dir)
	run := "run `" + home.Command(dir, "init") + "`"
	var problems []string
	stopped := map[string]bool{}
	for _, stop := range stops {
		problem := stop.err.Error()
		if stop.fix != "" {
			problem += ": " + stop.fix
		}
		problems = append(problems, problem)
		stopped[stop.name] = true
	}
	if !exists(dir) {
		return append(problems, "there is no chantier directory at "+dir+": "+run)
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return problems
	}

	// has reports whether an entry is there. One in a folder that isn't a real
	// one doesn't count as there or as missing: the folder is the problem.
	has := func(name string) bool { return exists(s.path(name)) }
	hidden := func(name string) bool {
		folder, _, nested := strings.Cut(name, "/")
		return nested && stopped[folder]
	}
	entries := []struct {
		name    string
		needed  bool   // it is a problem when it is missing
		without string // what doesn't work then
		problem func(path string) string
	}{
		{
			repositoryName, !stopped[repositoryName],
			"Codex and Antigravity may look for a repository in the folders above", s.repositoryProblem,
		},
		{
			gitignoreName, !has(gitignoreName) && !s.ignoresAll(rendered),
			"git doesn't ignore the files chantier renders", s.gitignoreProblem,
		},
		{instructionsName, false, "", s.instructionsProblem},
		{
			claudeName, claudeCode && has(instructionsName),
			"Claude Code may not read the instructions in AGENTS.md", s.claudeProblem,
		},
		{skillsName, false, "", s.skillsProblem},
		{
			claudeSkillsName, claudeCode && !hidden(skillsName) && has(skillsName),
			"Claude Code doesn't find the skills in .agents/skills", s.claudeSkillsProblem,
		},
		{manifest.Name, true, "there is nothing to render", nil},
	}
	for _, entry := range entries {
		path := s.path(entry.name)
		switch {
		case hidden(entry.name):
		case !has(entry.name):
			if entry.needed {
				problems = append(problems, path+" is missing, so "+entry.without+": "+run)
			}
		case entry.problem != nil:
			if problem := entry.problem(path); problem != "" {
				problems = append(problems, problem)
			}
		}
	}
	return problems
}

// ignoresAll reports whether git ignores every one of the paths in the
// directory. It says no when git can't tell.
func (s *Scaffold) ignoresAll(paths []string) bool {
	paths = s.notBehindLink(paths)
	if len(paths) == 0 {
		return true
	}
	if s.git == "" {
		return false
	}
	covered, err := s.ignoredAmong(paths)
	return err == nil && !slices.ContainsFunc(paths, func(path string) bool { return !slices.Contains(covered, path) })
}
