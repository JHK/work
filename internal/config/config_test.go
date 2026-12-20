package config

import (
	"reflect"
	"strings"
	"testing"

	"github.com/JHK/work-cli/internal/testenv"
	"github.com/JHK/work-cli/internal/worktree"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) { testenv.Main(m) }

func keyInTOML(f reflect.StructField) string {
	if tag, ok := f.Tag.Lookup("toml"); ok {
		return tag
	}
	return strings.ToLower(f.Name)
}

// No command lists the settings the tables declare.
func TestEveryDeclaredSettingIsDumped(t *testing.T) {
	var want []string
	for table := range reflect.TypeFor[Config]().Fields() {
		standsInNoTable := table.Type.Kind() != reflect.Struct
		if standsInNoTable {
			want = append(want, keyInTOML(table))
			continue
		}
		for field := range table.Type.Fields() {
			want = append(want, strings.ToLower(table.Name)+"."+keyInTOML(field))
		}
	}

	var got []string
	for _, k := range Default().keys() {
		got = append(got, k.name)
	}
	testenv.Equal(t, want, got, "the dump and the tables name different settings")
}

// No command reaches a Config that Load did not make.
func TestTheZeroConfigNamesWhatWorkNeeds(t *testing.T) {
	var c Config

	require.Equal(t, "/repo/.worktrees", c.Worktree.Dir("/repo"), "the zero Config names no worktree directory")
	require.Equal(t, "bd-42", c.Beads.Branch("bd-42", ""), "the zero Config names no ticket branch")

	got, err := c.Claude.Command().Render(worktree.Values{
		worktree.SourceValue:  "github",
		worktree.IDValue:      "7",
		worktree.NameValue:    "pr-7",
		worktree.DirValue:     "/wt",
		worktree.SubjectValue: "PR #7",
	})
	require.NoError(t, err)
	testenv.Equal(t, []string{"claude", "--name=PR #7"}, got, "the zero Config names no command")
}
