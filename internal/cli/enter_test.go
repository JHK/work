package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/JHK/work-cli/internal/testenv"
	"github.com/stretchr/testify/require"
)

func TestAShellWithoutTheIntegrationIsPrintedTheWorktree(t *testing.T) {
	s := repository(t)
	path := s.addWorktree("scratch")
	s.ShimFile = ""

	r := s.run("switch", "scratch")

	r.came(t, result{Out: path + "\n"})
}

func TestAPersonReadingThePathIsToldOfTheIntegration(t *testing.T) {
	s := repository(t)
	s.addWorktree("scratch")
	s.ShimFile = ""

	r := s.runPrintingTo(testenv.Terminal(t), "switch", "scratch")

	r.came(t, result{Warned: []string{"the shell integration is not sourced, so your shell stays where it is; see work init --help"}})
}

func TestAFileTheShellNamedThatCannotBeWrittenIsRefused(t *testing.T) {
	s := repository(t)
	s.addWorktree("scratch")
	s.ShimFile = filepath.Join(t.TempDir(), "nowhere", "answer")

	r := s.run("switch", "scratch")

	r.refused(t, s.ShimFile)
}

func TestAWorktreeOpeningOnACommandThatIsNotThereIsRefused(t *testing.T) {
	s := tracking(t, []ticket{doable}, []ticket{doable}, []string{"claude"},
		commandBlock("no-such-binary-xyz"))

	r := s.run("add", "bd-1")

	r.came(t, result{Code: 1, Asked: askedToWorkFromScratch("bd-1", s.worktreePath("bd-1"), "bd-1-do-a-thing")}, ignoringWhatWasSaid)
	r.refusedOnceNaming(t, "no-such-binary-xyz")
	here, err := os.Getwd()
	require.NoError(t, err)
	require.Equal(t, s.Dir, here, "the refused handoff left the process elsewhere")
}

func TestAWorktreeThatOpensOnACommandHandsItTheTerminal(t *testing.T) {
	s := tracking(t, []ticket{doable}, []ticket{doable}, []string{"claude"}, "",
		testenv.Stub{Name: "claude", Shell: "git rev-parse --show-toplevel"})

	r := s.hands("add", "bd-1")

	r.came(t, result{Out: s.worktreePath("bd-1") + "\n", Asked: append(askedToWorkFromScratch("bd-1", s.worktreePath("bd-1"), "bd-1-do-a-thing"),
		defaultSessionOnTicket("bd-1", "Do a thing"))})
}

func TestTheCommandTheTerminalGoesToDoesNotInheritTheShellsFile(t *testing.T) {
	s := tracking(t, []ticket{doable}, []ticket{doable}, []string{"claude"}, "",
		testenv.Stub{Name: "claude", Shell: `printf '[%s]' "$WORK_CD_FILE"`})

	r := s.hands("add", "bd-1")

	r.came(t, result{Out: "[]", Asked: append(askedToWorkFromScratch("bd-1", s.worktreePath("bd-1"), "bd-1-do-a-thing"),
		defaultSessionOnTicket("bd-1", "Do a thing"))})
}

func TestSwitchWithNoIdentifierTakesThePickersRow(t *testing.T) {
	s := repository(t, testenv.Stub{Name: "fzf", Says: "0\tscratch\n"})
	path := s.addWorktree("scratch")

	r := s.run("switch")

	r.came(t, result{Answered: path, Asked: []string{pickerPutUp}})
}

func TestSwitchClaimsNothingOnTheWayBackIn(t *testing.T) {
	s := tracking(t, []ticket{doable}, []ticket{doable}, nil, "")
	path := s.addWorktreeOnBranch("bd-1", "bd-1-do-a-thing")

	r := s.run("switch", "bd-1")

	r.came(t, result{Answered: path, Asked: []string{askedForEveryTicket}})
}

func TestSwitchRefuses(t *testing.T) {
	tests := []struct {
		name      string
		idIsABead bool
		args      []string
		said      string
	}{
		{"a ticket with no worktree open", true, []string{"switch", "bd-1"},
			"bd-1 has no worktree open; work add bd-1 makes one"},
		{"a name nothing answers for", false, []string{"switch", "typo"},
			`nothing answers for "typo"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, asked := repository(t), []string(nil)
			if tt.idIsABead {
				s = tracking(t, []ticket{doable}, []ticket{doable}, nil, "")
				asked = []string{askedForEveryTicket}
			}

			r := s.run(tt.args...)

			r.came(t, result{Code: 1, Errored: []string{tt.said}, Asked: asked})
		})
	}
}

func TestSwitchRefusesAWorktreeThatIsNoLongerThere(t *testing.T) {
	s := repository(t)
	path := s.addWorktree("scratch")
	require.NoError(t, os.RemoveAll(path), "empty the worktree")

	r := s.run("switch", "scratch")

	r.refused(t, path)
}
