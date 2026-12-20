package beads

import (
	"fmt"
	"regexp"
	"strings"
	"sync"

	"github.com/JHK/work-cli/internal/config"
	"github.com/JHK/work-cli/internal/run"
	"github.com/JHK/work-cli/internal/worktree"
)

type Resolver struct {
	forkFrom             worktree.Path
	settings             config.Beads
	allBeads, readyBeads func() ([]bead, error)

	offeredBeads sync.Map // worktree.ID -> bead
}

func NewResolver(repo worktree.Repo, forkFrom worktree.Path, settings config.Beads) *Resolver {
	return &Resolver{
		forkFrom:   forkFrom,
		settings:   settings,
		allBeads:   sync.OnceValues(func() ([]bead, error) { return listAll(repo) }),
		readyBeads: sync.OnceValues(func() ([]bead, error) { return listReadyToWork(repo) }),
	}
}

func (r *Resolver) Name() worktree.IntegrationName { return config.BeadsIntegration }

func (r *Resolver) Icon() string { return "◆" }

func (r *Resolver) Identify(id worktree.ID, o worktree.Open) (worktree.Place, error) {
	if o.None() {
		return r.byID(id)
	}
	return r.byBranch(id, o)
}

func (r *Resolver) byID(id worktree.ID) (worktree.Place, error) {
	list, err := r.allBeads()
	if err != nil {
		return worktree.Place{}, err
	}
	b, ok := find(list, id)
	if !ok {
		return worktree.Place{}, fmt.Errorf("%w: bd names no bead %q", worktree.ErrUnknown, id)
	}
	return placeOf(b), nil
}

func placeOf(b bead) worktree.Place {
	return worktree.Place{ID: b.ID, Name: worktree.Name(b.ID), Label: b.Title}
}

func (r *Resolver) byBranch(id worktree.ID, o worktree.Open) (worktree.Place, error) {
	// Ahead of the listing: confirming an identifier must not need bd.
	if id != "" && !r.settings.Owns(string(id), string(o.Branch)) {
		return worktree.Place{}, notMine(o)
	}

	owner := r.longestIDOwning(o.Branch)
	if id != "" {
		ownedByALongerID := len(owner) > len(id)
		if ownedByALongerID {
			return worktree.Place{}, notMine(o)
		}
		owner = id
	}
	if owner == "" {
		return worktree.Place{}, notMine(o)
	}
	b, _ := r.listed(owner)
	return worktree.Place{ID: owner, Name: worktree.Name(owner), Branch: o.Branch, Label: b.Title}, nil
}

func notMine(o worktree.Open) error {
	return fmt.Errorf("%w: no bead is named by branch %q", worktree.ErrUnknown, o.Branch)
}

func (r *Resolver) Offer() ([]worktree.Place, error) {
	list, err := r.readyBeads()
	if err != nil {
		return nil, err
	}
	out := make([]worktree.Place, 0, len(list))
	for _, b := range list {
		r.offeredBeads.Store(b.ID, b)
		out = append(out, placeOf(b))
	}
	return out, nil
}

func (r *Resolver) Prepare(p worktree.Place) (worktree.Place, error) {
	b, err := r.bead(p.ID)
	if err != nil {
		return p, err
	}
	if err := r.vet(b); err != nil {
		return p, err
	}
	p.Branch = worktree.Branch(r.settings.Branch(string(b.ID), slug(b.Title)))
	p.Label = b.Title
	return p, nil
}

// Create goes through bd, which wires the worktree to the repository's shared database.
func (r *Resolver) Create(p worktree.Place, path worktree.Path) error {
	_, err := run.Output(string(r.forkFrom), binary, "worktree", "create", string(path), "--branch", string(p.Branch))
	return err
}

func (r *Resolver) Supply(t worktree.Tree) (worktree.Values, error) {
	subject := string(t.ID)
	if t.Label != "" {
		subject += ": " + string(t.Label)
	}
	vals := worktree.Values{worktree.SubjectValue: subject}
	if b, err := r.bead(t.ID); err == nil {
		vals[worktree.LabelsValue] = b.Labels
	}
	return vals, nil
}

func (r *Resolver) vet(b bead) error {
	label, child := b.labelAwaitingTriage(), b.mapChildLabel()
	switch {
	case b.Status == "closed":
		return fmt.Errorf("%s is already closed", b.ID)
	case label != "":
		return fmt.Errorf("%s is labelled %s; triage it first with /triage %s", b.ID, label, b.ID)
	case child != "" && b.Parent == "":
		return fmt.Errorf("%s is labelled %s but belongs to no map", b.ID, child)
	case child != "":
		return fmt.Errorf("%s is labelled %s; work it through its map with /wayfinder %s", b.ID, child, b.Parent)
	case b.Status != "open" && b.Status != "in_progress":
		return fmt.Errorf("%s is %s, not workable", b.ID, b.Status)
	case b.Status == "open":
		ok, err := r.isReady(b.ID)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("%s is blocked by an open dependency", b.ID)
		}
	}
	return nil
}

func (r *Resolver) isReady(id worktree.ID) (bool, error) {
	list, err := r.readyBeads()
	if err != nil {
		return false, err
	}
	_, ok := find(list, id)
	return ok, nil
}

func (r *Resolver) bead(id worktree.ID) (bead, error) {
	if b, ok := r.offeredBeads.Load(id); ok {
		return b.(bead), nil
	}
	if b, ok := r.listed(id); ok {
		return b, nil
	}
	return bead{}, fmt.Errorf("bd names no bead %q", id)
}

func (r *Resolver) listed(id worktree.ID) (bead, bool) {
	list, err := r.allBeads()
	if err != nil {
		return bead{}, false
	}
	return find(list, id)
}

func (r *Resolver) longestIDOwning(branch worktree.Branch) worktree.ID {
	detached := branch == ""
	if detached {
		return ""
	}
	list, err := r.allBeads()
	if err != nil {
		return ""
	}
	var best worktree.ID
	for _, b := range list {
		if len(b.ID) > len(best) && r.settings.Owns(string(b.ID), string(branch)) {
			best = b.ID
		}
	}
	return best
}

func find(list []bead, id worktree.ID) (bead, bool) {
	for _, b := range list {
		if b.ID == id {
			return b, true
		}
	}
	return bead{}, false
}

const slugLen = 40

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slug(title worktree.Label) string {
	s := nonSlug.ReplaceAllString(strings.ToLower(string(title)), "-")
	s = strings.Trim(s, "-")
	if len(s) > slugLen {
		s = s[:slugLen]
	}
	return strings.Trim(s, "-")
}
