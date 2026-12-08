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

// Resolver answers for the repository's beads. It holds the listings it made, so
// one run asks bd for each of them at most once and the vetting reads the very
// snapshot that called a bead ready.
type Resolver struct {
	from     worktree.Path // the checkout work was invoked in, whose HEAD a new branch forks from
	settings config.Beads

	// allBeads is every bead bd knows, closed ones included; readyBeads is every
	// bead bd calls unblocked. Each is listed at most once per run.
	allBeads, readyBeads func() ([]bead, error)

	held sync.Map // worktree.ID -> bead, the records already in hand
}

// NewResolver answers for the repository at repo, naming branches by the
// tracker's own pattern.
func NewResolver(repo worktree.Repo, from worktree.Path, settings config.Beads) *Resolver {
	return &Resolver{
		from:       from,
		settings:   settings,
		allBeads:   sync.OnceValues(func() ([]bead, error) { return all(repo) }),
		readyBeads: sync.OnceValues(func() ([]bead, error) { return ready(repo) }),
	}
}

func (r *Resolver) Name() worktree.IntegrationName { return config.BeadsIntegration }

// Icon marks a row that stands for a ticket.
func (r *Resolver) Icon() string { return "◆" }

// Identify names the bead behind an identifier bd lists, or behind a worktree
// whose branch the longest id bd knows owns. A bd that will not list leaves a
// worktree to git.
func (r *Resolver) Identify(id worktree.ID, o worktree.Open) (worktree.Place, error) {
	if o.None() {
		return r.byID(id)
	}
	return r.byBranch(id, o)
}

// byID is the bead bd lists under an identifier.
func (r *Resolver) byID(id worktree.ID) (worktree.Place, error) {
	list, err := r.allBeads()
	if err != nil {
		return worktree.Place{}, err
	}
	b, ok := find(list, id)
	if !ok {
		return worktree.Place{}, fmt.Errorf("%w: bd names no bead %q", worktree.ErrUnknown, id)
	}
	return place(b), nil
}

// place is the bead as a place to work, which its own identifier names.
func place(b bead) worktree.Place {
	return worktree.Place{ID: b.ID, Name: worktree.Name(b.ID), Label: b.Title}
}

// byBranch is the bead a worktree's branch belongs to, an identifier in hand
// being one to confirm rather than to look up.
func (r *Resolver) byBranch(id worktree.ID, o worktree.Open) (worktree.Place, error) {
	// Ahead of the listing: confirming an identifier against a branch must not need bd.
	if id != "" && !r.settings.Owns(string(id), string(o.Branch)) {
		return worktree.Place{}, notMine(o)
	}

	found := r.owner(o.Branch)
	if id != "" {
		// A longer id bd knows owns this branch, so the branch is that ticket's.
		if len(found) > len(id) {
			return worktree.Place{}, notMine(o)
		}
		found = id
	}
	if found == "" {
		return worktree.Place{}, notMine(o)
	}
	b, _ := r.listed(found)
	return worktree.Place{ID: found, Name: worktree.Name(found), Branch: o.Branch, Label: b.Title}, nil
}

func notMine(o worktree.Open) error {
	return fmt.Errorf("%w: no bead is named by branch %q", worktree.ErrUnknown, o.Branch)
}

// Offer is what bd calls workable, which is what is worth starting.
func (r *Resolver) Offer() ([]worktree.Place, error) {
	list, err := r.readyBeads()
	if err != nil {
		return nil, err
	}
	out := make([]worktree.Place, 0, len(list))
	for _, b := range list {
		// Kept whole, so entering one of these vets it against the snapshot that called
		// it ready rather than asking bd again.
		r.held.Store(b.ID, b)
		out = append(out, place(b))
	}
	return out, nil
}

// Prepare names the branch the ticket's worktree will check out, a slug of the
// title following the id, or says why the ticket may not be worked at all. It
// asks bd and nothing more.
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

// Create has bd add the worktree, wired to the repository's shared database and
// forked from what the checkout work was invoked in has at HEAD.
func (r *Resolver) Create(p worktree.Place, path worktree.Path) error {
	_, err := run.Output(string(r.from), binary, "worktree", "create", string(path), "--branch", string(p.Branch))
	return err
}

// Supply spells out the ticket a worktree was made for, and the labels it
// carries.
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

// vet reports why the bead cannot be worked. Only the last rule asks bd anything.
func (r *Resolver) vet(b bead) error {
	label, child := b.triageLabel(), b.mapChildLabel()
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
		ok, err := r.workable(b.ID)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("%s is blocked by an open dependency", b.ID)
		}
	}
	return nil
}

// workable asks whether bd lists the bead as unblocked.
func (r *Resolver) workable(id worktree.ID) (bool, error) {
	list, err := r.readyBeads()
	if err != nil {
		return false, err
	}
	_, ok := find(list, id)
	return ok, nil
}

// bead is the record for an id: one already in hand, else the full listing's own.
func (r *Resolver) bead(id worktree.ID) (bead, error) {
	if b, ok := r.held.Load(id); ok {
		return b.(bead), nil
	}
	if b, ok := r.listed(id); ok {
		return b, nil
	}
	return bead{}, fmt.Errorf("bd names no bead %q", id)
}

// listed is the bead the full listing named, if it named one. A bd that will not
// list names none.
func (r *Resolver) listed(id worktree.ID) (bead, bool) {
	list, err := r.allBeads()
	if err != nil {
		return bead{}, false
	}
	return find(list, id)
}

// owner names the bead a branch belongs to: the longest known id owning it, so
// that a branch of one-two's does not fall to one.
func (r *Resolver) owner(branch worktree.Branch) worktree.ID {
	// Ahead of the listing: a detached worktree has no branch for any id to own.
	if branch == "" {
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
