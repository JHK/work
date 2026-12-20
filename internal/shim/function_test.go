package shim

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/JHK/work-cli/internal/testenv"
)

func TestMain(m *testing.M) { testenv.Main(m) }

// No command runs the function, which work init only prints.
func TestTheFunctionStandsTheShellWhereTheBinaryAnswered(t *testing.T) {
	for _, f := range []struct{ shell, function string }{
		{"fish", Fish},
		{"bash", BashAndZsh},
		{"zsh", BashAndZsh},
	} {
		t.Run(f.shell, func(t *testing.T) {
			worktree := t.TempDir()
			ran := testenv.Stubs(t, testenv.Stub{Name: "work", Shell: "echo " + worktree + " >\"$" + CDFileEnv + "\"\n"})

			got := runSourcedLeavingNoFiles(t, f.shell, f.function, "work bd-1\npwd")

			require.Equal(t, worktree+"\n", got, "the shell stands somewhere else")
			testenv.Equal(t, []string{"work bd-1"}, ran(), "the binary was asked the wrong thing")
		})
	}
}

func runSourcedLeavingNoFiles(t *testing.T, shell, function, script string) string {
	t.Helper()
	path, err := exec.LookPath(shell)
	require.NoErrorf(t, err, "%s is not on PATH", shell)
	sourced, tmp := filepath.Join(t.TempDir(), "function"), t.TempDir()
	testenv.Write(t, sourced, function)
	// Set after every t.TempDir above, which would otherwise land in it.
	t.Setenv("TMPDIR", tmp)

	out, err := exec.Command(path, "-c", "source "+sourced+"\n"+script).CombinedOutput()
	require.NoErrorf(t, err, "%s: %s", shell, out)
	left, err := os.ReadDir(tmp)
	require.NoError(t, err)
	require.Empty(t, left, "%q left files behind", script)
	return string(out)
}
