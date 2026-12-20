package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/JHK/work-cli/internal/testenv"
	"github.com/stretchr/testify/require"
)

func TestRemoveTakesTheWorktreeAndItsBranch(t *testing.T) {
	s := repository(t)
	path := s.addWorktree("scratch")
	// git branch --delete would refuse a branch whose commit never landed.
	testenv.Git(t, path, "commit", "--allow-empty", "-m", "never landed")

	r := s.run("remove", "scratch")

	r.came(t, result{Out: "removed worktree " + path + "\ndeleted branch scratch\n"})
	require.NoDirExists(t, path, "the worktree is still on disk")
	require.False(t, s.hasWorktree(path), "git still reports the worktree")
	require.False(t, s.hasBranch("scratch"), "branch scratch is still there")
}

func TestRemoveADetachedWorktreeTakesNoBranch(t *testing.T) {
	s := repository(t)
	path := s.addDetachedWorktree("adrift")

	r := s.run("remove", "adrift")

	r.came(t, result{Out: "removed worktree " + path + "\n"})
	require.NoDirExists(t, path, "the worktree is still on disk")
}

func TestRemoveDropsTheDirectoriesItEmptied(t *testing.T) {
	s := repository(t)
	kept := s.addWorktree("feature/kept")
	gone := s.addWorktree("feature/gone")
	nest := filepath.Dir(gone)

	r := s.run("remove", "feature/gone")

	r.came(t, result{Out: "removed worktree " + gone + "\ndeleted branch feature/gone\n"})
	require.DirExists(t, nest, "the directory the other worktree still sits in went with the removal")

	last := s.run("remove", "feature/kept")

	last.came(t, result{Out: "removed worktree " + kept + "\ndeleted branch feature/kept\n"})
	require.NoDirExists(t, nest, "the directory the removal emptied was left behind")
	require.DirExists(t, defaultWorktreesDir(s.Repo), "the worktree directory went with the last worktree under it")
}

func TestRemoveWithNoNameTakesThePickersRow(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"no name", []string{"remove"}},
		{"forced with no name", []string{"remove", "--force"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := repository(t, testenv.Stub{Name: "fzf", Says: "0\tscratch\n"})
			path := s.addWorktree("scratch")

			r := s.run(tt.args...)

			r.came(t, result{Out: "removed worktree " + path + "\ndeleted branch scratch\n", Asked: []string{pickerPutUp}})
			require.NoDirExists(t, path, "the worktree the picker offered is still on disk")
		})
	}
}

// R5 of docs/rules/refusals.md.
func TestRemoveRefusesAWorktreeCarryingChanges(t *testing.T) {
	tests := []struct {
		name  string
		force []string
	}{
		{"forced before the name", []string{"remove", "--force", "scratch"}},
		{"forced after the name", []string{"remove", "scratch", "--force"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := repository(t)
			path := s.addWorktree("scratch")
			testenv.Write(t, filepath.Join(path, "new"), "loose")

			r := s.run("remove", "scratch")

			r.came(t, result{Code: 1, Errored: []string{"scratch carries changes; take it and them with work remove --force scratch"}})
			require.DirExists(t, path, "the worktree went despite the refusal")
			require.True(t, s.hasBranch("scratch"), "the branch went despite the refusal")

			forced := s.run(tt.force...)

			forced.came(t, result{Out: "removed worktree " + path + "\ndeleted branch scratch\n"})
			require.NoDirExists(t, path, "--force left the worktree behind")
			require.False(t, s.hasBranch("scratch"), "--force left branch scratch behind")
		})
	}
}

// R5 of docs/rules/refusals.md.
func TestRemoveRefusesTheMainWorktree(t *testing.T) {
	tests := []struct {
		name    string
		stoodIn bool
	}{
		{"from the main worktree", false},
		{"from a worktree under it", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := repository(t)
			scratch := s.addWorktree("scratch")
			if tt.stoodIn {
				s.Dir = scratch
			}

			for _, args := range [][]string{{"remove", "main"}, {"remove", "--force", "main"}} {
				r := s.run(args...)

				r.came(t, result{Code: 1, Errored: []string{"main is the main worktree; work remove acts on a worktree under it"}})
			}
			require.True(t, s.hasWorktree(s.Repo), "the main worktree is no longer a worktree git reports")
			require.True(t, s.hasBranch("main"), "the refusal cost the main worktree its branch")
		})
	}
}

// R5 of docs/rules/refusals.md.
func TestRemoveRefusesTheWorktreeStoodIn(t *testing.T) {
	tests := []struct {
		name     string
		standsIn func(t *testing.T, s *session, scratch string) string
	}{
		{"the worktree itself", func(_ *testing.T, _ *session, scratch string) string { return scratch }},
		{"a directory under it", func(t *testing.T, _ *session, scratch string) string {
			// Left empty, so git still reports the worktree clean.
			within := filepath.Join(scratch, "within")
			require.NoError(t, os.MkdirAll(within, 0o755))
			return within
		}},
		{"a worktree nested in it", func(t *testing.T, s *session, scratch string) string {
			nested := filepath.Join(scratch, "nested")
			testenv.Git(t, s.Repo, "worktree", "add", "-b", "nested", nested)
			return nested
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := repository(t)
			scratch := s.addWorktree("scratch")
			s.Dir = tt.standsIn(t, s, scratch)

			for _, args := range [][]string{{"remove", "scratch"}, {"remove", "--force", "scratch"}} {
				r := s.run(args...)

				r.came(t, result{Code: 1, Errored: []string{"scratch is the worktree you are standing in; run work remove from outside it"}})
			}
			require.DirExists(t, scratch, "the worktree went despite the refusal")
			require.True(t, s.hasBranch("scratch"), "the branch went despite the refusal")
		})
	}
}

func TestRemoveWhatIsNotThere(t *testing.T) {
	tests := []struct {
		name     string
		settings string
		target   string
		said     string
	}{
		{
			"a name nothing answers for",
			"", "nowhere",
			"nothing answers for \"nowhere\"",
		},
		{
			"a place with no worktree open",
			integrationsOn("github"), "7",
			"pr-7 has no worktree to remove",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := repository(t)
			s.writeSettings(tt.settings)
			scratch := s.addWorktree("scratch")

			r := s.run("remove", tt.target)

			r.came(t, result{Code: 1, Errored: []string{tt.said}})
			require.DirExists(t, scratch, "the worktree that is there went with the refusal")
		})
	}
}
