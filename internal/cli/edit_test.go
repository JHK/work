package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/JHK/work-cli/internal/testenv"
	"github.com/stretchr/testify/require"
)

// Spelled out, so no case derives it from the code.
const settingsRelativePath = "work/config.toml"

func editing(t *testing.T, editors ...string) (_ *session, settingsFile string) {
	t.Helper()
	stubs := make([]testenv.Stub, len(editors))
	for i, name := range editors {
		stubs[i] = testenv.Stub{Name: name}
	}
	s := repository(t, stubs...)
	return s, filepath.Join(testenv.SettingsHome(t), settingsRelativePath)
}

func TestConfigEditOpensTheSettingsFile(t *testing.T) {
	s, path := editing(t, "gvim")
	t.Setenv("VISUAL", "gvim")

	r := s.hands("config", "edit")

	r.came(t, result{Asked: []string{"gvim " + path}})
	require.FileExists(t, path, "the settings file was not created")
}

func TestConfigEditReadsTheEditorOutOfTheEnvironment(t *testing.T) {
	tests := []struct {
		name, visual, editor, asked string
	}{
		{"$VISUAL over $EDITOR, and its flags", "emacsclient -nw", "vi", "emacsclient -nw"},
		{"$VISUAL unset, so $EDITOR and its flags", "", "  code   --wait ", "code --wait"},
		{"$VISUAL naming nothing, so $EDITOR", "   ", "vi", "vi"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, path := editing(t, "emacsclient", "code", "vi")
			t.Setenv("VISUAL", tt.visual)
			t.Setenv("EDITOR", tt.editor)

			r := s.hands("config", "edit")

			// The path holds the case's name, its $ included.
			r.came(t, result{Asked: []string{tt.asked + " '" + path + "'"}})
		})
	}
}

func TestConfigEditKeepsAFileThatIsThere(t *testing.T) {
	s := repository(t, testenv.Stub{Name: "gvim"})
	body := directorySetting("trees")
	path := s.writeSettings(body)
	t.Setenv("VISUAL", "gvim")

	r := s.hands("config", "edit")

	r.came(t, result{Asked: []string{"gvim " + path}})
	held, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, body, string(held), "the settings file was written over")
}

func TestConfigEditWithNoEditor(t *testing.T) {
	for _, tt := range []struct{ name, visual, editor string }{
		{"unset", "", ""},
		{"whitespace", "   ", "\t"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, path := editing(t)
			t.Setenv("VISUAL", tt.visual)
			t.Setenv("EDITOR", tt.editor)

			r := s.run("config", "edit")

			r.refused(t, "$EDITOR")
			require.NoDirExists(t, filepath.Dir(path), "the settings directory was created for a verb that refused")
		})
	}
}

func TestConfigEditOpensAFileWorkWillNotRead(t *testing.T) {
	s := repository(t, testenv.Stub{Name: "gvim"})
	path := s.writeSettings("[worktree]\ndirectry = \"oops\"\n")
	t.Setenv("VISUAL", "gvim")

	r := s.hands("config", "edit")

	r.came(t, result{Asked: []string{"gvim " + path}})
}

func TestConfigEditHandsTheTerminalToTheEditorInTheSettingsDirectory(t *testing.T) {
	// -P, because work's own chdir leaves a stale $PWD for a plain pwd to answer from.
	s := repository(t, testenv.Stub{Name: "gvim", Shell: "pwd -P"})
	path := filepath.Join(testenv.SettingsHome(t), settingsRelativePath)
	t.Setenv("VISUAL", "gvim")

	r := s.hands("config", "edit")

	r.came(t, result{Out: withoutSymlinks(t, filepath.Dir(path)) + "\n", Asked: []string{"gvim " + path}})
}
