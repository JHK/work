// Package beads is the bd issue tracker: it turns the tickets bd knows into
// places to work and claims the ticket a worktree was made for.
package beads

import (
	"slices"
	"strings"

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
	Parent worktree.ID    `json:"parent"`
}

// awaitingTriage are the labels a bead carries until it is triaged.
var awaitingTriage = []string{"needs-triage", "needs-info"}

// triageLabel is the first label the bead still waits on triage under, empty
// where it carries none.
func (b bead) triageLabel() string {
	for _, label := range b.Labels {
		if slices.Contains(awaitingTriage, label) {
			return label
		}
	}
	return ""
}

// mapLabel marks a wayfinder map. Every other label under wayfinderPrefix marks
// a bead worked through its map.
const (
	wayfinderPrefix = "wayfinder:"
	mapLabel        = wayfinderPrefix + "map"
)

// mapChildLabel is the first label marking the bead as worked through its map,
// empty where it carries none.
func (b bead) mapChildLabel() string {
	for _, label := range b.Labels {
		if strings.HasPrefix(label, wayfinderPrefix) && label != mapLabel {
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

// ready lists every bead whose dependencies are satisfied, that waits on no
// triage and that is not worked through a map.
func ready(repo worktree.Repo) ([]bead, error) {
	args := []string{"ready", "--limit", "0"}
	for _, label := range awaitingTriage {
		args = append(args, "--exclude-label", label)
	}
	list, err := run.JSON[[]bead](string(repo), binary, append(args, "--json")...)
	// bd excludes exact labels only, and a map's child carries one of many.
	return slices.DeleteFunc(list, func(b bead) bool { return b.mapChildLabel() != "" }), err
}
