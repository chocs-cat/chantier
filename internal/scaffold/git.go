package scaffold

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/chocs-cat/chantier/internal/home"
)

// ignored are the lines of the starter .gitignore, each with paths that show
// whether a .gitignore covers the same files. They stay the same whichever
// harnesses are enabled (DEC-21).
var ignored = []struct {
	comment string // starts a group
	pattern string
	samples []string
}{
	{"Rendered from chantier.toml.", "/.mcp.json", []string{".mcp.json"}},
	{"", "/.claude/settings.json", []string{".claude/settings.json"}},
	{"", "/.codex/config.toml", []string{".codex/config.toml"}},
	{"", "/.agents/hooks.json", []string{".agents/hooks.json"}},
	{"", "/.agents/mcp_config.json", []string{".agents/mcp_config.json"}},
	{"Written by Claude Code.", "/.claude/settings.local.json", []string{".claude/settings.local.json"}},
	{"", "/.claude/worktrees/", []string{".claude/worktrees/x"}},
	{"", "/.claude/agent-memory-local/", []string{".claude/agent-memory-local/x"}},
	{
		"Left by a chantier that was cut short.", tempPattern,
		[]string{".chantier-0.tmp", ".claude/.chantier-0.tmp", ".codex/.chantier-0.tmp", ".agents/.chantier-0.tmp"},
	},
}

func gitignore() []byte {
	var b bytes.Buffer
	for i, line := range ignored {
		if line.comment != "" {
			if i > 0 {
				b.WriteByte('\n')
			}
			fmt.Fprintln(&b, "#", line.comment)
		}
		fmt.Fprintln(&b, line.pattern)
	}
	return b.Bytes()
}

// findGit returns the path of a git that runs. Finding one isn't enough: macOS
// has a git command that only offers to install the real one.
func findGit() (string, error) {
	path, err := exec.LookPath("git")
	if err != nil {
		return "", err
	}
	if _, err := runGit(path, "version"); err != nil {
		return "", err
	}
	return path, nil
}

// runGit runs git, away from any repository the environment points at, and
// returns what it printed on standard output.
func runGit(git string, args ...string) (string, error) {
	cmd := exec.Command(git, args...)
	cmd.Env = slices.DeleteFunc(os.Environ(), func(variable string) bool {
		name, _, _ := strings.Cut(variable, "=")
		switch name {
		case "GIT_EXEC_PATH", "GIT_CONFIG_GLOBAL", "GIT_CONFIG_SYSTEM", "GIT_CONFIG_NOSYSTEM":
			return false // where git and its configuration are
		}
		return strings.HasPrefix(name, "GIT_")
	})
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if message := strings.TrimSpace(stderr.String()); message != "" {
			err = fmt.Errorf("%w: %s", err, message)
		}
		return "", fmt.Errorf("run git: %w", err)
	}
	return stdout.String(), nil
}

// createRepository creates the repository in a temporary folder and moves it
// into place whole: git takes one that was cut short for no repository, and
// looks for another in the folders above. The user's templates are left out,
// since they can hold anything, a setting that moves the work tree included.
func (s *Scaffold) createRepository(path string) error {
	temp, err := os.MkdirTemp(s.dir, tempPattern)
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(temp) }()
	if _, err := runGit(s.git, "init", "--quiet", "--template=", temp); err != nil {
		return err
	}
	err = os.Rename(filepath.Join(temp, repositoryName), path)
	if err != nil && exists(path) {
		return fs.ErrExist
	}
	return err
}

// inRepository runs a git command on the chantier directory's own repository,
// never one above it.
func (s *Scaffold) inRepository(args ...string) (string, error) {
	return runGit(s.git, append([]string{"--git-dir=" + s.path(repositoryName), "--work-tree=" + s.dir}, args...)...)
}

func (s *Scaffold) repositoryProblem(path string) string {
	if s.git == "" {
		return ""
	}
	if _, err := s.inRepository("rev-parse", "--git-dir"); err != nil {
		return path + " isn't a git repository, so Codex and Antigravity may look for one in the folders above: move it away and run `" + home.Command(s.dir, "init") + "` again"
	}
	return ""
}

// ignoredAmong returns which of the paths in the chantier directory git
// ignores, leaving out the user's settings for every repository.
func (s *Scaffold) ignoredAmong(paths []string) ([]string, error) {
	args := []string{"-C", s.dir, "-c", "core.excludesFile=", "check-ignore", "--no-index", "--"}
	out, err := s.inRepository(append(args, paths...)...)
	// Status 1 means that nothing is ignored.
	var exit *exec.ExitError
	if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
		return nil, err
	}
	return strings.Split(out, "\n"), nil
}

// notBehindLink returns the paths that aren't in a linked folder: git fails on
// those, and the folder is a problem of its own.
func (s *Scaffold) notBehindLink(paths []string) []string {
	return slices.DeleteFunc(slices.Clone(paths), func(name string) bool {
		folder, _, nested := strings.Cut(name, "/")
		if !nested {
			return false
		}
		_, err := os.Readlink(s.path(folder))
		return err == nil
	})
}

func (s *Scaffold) gitignoreProblem(path string) string {
	if s.git == "" {
		return path + " wasn't checked, because git doesn't run: install git, or check that it ignores the files chantier renders"
	}
	var samples []string
	for _, line := range ignored {
		samples = append(samples, s.notBehindLink(line.samples)...)
	}
	covered, err := s.ignoredAmong(samples)
	if err != nil {
		if s.repositoryProblem(s.path(repositoryName)) != "" {
			return "" // said already
		}
		return fmt.Sprintf("%s couldn't be checked: %v", path, err)
	}
	var missing []string
	for _, line := range ignored {
		for _, sample := range s.notBehindLink(line.samples) {
			if !slices.Contains(covered, sample) {
				missing = append(missing, line.pattern)
				break
			}
		}
	}
	if len(missing) == 0 {
		return ""
	}
	return fmt.Sprintf("%s doesn't ignore files that shouldn't be committed: add %s", path, strings.Join(missing, ", "))
}
