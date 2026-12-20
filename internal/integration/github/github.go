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

const binary = "gh"

// The host may be left out: o/r/pull/7 matches too.
var pullRequestURL = regexp.MustCompile(`^(?:[a-z]+://[^/]+/)?[^/\s]+/[^/\s]+/pull/([0-9]+)(?:[/?#].*)?$`)

const branchPrefix = "pr-"

var prBranch = regexp.MustCompile(`^` + regexp.QuoteMeta(branchPrefix) + `([0-9]+)$`)

func branchFor(number string) worktree.Branch { return worktree.Branch(branchPrefix + number) }

type Resolver struct {
	repo worktree.Repo
}

func New(repo worktree.Repo) Resolver {
	return Resolver{repo: repo}
}

func (Resolver) Name() worktree.IntegrationName { return config.GithubIntegration }

func (Resolver) Icon() string { return "⇄" }

func (r Resolver) Identify(id worktree.ID, o worktree.Open) (worktree.Place, error) {
	if o.None() {
		return r.placeSpelledAs(string(id))
	}
	p, err := r.placeSpelledAs(cmp.Or(string(id), string(o.Branch)))
	// pr-007 reads as pull request 7, whose branch is pr-7.
	if err != nil || p.Branch != o.Branch {
		return worktree.Place{}, notMine(o)
	}
	return p, nil
}

func notMine(o worktree.Open) error {
	return fmt.Errorf("%w: no pull request is named by branch %q", worktree.ErrUnknown, o.Branch)
}

func (r Resolver) placeSpelledAs(arg string) (worktree.Place, error) {
	n := ""
	if _, err := strconv.ParseUint(arg, 10, 32); err == nil {
		n = arg
	} else if m := pullRequestURL.FindStringSubmatch(arg); m != nil {
		n = m[1]
	} else if m := prBranch.FindStringSubmatch(arg); m != nil {
		n = m[1]
	}
	if n == "" {
		return worktree.Place{}, fmt.Errorf("%w: %q is no pull request of ours", worktree.ErrUnknown, arg)
	}
	canonical, err := strconv.ParseUint(n, 10, 32)
	if err != nil || canonical == 0 {
		return worktree.Place{}, fmt.Errorf("%q is not a pull request number", arg)
	}
	return r.placeNumbered(strconv.FormatUint(canonical, 10), ""), nil
}

func (r Resolver) Offer() ([]worktree.Place, error) {
	pulls, err := r.openPulls()
	if err != nil {
		return nil, err
	}
	out := make([]worktree.Place, 0, len(pulls))
	for _, p := range pulls {
		out = append(out, r.placeNumbered(strconv.Itoa(p.Number), p.Title))
	}
	return out, nil
}

func (r Resolver) Prepare(p worktree.Place) (worktree.Place, error) { return p, nil }

func (r Resolver) Create(p worktree.Place, path worktree.Path) error {
	if err := r.fetchOrReuseBranch(p); err != nil {
		return err
	}
	if err := git.TrackOriginRef(r.repo, p.Branch, "refs/"+headOf(p)); err != nil {
		return err
	}
	return git.AddWorktreeOnExistingBranch(r.repo, path, p.Branch)
}

func (r Resolver) fetchOrReuseBranch(p worktree.Place) error {
	err := git.FetchFromOrigin(r.repo, headOf(p)+":"+string(p.Branch))
	if err != nil && git.HasBranch(r.repo, p.Branch) {
		return nil
	}
	return err
}

func headOf(p worktree.Place) string { return fmt.Sprintf("pull/%s/head", p.ID) }

func (r Resolver) Supply(t worktree.Tree) (worktree.Values, error) {
	subject := "PR #" + string(t.ID)
	if t.Label != "" {
		subject += ": " + string(t.Label)
	}
	return worktree.Values{worktree.SubjectValue: subject}, nil
}

func (r Resolver) placeNumbered(number, title string) worktree.Place {
	b := branchFor(number)
	return worktree.Place{ID: worktree.ID(number), Name: worktree.Name(b), Branch: b, Label: worktree.Label(title)}
}

type pull struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
}

// gh lists 30 by default and has no unlimited form.
const prLimit = "200"

func (r Resolver) openPulls() ([]pull, error) {
	remote := git.OriginURL(r.repo)
	if remote == "" {
		return nil, nil
	}
	// Left to itself, gh reads whichever of several remotes it prefers.
	return run.OutputJSON[[]pull](string(r.repo), binary, "pr", "list", "--repo", remote,
		"--state", "open", "--limit", prLimit, "--json", "number,title")
}
