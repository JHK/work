package cli

import (
	"testing"

	"github.com/JHK/work-cli/internal/testenv"
)

var bracketingEachArgument = testenv.Stub{Name: "claude", Shell: `printf '[%s]' "$@"`}

func TestEachLineOfABlockIsOneArgument(t *testing.T) {
	s := repository(t, bracketingEachArgument)
	s.writeSettings(integrationsOn("claude") + commandBlock("claude", "  --name=one two", "\ta b c"))

	r := s.hands("add", "scratch")

	r.came(t, result{Out: "[--name=one two][a b c]", Asked: []string{"claude '--name=one two' 'a b c'"}})
}

func commandOnlyForSource(source string) string {
	return commandBlock(`{{if eq .Source "`+source+`"}}`, "claude", "--name={{.ID}}", "/implement {{.ID}}", "{{end}}")
}

func TestOneConditionalGuardsEveryLineOfABlock(t *testing.T) {
	s := tracking(t, []ticket{doable}, []ticket{doable}, []string{"claude"}, commandOnlyForSource("beads"), bracketingEachArgument)

	r := s.hands("add", "bd-1")

	r.came(t, result{Out: "[--name=bd-1][/implement bd-1]",
		Asked: append(askedToWorkFromScratch("bd-1", s.worktreePath("bd-1"), "bd-1-do-a-thing"), "claude --name=bd-1 '/implement bd-1'")})
}

func TestANameOfYourOwnIsSourcedToGit(t *testing.T) {
	s := repository(t, bracketingEachArgument)
	s.writeSettings(integrationsOn("claude") + commandOnlyForSource("git"))

	r := s.hands("add", "scratch")

	r.came(t, result{Out: "[--name=scratch][/implement scratch]",
		Asked: []string{"claude --name=scratch '/implement scratch'"}})
}

func TestAWorktreeWhoseGuardRendersFalseIsHandedBack(t *testing.T) {
	s := tracking(t, []ticket{doable}, []ticket{doable}, []string{"claude"}, commandOnlyForSource("github"))

	r := s.run("add", "bd-1")

	r.came(t, result{Answered: s.worktreePath("bd-1"), Asked: askedToWorkFromScratch("bd-1", s.worktreePath("bd-1"), "bd-1-do-a-thing")})
}

func TestACommandQuotesAValueIntoAShellString(t *testing.T) {
	awkward := with(doable, func(t *ticket) { t.Title = `Do a $HOME thing it's "own" way` })
	s := tracking(t, []ticket{awkward}, []ticket{awkward}, []string{"claude"},
		commandBlock("sh", "-c", "claude {{.Subject | squote}}"), bracketingEachArgument)

	r := s.hands("add", "bd-1")

	r.came(t, result{Out: "[bd-1: " + awkward.Title + "]",
		Asked: append(askedToWorkFromScratch("bd-1", s.worktreePath("bd-1"), "bd-1-do-a-home-thing-it-s-own-way"), `claude 'bd-1: Do a $HOME thing it'\''s "own" way'`)})
}

func TestAnEmptyValueQuotesToAnEmptyWord(t *testing.T) {
	untitled := with(doable, func(b *ticket) { b.Title = "" })
	s := tracking(t, []ticket{untitled}, []ticket{untitled}, []string{"claude"},
		commandBlock("sh", "-c", "claude {{.Title | squote}} last"), bracketingEachArgument)

	r := s.hands("add", "bd-1")

	r.came(t, result{Out: "[][last]", Asked: append(askedToWorkFromScratch("bd-1", s.worktreePath("bd-1"), "bd-1"), "claude '' last")})
}

func TestACommandBranchesOnATicketsLabel(t *testing.T) {
	tagged := with(doable, func(b *ticket) { b.Labels = []string{"ready-for-agent", "area:cli"} })
	s := tracking(t, []ticket{tagged}, []ticket{tagged}, []string{"claude"},
		commandBlock("claude", `{{if has "area:cli" .Labels}}--cli{{end}}`, `{{if has "area:web" .Labels}}--web{{end}}`), bracketingEachArgument)

	r := s.hands("add", "bd-1")

	r.came(t, result{Out: "[--cli]", Asked: append(askedToWorkFromScratch("bd-1", s.worktreePath("bd-1"), "bd-1-do-a-thing"), "claude --cli")})
}

func TestAWorktreeNoTrackerAnsweredForCarriesNoLabels(t *testing.T) {
	labelled := commandBlock("claude", "{{.Name}}{{.Labels}}")
	t.Run("git", func(t *testing.T) {
		s := repository(t, bracketingEachArgument)
		s.writeSettings(integrationsOn("claude") + labelled)

		r := s.hands("add", "scratch")

		r.came(t, result{Out: "[scratch[]]", Asked: []string{"claude 'scratch[]'"}})
	})
	t.Run("github", func(t *testing.T) {
		s := reviewingPullRequest7(t, nil, bracketingEachArgument)
		s.writeSettings(integrationsOn("github", "claude") + labelled)

		r := s.hands("add", "7")

		r.came(t, result{Out: "[pr-7[]]", Asked: []string{"claude 'pr-7[]'"}})
	})
}
