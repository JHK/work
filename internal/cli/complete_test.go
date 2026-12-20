package cli

import (
	"strconv"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/JHK/work-cli/internal/shim"
	"github.com/JHK/work-cli/internal/testenv"
	"github.com/stretchr/testify/require"
)

func TestNoPositionCompletesAFileName(t *testing.T) {
	s := repository(t)

	answeredByCobraAlone, answeredByAListing := []string{"list", ""}, []string{"go", ""}
	for _, position := range [][]string{answeredByCobraAlone, answeredByAListing} {
		t.Run(position[0], func(t *testing.T) {
			out := s.completes(position...)

			// Cobra names the directive in prose too, whatever other bits it carries.
			directiveLine := ":" + strconv.Itoa(int(cobra.ShellCompDirectiveNoFileComp))
			require.Contains(t, strings.Split(strings.TrimSpace(out), "\n"), directiveLine, "completion %q may fall back to file names", out)
		})
	}
}

func TestTheBarePositionCompletesTheVerbsAlone(t *testing.T) {
	s := tracking(t, []ticket{doable}, []ticket{doable}, nil, "")
	s.addWorktree("scratch")

	out := s.completes("")

	offered := completedNames(rowsLessDirective(out))
	for _, verb := range []string{"go", "switch", "add", "carry", "remove", "move", "list", "init"} {
		require.Contains(t, offered, verb, "completing the bare position offered no %s row", verb)
	}
	for _, absent := range []string{"bd-1", "scratch"} {
		require.NotContains(t, offered, absent, "completing the bare position offered a %s row", absent)
	}
}

func TestNothingCompletesPastAVerbsPosition(t *testing.T) {
	s := tracking(t, []ticket{doable}, []ticket{doable}, nil, "")
	s.addWorktree("spare")

	for _, verb := range []string{"go", "switch", "add", "remove", "move"} {
		t.Run(verb, func(t *testing.T) {
			out := s.completes(verb, "spare", "")

			require.Empty(t, rowsLessDirective(out), "completing past %s's position offered rows", verb)
		})
	}
}

func TestCompletingASilentRepository(t *testing.T) {
	s := repository(t)
	s.Dir = t.TempDir()

	out := s.completes("go", "")

	require.Empty(t, rowsLessDirective(out), "completing go outside a repository offered rows")
}

func TestNothingCompletesAfterList(t *testing.T) {
	s := repository(t)
	s.addWorktree("scratch")

	out := s.completes("list", "")

	require.Empty(t, rowsLessDirective(out), "completing list offered rows")
}

func TestEachVerbCompletesWhatItsPickerOffers(t *testing.T) {
	picker := newRecordingPicker(t)
	spare := with(doable, func(b *ticket) { b.ID = "spare" })
	s := tracking(t, []ticket{spare}, []ticket{spare}, nil, "", picker.dismissing())
	s.addWorktree("one")
	s.Dir = s.addWorktree("stood-in")

	for _, verb := range []string{"go", "switch", "add", "remove", "move"} {
		t.Run(verb, func(t *testing.T) {
			r := s.run(verb)
			r.came(t, result{Code: 1}, ignoring("Asked"))

			out := s.completes(verb, "")

			testenv.Equal(t, namesOnScreen(picker.takeRows()), completedNames(rowsLessDirective(out)), "work "+verb+" completes other than what it put up")
		})
	}
}

func TestInitPrintsTheFunctionThenTheShellsCompletions(t *testing.T) {
	s := repository(t)
	firstCompletionLine := map[string]string{}

	for _, c := range []struct{ shell, function string }{
		{"fish", shim.Fish},
		{"bash", shim.BashAndZsh},
		{"zsh", shim.BashAndZsh},
	} {
		t.Run(c.shell, func(t *testing.T) {
			r := s.run("init", c.shell)

			r.came(t, result{}, ignoring("Out"))
			require.True(t, strings.HasPrefix(r.Out, c.function), "work init %s printed the shim behind the completions", c.shell)
			printed := strings.TrimPrefix(r.Out, c.function)
			require.NotEmpty(t, printed, "work init %s printed the shim and no completions", c.shell)
			firstCompletionLine[c.shell], _, _ = strings.Cut(printed, "\n")
		})
	}

	for _, pair := range [][2]string{{"bash", "fish"}, {"bash", "zsh"}, {"fish", "zsh"}} {
		require.NotEqual(t, firstCompletionLine[pair[0]], firstCompletionLine[pair[1]], "work init gave %s and %s the one completion script", pair[0], pair[1])
	}
}

func TestInitCompletesTheShellsWorkPrintsFor(t *testing.T) {
	s := repository(t)

	out := s.completes("init", "")

	want := []string{"bash\tbash shell integration", "fish\tfish shell integration", "zsh\tzsh shell integration"}
	testenv.Equal(t, want, rowsLessDirective(out), "completing init offered other than the shells work prints for")

	second := s.completes("init", "fish", "")
	require.Empty(t, rowsLessDirective(second), "completing a second shell after init offered rows")
}

func TestTheLogLevelCompletesTheLevelsWorkSaysAt(t *testing.T) {
	s := repository(t)

	for _, before := range [][]string{{}, {"list"}} {
		out := s.completes(append(before, "--log-level", "")...)

		testenv.Equal(t, []string{"warn", "info", "debug"}, rowsLessDirective(out), "completing --log-level offered other than the levels")
	}
}

func (s *session) completes(args ...string) string {
	t := s.t
	t.Helper()
	r := s.run(append([]string{cobra.ShellCompRequestCmd}, args...)...)
	r.came(t, result{}, ignoring("Out", "Asked"))
	return r.Out
}

func completedNames(rows []string) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i], _, _ = strings.Cut(r, "\t")
	}
	return out
}

func rowsLessDirective(out string) []string {
	var got []string
	for line := range strings.SplitSeq(strings.TrimSpace(out), "\n") {
		if line != "" && !strings.HasPrefix(line, ":") {
			got = append(got, line)
		}
	}
	return got
}
