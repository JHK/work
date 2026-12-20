package mise

import (
	"log/slog"

	"github.com/JHK/work-cli/internal/config"
	"github.com/JHK/work-cli/internal/run"
	"github.com/JHK/work-cli/internal/worktree"
)

type Trust struct{}

func (Trust) Name() worktree.IntegrationName { return config.MiseIntegration }

func (Trust) OnCreated(t worktree.Tree) error {
	// Best effort: without the trust the session only prompts.
	if _, err := run.Output(string(t.Path), "mise", "trust"); err != nil {
		slog.Warn(err.Error())
	}
	return nil
}

func (Trust) Open(worktree.Tree) (worktree.Handoff, error) { return worktree.Handoff{}, nil }
