package cli

import (
	"testing"

	"github.com/JHK/work-cli/internal/testenv"
	"github.com/stretchr/testify/require"
)

// R1 of docs/rules/command-grammar.md.
func TestTheFirstWordDecides(t *testing.T) {
	s := repository(t, testenv.Stub{Name: "fzf", Says: "0\tscratch\n"})
	path := s.addWorktree("scratch")

	tests := []struct {
		name string
		args []string
		want result
	}{
		{"nothing at all", nil, result{Answered: path, Asked: []string{pickerPutUp}}},
		{"a flag the root does not declare", []string{"--force", "scratch"}, result{Code: 1}},
		{"the level spelled out", []string{"--log-level=info", "scratch"}, result{Answered: path}},
		{"the level and the word it takes", []string{"--log-level", "info", "scratch"}, result{Answered: path}},
		{"the level and nothing behind it", []string{"--log-level", "info"}, result{Answered: path, Asked: []string{pickerPutUp}}},
		{"a root flag spelling its own value", []string{"--version=true"}, result{Out: versionLine}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := s.run(tt.args...)

			r.came(t, tt.want, ignoringWhatWasSaid)
		})
	}
}

func TestTheHelpIsTheRootsOwn(t *testing.T) {
	s := repository(t)

	for _, args := range [][]string{{"--help"}, {"-h"}, {"help"}} {
		r := s.run(args...)

		r.came(t, result{}, ignoring("Out"))
		for _, verb := range []string{"go", "switch", "add", "carry", "remove", "move", "list", "init", "config"} {
			require.Contains(t, r.Out, verb, "work %v named no %s", args, verb)
		}
	}
}

func TestCompletionIsAWorktreeNameLikeAnyOther(t *testing.T) {
	s := repository(t)
	path := s.addWorktree("completion")

	r := s.run("completion")

	r.came(t, result{Answered: path})
}
