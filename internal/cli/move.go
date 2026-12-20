package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/JHK/work-cli/internal/work"
	"github.com/JHK/work-cli/internal/worktree"
)

func moveCommand(verb verbWithListing[moveVerb]) *cobra.Command {
	return &cobra.Command{
		Use:   "move [<name>] [<destination>]",
		Short: "Move a worktree and rename its branch to the destination",
		Long: `Move a worktree's directory and rename the branch it has checked out to the
destination's last element. Both land or neither does.

A destination spelled as a bare name lands the worktree beside where it sits;
one carrying a path separator is a path, read from where you are standing.

With no destination you are asked for one, the directory's current name already
in it; with no name either, choose among the repository's worktrees first, less
the one you are standing in and the main worktree. Both forms need fzf.

The worktree you are standing in cannot be moved, and neither can the main
worktree.`,
		Args:              cobra.MaximumNArgs(2),
		ValidArgsFunction: suggest(verb.list),
		RunE: func(cmd *cobra.Command, args []string) error {
			m, err := verb.run(argOrEmpty(args, 0), argOrEmpty(args, 1))
			if err != nil {
				return err
			}
			return printMove(cmd.OutOrStdout(), m)
		},
	}
}

func move(env work.Env, l listing, target, dest string) (work.Move, error) {
	c, err := resolveOrPick(env, l, target, env.Resolve)
	if err != nil {
		return work.Move{}, err
	}
	if err := env.CheckMovable(c); err != nil {
		return work.Move{}, err
	}
	if dest == "" {
		// Not c.Name, a branch whose separator the destination would read as a path.
		if dest, err = askWithAnswerTypedIn(string(c.DirName())); err != nil {
			return work.Move{}, err
		}
	}
	return env.Move(c, worktree.Path(dest))
}

func printMove(out io.Writer, m work.Move) error {
	said := fmt.Sprintf("moved worktree %s to %s\n", m.From, m.To)
	if m.BranchRenamed() {
		said += fmt.Sprintf("renamed branch %s to %s\n", m.OldBranch, m.NewBranch)
	}
	_, err := io.WriteString(out, said)
	return err
}
