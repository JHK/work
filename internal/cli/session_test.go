package cli

import (
	"testing"

	"github.com/JHK/work-cli/internal/testenv"
)

func TestACreationIsHandedBackWhereTheAgentIsNotNamed(t *testing.T) {
	s := tracking(t, []ticket{doable}, []ticket{doable}, nil, "", testenv.Stub{Name: "claude"})
	path := s.worktreePath("bd-1")

	r := s.run("add", "bd-1")

	r.came(t, result{Answered: path, Asked: askedToWorkFromScratch("bd-1", path, "bd-1-do-a-thing")})
}

func TestACreationNothingAnsweredForIsHandedBack(t *testing.T) {
	s := repository(t, testenv.Stub{Name: "claude"})
	s.writeSettings(integrationsOn("claude"))
	s.makeEverySortOfChange()

	r := s.run("carry", "fresh")

	r.came(t, result{Answered: s.worktreePath("fresh")})
}

func TestSwitchIsHandedBackThoughTheAgentIsNamed(t *testing.T) {
	s := repository(t, testenv.Stub{Name: "claude"})
	s.writeSettings(integrationsOn("claude"))
	path := s.addWorktree("scratch")

	r := s.run("switch", "scratch")

	r.came(t, result{Answered: path})
}

func TestGoOpensASessionOnlyOnTheWorktreeItCreated(t *testing.T) {
	s := tracking(t, []ticket{doable}, []ticket{doable}, []string{"claude"}, "", testenv.Stub{Name: "claude"})
	path := s.worktreePath("bd-1")

	made := s.hands("go", "bd-1")

	made.came(t, result{Asked: append(askedToWorkFromScratch("bd-1", path, "bd-1-do-a-thing"),
		defaultSessionOnTicket("bd-1", "Do a thing"))})

	again := s.run("go", "bd-1")

	again.came(t, result{Answered: path, Asked: []string{askedForEveryTicket}})
}

func TestCarryOpensOnASessionTheCommandRendersFor(t *testing.T) {
	s := repository(t, testenv.Stub{Name: "claude"})
	s.writeSettings(integrationsOn("claude") + commandBlock("claude", "--name={{.Name}}"))
	s.makeEverySortOfChange()

	r := s.hands("carry", "carried")

	r.came(t, result{Asked: []string{"claude --name=carried"}})
}

func TestATicketsLabelsChooseThePromptItsSessionOpensOn(t *testing.T) {
	tests := []struct {
		name   string
		labels []string
		prompt string
	}{
		{"a map", []string{"wayfinder:map"}, " '/wayfinder bd-1'"},
		{"a map ready for an agent", []string{"ready-for-agent", "wayfinder:map"}, " '/wayfinder bd-1'"},
		{"ready for a human", []string{"ready-for-human"}, ""},
		{"no label", nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bead := with(doable, func(b *ticket) { b.Labels = tt.labels })
			s := tracking(t, []ticket{bead}, []ticket{bead}, []string{"claude"}, "", testenv.Stub{Name: "claude"})

			r := s.hands("add", "bd-1")

			r.came(t, result{Asked: append(askedToWorkFromScratch("bd-1", s.worktreePath("bd-1"), "bd-1-do-a-thing"),
				"claude --permission-mode=auto '--name=bd-1: Do a thing'"+tt.prompt)})
		})
	}
}
