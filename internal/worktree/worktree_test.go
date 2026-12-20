package worktree

import (
	"testing"

	"github.com/JHK/work-cli/internal/testenv"
)

func TestMain(m *testing.M) { testenv.Main(m) }

// No integration that ships supplies a name the core holds, so no command reaches the clash.
func TestValuesMergeKeepsTheFirstAnswer(t *testing.T) {
	// A name set to nothing is set all the same.
	vals := Values{"Name": "bd-1", "Editor": ""}

	vals.Merge(Values{"Name": "the resolver's", "Editor": "vi", "Shell": "fish"})

	want := Values{"Name": "bd-1", "Editor": "", "Shell": "fish"}
	testenv.Equal(t, want, vals, "Merge overwrote a name already set")
}
