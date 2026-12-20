package work

import (
	"fmt"
	"os"

	"github.com/JHK/work-cli/internal/git"
	"github.com/JHK/work-cli/internal/worktree"
)

type gitAlone struct {
	repo     worktree.Repo
	forkFrom worktree.Path
}

func (e Env) gitAlone() gitAlone { return gitAlone{repo: e.Repo, forkFrom: e.InvokedIn} }

func (gitAlone) Name() worktree.IntegrationName { return worktree.GitSource }

func (gitAlone) Icon() string { return "◇" }

func (gitAlone) Identify(id worktree.ID, o worktree.Open) (worktree.Place, error) {
	if o.None() {
		return worktree.Place{}, fmt.Errorf("%w: %q is a name to add, not one to recognise", worktree.ErrUnknown, id)
	}
	if id != "" && !git.SameDir(o.Path, worktree.Path(id)) {
		return worktree.Place{}, fmt.Errorf("%w: the worktree at %s is not %s", worktree.ErrUnknown, o.Path, id)
	}
	return worktree.Place{ID: worktree.ID(o.Path), Name: o.Name(), Branch: o.Branch}, nil
}

func (gitAlone) placeNamed(name worktree.Name) worktree.Place {
	return worktree.Place{ID: worktree.ID(name), Name: name, Branch: worktree.Branch(name)}
}

func (gitAlone) Offer() ([]worktree.Place, error) { return nil, nil }

func (r gitAlone) Prepare(p worktree.Place) (worktree.Place, error) {
	if git.HasBranch(r.repo, p.Branch) {
		return p, fmt.Errorf("branch %s already exists; enter its worktree with work %s", p.Branch, p.Name)
	}
	return p, nil
}

func (r gitAlone) Create(p worktree.Place, path worktree.Path) error {
	return git.AddWorktreeOnNewBranch(r.forkFrom, path, p.Branch)
}

type handback struct{}

func (handback) Name() worktree.IntegrationName { return worktree.GitSource }

func (handback) OnCreated(worktree.Tree) error { return nil }

func (handback) Open(t worktree.Tree) (worktree.Handoff, error) {
	// git still lists a worktree whose directory is gone.
	if _, err := os.Stat(string(t.Path)); err != nil {
		return worktree.Handoff{}, err
	}
	return worktree.Handoff{Dir: t.Path}, nil
}
