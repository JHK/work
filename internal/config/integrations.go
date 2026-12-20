package config

import (
	"fmt"
	"slices"

	"github.com/JHK/work-cli/internal/worktree"
)

const (
	GithubIntegration worktree.IntegrationName = "github"
	BeadsIntegration  worktree.IntegrationName = "beads"
	MiseIntegration   worktree.IntegrationName = "mise"
	ClaudeIntegration worktree.IntegrationName = "claude"
)

func KnownSources() []worktree.IntegrationName {
	return []worktree.IntegrationName{GithubIntegration, BeadsIntegration, worktree.GitSource}
}

const integrationsKey = "integrations"

// KnownIntegrations are in the order a dump prints them.
func KnownIntegrations() []worktree.IntegrationName {
	return []worktree.IntegrationName{GithubIntegration, BeadsIntegration, MiseIntegration, ClaudeIntegration}
}

func (c Config) On(name worktree.IntegrationName) bool { return slices.Contains(c.Integrations, name) }

func (c Config) switchedOnInKnownOrder() []worktree.IntegrationName {
	return slices.DeleteFunc(KnownIntegrations(), func(name worktree.IntegrationName) bool { return !c.On(name) })
}

func (c Config) validateIntegrations() error {
	known := KnownIntegrations()
	for _, name := range c.Integrations {
		if !slices.Contains(known, name) {
			return fmt.Errorf("%q is no integration work has; they are %s", name, joined(known, ", "))
		}
	}
	return nil
}
