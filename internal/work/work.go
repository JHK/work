// Package work is the core beneath every front end.
package work

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/JHK/work-cli/internal/config"
	"github.com/JHK/work-cli/internal/git"
	"github.com/JHK/work-cli/internal/worktree"
)

type Resolver interface {
	worktree.Integration

	// Icon is the mark a screen draws the rows this resolver answers for, one
	// column wide.
	Icon() string

	// Identify names the place behind what the core is holding: an identifier a
	// person typed, or a worktree the repository has open, which a resolver tells
	// apart by [worktree.Open.None]. An identifier is read into a place rather than
	// checked against the integration behind it; whether that place exists is
	// [Resolver.Prepare]'s question. Where both are in hand the identifier is one to
	// confirm, and confirming it must ask no more than naming the worktree from its
	// branch alone would.
	//
	// A resolver owns a worktree under the branch it named that worktree by, which
	// is what [Env.WorktreeNames] prints, or a listing prints what cannot be retyped.
	//
	// [worktree.ErrUnknown] means this resolver does not answer for what it was
	// shown, and the next one is asked. Every other error stops the run.
	Identify(id worktree.ID, o worktree.Open) (worktree.Place, error)

	// Offer lists the places worth starting, whether or not they have a worktree. A
	// refusal costs the offered rows and nothing else.
	Offer() ([]worktree.Place, error)

	// Prepare completes a place a worktree is about to be made for, naming the
	// branch, or says why no worktree may be made for it. Both are free of
	// consequence, so the core runs it ahead of the creation.
	Prepare(p worktree.Place) (worktree.Place, error)

	// Create checks the place's branch out into a worktree at path.
	Create(p worktree.Place, path worktree.Path) error
}

type CreationAction interface {
	worktree.Integration

	// OnCreated tells the action a worktree came into being. Every creation action
	// is told, in order, and none is told for a worktree that was already there.
	OnCreated(t worktree.Tree) error
}

type OpeningAction interface {
	worktree.Integration

	// Open renders the handoff from the values the worktree carries. Exactly one
	// opening action is asked, on every run.
	Open(t worktree.Tree) (worktree.Handoff, error)
}

type Integrations struct {
	// Both in the order they are asked.
	Resolvers       []Resolver
	CreationActions []CreationAction

	// OpeningAction decides where the shell goes, and what runs there, once a
	// worktree is created. Nil only changes directory.
	OpeningAction OpeningAction
}

// Wiring names integrations that reach for nothing until one is asked a question.
type Wiring func(repo worktree.Repo, forkFrom worktree.Path, cfg config.Config) Integrations

type Env struct {
	Repo         worktree.Repo
	InvokedIn    worktree.Path // absolute, or empty to stand nowhere
	Config       config.Config
	Integrations Integrations
}

func Open(dir worktree.Path, cfg config.Config, wire Wiring) (Env, error) {
	repo, err := git.Root(dir)
	if err != nil {
		return Env{}, err
	}
	abs, err := filepath.Abs(string(dir))
	if err != nil {
		return Env{}, err
	}
	here := worktree.Path(abs)
	sayWhatWorkRead(repo, here, cfg)
	return Env{Repo: repo, InvokedIn: here, Config: cfg, Integrations: wire(repo, dir, cfg)}, nil
}

func sayWhatWorkRead(repo worktree.Repo, here worktree.Path, cfg config.Config) {
	ctx := context.Background()
	if !slog.Default().Enabled(ctx, slog.LevelDebug) {
		return
	}
	slog.LogAttrs(ctx, slog.LevelDebug, "work opened a repository",
		slog.String("repository", string(repo)), slog.String("checkout", string(here)))
	var settings []slog.Attr
	for name, value := range cfg.Settings() {
		settings = append(settings, slog.Any(name, value))
	}
	slog.LogAttrs(ctx, slog.LevelDebug, "the settings in force", settings...)
}

// git worktree add reads a leading dash as a switch, and no -- gets past that.
func checkName(name worktree.Name) error {
	if strings.HasPrefix(string(name), "-") {
		return fmt.Errorf("git will not name a branch %q", name)
	}
	return nil
}

type Candidate struct {
	worktree.Place
	HasWorktree bool
	Main        bool
	Icon        string

	resolver Resolver
	path     worktree.Path
	branch   worktree.Branch // empty where the worktree is detached
}

// DirName is empty where the candidate has no worktree.
func (c Candidate) DirName() worktree.Name {
	if c.path == "" {
		return ""
	}
	return worktree.Name(filepath.Base(string(c.path)))
}

// Path is empty where the candidate has no worktree.
func (c Candidate) Path() worktree.Path { return c.path }

func (e Env) checkActionable(c Candidate, verb string) error {
	if !c.HasWorktree {
		return fmt.Errorf("%s has no worktree to %s", c.Name, verb)
	}
	if c.Main {
		return fmt.Errorf("%s is the main worktree; work %s acts on a worktree under it", c.Name, verb)
	}
	if e.standsWithin(c) {
		return fmt.Errorf("%s is the worktree you are standing in; run work %s from outside it", c.Name, verb)
	}
	return nil
}

func withWorktree(c Candidate, w git.Worktree) Candidate {
	c.HasWorktree, c.path, c.branch, c.Main = true, w.Path, w.Branch, w.Main
	return c
}

func (e Env) standsWithin(c Candidate) bool {
	return e.InvokedIn != "" && git.Inside(e.InvokedIn, c.path)
}

func (e Env) innermostStoodIn(open []Candidate) worktree.Path {
	var found worktree.Path
	for _, c := range open {
		if e.standsWithin(c) && (found == "" || git.Inside(c.path, found)) {
			found = c.path
		}
	}
	return found
}

func withoutWorktreeAt(rows []Candidate, path worktree.Path) []Candidate {
	// A row with no worktree has the empty path too.
	if path == "" {
		return rows
	}
	return slices.DeleteFunc(rows, func(c Candidate) bool { return c.path == path })
}

func (e Env) Resolve(arg worktree.ID) (Candidate, error) {
	if arg == "" {
		return Candidate{}, errors.New("no target given")
	}
	open, err := e.Worktrees()
	if err != nil {
		return Candidate{}, err
	}
	c, err := e.candidateFor(arg, open)
	if errors.Is(err, errUnanswered) {
		return Candidate{}, fmt.Errorf("%w %q", errUnanswered, arg)
	}
	return c, err
}

func IsUnanswered(err error) bool { return errors.Is(err, errUnanswered) }

func Nameable(name worktree.Name) bool { return checkName(name) == nil }

func (e Env) candidateFor(id worktree.ID, open []Candidate) (Candidate, error) {
	if named := candidatesNamed(open, worktree.Name(id)); len(named) > 0 {
		return preferAttachedThenShortestBranch(named), nil
	}
	r, p, err := e.firstToIdentify(id, worktree.Open{})
	if err != nil {
		return Candidate{}, err
	}
	if err := checkName(p.Name); err != nil {
		return Candidate{}, err
	}
	return e.withItsWorktree(r, p, open)
}

func candidatesNamed(open []Candidate, name worktree.Name) []Candidate {
	var found []Candidate
	for _, c := range open {
		if c.Name == name {
			found = append(found, c)
		}
	}
	return found
}

func answeredBy(r Resolver, c Candidate) Candidate {
	c.Source, c.resolver, c.Icon = r.Name(), r, r.Icon()
	return c
}

var errUnanswered = errors.New("nothing answers for")

func (e Env) Chain() []Resolver {
	return append(slices.Clone(e.Integrations.Resolvers), e.gitAlone())
}

func (e Env) firstToIdentify(id worktree.ID, o worktree.Open) (Resolver, worktree.Place, error) {
	for _, r := range e.Chain() {
		p, err := r.Identify(id, o)
		if errors.Is(err, worktree.ErrUnknown) {
			continue
		}
		if err != nil {
			return nil, worktree.Place{}, err
		}
		return r, p, nil
	}
	if o.None() {
		return nil, worktree.Place{}, errUnanswered
	}
	return nil, worktree.Place{}, fmt.Errorf("nothing answers for the worktree at %s", o.Path)
}

// CandidateToAdd takes an identifier nothing answers for as a name of the user's own.
func (e Env) CandidateToAdd(id worktree.ID) (Candidate, error) {
	open, err := e.Worktrees()
	if err != nil {
		return Candidate{}, err
	}
	c, err := e.candidateFor(id, open)
	if errors.Is(err, errUnanswered) {
		return e.gitAloneCandidate(worktree.Name(id))
	}
	if err != nil {
		return Candidate{}, err
	}
	if c.HasWorktree {
		return Candidate{}, alreadyHasWorktreeError(c.Name)
	}
	return c, nil
}

func (e Env) gitAloneCandidate(name worktree.Name) (Candidate, error) {
	if err := checkName(name); err != nil {
		return Candidate{}, err
	}
	by := e.gitAlone()
	return answeredBy(by, Candidate{Place: by.placeNamed(name)}), nil
}

// CandidateOfOwnName asks git alone, never an integration.
func (e Env) CandidateOfOwnName(name worktree.Name) (Candidate, error) {
	open, err := e.WorktreeNames()
	if err != nil {
		return Candidate{}, err
	}
	if slices.Contains(open, name) {
		return Candidate{}, alreadyHasWorktreeError(name)
	}
	return e.gitAloneCandidate(name)
}

func alreadyHasWorktreeError(name worktree.Name) error {
	return fmt.Errorf("%s already has a worktree; enter it with work switch %s", name, name)
}

func (e Env) CheckSwitchable(c Candidate) error {
	if c.HasWorktree {
		return nil
	}
	return fmt.Errorf("%s has no worktree open; work add %s makes one", c.Name, c.Name)
}

// Worktrees lists the main worktree first, and leaves out a bare repository's own row.
func (e Env) Worktrees() ([]Candidate, error) {
	list, err := e.worktreesWithWorkingTree()
	if err != nil {
		return nil, err
	}
	out := make([]Candidate, 0, len(list))
	for _, w := range list {
		c, err := e.candidateOfWorktree(w)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

// Enterable leaves out the worktree the shell stands in.
func (e Env) Enterable() ([]Candidate, error) {
	open, err := e.Worktrees()
	if err != nil {
		return nil, err
	}
	return withoutWorktreeAt(open, e.innermostStoodIn(open)), nil
}

func (e Env) Removable() ([]Candidate, error) {
	open, err := e.Worktrees()
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(open, func(c Candidate) bool { return e.checkActionable(c, "remove") != nil }), nil
}

func (e Env) worktreesWithWorkingTree() ([]git.Worktree, error) {
	list, err := git.Worktrees(e.Repo)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(list, func(w git.Worktree) bool { return w.Bare }), nil
}

// WorktreeNames asks git alone, never an integration.
func (e Env) WorktreeNames() ([]worktree.Name, error) {
	list, err := e.worktreesWithWorkingTree()
	if err != nil {
		return nil, err
	}
	out := make([]worktree.Name, 0, len(list))
	for _, w := range list {
		out = append(out, worktree.Open{Path: w.Path, Branch: w.Branch}.Name())
	}
	return out, nil
}

func (e Env) candidateOfWorktree(w git.Worktree) (Candidate, error) {
	r, p, err := e.firstToIdentify("", worktree.Open{Path: w.Path, Branch: w.Branch})
	if err != nil {
		return Candidate{}, err
	}
	return answeredBy(r, withWorktree(Candidate{Place: p}, w)), nil
}

func (e Env) withItsWorktree(r Resolver, p worktree.Place, open []Candidate) (Candidate, error) {
	var found []Candidate
	for _, c := range open {
		o := worktree.Open{Path: c.path, Branch: c.branch}
		placeOnWorktree, err := r.Identify(p.ID, o)
		if errors.Is(err, worktree.ErrUnknown) {
			continue
		}
		if err != nil {
			return Candidate{}, err
		}
		at := c
		at.Place = placeOnWorktree
		found = append(found, answeredBy(r, at))
	}
	if len(found) == 0 {
		return answeredBy(r, Candidate{Place: p}), nil
	}
	return preferAttachedThenShortestBranch(found), nil
}

func preferAttachedThenShortestBranch(found []Candidate) Candidate {
	return slices.MinFunc(found, func(a, b Candidate) int {
		return cmp.Or(
			cmp.Compare(orderDetachedLast(a), orderDetachedLast(b)),
			cmp.Compare(len(a.branch), len(b.branch)),
			cmp.Compare(a.branch, b.branch),
		)
	})
}

func orderDetachedLast(c Candidate) int {
	if c.branch == "" {
		return 1
	}
	return 0
}

// Candidates lists every other row where a resolver refuses to offer its own, and
// hands the refusals back beside them.
func (e Env) Candidates() (_ []Candidate, refusals []error, _ error) {
	chain := e.Chain()
	var (
		open    []Candidate
		err     error
		offers  = make([]offersOf, len(chain))
		refused = make([]error, len(chain))
	)
	var wg sync.WaitGroup
	wg.Go(func() { open, err = e.Worktrees() })
	for i, r := range chain {
		offers[i].resolver = r
		wg.Go(func() { offers[i].places, refused[i] = r.Offer() })
	}
	wg.Wait()
	if err != nil {
		return nil, nil, err
	}
	// After the merge, or a resolver's offer would put the place stood in back.
	out := withoutWorktreeAt(openThenUnopenedOffers(open, offers), e.innermostStoodIn(open))
	return out, slices.DeleteFunc(refused, func(err error) bool { return err == nil }), nil
}

type offersOf struct {
	resolver Resolver
	places   []worktree.Place
}

func openThenUnopenedOffers(open []Candidate, offers []offersOf) []Candidate {
	out := slices.Clone(open)
	rowNamed := make(map[worktree.Name]int, len(out))
	for i, c := range out {
		rowNamed[c.Name] = i
	}
	for _, o := range offers {
		for _, p := range o.places {
			if at, already := rowNamed[p.Name]; already {
				ownOffer := out[at].Source == o.resolver.Name()
				untitled := out[at].Label == ""
				if ownOffer && untitled {
					out[at].Label = p.Label
				}
				continue
			}
			if !Nameable(p.Name) {
				continue
			}
			rowNamed[p.Name] = len(out)
			out = append(out, answeredBy(o.resolver, Candidate{Place: p}))
		}
	}
	return out
}

func (e Env) Addable() (_ []Candidate, refusals []error, _ error) {
	list, refused, err := e.Candidates()
	if err != nil {
		return nil, nil, err
	}
	return slices.DeleteFunc(list, func(c Candidate) bool { return c.HasWorktree }), refused, nil
}

func (e Env) worktreesDir() worktree.Path { return worktree.Path(e.Config.Worktree.Dir(e.Repo)) }

func (e Env) newWorktreePath(name worktree.Name) worktree.Path {
	return worktree.Path(filepath.Join(string(e.worktreesDir()), string(name)))
}

func (e Env) templateValues(t worktree.Tree) worktree.Values {
	vals := worktree.Values{
		worktree.SourceValue: string(t.Source),
		worktree.IDValue:     string(t.ID),
		worktree.TitleValue:  string(t.Label),
		worktree.NameValue:   string(t.Name),
		worktree.DirValue:    string(t.Path),
	}
	if s, ok := t.By.(worktree.Supplier); ok {
		if supplied, err := s.Supply(t); err == nil {
			vals.Merge(supplied)
		}
	}
	return vals
}
