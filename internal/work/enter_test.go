package work

import (
	"testing"

	"github.com/JHK/work-cli/internal/config"
	"github.com/JHK/work-cli/internal/git"
	"github.com/JHK/work-cli/internal/testenv"
	"github.com/JHK/work-cli/internal/worktree"
	"github.com/stretchr/testify/require"
)

// No action that ships reads the values when a worktree is created, so no command
// reaches this.
func TestBothOfAnActionsMomentsReadOneSetOfValues(t *testing.T) {
	repo := worktree.Repo(testenv.InitRepo(t))
	by := &supplyingResolver{repo: repo}
	a := &valueKeepingAction{}
	e := Env{
		Repo:         repo,
		Config:       config.Default(),
		Integrations: Integrations{Actions: []Action{a}},
	}
	place := worktree.Place{ID: "bd-1", Name: "bd-1", Label: "a title"}

	_, err := e.Enter(answeredBy(by, Candidate{Place: place}), Options{})

	require.NoError(t, err, "the worktree was refused")
	testenv.Equal(t, a.opened, a.created, "the two moments read values of their own")
	require.Equal(t, 1, by.asks, "the values were assembled more than once")
}

type supplyingResolver struct {
	repo worktree.Repo
	asks int
}

func (*supplyingResolver) Name() worktree.IntegrationName { return "supplier" }

func (*supplyingResolver) Icon() string { return "s" }

func (*supplyingResolver) Identify(worktree.ID, worktree.Open) (worktree.Place, error) {
	return worktree.Place{}, worktree.ErrUnknown
}

func (*supplyingResolver) Offer() ([]worktree.Place, error) { return nil, nil }

func (*supplyingResolver) Prepare(p worktree.Place) (worktree.Place, error) {
	p.Branch = worktree.Branch(p.Name)
	return p, nil
}

func (s *supplyingResolver) Create(p worktree.Place, path worktree.Path) error {
	return git.AddWorktreeOnNewBranch(worktree.Path(s.repo), path, p.Branch)
}

func (s *supplyingResolver) Supply(t worktree.Tree) (worktree.Values, error) {
	s.asks++
	return worktree.Values{worktree.SubjectValue: string(t.ID) + ": " + string(t.Label)}, nil
}

type valueKeepingAction struct{ created, opened worktree.Values }

// A creation opens on the action of this name.
func (*valueKeepingAction) Name() worktree.IntegrationName { return config.ClaudeIntegration }

func (k *valueKeepingAction) OnCreated(t worktree.Tree) error {
	k.created = t.Values
	return nil
}

func (k *valueKeepingAction) Open(t worktree.Tree) (worktree.Handoff, error) {
	k.opened = t.Values
	return worktree.Handoff{Dir: t.Path}, nil
}
