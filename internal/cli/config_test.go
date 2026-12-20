package cli

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestConfigWithoutASubVerb(t *testing.T) {
	s := repository(t)

	r := s.run("config")

	r.came(t, result{}, ignoring("Out"))
	for _, verb := range []string{"dump", "edit"} {
		require.Contains(t, r.Out, verb, "work config did not name the sub-verbs")
	}
}
