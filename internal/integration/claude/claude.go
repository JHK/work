package claude

import (
	"github.com/JHK/work-cli/internal/config"
	"github.com/JHK/work-cli/internal/worktree"
)

type Session struct {
	command config.Command
}

func New(table config.Claude) Session { return Session{command: table.Command()} }

func (s Session) Name() worktree.IntegrationName { return config.ClaudeIntegration }

func (Session) OnCreated(worktree.Tree) error { return nil }

func (s Session) Open(t worktree.Tree) (worktree.Handoff, error) {
	run, err := s.command.Render(t.Values)
	if err != nil {
		return worktree.Handoff{}, err
	}
	return worktree.Handoff{Dir: t.Path, Run: run}, nil
}
