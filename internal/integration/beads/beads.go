// Package beads is the bd issue tracker: it turns the tickets bd knows into
// places to work and claims the ticket a worktree was made for.
package beads

import (
	"slices"

	"github.com/JHK/work-cli/internal/run"
	"github.com/JHK/work-cli/internal/worktree"
)

// binary is the CLI this integration goes through.
const binary = "bd"

// bead carries the fields work needs to name a worktree and judge whether the
// ticket can be worked. bd reports far more; the rest is the tracker's business.
type bead struct {
	ID     worktree.ID    `json:"id"`
	Title  worktree.Label `json:"title"`
	Status string         `json:"status"`
	Labels []string       `json:"labels"`
}

// awaitingTriage are the labels a bead carries until it is triaged, as Matt
// Pocock's skills spell them by default.
var awaitingTriage = []string{"needs-triage", "needs-info"}

// awaiting is the first label the bead still waits on triage under, empty where
// it carries none.
func (b bead) awaiting() string {
	for _, label := range b.Labels {
		if slices.Contains(awaitingTriage, label) {
			return label
		}
	}
	return ""
}

// all lists every bead the tracker knows, closed ones included: a worktree
// outlives the status of the ticket it was opened for.
func all(repo worktree.Repo) ([]bead, error) {
	return run.JSON[[]bead](string(repo), binary, "list", "--all", "--limit", "0", "--json")
}

// ready lists every bead whose dependencies are satisfied and that waits on no
// triage.
func ready(repo worktree.Repo) ([]bead, error) {
	args := []string{"ready", "--limit", "0"}
	for _, label := range awaitingTriage {
		args = append(args, "--exclude-label", label)
	}
	return run.JSON[[]bead](string(repo), binary, append(args, "--json")...)
}
