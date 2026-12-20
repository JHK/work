package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/JHK/work-cli/internal/testenv"
	"github.com/stretchr/testify/require"
)

func TestMoveTakesTheWorktreeAndItsBranch(t *testing.T) {
	s := repository(t)
	from := s.addWorktree("scratch")
	to := s.worktreePath("settled")

	r := s.run("move", "scratch", "settled")

	r.came(t, result{Out: "moved worktree " + from + " to " + to + "\nrenamed branch scratch to settled\n"})
	require.NoDirExists(t, from, "the worktree is still where it was")
	require.True(t, s.hasWorktree(to), "git does not report the worktree where it landed")
	require.False(t, s.hasBranch("scratch"), "branch scratch is still there")

	again := s.run("switch", "settled")

	again.came(t, result{Answered: to})
}

func TestMoveReadsTheDestination(t *testing.T) {
	elsewhere := t.TempDir()
	tests := []struct {
		name, dest string
		want       func(s *session) string
	}{
		{"a bare name", "settled", func(s *session) string { return s.worktreePath("settled") }},
		{"a path of its own", filepath.Join(elsewhere, "settled"), func(*session) string { return filepath.Join(elsewhere, "settled") }},
		{"a relative path", filepath.Join("..", "beside"), func(s *session) string { return filepath.Join(s.Repo, "beside") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := repository(t)
			from := s.addWorktree("scratch")
			s.Dir = defaultWorktreesDir(s.Repo)

			r := s.run("move", "scratch", "--", tt.dest)

			to := tt.want(s)
			r.came(t, result{Out: "moved worktree " + from + " to " + to + "\nrenamed branch scratch to " + filepath.Base(to) + "\n"})
			require.DirExists(t, to, "the worktree did not land where the destination named")
		})
	}
}

// R5 of docs/rules/refusals.md.
func TestMoveRefusesTheDestination(t *testing.T) {
	tests := []struct {
		name, dest string
		said       func(s *session) string
	}{
		{"a directory already there", "occupied", func(s *session) string {
			return s.worktreePath("occupied") + " is already there; take that directory away first"
		}},
		{"a branch already there", "spoken-for", func(*session) string { return "branch spoken-for already exists" }},
		{"where it already sits", "scratch", func(s *session) string {
			return s.worktreePath("scratch") + " is where scratch already sits"
		}},
		{"a name opening with a dash", "-foo", func(*session) string {
			return `git will not name a branch "-foo"`
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := repository(t)
			from := s.addWorktree("scratch")
			// git would nest the worktree in a directory already there, not refuse it.
			require.NoError(t, os.Mkdir(s.worktreePath("occupied"), 0o755))
			testenv.Git(t, s.Repo, "branch", "spoken-for")

			r := s.run("move", "scratch", "--", tt.dest)

			r.came(t, result{Code: 1, Errored: []string{tt.said(s)}})
			require.DirExists(t, from, "the worktree moved despite the refusal")
			require.True(t, s.hasBranch("scratch"), "the branch was renamed despite the refusal")
		})
	}
}

func TestMoveRefusesANameGitWillNotTakeBeforeAnythingMoves(t *testing.T) {
	tests := []struct {
		name, dest, quoted string
	}{
		{"plain", "AZaz09_@%+=:,.-", "AZaz09_@%+=:,.-"},
		{"a space", "a b", "'a b'"},
		{"a tab", "a\tb", "'a\tb'"},
		{"a glob", "a*", "'a*'"},
		{"a dollar sign", "$HOME.lock", "'$HOME.lock'"},
		{"a single quote", "it's.lock", `'it'\''s.lock'`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := repository(t)
			from := s.addWorktree("scratch")

			r := s.run("move", "scratch", "--", tt.dest)

			r.refused(t, "git branch --move scratch "+tt.quoted+": ", "is not a valid branch name")
			require.DirExists(t, from, "the worktree moved despite the refusal")
			require.True(t, s.hasBranch("scratch"), "the branch was renamed despite the refusal")
		})
	}
}

func TestMoveRefusesTheMainWorktree(t *testing.T) {
	s := repository(t)
	testenv.Git(t, s.Repo, "branch", "--move", "trunk")
	s.Dir = s.addWorktree("scratch")

	r := s.run("move", "trunk", filepath.Join(t.TempDir(), "elsewhere"))

	r.came(t, result{Code: 1, Errored: []string{"trunk is the main worktree; work move acts on a worktree under it"}})
	require.Equal(t, "trunk", testenv.Git(t, s.Repo, "rev-parse", "--abbrev-ref", "HEAD"), "the main worktree was left off trunk")
	require.True(t, s.hasWorktree(s.Repo), "the main worktree is no longer a worktree git reports")
}

func TestMoveADetachedWorktreeTakesNoBranch(t *testing.T) {
	s := repository(t)
	from := s.addDetachedWorktree("adrift")
	to := s.worktreePath("settled")

	r := s.run("move", "adrift", "settled")

	r.came(t, result{Out: "moved worktree " + from + " to " + to + "\n"})
	require.DirExists(t, to, "the worktree did not land")
	require.False(t, s.hasBranch("settled"), "a branch a detached worktree never had was made")
}
