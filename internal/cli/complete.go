package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/JHK/work-cli/internal/shim"
	"github.com/JHK/work-cli/internal/work"
)

func (v verbs) completionRows(l listing) func() ([]work.Candidate, error) {
	return func() ([]work.Candidate, error) {
		return inRepository(v, func(env work.Env) ([]work.Candidate, error) {
			// A refusal said here would land in the completions the shell is drawing.
			rows, _, err := l.rows(env)
			return rows, err
		})
	}
}

func suggest(list func() ([]work.Candidate, error)) cobra.CompletionFunc {
	return func(_ *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
		var candidates []work.Candidate
		if len(args) == 0 {
			candidates, _ = list()
		}
		return completions(candidates), cobra.ShellCompDirectiveNoFileComp
	}
}

func completions(candidates []work.Candidate) []cobra.Completion {
	out := make([]cobra.Completion, len(candidates))
	for i, c := range candidates {
		if c.Label == "" {
			out[i] = string(c.Name)
			continue
		}
		out[i] = cobra.CompletionWithDesc(string(c.Name), string(c.Label))
	}
	return out
}

type shellIntegration struct {
	shell      string
	function   string
	completion func(root *cobra.Command, out io.Writer, desc bool) error
}

var shellIntegrations = []shellIntegration{
	{"bash", shim.BashAndZsh, (*cobra.Command).GenBashCompletionV2},
	{"fish", shim.Fish, (*cobra.Command).GenFishCompletion},
	{"zsh", shim.BashAndZsh, zshCompletion},
}

// GenZshCompletion always writes the descriptions.
func zshCompletion(root *cobra.Command, out io.Writer, _ bool) error {
	return root.GenZshCompletion(out)
}

func initCommand() *cobra.Command {
	valid := make([]cobra.Completion, len(shellIntegrations))
	for i, in := range shellIntegrations {
		valid[i] = cobra.CompletionWithDesc(in.shell, in.shell+" shell integration")
	}
	return &cobra.Command{
		Use:   "init <shell>",
		Short: "Print the shell integration to source",
		Long: `Print the shell integration for bash, fish or zsh. Source it from the shell's
own startup file:

    source <(work init bash)    # .bashrc
    work init fish | source     # config.fish
    source <(work init zsh)     # .zshrc, below compinit

It puts a work function in front of the binary, which is what changes the shell
into the worktree, and completes the commands and each verb's argument.`,
		Args:      cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs),
		ValidArgs: valid,
		RunE: func(cmd *cobra.Command, args []string) error {
			in, ok := shellIntegrationFor(args[0])
			if !ok {
				return fmt.Errorf("no %s integration", args[0])
			}
			out := cmd.OutOrStdout()
			if _, err := io.WriteString(out, in.function); err != nil {
				return err
			}
			return in.completion(cmd.Root(), out, true)
		},
	}
}

func shellIntegrationFor(shell string) (shellIntegration, bool) {
	for _, in := range shellIntegrations {
		if in.shell == shell {
			return in, true
		}
	}
	return shellIntegration{}, false
}
