package wiring

import (
	"github.com/JHK/work-cli/internal/config"
	"github.com/JHK/work-cli/internal/integration/beads"
	"github.com/JHK/work-cli/internal/integration/claude"
	"github.com/JHK/work-cli/internal/integration/github"
	"github.com/JHK/work-cli/internal/integration/mise"
	"github.com/JHK/work-cli/internal/work"
	"github.com/JHK/work-cli/internal/worktree"
)

func Wire(repo worktree.Repo, forkFrom worktree.Path, cfg config.Config) work.Integrations {
	wired := work.Integrations{
		Resolvers: resolversSwitchedOn(repo, forkFrom, cfg),
		Actions:   creationActionsSwitchedOn(repo, cfg),
	}
	if cfg.On(config.ClaudeIntegration) {
		session := claude.New(cfg.Claude)
		wired.Actions = append(wired.Actions, session)
		wired.OpeningAction = session
	}
	return wired
}

func resolversSwitchedOn(repo worktree.Repo, forkFrom worktree.Path, cfg config.Config) []work.Resolver {
	var chain []work.Resolver

	// The forge goes first: a bare number is a pull request, not a ticket id.
	if cfg.On(config.GithubIntegration) {
		chain = append(chain, github.New(repo))
	}
	if cfg.On(config.BeadsIntegration) {
		chain = append(chain, beads.NewResolver(repo, forkFrom, cfg.Beads))
	}
	return chain
}

func creationActionsSwitchedOn(repo worktree.Repo, cfg config.Config) []work.Action {
	var run []work.Action

	if cfg.On(config.BeadsIntegration) {
		run = append(run, beads.NewClaim(repo))
	}
	if cfg.On(config.MiseIntegration) {
		run = append(run, mise.Trust{})
	}
	return run
}
