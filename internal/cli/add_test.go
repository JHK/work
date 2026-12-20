package cli

import (
	"testing"

	"github.com/JHK/work-cli/internal/testenv"
	"github.com/stretchr/testify/require"
)

func TestAddClaimsTheTicketItMadeAWorktreeFor(t *testing.T) {
	s := tracking(t, []ticket{doable}, []ticket{doable}, nil, "")
	path := s.worktreePath("bd-1")

	r := s.run("add", "bd-1")

	r.came(t, result{Answered: path, Asked: askedToWorkFromScratch("bd-1", path, "bd-1-do-a-thing")})
	require.True(t, s.hasBranch("bd-1-do-a-thing"), "the worktree is not on the branch the ticket names")
}

func TestAddWithNoIdentifierTakesThePickersRow(t *testing.T) {
	s := reviewingPullRequest7(t, nil,
		testenv.Stub{Name: "fzf", Says: "0\tpr-7\n"},
		testenv.Stub{Name: "gh", Replies: []testenv.Reply{
			{To: []string{"list"}, Says: `[{"number":7,"title":"Review this"},{"number":8,"title":"Already open"}]`},
		}})
	// fzf answers with an index, so a row for pr-8 would be the one taken.
	s.addWorktree("pr-8")

	r := s.run("add")

	r.came(t, result{Answered: s.worktreePath("pr-7"), Asked: []string{askedForPullRequests(s.Origin), pickerPutUp}})
	require.True(t, s.hasBranch("pr-7"), "the pull request's branch is not there")
}

func TestAddRefuses(t *testing.T) {
	tests := []struct {
		name        string
		idIsABead   bool
		id          string
		putInTheWay func(s *session) (refusal string)
	}{
		{"an identifier that already has a worktree", true, "bd-1", func(s *session) string {
			s.addWorktreeOnBranch("bd-1", "bd-1-do-a-thing")
			return "bd-1 already has a worktree; enter it with work switch bd-1"
		}},
		{"a name that already has one", false, "scratch", func(s *session) string {
			s.addWorktree("scratch")
			return "scratch already has a worktree; enter it with work switch scratch"
		}},
		{"a branch already there", false, "other", func(s *session) string {
			testenv.Git(s.t, s.Repo, "branch", "other")
			return "branch other already exists; enter its worktree with work other"
		}},
		{"a directory already where the worktree would go", false, "blocked", func(s *session) string {
			testenv.Write(s.t, s.worktreePath("blocked/kept"), "something")
			return s.worktreePath("blocked") + " is already there; take that directory away first"
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := repository(t)
			var asked []string
			if tt.idIsABead {
				s = tracking(t, []ticket{doable}, []ticket{doable}, nil, "")
				asked = []string{askedForEveryTicket}
			}
			refusal := tt.putInTheWay(s)

			r := s.run("add", tt.id)

			r.came(t, result{Code: 1, Errored: []string{refusal}, Asked: asked})
		})
	}
}

func TestAddNestsANameSpelledWithASeparator(t *testing.T) {
	s := repository(t)

	r := s.run("add", "feature/abc-123")

	r.came(t, result{Answered: s.worktreePath("feature/abc-123")})
	require.True(t, s.hasBranch("feature/abc-123"), "the worktree is not on the branch the name spells")
}

// R5 of docs/rules/refusals.md.
func TestAddRefusesANameOpeningWithADash(t *testing.T) {
	s := repository(t)

	r := s.run("add", "--", "-foo")

	r.came(t, result{Code: 1, Errored: []string{`git will not name a branch "-foo"`}})
}

// Every spelling past a leading dash is git's to judge: docs/rules/refusals.md.
func TestAddCarriesGitsRefusalOfAName(t *testing.T) {
	s := repository(t)

	r := s.run("add", "a..b")

	r.refused(t, "git worktree add -q "+s.worktreePath("a..b")+" -b a..b", "is not a valid branch name")
	require.NoDirExists(t, s.worktreePath("a..b"), "git was let make a directory for a branch it would not name")
}

func TestAClaudeSessionIsOpenedOnWhatTheWorktreeWasMadeFor(t *testing.T) {
	s := tracking(t, []ticket{doable}, []ticket{doable}, []string{"claude"}, "", testenv.Stub{Name: "claude"})

	r := s.hands("add", "bd-1")

	r.came(t, result{Asked: append(askedToWorkFromScratch("bd-1", s.worktreePath("bd-1"), "bd-1-do-a-thing"),
		defaultSessionOnTicket("bd-1", "Do a thing"))})
}

func TestAnActionSaysWhatItThrewAway(t *testing.T) {
	s := repository(t)
	s.writeSettings(integrationsOn("mise"))

	r := s.run("add", "scratch")

	r.came(t, result{Answered: s.worktreePath("scratch"), Warned: []string{"mise trust: exit status 1"},
		Asked: []string{"mise trust"}})
	require.True(t, s.hasBranch("scratch"), "the worktree was refused over a grant that only means the session prompts")
}

func TestAPlaceAnotherIntegrationAnsweredForIsNotClaimed(t *testing.T) {
	s := reviewingPullRequest7(t, []string{"beads"}, testenv.Stub{Name: "bd", Replies: []testenv.Reply{{To: []string{"list"}, Says: "[]"}}})

	r := s.run("add", "7")

	r.came(t, result{Answered: s.worktreePath("pr-7"), Asked: []string{askedForEveryTicket}})
}
