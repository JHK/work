package cli

import (
	"io"
	"log/slog"
	"os"
	"os/exec"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/JHK/work-cli/internal/run"
	"github.com/JHK/work-cli/internal/shim"
	"github.com/JHK/work-cli/internal/work"
	"github.com/JHK/work-cli/internal/worktree"
)

func switchCommand(verb verbWithListing[openVerb]) *cobra.Command {
	return openingCommand(&cobra.Command{
		Use:   "switch [<name>|<id>|<pr>|<url>]",
		Short: "Enter the worktree an identifier names",
		Long: `Enter the worktree an identifier names. An identifier is a worktree name, a
ticket id or a pull request; one with no worktree open is refused, work add
being what makes one.

With no identifier, choose among the repository's worktrees, less the one you are
standing in. That form needs fzf.

The worktree is handed back: your shell stands in it.`,
	}, verb)
}

func enter(env work.Env, l listing, target string) (worktree.Handoff, error) {
	c, err := resolveOrPick(env, l, target, env.Resolve)
	if err != nil {
		return worktree.Handoff{}, err
	}
	if err := env.CheckSwitchable(c); err != nil {
		return worktree.Handoff{}, err
	}
	return env.Enter(c, work.Options{})
}

const shellIntegrationAdvice = "the shell integration is not sourced, so your shell stays where it is; see work init --help"

func handOff(h worktree.Handoff, stdout io.Writer) error {
	if h.Directory() {
		return answerWorktree(h.Dir, stdout)
	}
	// A work run inside the command would answer into the file this shell waits on.
	if err := shim.UnsetCDFile(); err != nil {
		return err
	}
	return takeTerminal(h)
}

func answerWorktree(dir worktree.Path, stdout io.Writer) error {
	shellRead, err := shim.Answer(string(dir), stdout)
	if err != nil {
		return err
	}
	personReadsThePath := !shellRead && isTerminal(stdout)
	if personReadsThePath {
		slog.Warn(shellIntegrationAdvice)
	}
	return nil
}

// takeTerminal returns only on failure.
func takeTerminal(h worktree.Handoff) error {
	slog.Info(run.CommandLine(h.Run[0], h.Run[1:]...))
	// Ahead of the chdir, so a failure leaves the process where it started.
	bin, err := exec.LookPath(h.Run[0])
	if err != nil {
		return err
	}
	if err := os.Chdir(string(h.Dir)); err != nil {
		return err
	}
	return syscall.Exec(bin, h.Run, os.Environ())
}
