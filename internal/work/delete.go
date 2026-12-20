package work

import (
	"fmt"

	"github.com/JHK/work-cli/internal/git"
	"github.com/JHK/work-cli/internal/worktree"
)

type Deletion struct {
	Path   worktree.Path
	Branch worktree.Branch // empty where the worktree was detached
}

// Delete deletes the branch too, whether or not its work has landed.
func (e Env) Delete(c Candidate, force bool) (Deletion, error) {
	if err := e.checkActionable(c, "remove"); err != nil {
		return Deletion{}, err
	}
	if !force && git.Dirty(c.path) {
		return Deletion{}, fmt.Errorf("%s carries changes; take it and them with work remove --force %s", c.Name, c.Name)
	}
	if err := git.RemoveWorktree(e.Repo, c.path, force); err != nil {
		return Deletion{}, err
	}
	git.RemoveEmptyParents(c.path, e.worktreesDir())
	if c.branch != "" {
		if err := git.ForceDeleteBranch(e.Repo, c.branch); err != nil {
			return Deletion{}, fmt.Errorf("removed worktree %s, but %w", c.path, err)
		}
	}
	return Deletion{Path: c.path, Branch: c.branch}, nil
}
