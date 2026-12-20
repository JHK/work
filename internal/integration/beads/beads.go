package beads

import (
	"slices"
	"strings"

	"github.com/JHK/work-cli/internal/run"
	"github.com/JHK/work-cli/internal/worktree"
)

const binary = "bd"

type bead struct {
	ID     worktree.ID    `json:"id"`
	Title  worktree.Label `json:"title"`
	Status string         `json:"status"`
	Labels []string       `json:"labels"`
	Parent worktree.ID    `json:"parent"`
}

var awaitingTriageLabels = []string{"needs-triage", "needs-info"}

func (b bead) labelAwaitingTriage() string {
	for _, label := range b.Labels {
		if slices.Contains(awaitingTriageLabels, label) {
			return label
		}
	}
	return ""
}

const (
	wayfinderPrefix   = "wayfinder:"
	wayfinderMapLabel = wayfinderPrefix + "map"
)

func (b bead) mapChildLabel() string {
	for _, label := range b.Labels {
		if strings.HasPrefix(label, wayfinderPrefix) && label != wayfinderMapLabel {
			return label
		}
	}
	return ""
}

func listAll(repo worktree.Repo) ([]bead, error) {
	return run.OutputJSON[[]bead](string(repo), binary, "list", "--all", "--limit", "0", "--json")
}

func listReadyToWork(repo worktree.Repo) ([]bead, error) {
	args := []string{"ready", "--limit", "0"}
	for _, label := range awaitingTriageLabels {
		args = append(args, "--exclude-label", label)
	}
	list, err := run.OutputJSON[[]bead](string(repo), binary, append(args, "--json")...)
	// bd excludes exact labels only, and a map's child carries one of many.
	return slices.DeleteFunc(list, func(b bead) bool { return b.mapChildLabel() != "" }), err
}
