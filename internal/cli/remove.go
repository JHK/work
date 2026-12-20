package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/JHK/work-cli/internal/work"
)

func removeCommand(verb verbWithListing[removeVerb]) *cobra.Command {
	var force bool

	cmd := &cobra.Command{
		Use:   "remove [<name>]",
		Short: "Remove a worktree and delete the branch it had checked out",
		Long: `Remove a worktree and delete the branch it had checked out.

Only a clean worktree can be removed, an unclean one with --force. The main
worktree cannot be removed, and neither can the worktree you are standing in.

With no name, choose among the repository's worktrees, less the one you are
standing in and the main worktree. That form needs fzf.`,
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: suggest(verb.list),
		RunE: func(cmd *cobra.Command, args []string) error {
			d, err := verb.run(force, argOrEmpty(args, 0))
			if err != nil {
				return err
			}
			return printDeletion(cmd.OutOrStdout(), d)
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "take an unclean worktree")

	return cmd
}

func remove(env work.Env, l listing, force bool, target string) (work.Deletion, error) {
	c, err := resolveOrPick(env, l, target, env.Resolve)
	if err != nil {
		return work.Deletion{}, err
	}
	return env.Delete(c, force)
}

func printDeletion(out io.Writer, d work.Deletion) error {
	said := fmt.Sprintln("removed worktree", d.Path)
	if d.Branch != "" {
		said += fmt.Sprintln("deleted branch", d.Branch)
	}
	_, err := io.WriteString(out, said)
	return err
}
