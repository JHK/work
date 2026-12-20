package cli

import (
	"testing"

	"github.com/JHK/work-cli/internal/testenv"
	"github.com/stretchr/testify/require"
)

func TestGoEntersTheWorktreeAnIdentifierAlreadyHas(t *testing.T) {
	tests := []struct {
		name              string
		dirUnlessMain     string
		branch            string
		id                string
		forgeIsSwitchedOn bool
	}{
		{"a worktree of its own", "scratch", "scratch", "scratch", false},
		{"a branch spelled with a separator", "login", "feature/x", "feature/x", false},
		{"the main worktree", "", "main", "main", false},
		// R1 of docs/rules/command-grammar.md.
		{"a name a verb wins the first position with", "add", "add", "add", false},
		{"a name an integration would read as its own", "1234", "1234", "1234", true},
		{"a pull request by its number", "pr-7", "pr-7", "7", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := repository(t)
			if tt.forgeIsSwitchedOn {
				s.writeSettings(integrationsOn("github"))
			}
			path := s.Repo
			if tt.dirUnlessMain != "" {
				path = s.addWorktreeOnBranch(tt.dirUnlessMain, tt.branch)
			}

			r := s.run("go", tt.id)

			r.came(t, result{Answered: path})
		})
	}
}

func TestTheBareFormReachesWhatGoReaches(t *testing.T) {
	s := repository(t)
	path := s.addWorktree("scratch")

	r := s.run("scratch")

	r.came(t, result{Answered: path})
}

func TestGoMakesTheWorktreeATicketHasNone(t *testing.T) {
	s := tracking(t, []ticket{doable}, []ticket{doable}, nil, "")
	path := s.worktreePath("bd-1")

	r := s.run("go", "bd-1")

	r.came(t, result{Answered: path, Asked: askedToWorkFromScratch("bd-1", path, "bd-1-do-a-thing")})
	require.DirExists(t, path, "the worktree is not on disk")
	require.True(t, s.hasBranch("bd-1-do-a-thing"), "the worktree is not on the branch the ticket names")
}

func TestGoWithNoIdentifierTakesThePickersRow(t *testing.T) {
	s := repository(t, testenv.Stub{Name: "fzf", Says: "0\tscratch\n"})
	path := s.addWorktree("scratch")

	r := s.run("go")

	r.came(t, result{Answered: path, Asked: []string{pickerPutUp}})
}

func TestGoRefusesWhatNothingInTheChainAnswersFor(t *testing.T) {
	tests := []struct {
		name     string
		settings string
		id       string
		said     string
	}{
		{
			"a name nothing answers for", "", "typo",
			`nothing answers for "typo"; work add typo makes a worktree of it`,
		},
		{
			"a name spelled with a separator, the forge wired", integrationsOn("github"), "a/b",
			`nothing answers for "a/b"; work add a/b makes a worktree of it`,
		},
		{
			"a pull request URL nothing wired answers for", "", "https://host/owner/repo/pull/7",
			`nothing answers for "https://host/owner/repo/pull/7"; work add https://host/owner/repo/pull/7 makes a worktree of it`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := repository(t)
			s.writeSettings(tt.settings)

			r := s.run("go", tt.id)

			r.came(t, result{Code: 1, Errored: []string{tt.said}})
		})
	}
}

func TestGoTakesTheShortestOfTheBranchesATicketOwns(t *testing.T) {
	s := tracking(t, []ticket{doable}, []ticket{doable}, nil, "")
	// git lists the worktrees by directory name, so the longer branch comes first.
	s.addWorktreeOnBranch("a", "bd-1-do-a-thing-again")
	shortest := s.addWorktreeOnBranch("z", "bd-1-do")

	r := s.run("go", "bd-1")

	r.came(t, result{Answered: shortest, Asked: []string{askedForEveryTicket}})
}

func TestGoTakesTheBranchAheadOfADetachedWorktreeOfThatName(t *testing.T) {
	s := repository(t)
	held := s.addWorktreeOnBranch("held", "spike")
	s.addDetachedWorktree("spike")

	r := s.run("go", "spike")

	r.came(t, result{Answered: held})
}

// R5 of docs/rules/refusals.md.
func TestGoSaysWhatTheTrackerWouldNotAnswer(t *testing.T) {
	s := repository(t)
	s.writeSettings(integrationsOn("beads"))

	r := s.run("go", "bd-1")

	r.came(t, result{Code: 1, Errored: []string{askedForEveryTicket + ": exit status 1"}, Asked: []string{askedForEveryTicket}})
}
