package wiring

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/JHK/work-cli/internal/config"
	"github.com/JHK/work-cli/internal/testenv"
	"github.com/JHK/work-cli/internal/work"
	"github.com/JHK/work-cli/internal/worktree"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) { testenv.Main(m) }

// No command reaches the whole set of integrations, only the ones its settings name.
func TestTheSettingsSpellEveryIntegrationTheWiringHas(t *testing.T) {
	repo := worktree.Repo(t.TempDir())
	from := worktree.Path(repo)
	// Loaded before switchingEveryIntegrationOn puts settings of its own in force.
	wiredByDefault := integrationNames(Wire(repo, from, loadedSettings(t)))
	switchedOn := integrationNames(Wire(repo, from, switchingEveryIntegrationOn(t)))

	switchedOn = slices.DeleteFunc(switchedOn, func(name worktree.IntegrationName) bool { return slices.Contains(wiredByDefault, name) })

	// The tracker fills both seams, so it is listed twice.
	slices.Sort(switchedOn)
	want := config.KnownIntegrations()
	slices.Sort(want)
	testenv.Equal(t, want, slices.Compact(switchedOn),
		"an integration the wiring has is one no settings file spells")
}

// A command draws the rows its case sets up, so it would miss an integration added later.
func TestTheResolversMarksAreDistinctAndOneColumnWide(t *testing.T) {
	marks := map[string]worktree.IntegrationName{}
	for _, r := range everyResolverAndTheCoresOwn(t) {
		icon := r.Icon()
		by, taken := marks[icon]
		require.Falsef(t, taken, "%s and %s both mark their rows %q", by, r.Name(), icon)
		require.Equalf(t, 1, utf8.RuneCountInString(icon),
			"%s marks its rows with more than the one column the picker pads for", r.Name())
		marks[icon] = r.Name()
	}
}

// A command asks the resolvers its case switches on, so it would miss one added later.
func TestTheSettingsSpellEverySourceAResolverAnswersWith(t *testing.T) {
	answered := names(everyResolverAndTheCoresOwn(t))
	slices.Sort(answered)
	want := config.KnownSources()
	slices.Sort(want)

	testenv.Equal(t, want, answered, "a place is sourced to a name no command is judged against")
}

func everyResolverAndTheCoresOwn(t *testing.T) []work.Resolver {
	t.Helper()
	repo := worktree.Repo(t.TempDir())
	return work.Env{Integrations: Wire(repo, worktree.Path(repo), switchingEveryIntegrationOn(t))}.Chain()
}

func switchingEveryIntegrationOn(t *testing.T) config.Config {
	t.Helper()
	var quoted []string
	for _, name := range config.KnownIntegrations() {
		quoted = append(quoted, `"`+string(name)+`"`)
	}
	testenv.Settings(t, "integrations = ["+strings.Join(quoted, ", ")+"]\n")
	return loadedSettings(t)
}

func loadedSettings(t *testing.T) config.Config {
	t.Helper()
	cfg, err := config.Load()
	require.NoError(t, err, "the settings")
	return cfg
}

func integrationNames(integrations work.Integrations) []worktree.IntegrationName {
	wired := slices.Concat(names(integrations.Resolvers), names(integrations.CreationActions))
	if integrations.OpeningAction != nil {
		wired = append(wired, integrations.OpeningAction.Name())
	}
	return wired
}

func names[T worktree.Integration](integrations []T) []worktree.IntegrationName {
	var under []worktree.IntegrationName
	for _, s := range integrations {
		under = append(under, s.Name())
	}
	return under
}
