package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/JHK/work-cli/internal/testenv"
	"github.com/stretchr/testify/require"
)

func onlyGitInstalled(t *testing.T) {
	t.Helper()
	git, err := exec.LookPath("git")
	require.NoError(t, err, "git is not on PATH to begin with")
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "git"),
		[]byte("#!/bin/sh\nexec "+git+" \"$@\"\n"), 0o755), "put git on a PATH of the case's own")
	t.Setenv("PATH", dir)
}

func TestAToolTheMachineDoesNotHaveIsRefused(t *testing.T) {
	s := repository(t)
	s.writeSettings(integrationsOn("beads"))
	onlyGitInstalled(t)

	r := s.run("go", "bd-1")

	r.came(t, result{Code: 1, Errored: []string{askedForEveryTicket + ": bd is not on PATH"}})
}

func TestAnAnswerThatIsNotJSONNamesTheCommandThatGaveIt(t *testing.T) {
	s := repository(t, testenv.Stub{Name: "bd", Says: "not json"})
	s.writeSettings(integrationsOn("beads"))

	r := s.run("go", "bd-1")

	r.came(t, result{Code: 1, Asked: []string{askedForEveryTicket}}, ignoringWhatWasSaid)
	r.refusedOnceNaming(t, askedForEveryTicket+": ")
}
