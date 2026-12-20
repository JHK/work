package cli

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"runtime"

	"github.com/spf13/cobra"

	"github.com/JHK/work-cli/internal/config"
	"github.com/JHK/work-cli/internal/work"
	"github.com/JHK/work-cli/internal/worktree"
)

var errCancelled = errors.New("cancelled")

type (
	openVerb   = func(target string) (worktree.Handoff, error)
	removeVerb = func(force bool, target string) (work.Deletion, error)
	moveVerb   = func(target, dest string) (work.Move, error)
)

type verbWithListing[T any] struct {
	run  T
	list func() ([]work.Candidate, error)
}

type frontEnd struct {
	reach         verbWithListing[openVerb]
	enter         verbWithListing[openVerb]
	add           verbWithListing[openVerb]
	carry         openVerb
	remove        verbWithListing[removeVerb]
	move          verbWithListing[moveVerb]
	dump          func(out io.Writer) error
	edit          func(out io.Writer) error
	worktreeNames func() ([]worktree.Name, error)
}

type verbs struct {
	cfg             config.Config
	settingsRefusal error
	wire            work.Wiring
}

func (v verbs) openRepository() (work.Env, error) {
	if v.settingsRefusal != nil {
		return work.Env{}, v.settingsRefusal
	}
	return work.Open(".", v.cfg, v.wire)
}

func inRepository[R any](v verbs, do func(work.Env) (R, error)) (R, error) {
	env, err := v.openRepository()
	if err != nil {
		var none R
		return none, err
	}
	return do(env)
}

func verbOnTarget[A, R any](v verbs, l listing, verb func(work.Env, listing, A) (R, error)) verbWithListing[func(A) (R, error)] {
	return verbWithListing[func(A) (R, error)]{
		run: func(a A) (R, error) {
			return inRepository(v, func(env work.Env) (R, error) { return verb(env, warningOfRefusals(l), a) })
		},
		list: v.completionRows(l),
	}
}

func verbOnTargetWith[A, B, R any](v verbs, l listing, verb func(work.Env, listing, A, B) (R, error)) verbWithListing[func(A, B) (R, error)] {
	return verbWithListing[func(A, B) (R, error)]{
		run: func(a A, b B) (R, error) {
			return inRepository(v, func(env work.Env) (R, error) { return verb(env, warningOfRefusals(l), a, b) })
		},
		list: v.completionRows(l),
	}
}

func warningOfRefusals(l listing) listing {
	rows := l.rows
	l.rows = func(env work.Env) ([]work.Candidate, []error, error) {
		found, refused, err := rows(env)
		for _, was := range refused {
			slog.Warn(was.Error())
		}
		return found, refused, err
	}
	return l
}

func newFrontEnd(v verbs) frontEnd {
	return frontEnd{
		reach:         verbOnTarget(v, workable, reach),
		enter:         verbOnTarget(v, enterable, enter),
		add:           verbOnTarget(v, addable, add),
		carry:         v.carryVerb(),
		remove:        verbOnTargetWith(v, removable, remove),
		move:          verbOnTargetWith(v, movable, move),
		dump:          v.dumpSettings,
		edit:          editSettings,
		worktreeNames: v.worktreeNames,
	}
}

// Execute returns the process exit status, and logs through [slog.Default].
func Execute(version string, wire work.Wiring, args []string, stdout io.Writer, logLevel *slog.LevelVar) int {
	cfg, settingsRefusal := config.Load()

	cmd := commandTree(version, logLevel, newFrontEnd(verbs{cfg: cfg, settingsRefusal: settingsRefusal, wire: wire}))
	if settingsRefusal != nil {
		// A flag the verb refuses must not hide that the settings would not load.
		cmd.SetFlagErrorFunc(func(*cobra.Command, error) error { return settingsRefusal })
	}
	if err := executeDispatched(cmd, args, stdout); err != nil {
		if !errors.Is(err, errCancelled) {
			slog.Error(err.Error())
		}
		return 1
	}
	return 0
}

func executeDispatched(cmd *cobra.Command, args []string, stdout io.Writer) error {
	cmd.SetOut(stdout)
	cmd.SetErr(io.Discard)
	cmd.SetArgs(dispatch(cmd, args))
	return cmd.Execute()
}

func commandTree(version string, logLevel *slog.LevelVar, f frontEnd) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "work",
		Short: "A smarter cd for git worktrees",
		Long: `work is a smarter cd for git worktrees. It knows which worktrees a repository
has open and which tickets and pull requests are waiting, and hands you the one
you pick: your shell stands in it, or a command takes the terminal.`,
		Version:       fmt.Sprintf("%s (%s)", version, runtime.Version()),
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	// Cobra's own completion command, whose place work init takes.
	cmd.CompletionOptions.DisableDefaultCmd = true
	cmd.CompletionOptions.SetDefaultShellCompDirective(cobra.ShellCompDirectiveNoFileComp)
	cmd.AddCommand(initCommand(), goCommand(f.reach), switchCommand(f.enter), addCommand(f.add), carryCommand(f.carry), removeCommand(f.remove), moveCommand(f.move), listCommand(f.worktreeNames), configCommand(f.dump, f.edit))
	declareLogLevelFlag(cmd, logLevel)
	// Declared here, or cobra declares it with -v as its shorthand.
	cmd.Flags().Bool("version", false, "print the version and the Go toolchain")
	// Cobra would add these as it runs, too late for [dispatch] to read them.
	cmd.InitDefaultHelpCmd()
	cmd.InitDefaultHelpFlag()

	return cmd
}

func openingCommand(cmd *cobra.Command, offer verbWithListing[openVerb]) *cobra.Command {
	cmd.Args = cobra.MaximumNArgs(1)
	cmd.ValidArgsFunction = suggest(offer.list)
	return handingOffCommand(cmd, offer.run)
}

func handingOffCommand(cmd *cobra.Command, run openVerb) *cobra.Command {
	cmd.RunE = func(_ *cobra.Command, args []string) error {
		h, err := run(argOrEmpty(args, 0))
		if err != nil {
			return err
		}
		return handOff(h, cmd.OutOrStdout())
	}
	return cmd
}

func argOrEmpty(args []string, at int) string {
	if at >= len(args) {
		return ""
	}
	return args[at]
}
