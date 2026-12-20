package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JHK/work-cli/internal/testenv"
	"github.com/stretchr/testify/require"
)

func TestTheRowsLineUpUnderTheirMarks(t *testing.T) {
	picker := newRecordingPicker(t)
	longer := with(doable, func(b *ticket) { b.ID, b.Title = "bd-longer", "Other" })
	untitledAndLongest := with(doable, func(b *ticket) { b.ID, b.Title = "bd-untitled-and-longest", "" })
	s := tracking(t, []ticket{longer, doable, untitledAndLongest}, []ticket{longer, doable, untitledAndLongest}, []string{"github"}, "",
		picker.dismissing(), testenv.Stub{Name: "gh", Replies: []testenv.Reply{
			{To: []string{"list"}, Says: `[{"number":7,"title":"Review this"},{"number":9,"title":""}]`},
		}})
	testenv.Git(t, s.Repo, "remote", "add", "origin", githubOrigin)
	s.addWorktreeOnBranch("worked", "bd-longer-other")
	s.addWorktreeOnBranch("review", "pr-7")
	s.addWorktree("spike")

	r := s.run("go")

	r.came(t, result{Code: 1, Asked: []string{askedForEveryTicket, askedForReadyTickets, askedForPullRequests(githubOrigin), pickerPutUp}}, askedInAnyOrder)
	// git lists the worktrees by directory name: review, spike, worked.
	in := filepath.Base(s.Repo) + "/" + s.worktreesDirInRepo()
	blankAsWideAsTheWidestTitledWhere := strings.Repeat(" ", len("("+in+"review)"))
	want := []string{
		highlight + "⎇ ⇄ pr-7       (" + in + "review)" + reset + "  ·  Review this",
		highlight + "⎇ ◇ spike      (" + in + ")" + reset,
		highlight + "⎇ ◆ bd-longer  (" + in + "worked)" + reset + "  ·  Other",
		"  ⇄ pr-9",
		"  ◆ bd-1       " + blankAsWideAsTheWidestTitledWhere + "  ·  Do a thing",
		"  ◆ bd-untitled-and-longest",
	}
	testenv.Equal(t, want, picker.takeRows(), "the rows the picker offers are not what a reader lines up")
}

func TestAnEmptyListingIsRefusedRatherThanPutUp(t *testing.T) {
	for verb, said := range map[string]string{
		"switch": "no worktree to switch to",
		"remove": "no worktree to remove",
		"move":   "no worktree to move",
		"add":    "nothing left to add",
	} {
		t.Run(verb, func(t *testing.T) {
			s := repository(t)

			r := s.run(verb)

			r.came(t, result{Code: 1, Errored: []string{said}})
		})
	}
}

func promptPutUp(preset string) string {
	return "fzf --height 40% --reverse --prompt " + prompt + " --print-query --query " + preset
}

func TestMoveAsksForTheDestination(t *testing.T) {
	s := repository(t, testenv.Stub{Name: "fzf", Says: "settled\n", Exits: 1})
	from := s.addWorktree("scratch")
	to := s.worktreePath("settled")

	r := s.run("move", "scratch")

	r.came(t, result{Asked: []string{promptPutUp("scratch")},
		Out: "moved worktree " + from + " to " + to + "\nrenamed branch scratch to settled\n"})
	require.DirExists(t, to, "the worktree did not land where the answer named")
}

func TestMoveAsksWithTheDirectoryNotTheBranch(t *testing.T) {
	s := repository(t, testenv.Stub{Name: "fzf", Says: "login\n", Exits: 1})
	at := s.worktreePath("login")
	testenv.Git(t, s.Repo, "worktree", "add", "-b", "feature/login", at)

	r := s.run("move", "feature/login")

	r.came(t, result{Code: 1, Asked: []string{promptPutUp("login")},
		Errored: []string{at + " is where feature/login already sits"}})
}

func TestMoveWithoutAnAnswerToThePrompt(t *testing.T) {
	tests := []struct {
		name string
		fzf  testenv.Stub
	}{
		{"interrupted", testenv.Stub{Name: "fzf", Exits: 130}},
		{"emptied out", testenv.Stub{Name: "fzf", Says: "\n", Exits: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := repository(t, tt.fzf)
			from := s.addWorktree("scratch")

			r := s.run("move", "scratch")

			r.came(t, result{Code: 1, Asked: []string{promptPutUp("scratch")}})
			require.DirExists(t, from, "the worktree moved on an answer nobody gave")
		})
	}
}

func TestMoveWhenThePromptWillNotRun(t *testing.T) {
	s := repository(t, testenv.Stub{Name: "fzf", Says: "settled\n", Exits: 2})
	from := s.addWorktree("scratch")

	r := s.run("move", "scratch")

	r.came(t, result{Code: 1, Errored: []string{"fzf: exit status 2"}, Asked: []string{promptPutUp("scratch")}})
	require.DirExists(t, from, "the worktree moved on a prompt that never ran")
}

func TestMoveRefusesBeforeAsking(t *testing.T) {
	tests := []struct {
		name, settings, target, said string
		stoodIn                      bool
	}{
		{"the worktree stood in", "", "scratch",
			"scratch is the worktree you are standing in; run work move from outside it", true},
		{"a place with no worktree open", integrationsOn("github"), "7", "pr-7 has no worktree to move", false},
		{"a name nothing answers for", "", "typo", `nothing answers for "typo"`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := repository(t)
			s.writeSettings(tt.settings)
			path := s.addWorktree("scratch")
			if tt.stoodIn {
				s.Dir = path
			}

			for _, args := range [][]string{{"move", tt.target}, {"move", tt.target, "settled"}} {
				r := s.run(args...)

				r.came(t, result{Code: 1, Errored: []string{tt.said}})
			}
		})
	}
}

func TestThePickerSaysEveryIntegrationItsListingCouldNotReach(t *testing.T) {
	s := repository(t)
	remote := githubOrigin + ".git"
	testenv.Git(t, s.Repo, "remote", "add", "origin", remote)
	s.writeSettings(integrationsOn("beads", "github"))
	s.addWorktree("scratch")

	r := s.run("go")

	r.came(t, result{Code: 1,
		Warned: []string{askedForPullRequests(remote) + ": exit status 1", askedForReadyTickets + ": exit status 1"},
		Asked:  []string{askedForEveryTicket, askedForReadyTickets, askedForPullRequests(remote), pickerPutUp}}, askedInAnyOrder)
}

func sortedRowsOfEachVerb(s *session, picker *recordingPicker) map[string][]string {
	t := s.t
	t.Helper()
	out := map[string][]string{}
	for _, verb := range []string{"go", "switch", "add", "remove", "move"} {
		r := s.run(verb)

		r.came(t, result{Code: 1}, ignoring("Asked"))
		out[verb] = slices.Sorted(slices.Values(namesOnScreen(picker.takeRows())))
	}
	return out
}

func TestEachVerbOffersWhatItCanActOn(t *testing.T) {
	tests := []struct {
		name                 string
		standsIn             func(s *session, away string) string
		reach, enter, remove []string
	}{
		{
			"the main worktree",
			func(s *session, _ string) string { return s.Repo },
			[]string{"away", "one", "spare", "two"}, []string{"away", "one", "two"}, []string{"away", "one", "two"},
		},
		{
			"a directory under it",
			func(s *session, _ string) string { return filepath.Join(s.Repo, "under") },
			[]string{"away", "one", "spare", "two"}, []string{"away", "one", "two"}, []string{"away", "one", "two"},
		},
		{
			"a worktree",
			func(s *session, _ string) string { return s.worktreePath("one") },
			[]string{"away", "spare", "trunk", "two"}, []string{"away", "trunk", "two"}, []string{"away", "two"},
		},
		{
			"a directory under a worktree",
			func(s *session, _ string) string { return filepath.Join(s.worktreePath("two"), "under") },
			[]string{"away", "one", "spare", "trunk"}, []string{"away", "one", "trunk"}, []string{"away", "one"},
		},
		{
			"a worktree outside the repository",
			func(_ *session, away string) string { return away },
			[]string{"one", "spare", "trunk", "two"}, []string{"one", "trunk", "two"}, []string{"one", "two"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			picker := newRecordingPicker(t)
			spare := with(doable, func(b *ticket) { b.ID = "spare" })
			s := tracking(t, []ticket{spare}, []ticket{spare}, nil, "", picker.dismissing())
			testenv.Git(t, s.Repo, "branch", "--move", "trunk")
			s.addWorktree("one")
			s.addWorktree("two")
			away := filepath.Join(t.TempDir(), "away")
			testenv.Git(t, s.Repo, "worktree", "add", "-b", "away", away)
			s.Dir = tt.standsIn(s, away)
			require.NoError(t, os.MkdirAll(s.Dir, 0o755), "the directory the shell stands in")

			want := map[string][]string{"go": tt.reach, "switch": tt.enter,
				"remove": tt.remove, "move": tt.remove, "add": {"spare"}}
			testenv.Equal(t, want, sortedRowsOfEachVerb(s, picker), "what the verbs offer from "+tt.name+" is not what they can act on")
		})
	}
}

func TestTheWorktreeAboveTheOneStoodInIsNeitherOfferedNorRemoved(t *testing.T) {
	picker := newRecordingPicker(t)
	s := repository(t, picker.dismissing())
	one := s.addWorktree("one")
	nested := filepath.Join(one, "nested")
	testenv.Git(t, s.Repo, "worktree", "add", "-b", "nested", nested)
	s.addWorktree("two")
	s.Dir = nested

	r := s.run("remove")

	r.came(t, result{Code: 1, Asked: []string{pickerPutUp}})
	testenv.Equal(t, []string{"two"}, namesOnScreen(picker.takeRows()), "removing offered a worktree it would refuse")

	refused := s.run("remove", "one")

	refused.came(t, result{Code: 1, Errored: []string{"one is the worktree you are standing in; run work remove from outside it"}})
}

func TestTheRowsAreTheWorktreesThenWhatHasNoneYet(t *testing.T) {
	picker := newRecordingPicker(t)
	other := with(doable, func(b *ticket) { b.ID, b.Title = "bd-2", "Another thing" })
	s := tracking(t, []ticket{doable, other}, []ticket{doable, other}, nil, "", picker.dismissing())
	s.addWorktreeOnBranch("worked", "bd-1-do-a-thing")
	s.addWorktree("loose")
	s.Dir = s.addWorktree("spike")

	r := s.run("go")

	r.came(t, result{Code: 1, Asked: []string{askedForEveryTicket, askedForReadyTickets, pickerPutUp}}, askedInAnyOrder)
	rows := picker.takeRows()
	names := namesOnScreen(rows)
	require.Equal(t, "main", names[0], "the first row is not the main worktree")
	testenv.Equal(t, []string{"bd-1", "loose", "main"}, slices.Sorted(slices.Values(names[:3])),
		"the open rows are not what is ahead of what is merely offered")
	for _, row := range rows[:3] {
		require.Contains(t, row, openMark, "row %q is not marked open; want the worktrees ahead of the offers", row)
	}
	testenv.Equal(t, []string{"bd-2"}, namesOnScreen(rows[3:]), "the offered rows are not the places with no worktree yet")
	require.NotContains(t, rows[3], openMark, "the offered row came back with a worktree")
}

func TestAnOpenRowTakesTheTitleFromItsOffer(t *testing.T) {
	picker := newRecordingPicker(t)
	s := reviewingPullRequest7(t, nil, picker.dismissing(), testenv.Stub{Name: "gh", Replies: []testenv.Reply{
		{To: []string{"list"}, Says: `[{"number":7,"title":"Review this"}]`},
	}})
	s.addWorktreeOnBranch("review", "pr-7")

	r := s.run("go")

	r.came(t, result{Code: 1, Asked: []string{askedForPullRequests(s.Origin), pickerPutUp}}, askedInAnyOrder)
	rows := picker.takeRows()
	testenv.Equal(t, []string{"pr-7"}, namesOnScreen(rows), "the pull request was counted other than once, open and offered")
	require.Regexp(t, `pr-7\s+\(.+\)\s+·\s+Review this`, withoutHighlight(rows[0]), "the row did not take the title its own offer had")
}

func TestAnOpenRowTakesNoTitleFromAnotherIntegrationsOffer(t *testing.T) {
	picker := newRecordingPicker(t)
	alike := with(doable, func(b *ticket) { b.ID, b.Title = "pr-7", "Another place spelled alike" })
	// With no origin, the forge names the worktree off its branch and offers nothing.
	s := tracking(t, []ticket{alike}, []ticket{alike}, []string{"github"}, "", picker.dismissing())
	s.addWorktreeOnBranch("review", "pr-7")

	r := s.run("go")

	r.came(t, result{Code: 1, Asked: []string{askedForEveryTicket, askedForReadyTickets, pickerPutUp}}, askedInAnyOrder)
	rows := picker.takeRows()
	testenv.Equal(t, []string{"pr-7"}, namesOnScreen(rows), "the place was counted other than once")
	require.NotContains(t, rows[0], "·", "the row took another integration's title")
}

func TestAnOfferNoWorktreeCouldBeMadeForIsLeftOff(t *testing.T) {
	picker := newRecordingPicker(t)
	unusable := with(doable, func(b *ticket) { b.ID = "-x" })
	s := tracking(t, []ticket{doable, unusable}, []ticket{doable, unusable}, nil, "", picker.dismissing())

	r := s.run("add")

	r.came(t, result{Code: 1, Asked: []string{askedForEveryTicket, askedForReadyTickets, pickerPutUp}}, askedInAnyOrder)
	testenv.Equal(t, []string{"bd-1"}, namesOnScreen(picker.takeRows()), "a name no worktree could be made for was offered")
}

func TestEachRowSaysWhereItsWorktreeSits(t *testing.T) {
	picker := newRecordingPicker(t)
	s := tracking(t, []ticket{doable}, []ticket{doable}, nil, "", picker.dismissing())
	testenv.Git(t, s.Repo, "branch", "--move", "trunk")
	s.addWorktree("spike")
	testenv.Git(t, s.Repo, "worktree", "add", "-b", "feature/login", s.worktreePath("login"))
	s.addWorktree("wip/nested")
	home := t.TempDir()
	t.Setenv("HOME", home)
	testenv.Git(t, s.Repo, "worktree", "add", "-b", "scratch", filepath.Join(home, "tmp", "scratch"))
	s.Dir = s.addWorktree("stood-in")

	r := s.run("go")

	r.came(t, result{Code: 1, Asked: []string{askedForEveryTicket, askedForReadyTickets, pickerPutUp}}, askedInAnyOrder)
	rows := picker.takeRows()
	in := filepath.Base(s.Repo) + "/" + s.worktreesDirInRepo()
	want := map[string]string{
		"trunk":         "main worktree",
		"spike":         in,
		"feature/login": in + "login",
		"wip/nested":    in,
		"scratch":       "~/tmp/",
		"bd-1":          "",
	}
	got := map[string]string{}
	for _, row := range rows {
		name, where := nameAndWhere(row)
		got[name] = where
	}
	testenv.Equal(t, want, got, "the rows do not say where their worktrees sit")
}
