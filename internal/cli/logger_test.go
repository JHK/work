package cli

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// The harness puts a JSON log in place of this one, so no command reaches it.
func TestALineIsTheLevelTagAndTheMessage(t *testing.T) {
	var said strings.Builder

	log := Logger(&said, slog.LevelDebug)
	log.Error("scratch carries changes")
	log.Warn("gh pr list: exit status 1")
	log.Info("git worktree list --porcelain")
	log.Debug("the settings in force")

	want := "ERR scratch carries changes\n" +
		"WRN gh pr list: exit status 1\n" +
		"INF git worktree list --porcelain\n" +
		"DBG the settings in force\n"
	require.Equal(t, want, said.String(), "the lines a reader is given")
}

// No command reaches this log either.
func TestColourReachesATerminalOnly(t *testing.T) {
	to, read := redirectToFile(t)

	Logger(to, slog.LevelError).Error("scratch carries changes")

	said := read()
	require.NotEmpty(t, said, "work said nothing to the stream")
	require.NotContains(t, said, "\x1b", "colour reached what is not a terminal")
}

func redirectToFile(t *testing.T) (to *os.File, read func() string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "said")
	to, err := os.Create(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = to.Close() })
	return to, func() string {
		said, err := os.ReadFile(path)
		require.NoError(t, err)
		return string(said)
	}
}
