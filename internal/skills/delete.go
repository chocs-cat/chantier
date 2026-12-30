package skills

import (
	"errors"
	"path/filepath"

	"github.com/chocs-cat/chantier/internal/sessions"
	"github.com/chocs-cat/chantier/internal/trash"
)

// Folder is the skill's folder, or the link to it, in .agents/skills. Unlike
// Name, it tells two skills apart. It isn't for printing.
func (s Skill) Folder() string { return filepath.Dir(s.Path) }

// FolderName is the name of the skill's folder, as it can be printed.
func (s Skill) FolderName() string { return folderName(filepath.Base(s.Folder())) }

// Delete deletes a skill of the chantier directory dir as trash.Delete does,
// unless .agents is a link (DEC-17).
func Delete(dir string, skill Skill) (trash.Deleted, error) {
	if err := checkAgents(dir); err != nil {
		return trash.Deleted{}, errors.New(sessions.OneLine(err.Error()))
	}
	return trash.Delete(skill.Folder())
}
