package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JHK/work-cli/internal/testenv"
	"github.com/stretchr/testify/require"
)

func changesIn(t *testing.T, path string) string {
	t.Helper()
	return testenv.Git(t, path, "status", "--porcelain")
}

func TestCarryTakesTheCheckoutsWorkIntoTheWorktree(t *testing.T) {
	s := repository(t)
	s.makeEverySortOfChange()

	r := s.run("carry", "carried")

	r.came(t, result{Answered: s.worktreePath("carried")})
	require.Empty(t, changesIn(t, s.Repo), "the checkout was left carrying something")
	require.Equal(t, "main", testenv.Git(t, s.Repo, "rev-parse", "--abbrev-ref", "HEAD"),
		"the checkout was left off the branch it was already on")
	require.Equal(t, "A  staged\n M tracked\n?? untracked", changesIn(t, r.Answered),
		"the worktree does not carry what the checkout was carrying")
	body, err := os.ReadFile(filepath.Join(r.Answered, "tracked"))
	require.NoError(t, err)
	require.Equal(t, "changed", string(body), "the worktree's tracked file is not the change that was in the checkout")
}

func TestCarryLeavesIgnoredFilesWhereTheyAre(t *testing.T) {
	s := repository(t)
	s.makeEverySortOfChange()

	r := s.run("carry", "carried")

	r.came(t, result{Answered: s.worktreePath("carried")})
	require.FileExists(t, filepath.Join(s.Repo, "ignored"), "the checkout's ignored file did not stay where it was")
	require.NoFileExists(t, filepath.Join(r.Answered, "ignored"), "the ignored file travelled into the worktree")
}

func TestCarryRefusesACleanCheckout(t *testing.T) {
	s := repository(t)

	r := s.run("carry", "carried")

	r.came(t, result{Code: 1, Errored: []string{
		"this checkout carries no changes; work add carried makes the worktree and carries nothing"}})
}

func TestCarryRefusesANameThatAlreadyHasAWorktree(t *testing.T) {
	s := repository(t)
	s.makeEverySortOfChange()
	path := s.addWorktree("scratch")
	was := changesIn(t, s.Repo)

	r := s.run("carry", "scratch")

	r.came(t, result{Code: 1, Errored: []string{"scratch already has a worktree; enter it with work switch scratch"}})
	require.Equal(t, was, changesIn(t, s.Repo), "the checkout no longer carries what it was carrying")
	require.Empty(t, changesIn(t, path), "something was carried into the worktree that was already there")
}

func TestCarryPutsUpNoListing(t *testing.T) {
	picker := newRecordingPicker(t)
	s := repository(t, picker.dismissing())
	s.makeEverySortOfChange()

	r := s.run("carry")

	r.came(t, result{Code: 1}, ignoringWhatWasSaid)
	require.Empty(t, rowsLessDirective(s.completes("carry", "")), "a tab press after carry offered rows")
}

func TestCarryRestoresOnlyTheEntryItMade(t *testing.T) {
	s := repository(t)
	s.makeEverySortOfChange()
	// An entry of the user's own.
	testenv.Git(t, s.Repo, "stash", "push", "--", "tracked")

	r := s.run("carry", "carried")

	r.came(t, result{Answered: s.worktreePath("carried")})
	require.Equal(t, "A  staged\n?? untracked", changesIn(t, r.Answered),
		"the worktree carries other than what the checkout was carrying")
	require.Len(t, strings.Split(strings.TrimSpace(testenv.Git(t, s.Repo, "stash", "list")), "\n"), 1,
		"the entry that was already there is gone, or the carry left one of its own")
}

func TestOnlyCarryTakesTheCheckoutsWork(t *testing.T) {
	for _, tt := range []struct{ verb, id string }{
		{"add", "made"}, {"switch", "reached"},
	} {
		t.Run(tt.verb, func(t *testing.T) {
			s := repository(t)
			s.makeEverySortOfChange()
			s.addWorktree("reached")
			was := changesIn(t, s.Repo)

			r := s.run(tt.verb, tt.id)

			r.came(t, result{Answered: s.worktreePath(tt.id)})
			require.Equal(t, was, changesIn(t, s.Repo), "the checkout no longer carries what it was carrying")
			require.Empty(t, changesIn(t, r.Answered), "the worktree is more than a checkout of the branch")
		})
	}
}

func TestACarryThatCannotFinishNamesWhereTheChangesAre(t *testing.T) {
	// Only a creation action runs between git making the worktree and the restore.
	collidesWithTheRestore := testenv.Stub{Name: "mise", Shell: `printf 'something else entirely' > untracked`}
	s := repository(t, collidesWithTheRestore)
	s.writeSettings(integrationsOn("mise"))
	s.makeEverySortOfChange()
	path := s.worktreePath("carried")

	r := s.run("carry", "carried")

	r.came(t, result{Code: 1, Asked: []string{"mise trust"}}, ignoringWhatWasSaid)
	r.refusedOnceNaming(t, "stashed", path)
	require.Contains(t, testenv.Git(t, s.Repo, "stash", "list"), "stash@{0}", "the entry was not kept")
	require.NotEmpty(t, changesIn(t, path),
		"the worktree carries nothing; want the part git did put there, which the refusal names")
}

func TestCarryNeverResolvesTheName(t *testing.T) {
	for _, name := range []string{"bd-1", "7"} {
		t.Run(name, func(t *testing.T) {
			s := tracking(t, []ticket{doable}, []ticket{doable}, []string{"github"}, "")
			s.makeEverySortOfChange()

			r := s.run("carry", name)

			r.came(t, result{Answered: s.worktreePath(name)})
			require.True(t, s.hasBranch(name), "the worktree is not on the branch the name spells")
		})
	}
}

func TestCarryRefusesANameOpeningWithADash(t *testing.T) {
	s := repository(t)
	s.makeEverySortOfChange()

	r := s.run("carry", "--", "-foo")

	r.came(t, result{Code: 1, Errored: []string{`git will not name a branch "-foo"`}})
}
