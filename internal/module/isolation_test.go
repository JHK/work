package module

import (
	"slices"
	"strings"
	"testing"

	"github.com/JHK/work-cli/internal/testenv"
)

const isolatingPackage = testenv.Module + "/internal/testenv"

var packagesReachingTheMachine = []string{
	testenv.Module + "/internal/git",
	testenv.Module + "/internal/config",
	testenv.Module + "/internal/integration/claude",
}

// R6 of docs/rules/test-isolation.md.
func TestEveryTestPackageReachingGitOrTheSettingsIsIsolated(t *testing.T) {
	// go list -test writes a test binary under .Name main, and .Deps is its whole closure.
	for _, line := range testenv.Listed(t, moduleRoot, "-test",
		"-f", `{{if eq .Name "main"}}{{.ImportPath}}{{range .Deps}} {{.}}{{end}}{{end}}`, "./...") {
		linked := strings.Fields(line)
		if len(linked) == 0 || !strings.HasSuffix(linked[0], ".test") || slices.Contains(linked, isolatingPackage) {
			continue
		}
		for _, pkg := range packagesReachingTheMachine {
			if slices.Contains(linked, pkg) {
				t.Errorf("%s reaches %s without pulling in %s; what its tests see is then "+
					"the runner's git config and settings", linked[0], pkg, isolatingPackage)
			}
		}
	}
}
