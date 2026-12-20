package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JHK/work-cli/internal/shim"
	"github.com/JHK/work-cli/internal/testenv"
	"github.com/stretchr/testify/require"
)

func directorySetting(dir string) string {
	return fmt.Sprintf("[worktree]\ndirectory = %q\n", dir)
}

// Spelled as docs/references/configuration.md spells them, never derived from the code.
var documentedSettings = []string{
	"integrations",
	"worktree.directory",
	"beads.branch",
	"claude.command",
}

type dumpedConfig struct {
	text string
	keys []string
}

func dumpConfig(t *testing.T, s *session) dumpedConfig {
	t.Helper()
	r := s.run("config", "dump")
	r.came(t, result{}, ignoring("Out"))

	return dumpedConfig{text: r.Out, keys: keysInPrintedOrder(r.Out)}
}

func keysInPrintedOrder(text string) []string {
	var keys []string
	table, inBlock := "", false
	for line := range strings.SplitSeq(text, "\n") {
		switch {
		case inBlock:
			inBlock = line != literalQuotes
		case strings.HasPrefix(line, "["):
			table = strings.TrimSuffix(strings.TrimPrefix(line, "["), "]")
		case strings.Contains(line, " = "):
			leaf, value, _ := strings.Cut(line, " = ")
			name := leaf
			if table != "" {
				name = table + "." + leaf
			}
			keys = append(keys, name)
			inBlock = value == literalQuotes
		}
	}
	return keys
}

func TestConfigDumpNamesEverySetting(t *testing.T) {
	s := repository(t)

	testenv.Equal(t, documentedSettings, dumpConfig(t, s).keys, "the dump names other settings than the reference does")
}

func TestConfigDumpLoadsBack(t *testing.T) {
	tests := []struct{ name, body string }{
		{"the compiled-in defaults", ""},
		{"a file naming every key", integrationsOn("claude") + commandBlock("claude", "--name=\"{{.Name}}\"", "a\tb") +
			directorySetting("{{.Repo}}/trees") +
			"[beads]\nbranch = \"{{.ID}}\"\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := repository(t)
			s.writeSettings(tt.body)

			first := dumpConfig(t, s)
			s.writeSettings(first.text)

			require.Equal(t, first.text, dumpConfig(t, s).text, "the dump loads back as another configuration")
		})
	}
}

func TestConfigDumpPrintsTheCommandAsABlock(t *testing.T) {
	s := repository(t)

	got := dumpConfig(t, s).text

	require.Contains(t, got, "\ncommand = "+literalQuotes+"\n", "the compiled-in command was printed as something other than a block")
	require.Contains(t, got, "\nclaude\n", "the block the dump printed names no command to run")
	require.True(t, strings.HasSuffix(got, "\n"+literalQuotes+"\n"), "the block the dump printed is never closed: %q", got)
}

func TestASettingsFileWorkWillNotRead(t *testing.T) {
	tests := []struct{ name, body, want string }{
		{"an unknown key", "[worktree]\ndirectry = \"trees\"\n", "unknown setting"},
		{"an unknown table", "[nonsense]\nkey = 1\n", "unknown setting"},
		{"a value of the wrong type", "[worktree]\ndirectory = 3\n", "directory"},
		{"a key spelled in another case", "[worktree]\nDirectory = \"trees\"\n", "unknown setting"},
		{"a table spelled in another case", "[Worktree]\ndirectory = \"trees\"\n", "unknown setting"},
		{"a directory that does not parse", directorySetting("{{.Repo"), "worktree.directory"},
		{"a value the directory does not have", directorySetting("{{.Root}}/trees"), "{{.Repo}}"},
		{"a pattern that does not parse", "[beads]\nbranch = \"{{.ID\"\n", "beads.branch"},
		{"a pattern that is not a string", "[beads]\nbranch = 3\n", "branch"},
		{"a ticket pattern without its id", "[beads]\nbranch = \"feature/{{.Slug}}\"\n", "places no {{.ID}}"},
		{"an id only a ticket with a slug reaches", "[beads]\nbranch = \"{{with .Slug}}{{$.ID}}-{{.}}{{end}}\"\n", "places no {{.ID}}"},
		{"a branch opening with a dash", "[beads]\nbranch = \"-{{.ID}}\"\n", "dash"},
		{"a name in the list no integration goes by", "integrations = [\"linear\"]\n", "is no integration work has"},
		{"an integration named in another case", "integrations = [\"Beads\"]\n", "is no integration work has"},
		{"integrations that are not a list", "integrations = \"beads\"\n", "integrations"},
		{"an integration that is not a string", "integrations = [3]\n", "integrations"},
		{"a key the agent's table does not have", "[claude]\nstart = [\"claude\"]\n", "unknown setting"},
		{"a command written as a list", "[claude]\ncommand = [\"claude\"]\n", "claude.command"},
		{"a command that is not text", "[claude]\ncommand = 3\n", "claude.command"},
		{"a template that does not parse", "[claude]\ncommand = '''\nclaude {{.ID\n'''\n", "claude.command"},
		{"a command naming nothing", "[claude]\ncommand = '''\n'''\n", "claude.command: names no command"},
		{"a command guarded on a source nothing answers with", "[claude]\ncommand = '''\n{{if eq .Source \"gitlab\"}}claude{{end}}\n'''\n", "claude.command: names no command"},
		{"a value the command does not have", "[claude]\ncommand = '''\nclaude {{.Number}}\n'''\n", "{{.Subject}}"},
		{"an unknown value only a titled worktree reaches", "[claude]\ncommand = '''\nclaude {{with .Title}}{{$.Number}}{{end}}\n'''\n", "claude.command"},
		{"an unknown value only the tracker's worktrees reach", "[claude]\ncommand = '''\nclaude {{if eq .Source \"beads\"}}{{.Number}}{{end}}\n'''\n", "claude.command"},
		{"an unknown value only a label reaches", "[claude]\ncommand = '''\nclaude {{if has \"x\" .Labels}}{{.Number}}{{end}}\n'''\n", "claude.command"},
		{"an unknown value only a subject without labels reaches", "[claude]\ncommand = '''\nclaude {{if .Subject}}{{if not .Labels}}{{.Number}}{{end}}{{end}}\n'''\n", "claude.command"},
		{"labels piped through squote", "[claude]\ncommand = '''\nclaude {{.Labels | squote}}\n'''\n", "claude.command"},
		{"has asked of a value that is no list", "[claude]\ncommand = '''\nclaude {{if has \"x\" .Subject}}--x{{end}}\n'''\n", "claude.command"},
		{"a command naming a filter that does not exist", "[claude]\ncommand = '''\nclaude {{.Subject | shout}}\n'''\n", "claude.command"},
		{"a branch pattern naming squote", "[beads]\nbranch = \"{{.ID | squote}}\"\n", "beads.branch"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := repository(t)
			file := s.writeSettings(tt.body)

			r := s.run("config", "dump")

			r.refused(t, tt.want, file)
		})
	}
}

func TestASettingsFileWorkWillNotReadStopsEveryVerb(t *testing.T) {
	commands := [][]string{
		{"go", "scratch"}, {"switch", "scratch"}, {"add", "other"}, {"carry", "other"},
		{"remove", "scratch"}, {"move", "scratch", "other"}, {"list"}, {"config", "dump"},
		// The command line refuses this word too, and the settings are still what is said.
		{"go", "--turbo", "scratch"},
	}
	for _, args := range commands {
		typed := strings.Join(args, " ")
		t.Run(typed, func(t *testing.T) {
			s := repository(t)
			path := s.addWorktree("scratch")
			file := s.writeSettings("[worktree]\ndirectry = \"trees\"\n")

			r := s.run(args...)

			r.refused(t, "unknown setting", file)
			require.True(t, s.hasWorktree(path), "the worktree the verb acted on is gone")
			require.NoDirExists(t, s.worktreePath("other"), "the verb made a worktree before reading the settings")
		})
	}
}

func TestAWorktreeLandsWhereASymlinkedDirectoryLeads(t *testing.T) {
	s := repository(t)
	elsewhere := t.TempDir()
	require.NoError(t, os.Symlink(elsewhere, defaultWorktreesDir(s.Repo)), "symlink the worktree directory")

	r := s.run("add", "scratch")

	r.came(t, result{Answered: filepath.Join(withoutSymlinks(t, elsewhere), "scratch")})
	require.DirExists(t, filepath.Join(elsewhere, "scratch"), "the worktree is not where the symlink leads")
}

func TestCreatingAWorktreeAnswersThePathEnteringItDoes(t *testing.T) {
	for _, verb := range []string{"add", "go"} {
		t.Run(verb, func(t *testing.T) {
			s := repository(t)
			require.NoError(t, os.Symlink(t.TempDir(), defaultWorktreesDir(s.Repo)), "symlink the worktree directory")

			made := s.run(verb, "scratch")
			entered := s.run("switch", "scratch")

			require.Equal(t, entered.Answered, made.Answered, "work %s answers what work switch does not", verb)
		})
	}
}

func TestASettingsFileWorkWillNotReadLeavesInitAlone(t *testing.T) {
	s := repository(t)
	s.writeSettings("[worktree]\ndirectry = \"oops\"\n")

	r := s.run("init", "fish")

	r.came(t, result{}, ignoring("Out"))
	require.Contains(t, r.Out, shim.Fish, "work init fish printed no shell integration")
}

func TestEachIntegrationIsReachedOnlyWhereTheListNamesIt(t *testing.T) {
	tests := []struct {
		name, body                 string
		askedToPick, askedToCreate []string
	}{
		{"the forge lists the pull requests", integrationsOn("github"), []string{askedForPullRequests(githubOrigin), pickerPutUp}, nil},
		{"the tracker lists the tickets", integrationsOn("beads"), []string{askedForEveryTicket, askedForReadyTickets, pickerPutUp}, []string{askedForEveryTicket}},
		{"the runner trusts a fresh worktree", integrationsOn("mise"), []string{pickerPutUp}, []string{"mise trust"}},
		{"the agent fills neither seam", integrationsOn("claude"), []string{pickerPutUp}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := repository(t, tracker("[]"), testenv.Stub{Name: "gh", Says: "[]"},
				testenv.Stub{Name: "mise"})
			s.writeSettings(tt.body)
			testenv.Git(t, s.Repo, "remote", "add", "origin", githubOrigin)
			s.addWorktree("scratch")

			s.run("go").came(t, result{Code: 1, Asked: tt.askedToPick}, askedInAnyOrder)

			s.run("add", "fresh").came(t, result{Answered: s.worktreePath("fresh"), Asked: tt.askedToCreate})
		})
	}
}

func TestWhereAWorktreeLands(t *testing.T) {
	tests := []struct {
		name  string
		lands func(s *session) (dir, at string)
	}{
		{"a directory under the repository", func(s *session) (string, string) {
			return "{{.Repo}}/mine", filepath.Join(s.Repo, "mine", "scratch")
		}},
		{"a directory outside the repository", func(s *session) (string, string) {
			outside := s.t.TempDir()
			return filepath.Join(outside, "trees"), filepath.Join(outside, "trees", "scratch")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := repository(t)
			dir, at := tt.lands(s)
			s.writeSettings(directorySetting(dir))

			r := s.run("add", "scratch")

			r.came(t, result{Answered: at})
		})
	}
}

func TestAFileNamingOneKeyLeavesTheRestToTheDefaults(t *testing.T) {
	s := tracking(t, []ticket{doable}, []ticket{doable}, []string{"claude"}, "[worktree]\n",
		testenv.Stub{Name: "claude"})

	r := s.hands("add", "bd-1")

	r.came(t, result{Asked: append(askedToWorkFromScratch("bd-1", s.worktreePath("bd-1"), "bd-1-do-a-thing"),
		defaultSessionOnTicket("bd-1", "Do a thing"))})
	require.DirExists(t, s.worktreePath("bd-1"), "the worktree did not land where the compiled-in directory names")
}

func TestACommandInTheFileReplacesTheDefaultWhole(t *testing.T) {
	// Shorter than the default, whose tail a replacement line by line would leave.
	s := tracking(t, []ticket{doable}, []ticket{doable}, []string{"claude"},
		commandBlock("claude", "{{.Name}}"), testenv.Stub{Name: "claude"})

	r := s.hands("add", "bd-1")

	r.came(t, result{Asked: append(askedToWorkFromScratch("bd-1", s.worktreePath("bd-1"), "bd-1-do-a-thing"), "claude bd-1")})
}
