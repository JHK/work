package cli

import (
	"regexp"
	"strings"
	"testing"

	"github.com/JHK/work-cli/internal/testenv"
)

// R2 of docs/rules/command-grammar.md.
func TestWhereEachFlagIsDeclared(t *testing.T) {
	s := repository(t)
	// All of them on, since none may bring the command line a flag of its own.
	s.writeSettings(integrationsOn("claude", "beads", "mise", "github"))

	want := map[string][]string{
		"":            {"help", "log-level", "version"},
		"go":          {"help", "log-level"},
		"switch":      {"help", "log-level"},
		"add":         {"help", "log-level"},
		"carry":       {"help", "log-level"},
		"remove":      {"force", "help", "log-level"},
		"move":        {"help", "log-level"},
		"list":        {"help", "log-level"},
		"init":        {"help", "log-level"},
		"config":      {"help", "log-level"},
		"config dump": {"help", "log-level"},
		"config edit": {"help", "log-level"},
	}
	got := map[string][]string{}
	for where := range want {
		got[where] = s.flagsInHelpOf(strings.Fields(where)...)
	}

	testenv.Equal(t, want, got, "a command offers other flags than R2 leaves it")
}

var flagLine = regexp.MustCompile(`(?m)^\s+(?:-\w, )?--([\w-]+)`)

func (s *session) flagsInHelpOf(args ...string) []string {
	s.t.Helper()
	r := s.run(append(args, "--help")...)
	r.came(s.t, result{}, ignoring("Out"))
	var flags []string
	for _, m := range flagLine.FindAllStringSubmatch(r.Out, -1) {
		flags = append(flags, m[1])
	}
	return flags
}

// R2 of docs/rules/command-grammar.md.
func TestCommandRejects(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"two identifiers", []string{"bd-1", "bd-2"}},
		{"two identifiers on go", []string{"go", "bd-1", "bd-2"}},
		{"a verb's flag on go", []string{"go", "bd-1", "--force"}},
		{"two identifiers on switch", []string{"switch", "bd-1", "bd-2"}},
		{"a verb's flag on switch", []string{"switch", "bd-1", "--force"}},
		{"adding two worktrees at once", []string{"add", "scratch", "other"}},
		{"carrying two worktrees at once", []string{"carry", "scratch", "other"}},
		{"another verb's flag on carry", []string{"carry", "scratch", "--force"}},
		{"a root flag on remove", []string{"remove", "scratch", "--version"}},
		{"removing two worktrees at once", []string{"remove", "scratch", "other"}},
		{"a name, a destination and a third word", []string{"move", "scratch", "settled", "over"}},
		{"a root flag on move", []string{"move", "scratch", "--version"}},
		{"another verb's flag on move", []string{"move", "scratch", "--force"}},
		{"list with a name", []string{"list", "scratch"}},
		{"a root flag on list", []string{"list", "--version"}},
		{"unknown flag", []string{"bd-1", "--turbo"}},
		{"the level with no value", []string{"--log-level"}},
		{"a verb where the level's value goes", []string{"--log-level", "list"}},
		{"config with a sub-verb it does not carry", []string{"config", "bogus"}},
		{"config dump with an argument", []string{"config", "dump", "extra"}},
		{"a verb's flag on config dump", []string{"config", "dump", "--force"}},
		{"config edit with an argument", []string{"config", "edit", "extra"}},
		{"a verb's flag on config edit", []string{"config", "edit", "--force"}},
		{"init without a shell", []string{"init"}},
		{"init with a shell work does not print", []string{"init", "tcsh"}},
		{"init with two shells", []string{"init", "bash", "fish"}},
	}
	s := repository(t)
	s.writeSettings(integrationsOn("claude", "beads"))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := s.run(tt.args...)

			r.came(t, result{Code: 1}, ignoringWhatWasSaid)
		})
	}
}
