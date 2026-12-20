package work

import (
	"errors"
	"fmt"

	"github.com/JHK/work-cli/internal/config"
	"github.com/JHK/work-cli/internal/git"
	"github.com/JHK/work-cli/internal/worktree"
)

type Options struct {
	CarryChanges bool // ignored where the place already has its worktree
}

func (e Env) Enter(c Candidate, o Options) (worktree.Handoff, error) {
	madeByTheFrontEnd := c.resolver == nil
	if madeByTheFrontEnd {
		return worktree.Handoff{}, errors.New("no integration answers for this place")
	}

	t, stillToCarry, err := e.createWhereMissing(c, o.CarryChanges)
	if err != nil {
		return worktree.Handoff{}, err
	}

	t.Values = e.templateValues(t)

	if t.Created {
		for _, a := range e.Integrations.Actions {
			if err := a.OnCreated(t); err != nil {
				return worktree.Handoff{}, err
			}
		}
	}

	// After the actions, so one that refuses leaves the changes in the checkout.
	if stillToCarry {
		if err := e.moveChangesTo(t.Path); err != nil {
			return worktree.Handoff{}, err
		}
	}

	return e.openingAction(c).Open(t)
}

func (e Env) createWhereMissing(c Candidate, carry bool) (_ worktree.Tree, stillToCarry bool, _ error) {
	t := worktree.Tree{Place: c.Place, Path: c.path, By: c.resolver}
	if c.HasWorktree {
		return t, false, nil
	}
	var err error
	if t.Place, err = c.resolver.Prepare(c.Place); err != nil {
		return worktree.Tree{}, false, err
	}
	// Prepare may have changed the name.
	if err := checkName(t.Name); err != nil {
		return worktree.Tree{}, false, err
	}
	t.Path, t.Created = e.newWorktreePath(t.Name), true
	if err := git.CheckVacant(t.Path); err != nil {
		return worktree.Tree{}, false, err
	}
	// Ahead of Create, whose directory under the checkout git would report as a change.
	stillToCarry = carry && e.checkoutHasChanges()
	if err := c.resolver.Create(t.Place, t.Path); err != nil {
		return worktree.Tree{}, false, err
	}
	if t.Path, err = e.pathGitReportsFor(t.Path); err != nil {
		return worktree.Tree{}, false, err
	}
	return t, stillToCarry, nil
}

func (e Env) pathGitReportsFor(path worktree.Path) (worktree.Path, error) {
	list, err := e.worktreesWithWorkingTree()
	if err != nil {
		return "", err
	}
	for _, w := range list {
		if git.SameDir(w.Path, path) {
			return w.Path, nil
		}
	}
	return "", fmt.Errorf("git lists no worktree at %s", path)
}

func (e Env) CheckCarryable() error {
	if e.checkoutHasChanges() {
		return nil
	}
	return errors.New("this checkout carries no changes")
}

func (e Env) checkoutHasChanges() bool {
	return e.InvokedIn != "" && git.Dirty(e.InvokedIn)
}

func (e Env) moveChangesTo(to worktree.Path) error {
	saved, err := git.Stash(e.InvokedIn)
	if err != nil {
		return fmt.Errorf("%w; the worktree at %s is made, and the changes are where they were", err, to)
	}
	if !saved {
		return nil
	}
	if err := git.Unstash(to); err != nil {
		return fmt.Errorf("%w; the changes are stashed and %s carries part of them already: put that right, then git stash drop", err, to)
	}
	return nil
}

func (e Env) openingAction(c Candidate) Action {
	if !c.HasWorktree {
		if a, wired := e.actionNamed(config.ClaudeIntegration); wired {
			return a
		}
	}
	return handback{}
}

func (e Env) actionNamed(name worktree.IntegrationName) (Action, bool) {
	for _, a := range e.Integrations.Actions {
		if a.Name() == name {
			return a, true
		}
	}
	return nil, false
}
