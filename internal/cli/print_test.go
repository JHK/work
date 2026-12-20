package cli

import (
	"errors"
	"testing"
)

type closedPipe struct{}

func (closedPipe) Write([]byte) (int, error) { return 0, errors.New("refused") }

func TestARefusedWriteFailsTheVerb(t *testing.T) {
	for _, args := range [][]string{{"move", "scratch", "settled"}, {"remove", "scratch"}} {
		t.Run(args[0], func(t *testing.T) {
			s := repository(t)
			s.addWorktree("scratch")

			r := s.runPrintingTo(closedPipe{}, args...)

			r.refused(t, "refused")
		})
	}
}
