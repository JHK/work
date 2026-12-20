package cli

import (
	"testing"

	"github.com/JHK/work-cli/internal/testenv"
)

func TestListPrintsTheWorktreesAndAsksNoIntegration(t *testing.T) {
	s := repository(t)
	s.writeSettings(integrationsOn("beads", "github"))
	testenv.Git(t, s.Repo, "branch", "--move", "trunk")
	s.addWorktreeOnBranch("worked", "bd-1-do-a-thing")
	s.addDetachedWorktree("adrift")

	r := s.run("list")

	r.came(t, result{Out: "trunk\nadrift\nbd-1-do-a-thing\n"})
}

func TestListOnASilentRepository(t *testing.T) {
	s := repository(t)
	s.Dir = t.TempDir()

	r := s.run("list")

	r.came(t, result{Code: 1}, ignoringWhatWasSaid)
}
