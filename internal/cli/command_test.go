package cli

import (
	"testing"

	"github.com/JHK/work-cli/internal/testenv"
)

// cutting is the agent as a stand-in that brackets each argument it was handed,
// so a case reads where the block was cut rather than the words it rendered.
var cutting = testenv.Stub{Name: "claude", Shell: `printf '[%s]' "$@"`}

// Each non-blank line of a block is one argument, trimmed, whatever whitespace
// it carries and however deep it is written.
func TestEachLineOfABlockIsOneArgument(t *testing.T) {
	s := repository(t, cutting)
	s.settings(integrationsOn("claude") + commandBlock("claude", "  --name=one two", "\ta b c"))

	r := s.hands("add", "scratch")

	r.came(t, result{Out: "[--name=one two][a b c]", Asked: []string{"claude --name=one two a b c"}})
}

// guarding is a whole command behind one conditional on the source, which is
// what a chain meant for the tracker's worktrees alone is written as.
func guarding(source string) string {
	return commandBlock(`{{if eq .Source "`+source+`"}}`, "claude", "--name={{.ID}}", "/implement {{.ID}}", "{{end}}")
}

// One conditional opening the block and closing it guards every line between:
// the whole command runs where it holds.
func TestOneConditionalGuardsEveryLineOfABlock(t *testing.T) {
	s := tracking(t, []ticket{doable}, []ticket{doable}, []string{"claude"}, guarding("beads"), cutting)

	r := s.hands("add", "bd-1")

	r.came(t, result{Out: "[--name=bd-1][/implement bd-1]",
		Asked: append(worked("bd-1", s.at("bd-1"), "bd-1-do-a-thing"), "claude --name=bd-1 /implement bd-1")})
}

// The source a command is guarded on is what these worktrees arm.
func TestANameOfYourOwnIsSourcedToGit(t *testing.T) {
	s := repository(t, cutting)
	s.settings(integrationsOn("claude") + guarding("git"))

	r := s.hands("add", "scratch")

	r.came(t, result{Out: "[--name=scratch][/implement scratch]",
		Asked: []string{"claude --name=scratch /implement scratch"}})
}

// A worktree the guard renders false for is created and its ticket claimed, then
// handed back the way one nothing opens on is.
func TestAWorktreeWhoseGuardRendersFalseIsHandedBack(t *testing.T) {
	s := tracking(t, []ticket{doable}, []ticket{doable}, []string{"claude"}, guarding("github"))

	r := s.run("add", "bd-1")

	r.came(t, result{Answered: s.at("bd-1"), Asked: worked("bd-1", s.at("bd-1"), "bd-1-do-a-thing")})
}

// Only the shell a script line names splits it, and squote hands that shell one
// word whatever the value holds.
func TestACommandQuotesAValueIntoAShellString(t *testing.T) {
	awkward := with(doable, func(t *ticket) { t.Title = `Do a $HOME thing it's "own" way` })
	s := tracking(t, []ticket{awkward}, []ticket{awkward}, []string{"claude"},
		commandBlock("sh", "-c", "claude {{.Subject | squote}}"), cutting)

	r := s.hands("add", "bd-1")

	subject := "bd-1: " + awkward.Title
	r.came(t, result{Out: "[" + subject + "]",
		Asked: append(worked("bd-1", s.at("bd-1"), "bd-1-do-a-home-thing-it-s-own-way"), "claude "+subject)})
}

// An empty value quotes to a word all the same, so a script written that way
// never loses a word to it.
func TestAnEmptyValueQuotesToAnEmptyWord(t *testing.T) {
	untitled := with(doable, func(b *ticket) { b.Title = "" })
	s := tracking(t, []ticket{untitled}, []ticket{untitled}, []string{"claude"},
		commandBlock("sh", "-c", "claude {{.Title | squote}} last"), cutting)

	r := s.hands("add", "bd-1")

	r.came(t, result{Out: "[][last]", Asked: append(worked("bd-1", s.at("bd-1"), "bd-1"), "claude  last")})
}

// A command may branch on a label the ticket carries, which only a ticket
// carrying it reaches.
func TestACommandBranchesOnATicketsLabel(t *testing.T) {
	tagged := with(doable, func(b *ticket) { b.Labels = []string{"ready-for-agent", "area:cli"} })
	s := tracking(t, []ticket{tagged}, []ticket{tagged}, []string{"claude"},
		commandBlock("claude", `{{if has "area:cli" .Labels}}--cli{{end}}`, `{{if has "area:web" .Labels}}--web{{end}}`), cutting)

	r := s.hands("add", "bd-1")

	r.came(t, result{Out: "[--cli]", Asked: append(worked("bd-1", s.at("bd-1"), "bd-1-do-a-thing"), "claude --cli")})
}

// A worktree no tracker answered for carries no labels, and a command naming
// them still renders.
func TestAWorktreeNoTrackerAnsweredForCarriesNoLabels(t *testing.T) {
	labelled := commandBlock("claude", "{{.Name}}{{.Labels}}")
	t.Run("git", func(t *testing.T) {
		s := repository(t, cutting)
		s.settings(integrationsOn("claude") + labelled)

		r := s.hands("add", "scratch")

		r.came(t, result{Out: "[scratch[]]", Asked: []string{"claude scratch[]"}})
	})
	t.Run("github", func(t *testing.T) {
		s := reviewing(t, nil, cutting)
		s.settings(integrationsOn("github", "claude") + labelled)

		r := s.hands("add", "7")

		r.came(t, result{Out: "[pr-7[]]", Asked: []string{"claude pr-7[]"}})
	})
}
