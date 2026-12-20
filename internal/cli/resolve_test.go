package cli

import (
	"cmp"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JHK/work-cli/internal/testenv"
	"github.com/stretchr/testify/require"
)

func TestATicketThatCannotBeWorkedIsRefused(t *testing.T) {
	epic := with(doable, func(b *ticket) { b.Type = "epic" })
	tests := []struct {
		name            string
		bead            ticket
		unblocked       bool
		refusal         string
		asksWhatIsReady bool
	}{
		{"open and ready", doable, true, "", true},
		{"in progress, its dependencies unasked", with(doable, func(b *ticket) { b.Status = "in_progress" }), false, "", false},
		{"an open dependency", doable, false, "bd-1 is blocked by an open dependency", true},
		{"closed", with(doable, func(b *ticket) { b.Status = "closed" }), false, "bd-1 is already closed", false},
		{"deferred", with(doable, func(b *ticket) { b.Status = "deferred" }), false, "bd-1 is deferred, not workable", false},
		{"a status nothing is worked from", with(doable, func(b *ticket) { b.Status = "blocked" }), false, "bd-1 is blocked, not workable", false},
		{"awaiting triage", with(doable, func(b *ticket) { b.Labels = []string{"needs-triage"} }), true, "bd-1 is labelled needs-triage; triage it first with /triage bd-1", false},
		{"awaiting info", with(doable, func(b *ticket) { b.Labels = []string{"needs-info"} }), true, "bd-1 is labelled needs-info; triage it first with /triage bd-1", false},
		{"a triage label outranking the status", with(doable, func(b *ticket) { b.Status, b.Labels = "deferred", []string{"needs-triage"} }), false, "bd-1 is labelled needs-triage; triage it first with /triage bd-1", false},
		{"closed outranking a triage label", with(doable, func(b *ticket) { b.Status, b.Labels = "closed", []string{"needs-triage"} }), false, "bd-1 is already closed", false},
		{"a map", with(doable, func(b *ticket) { b.Labels = []string{"wayfinder:map"} }), true, "", true},
		{"worked through its map", with(doable, func(b *ticket) { b.Labels, b.Parent = []string{"ready-for-agent", "wayfinder:research"}, "bd-0" }), true, "bd-1 is labelled wayfinder:research; work it through its map with /wayfinder bd-0", false},
		{"worked through no map", with(doable, func(b *ticket) { b.Labels = []string{"wayfinder:research"} }), true, "bd-1 is labelled wayfinder:research but belongs to no map", false},
		{"a map's child outranking the status", with(doable, func(b *ticket) { b.Status, b.Labels, b.Parent = "deferred", []string{"wayfinder:task"}, "bd-0" }), false, "bd-1 is labelled wayfinder:task; work it through its map with /wayfinder bd-0", false},
		{"closed outranking a map's child", with(doable, func(b *ticket) { b.Status, b.Labels, b.Parent = "closed", []string{"wayfinder:task"}, "bd-0" }), false, "bd-1 is already closed", false},
		{"a triage label outranking a map's child", with(doable, func(b *ticket) { b.Labels, b.Parent = []string{"wayfinder:task", "needs-triage"}, "bd-0" }), false, "bd-1 is labelled needs-triage; triage it first with /triage bd-1", false},
		{"an open epic bd lists as ready", epic, true, "", true},
		{"an open epic with an open dependency", epic, false, "bd-1 is blocked by an open dependency", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var ready []ticket
			if tt.unblocked {
				ready = []ticket{tt.bead}
			}
			s := tracking(t, []ticket{tt.bead}, ready, nil, "")
			path := s.worktreePath("bd-1")
			asked := []string{askedForEveryTicket}
			if tt.asksWhatIsReady {
				asked = append(asked, askedForReadyTickets)
			}

			r := s.run("go", "bd-1")

			if tt.refusal == "" {
				r.came(t, result{Answered: path,
					Asked: append(asked, askedToCreate(path, "bd-1-do-a-thing"), askedToClaim("bd-1"))})
				require.DirExists(t, path, "the worktree the ticket is worked in is not on disk")
				return
			}
			r.came(t, result{Code: 1, Errored: []string{tt.refusal}, Asked: asked})
			require.NoDirExists(t, path, "the worktree was made despite the refusal")
		})
	}
}

// R5 of docs/rules/refusals.md.
func TestATrackerThatWillNotSayWhetherATicketIsReady(t *testing.T) {
	s := repository(t, testenv.Stub{Name: "bd", Replies: []testenv.Reply{
		{To: []string{"list"}, Says: ticketListing(doable)},
		{To: []string{"ready"}, Grumbles: "the database is not there", Exits: 1},
	}})
	s.writeSettings(integrationsOn("beads"))

	r := s.run("go", "bd-1")

	r.came(t, result{Code: 1, Errored: []string{askedForReadyTickets + ": the database is not there"}, Asked: []string{askedForEveryTicket, askedForReadyTickets}})
	require.NoDirExists(t, s.worktreePath("bd-1"), "the worktree was made despite the refusal")
}

func TestTheBranchATicketsWorktreeChecksOut(t *testing.T) {
	tests := []struct{ name, title, branch string }{
		{"a title slugged", "Rate-limit /api/upload", "bd-1-rate-limit-api-upload"},
		{"a title past the limit", strings.Repeat("ab ", 30), "bd-1-" + strings.Repeat("ab-", 13) + "a"},
		{"a title nothing spells", "—", "bd-1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bead := with(doable, func(b *ticket) { b.Title = tt.title })
			s := tracking(t, []ticket{bead}, []ticket{bead}, nil, "")
			path := s.worktreePath("bd-1")

			r := s.run("add", "bd-1")

			r.came(t, result{Answered: path, Asked: askedToWorkFromScratch("bd-1", path, tt.branch)})
			require.True(t, s.hasBranch(tt.branch), "the ticket's worktree checks out none of the branches the repository has")
		})
	}
}

const branchPatternSetting = "[beads]\nbranch = \"feature/{{.ID}}-{{.Slug}}\"\n"

func TestAConfiguredPatternNamesATicketsBranch(t *testing.T) {
	s := tracking(t, []ticket{doable}, []ticket{doable}, nil, branchPatternSetting)
	path := s.worktreePath("bd-1")

	r := s.run("add", "bd-1")

	r.came(t, result{Answered: path, Asked: askedToWorkFromScratch("bd-1", path, "feature/bd-1-do-a-thing")})
	require.True(t, s.hasBranch("feature/bd-1-do-a-thing"), "the configured pattern did not name the branch on disk")
}

func TestAConfiguredPatternFindsATicketsWorktreeAgain(t *testing.T) {
	s := tracking(t, []ticket{doable}, nil, nil, branchPatternSetting)
	older := s.addWorktreeOnBranch("older", "feature/bd-1-an-older-title")

	r := s.run("switch", "bd-1")

	r.came(t, result{Answered: older, Asked: []string{askedForEveryTicket}})
}

func TestWhichWorktreeATicketReaches(t *testing.T) {
	known := []ticket{doable, with(doable, func(b *ticket) { b.ID, b.Title = "bd-1-2", "A ticket named after it" })}
	tests := []struct {
		name, branch, id, refusal string
	}{
		{"its own branch", "bd-1", "bd-1", ""},
		{"its branch under a slug", "bd-1-do-a-thing", "bd-1", ""},
		{"a title it has since been retitled from", "bd-1-an-older-title", "bd-1", ""},
		{"the longest id owning a branch takes it", "bd-1-2-a-slug", "bd-1-2", ""},
		{"a branch a longer id owns is not the shorter ticket's", "bd-1-2-a-slug", "bd-1", "bd-1 has no worktree open; work add bd-1 makes one"},
		{"a branch no ticket owns", "some-branch", "bd-1", "bd-1 has no worktree open; work add bd-1 makes one"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := tracking(t, known, nil, nil, "")
			path := s.addWorktreeOnBranch("wt", tt.branch)

			r := s.run("switch", tt.id)

			want := result{Answered: path, Asked: []string{askedForEveryTicket}}
			if tt.refusal != "" {
				want.Answered, want.Code, want.Errored = "", 1, []string{tt.refusal}
			}
			r.came(t, want)
		})
	}
}

func TestATicketsBranchForksFromTheCheckoutTheShellStandsIn(t *testing.T) {
	s := tracking(t, []ticket{doable}, []ticket{doable}, nil, "")
	s.Dir = s.addWorktree("scratch")
	testenv.Git(t, s.Dir, "commit", "--allow-empty", "-m", "not on main")
	path := s.worktreePath("bd-1")

	r := s.run("add", "bd-1")

	r.came(t, result{Answered: path, Asked: askedToWorkFromScratch("bd-1", path, "bd-1-do-a-thing")})
	head := testenv.Git(t, s.Dir, "rev-parse", "HEAD")
	require.Equal(t, head, testenv.Git(t, r.Answered, "rev-parse", "HEAD"),
		"the ticket's branch forked from somewhere other than the checkout the shell stands in")
}

func TestAPullRequestIsReachedHoweverItIsSpelled(t *testing.T) {
	tests := []struct {
		name, id string
		branch   string // pr-7 where empty
		refusal  string
	}{
		{"a bare number", "7", "", ""},
		{"a padded number", "007", "", ""},
		{"the branch its worktree checks out", "pr-7", "", ""},
		{"a padded branch", "pr-007", "", ""},
		{"a pull request URL", "https://github.com/o/r/pull/7", "", ""},
		{"a URL without its host", "o/r/pull/7", "", ""},
		{"a URL of a page under it", "https://github.com/o/r/pull/7/files", "", ""},
		{"another pull request's number", "70", "", "pr-70 has no worktree open; work add pr-70 makes one"},
		{"a branch the forge spells otherwise", "7", "pr-007", "pr-7 has no worktree open; work add pr-7 makes one"},
		{"a zero", "0", "", `"0" is not a pull request number`},
		{"a zero as a branch", "pr-0", "", `"pr-0" is not a pull request number`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := repository(t)
			s.writeSettings(integrationsOn("github"))
			path := s.addWorktreeOnBranch("wt", cmp.Or(tt.branch, "pr-7"))

			r := s.run("switch", tt.id)

			want := result{Answered: path}
			if tt.refusal != "" {
				want.Answered, want.Code, want.Errored = "", 1, []string{tt.refusal}
			}
			r.came(t, want)
		})
	}
}

func TestTheForgeIsAskedAheadOfTheTracker(t *testing.T) {
	spelledAsAPullRequest := with(doable, func(b *ticket) { b.ID = "7" })
	s := reviewingPullRequest7(t, []string{"beads"}, tracker(ticketListing(spelledAsAPullRequest)))

	r := s.run("add", "7")

	r.came(t, result{Answered: s.worktreePath("pr-7"), Asked: []string{askedForEveryTicket}})
}

func TestTheLastResolverMarksTheWorktreeNoIntegrationRecognises(t *testing.T) {
	picker := newRecordingPicker(t)
	s := tracking(t, nil, nil, []string{"github"}, "", picker.dismissing())
	s.addWorktreeOnBranch("held", "a-branch-no-integration-names")

	r := s.run("switch")

	r.came(t, result{Code: 1, Asked: []string{askedForEveryTicket, pickerPutUp}})
	require.Contains(t, withoutHighlight(picker.takeRows()[0]), "◇ a-branch-no-integration-names",
		"the worktree's row carries no mark of the resolver that adopted it")
}

func TestAPullRequestsWorktreeChecksOutTheHeadItFetches(t *testing.T) {
	s := reviewingPullRequest7(t, nil)

	r := s.run("add", "https://github.com/o/r/pull/7")

	r.came(t, result{Answered: s.worktreePath("pr-7")})
	require.True(t, s.hasBranch("pr-7"), "the pull request's branch is not there")
	require.Equal(t, pullRequest7HeadSubject, testenv.Git(t, r.Answered, "log", "-1", "--format=%s"), "the worktree checks out something other than the pull request's head")
}

func TestAPullRequestsWorktreePullsWhatItsAuthorPushes(t *testing.T) {
	s := reviewingPullRequest7(t, nil)
	r := s.run("add", "7")
	r.came(t, result{Answered: s.worktreePath("pr-7")})
	testenv.Git(t, s.Origin, "commit", "--allow-empty", "-m", "pushed since")
	testenv.Git(t, s.Origin, "update-ref", "refs/pull/7/head", "HEAD")

	testenv.Git(t, r.Answered, "pull")

	require.Equal(t, testenv.Git(t, s.Origin, "rev-parse", "refs/pull/7/head"), testenv.Git(t, r.Answered, "rev-parse", "HEAD"),
		"the pull landed on something other than the pull request's new head")
}

func TestADivergedBranchAnEarlierReviewLeftKeepsItsCommitsAndTracksThePullRequest(t *testing.T) {
	s := reviewingPullRequest7(t, nil)
	testenv.Git(t, s.Repo, "checkout", "-b", "pr-7")
	testenv.Git(t, s.Repo, "commit", "--allow-empty", "-m", "diverged from the pull request's head")
	testenv.Git(t, s.Repo, "checkout", "main")
	diverged := testenv.Git(t, s.Repo, "rev-parse", "pr-7")

	r := s.run("add", "7")

	r.came(t, result{Answered: s.worktreePath("pr-7")})
	require.Equal(t, "pr-7", testenv.Git(t, r.Answered, "rev-parse", "--abbrev-ref", "HEAD"), "the worktree checks out a branch of its own")
	require.Equal(t, diverged, testenv.Git(t, r.Answered, "rev-parse", "HEAD"), "the branch lost the commits it held")
	require.Equal(t, "branch.pr-7.remote origin\nbranch.pr-7.merge refs/pull/7/head",
		testenv.Git(t, s.Repo, "config", "--get-regexp", `^branch\.pr-7\.`), "the branch does not follow the pull request's head")
}

func TestNoWorktreeIsMadeWhereThePullRequestCannotBeTracked(t *testing.T) {
	s := reviewingPullRequest7(t, nil)
	lockHeldByAnotherGit := filepath.Join(s.Repo, ".git", "config.lock")
	testenv.Write(t, lockHeldByAnotherGit, "")

	r := s.run("add", "7")

	r.refused(t, "git config branch.pr-7.remote origin")
	require.NoDirExists(t, s.worktreePath("pr-7"), "the worktree was made despite the refusal")
}

func TestAPullRequestWithNothingToCheckOutIsRefused(t *testing.T) {
	s := repository(t)
	s.writeSettings(integrationsOn("github"))

	r := s.run("add", "7")

	r.refused(t, "git fetch origin pull/7/head:pr-7")
	require.NoDirExists(t, s.worktreePath("pr-7"), "the worktree was made despite the refusal")
}

func TestAClaudeSessionIsOpenedOnThePullRequestItWasMadeFor(t *testing.T) {
	picker := newRecordingPicker(t)
	s := reviewingPullRequest7(t, []string{"claude"},
		testenv.Stub{Name: "gh", Replies: []testenv.Reply{
			{To: []string{"list"}, Says: `[{"number":7,"title":"Review this"}]`},
		}},
		picker.answering("0\tpr-7\n"), testenv.Stub{Name: "claude"})

	r := s.hands("add")

	r.came(t, result{Asked: []string{askedForPullRequests(s.Origin), pickerPutUp, "claude '--name=PR #7: Review this'"}})
}

func TestAPullRequestWithNoTitleIsNamedByItsNumber(t *testing.T) {
	s := reviewingPullRequest7(t, []string{"claude"}, testenv.Stub{Name: "claude"})

	r := s.hands("add", "7")

	r.came(t, result{Asked: []string{"claude '--name=PR #7'"}})
}

func TestANameNoIntegrationAnswersForIsTakenAtItsWord(t *testing.T) {
	const couldBeATicketID = "one-two"
	s := tracking(t, nil, nil, nil, "")

	r := s.run("add", couldBeATicketID)

	r.came(t, result{Answered: s.worktreePath(couldBeATicketID), Asked: []string{askedForEveryTicket}})
	require.True(t, s.hasBranch(couldBeATicketID), "the branch is not spelled as the name is")
}

func TestADetachedWorktreeIsReachedByItsDirectory(t *testing.T) {
	s := tracking(t, []ticket{doable}, nil, nil, "")
	path := s.addDetachedWorktree("spike")

	r := s.run("go", "spike")

	r.came(t, result{Answered: path, Asked: []string{askedForEveryTicket}})
}

func TestAWorktreeOutsideTheConfiguredDirectoryIsReachedWhereItSits(t *testing.T) {
	s := repository(t)
	outside := filepath.Join(t.TempDir(), "elsewhere")
	testenv.Git(t, s.Repo, "worktree", "add", "-b", "spike", outside)

	r := s.run("switch", "spike")

	r.came(t, result{Answered: withoutSymlinks(t, outside)})
}

func TestThePickersRowsAreWhatEachIntegrationOffers(t *testing.T) {
	picker := newRecordingPicker(t)
	s := tracking(t, []ticket{doable}, []ticket{doable}, []string{"github"}, "",
		testenv.Stub{Name: "gh", Replies: []testenv.Reply{
			{To: []string{"list"}, Says: `[{"number":7,"title":"Review this"}]`},
		}},
		// The forge's row is 0, the tracker's 1.
		picker.answering("1\tbd-1\n"))
	testenv.Git(t, s.Repo, "remote", "add", "origin", githubOrigin)

	r := s.run("add")

	path := s.worktreePath("bd-1")
	r.came(t, result{Answered: path, Asked: []string{askedForEveryTicket, askedForReadyTickets, askedForPullRequests(githubOrigin), pickerPutUp,
		askedToCreate(path, "bd-1-do-a-thing"), askedToClaim("bd-1")}}, askedInAnyOrder)
	rows := strings.Join(picker.takeRows(), "\n")
	require.Regexp(t, `⇄ pr-7\s+·\s+Review this`, withoutHighlight(rows), "the forge's row is not what the picker was put up with")
	require.Regexp(t, `◆ bd-1\s+·\s+Do a thing`, withoutHighlight(rows), "the tracker's row is not what the picker was put up with")
}

func TestATicketAwaitingTriageIsNotOffered(t *testing.T) {
	for _, label := range []string{"needs-triage", "needs-info"} {
		t.Run(label, func(t *testing.T) {
			picker := newRecordingPicker(t)
			waiting := with(doable, func(b *ticket) { b.ID, b.Labels = "bd-2", []string{"ready-for-agent", label} })
			s := tracking(t, []ticket{doable, waiting}, []ticket{doable, waiting}, nil, "", picker.dismissing())

			r := s.run("add")
			out := s.completes("add", "")

			r.came(t, result{Code: 1, Asked: []string{askedForEveryTicket, askedForReadyTickets, pickerPutUp}}, askedInAnyOrder)
			testenv.Equal(t, []string{"bd-1"}, namesOnScreen(picker.takeRows()), "the picker offered a ticket awaiting triage")
			testenv.Equal(t, []string{"bd-1"}, completedNames(rowsLessDirective(out)), "the completion offered a ticket awaiting triage")
		})
	}
}

func TestATicketWorkedThroughItsMapIsNotOffered(t *testing.T) {
	picker := newRecordingPicker(t)
	mapped := with(doable, func(b *ticket) { b.ID, b.Labels = "bd-2", []string{"wayfinder:map"} })
	child := with(doable, func(b *ticket) { b.ID, b.Labels, b.Parent = "bd-3", []string{"wayfinder:research"}, "bd-2" })
	all := []ticket{doable, mapped, child}
	s := tracking(t, all, all, nil, "", picker.dismissing())

	r := s.run("add")
	out := s.completes("add", "")

	r.came(t, result{Code: 1, Asked: []string{askedForEveryTicket, askedForReadyTickets, pickerPutUp}}, askedInAnyOrder)
	testenv.Equal(t, []string{"bd-1", "bd-2"}, namesOnScreen(picker.takeRows()), "the picker offered other than the map and its peers")
	testenv.Equal(t, []string{"bd-1", "bd-2"}, completedNames(rowsLessDirective(out)), "the completion offered other than the map and its peers")
}

// R5 of docs/rules/refusals.md.
func TestAnIntegrationThatWillNotAnswerCostsItsOwnRowsAlone(t *testing.T) {
	s := repository(t,
		testenv.Stub{Name: "bd", Grumbles: "the database is not there", Exits: 1},
		testenv.Stub{Name: "gh", Grumbles: "not authenticated", Exits: 1},
		testenv.Stub{Name: "fzf", Says: "0\tscratch\n"})
	s.writeSettings(integrationsOn("beads", "github"))
	testenv.Git(t, s.Repo, "remote", "add", "origin", githubOrigin)
	path := s.addWorktree("scratch")

	r := s.run("go")

	r.came(t, result{Answered: path,
		Warned: []string{askedForPullRequests(githubOrigin) + ": not authenticated", askedForReadyTickets + ": the database is not there"},
		Asked:  []string{askedForEveryTicket, askedForReadyTickets, askedForPullRequests(githubOrigin), pickerPutUp}}, askedInAnyOrder)
}

func TestWhatNoIntegrationOffersIsNotPutUp(t *testing.T) {
	s := repository(t)
	s.writeSettings(integrationsOn("github"))
	s.addWorktree("scratch")

	r := s.run("add")

	r.came(t, result{Code: 1, Errored: []string{"nothing left to add"}})
}
