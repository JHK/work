package work

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/JHK/work-cli/internal/git"
	"github.com/JHK/work-cli/internal/worktree"
)

type Move struct {
	From, To             worktree.Path
	OldBranch, NewBranch worktree.Branch // both empty where the worktree is detached
}

func (m Move) BranchRenamed() bool { return m.OldBranch != m.NewBranch }

func (e Env) CheckMovable(c Candidate) error { return e.checkActionable(c, "move") }

// Move renames the branch to the destination's last element. Both land or neither does.
func (e Env) Move(c Candidate, dest worktree.Path) (Move, error) {
	m, err := e.planMove(c, dest)
	if err != nil {
		return Move{}, err
	}
	// The branch goes first: only git can judge its name, and nothing has moved yet.
	if m.BranchRenamed() {
		if err := git.RenameBranch(e.Repo, m.OldBranch, m.NewBranch); err != nil {
			return Move{}, err
		}
	}
	if err := git.MoveWorktree(e.Repo, c.path, m.To); err != nil {
		return Move{}, e.putTheBranchBack(m, err)
	}
	return m, nil
}

func (e Env) putTheBranchBack(m Move, why error) error {
	if !m.BranchRenamed() {
		return why
	}
	if back := git.RenameBranch(e.Repo, m.NewBranch, m.OldBranch); back != nil {
		return fmt.Errorf("renamed branch %s to %s, but %w, and it would not go back: %w", m.OldBranch, m.NewBranch, why, back)
	}
	return why
}

func (e Env) planMove(c Candidate, dest worktree.Path) (Move, error) {
	if err := e.CheckMovable(c); err != nil {
		return Move{}, err
	}
	to, err := e.destination(c.path, dest)
	if err != nil {
		return Move{}, err
	}
	// Ahead of the vacancy check, which would advise taking the worktree itself away.
	if git.SameDir(to, c.path) {
		return Move{}, fmt.Errorf("%s is where %s already sits", to, c.Name)
	}
	if err := git.CheckVacant(to); err != nil {
		return Move{}, err
	}
	m := Move{From: c.path, To: to, OldBranch: c.branch}
	if c.branch != "" {
		m.NewBranch = worktree.Branch(filepath.Base(string(to)))
	}
	if m.BranchRenamed() && git.HasBranch(e.Repo, m.NewBranch) {
		return Move{}, fmt.Errorf("branch %s already exists", m.NewBranch)
	}
	return m, nil
}

func (e Env) destination(from, dest worktree.Path) (worktree.Path, error) {
	to := string(dest)
	if err := checkName(worktree.Name(filepath.Base(to))); err != nil {
		return "", err
	}
	bareName := !strings.ContainsRune(to, filepath.Separator)
	switch {
	case bareName:
		return worktree.Path(filepath.Join(filepath.Dir(string(from)), to)), nil
	case filepath.IsAbs(to):
		return worktree.Path(filepath.Clean(to)), nil
	}
	return worktree.Path(filepath.Join(string(e.InvokedIn), to)), nil
}
