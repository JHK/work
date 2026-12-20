package cli

import (
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/spf13/cobra"
)

func DefaultLogLevel() *slog.LevelVar {
	level := new(slog.LevelVar)
	level.Set(slog.LevelWarn)
	return level
}

func declareLogLevelFlag(cmd *cobra.Command, logLevel *slog.LevelVar) {
	cmd.PersistentFlags().Var(levelFlag{logLevel: logLevel}, "log-level", "say what work reached for")
	_ = cmd.RegisterFlagCompletionFunc("log-level", cobra.FixedCompletions(levels, cobra.ShellCompDirectiveNoFileComp))
}

var levels = []string{"warn", "info", "debug"}

type levelFlag struct{ logLevel *slog.LevelVar }

func (l levelFlag) Set(word string) error {
	var at slog.Level
	// slog reads words work does not take, error and warn+2 among them.
	if at.UnmarshalText([]byte(word)) != nil || !slices.Contains(levels, word) {
		return fmt.Errorf("work says at %s", strings.Join(levels, ", "))
	}
	l.logLevel.Set(at)
	return nil
}

// pflag prints String as the default.
func (l levelFlag) String() string { return strings.ToLower(l.logLevel.Level().String()) }

// pflag prints Type where the placeholder goes.
func (l levelFlag) Type() string { return strings.Join(levels, "|") }
