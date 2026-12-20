package cli

import (
	"github.com/spf13/cobra"

	"github.com/JHK/work-cli/internal/work"
	"github.com/JHK/work-cli/internal/worktree"
)

func addCommand(verb verbWithListing[openVerb]) *cobra.Command {
	return openingCommand(&cobra.Command{
		Use:   "add [<name>|<id>|<pr>|<url>]",
		Short: "Create the worktree an identifier names and open it",
		Long: `Create the worktree an identifier names, forked from the checkout you are
standing in. A ticket is vetted and claimed, a pull request is checked out, and
a name no integration answers for becomes a branch spelled exactly as it is.

An identifier that already has a worktree is refused, work switch being what
enters one. The checkout is left as it stands, work carry being what takes its
changes along.

With no identifier, choose among the repository's ready tickets and open pull
requests that have no worktree yet. That form needs fzf.

The worktree opens on a Claude session where the integrations name claude. One
under a name of your own is handed back, the default claude.command naming
nothing to run for it.`,
	}, verb)
}

func add(env work.Env, l listing, target string) (worktree.Handoff, error) {
	c, err := resolveOrPick(env, l, target, env.CandidateToAdd)
	if err != nil {
		return worktree.Handoff{}, err
	}
	return env.Enter(c, work.Options{})
}
