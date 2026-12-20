package module

import (
	"slices"
	"strings"
	"testing"

	"github.com/JHK/work-cli/internal/testenv"
)

var importableByTheCore = []string{
	testenv.Module + "/internal/config",
	testenv.Module + "/internal/git",
	testenv.Module + "/internal/worktree",
}

// R3 of docs/rules/package-boundaries.md.
func TestCoreReachesNothingElse(t *testing.T) {
	for _, path := range testenv.Listed(t, moduleRoot, "-f", `{{join .Imports "\n"}}`, "./internal/work") {
		if inStandardLibrary(path) || slices.Contains(importableByTheCore, path) {
			continue
		}
		t.Errorf("the core imports %s; it may reach only the standard library and %s",
			path, strings.Join(importableByTheCore, ", "))
	}
}

// R8 of docs/rules/package-boundaries.md.
func TestTheVocabularyReachesNothing(t *testing.T) {
	for _, path := range testenv.Listed(t, moduleRoot, "-f", `{{join .Imports "\n"}}`, "./internal/worktree") {
		if inStandardLibrary(path) {
			continue
		}
		t.Errorf("the vocabulary imports %s; it may reach only the standard library", path)
	}
}

const integrationsPrefix = testenv.Module + "/internal/integration/"

// R4 of docs/rules/package-boundaries.md.
func TestNoIntegrationReachesAnother(t *testing.T) {
	// Listing the tree rather than the module makes go list fail where its path goes stale.
	packageThenItsImportsTestsIncluded := `{{.ImportPath}}{{range .Imports}} {{.}}{{end}}{{range .TestImports}} {{.}}{{end}}{{range .XTestImports}} {{.}}{{end}}`
	for _, line := range testenv.Listed(t, moduleRoot, "-f", packageThenItsImportsTestsIncluded, "./internal/integration/...") {
		paths := strings.Fields(line)
		from := integrationOwning(paths[0])
		if from == "" {
			continue
		}
		for _, imported := range paths[1:] {
			if to := integrationOwning(imported); to != "" && to != from {
				t.Errorf("%s imports %s; an integration reaches no other integration's package", paths[0], imported)
			}
		}
	}
}

func integrationOwning(path string) string {
	rest, ok := strings.CutPrefix(path, integrationsPrefix)
	if !ok {
		return ""
	}
	under, _, _ := strings.Cut(rest, "/")
	return under
}

func inStandardLibrary(path string) bool {
	firstElement, _, _ := strings.Cut(path, "/")
	isDomain := strings.Contains(firstElement, ".")
	return !isDomain
}
