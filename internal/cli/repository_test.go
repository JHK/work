package cli

import (
	"path/filepath"
	"testing"

	"github.com/JHK/work-cli/internal/testenv"
	"github.com/stretchr/testify/require"
)

// git reports no toplevel for a bare clone, and lists a row for it with no working
// tree behind.
func bareClone(t *testing.T, answering ...testenv.Stub) *session {
	t.Helper()
	s := repository(t, answering...)
	dir := t.TempDir()
	testenv.Git(t, dir, "clone", "--bare", s.Repo, "repo.git")
	s.Repo = withoutSymlinks(t, filepath.Join(dir, "repo.git"))
	s.Dir = s.Repo
	return s
}

// R5 of docs/rules/refusals.md.
func TestOutsideARepositoryTheRefusalIsWorksOwn(t *testing.T) {
	s := repository(t)
	s.Dir = t.TempDir()
	s.writeSettings(integrationsOn("beads", "github"))

	r := s.run("go")

	r.came(t, result{Code: 1, Errored: []string{"no git repository here"}})

	// Without this locale installed git answers in English, and the case still passes.
	t.Setenv("LC_ALL", "de_DE.UTF-8")

	translated := s.run("go")

	translated.came(t, result{Code: 1, Errored: []string{"no git repository here"}})
}

func TestABareRepositoryIsTheRepositoryItself(t *testing.T) {
	picker := newRecordingPicker(t)
	s := bareClone(t, picker.dismissing())
	one := s.addWorktree("one")
	s.addWorktree("two")

	r := s.run("list")

	r.came(t, result{Out: "one\ntwo\n"})

	putting := s.run("go")

	putting.came(t, result{Code: 1, Asked: []string{pickerPutUp}})
	testenv.Equal(t, []string{"one", "two"}, namesOnScreen(picker.takeRows()), "the row a bare repository lists for itself was put up")

	s.Dir = one

	inside := s.run("list")

	inside.came(t, result{Out: "one\ntwo\n"})
}

func TestAWorktreeUnderABareRepositoryForksFromItsHead(t *testing.T) {
	s := bareClone(t)

	r := s.run("add", "two")

	r.came(t, result{Answered: s.worktreePath("two")})
	require.Equal(t, testenv.Git(t, s.Repo, "rev-parse", "HEAD"), testenv.Git(t, r.Answered, "rev-parse", "HEAD"),
		"the worktree is not at the bare repository's HEAD")
}
