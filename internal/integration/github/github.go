// Package github resolves the pull requests of the repository's origin into
// places to work. It is the only thing that speaks to the gh CLI.
package github

import (
	"cmp"
	"fmt"
	"regexp"
	"strconv"

	"github.com/JHK/work-cli/internal/config"
	"github.com/JHK/work-cli/internal/git"
	"github.com/JHK/work-cli/internal/run"
	"github.com/JHK/work-cli/internal/worktree"
)

// binary is the CLI this integration goes through.
const binary = "gh"

// prURL matches an .../<owner>/<repo>/pull/<n> pull request URL.
var prURL = regexp.MustCompile(`^(?:[a-z]+://[^/]+/)?[^/\s]+/[^/\s]+/pull/([0-9]+)(?:[/?#].*)?$`)

const branchPrefix = "pr-"

// prBranch matches a branch [branch] names.
var prBranch = regexp.MustCompile(`^` + regexp.QuoteMeta(branchPrefix) + `([0-9]+)$`)

// branch names the branch a pull request's worktree checks out, which is also
// the name the pull request is retyped as.
func branch(number string) worktree.Branch { return worktree.Branch(branchPrefix + number) }

// Resolver answers for the repository's pull requests.
type Resolver struct {
	repo worktree.Repo
}

// New answers for the repository at repo.
func New(repo worktree.Repo) Resolver {
	return Resolver{repo: repo}
}

func (Resolver) Name() worktree.IntegrationName { return config.GithubIntegration }

// Icon marks a row that stands for a review.
func (Resolver) Icon() string { return "⇄" }

// Identify names the pull request behind what the core is holding: an identifier
// read by [Resolver.read], or a worktree, which is its own only where [branch]
// names that branch itself, so pr-007 does not stand for pr-7's worktree.
func (r Resolver) Identify(id worktree.ID, o worktree.Open) (worktree.Place, error) {
	if o.None() {
		return r.read(string(id))
	}
	p, err := r.read(cmp.Or(string(id), string(o.Branch)))
	if err != nil || p.Branch != o.Branch {
		return worktree.Place{}, notMine(o)
	}
	return p, nil
}

func notMine(o worktree.Open) error {
	return fmt.Errorf("%w: no pull request is named by branch %q", worktree.ErrUnknown, o.Branch)
}

// read makes a place of a bare number, a pull request URL, or a name [branch]
// could have produced. Anything else is another resolver's.
func (r Resolver) read(arg string) (worktree.Place, error) {
	n := ""
	if _, err := strconv.ParseUint(arg, 10, 32); err == nil {
		n = arg
	} else if m := prURL.FindStringSubmatch(arg); m != nil {
		n = m[1]
	} else if m := prBranch.FindStringSubmatch(arg); m != nil {
		// The worktree's own name, so that what the picker shows can be retyped.
		n = m[1]
	}
	if n == "" {
		return worktree.Place{}, fmt.Errorf("%w: %q is no pull request of ours", worktree.ErrUnknown, arg)
	}
	// Canonicalise, so that 7 and 007 name one worktree and one refspec.
	i, err := strconv.ParseUint(n, 10, 32)
	if err != nil || i == 0 {
		return worktree.Place{}, fmt.Errorf("%q is not a pull request number", arg)
	}
	return r.place(strconv.FormatUint(i, 10), ""), nil
}

// Offer lists the open pull requests, drafts included. gh being absent,
// unauthenticated or offline costs these rows and nothing else.
func (r Resolver) Offer() ([]worktree.Place, error) {
	pulls, err := r.pulls()
	if err != nil {
		return nil, err
	}
	out := make([]worktree.Place, 0, len(pulls))
	for _, p := range pulls {
		out = append(out, r.place(strconv.Itoa(p.Number), p.Title))
	}
	return out, nil
}

// Prepare has nothing to ask: the branch is named from the number alone.
func (r Resolver) Prepare(p worktree.Place) (worktree.Place, error) { return p, nil }

func (r Resolver) Create(p worktree.Place, path worktree.Path) error {
	if err := r.fetchOrReuseBranch(p); err != nil {
		return err
	}
	if err := git.TrackOriginRef(r.repo, p.Branch, "refs/"+headOf(p)); err != nil {
		return err
	}
	return git.AddWorktree(r.repo, path, p.Branch)
}

func (r Resolver) fetchOrReuseBranch(p worktree.Place) error {
	err := git.Fetch(r.repo, headOf(p)+":"+string(p.Branch))
	if err != nil && git.HasBranch(r.repo, p.Branch) {
		return nil
	}
	return err
}

func headOf(p worktree.Place) string { return fmt.Sprintf("pull/%s/head", p.ID) }

// Supply spells out the pull request a worktree was made for.
func (r Resolver) Supply(t worktree.Tree) (worktree.Values, error) {
	subject := "PR #" + string(t.ID)
	if t.Label != "" {
		subject += ": " + string(t.Label)
	}
	return worktree.Values{worktree.SubjectValue: subject}, nil
}

// place names a pull request by the branch its worktree checks out.
func (r Resolver) place(number, title string) worktree.Place {
	b := branch(number)
	return worktree.Place{ID: worktree.ID(number), Name: worktree.Name(b), Branch: b, Label: worktree.Label(title)}
}

// pull is a pull request as far as work is concerned: the number that names its
// worktree, and the title a row shows.
type pull struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
}

// prLimit caps the list; gh stops at 30 by default and has no unlimited form.
const prLimit = "200"

// pulls asks gh which pull requests are open, and asks nothing of a repository
// with no origin, which has none rather than an answer work could not get. The
// remote is named rather than left to gh, which resolves a checkout with several
// to whichever it prefers.
func (r Resolver) pulls() ([]pull, error) {
	remote := git.OriginURL(r.repo)
	if remote == "" {
		return nil, nil
	}
	return run.JSON[[]pull](string(r.repo), binary, "pr", "list", "--repo", remote,
		"--state", "open", "--limit", prLimit, "--json", "number,title")
}
