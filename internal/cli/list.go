package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/JHK/work-cli/internal/work"
	"github.com/JHK/work-cli/internal/worktree"
)

func listCommand(worktreeNames func() ([]worktree.Name, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "Print the repository's open worktrees",
		Long: `Print the repository's open worktrees, one per line: the branch each has checked
out, or its directory where it has none.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			list, err := worktreeNames()
			if err != nil {
				return err
			}
			for _, name := range list {
				if _, err := fmt.Fprintln(cmd.OutOrStdout(), name); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

func (v verbs) worktreeNames() ([]worktree.Name, error) {
	return inRepository(v, work.Env.WorktreeNames)
}
