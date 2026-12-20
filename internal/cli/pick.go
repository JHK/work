package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/JHK/work-cli/internal/git"
	"github.com/JHK/work-cli/internal/run"
	"github.com/JHK/work-cli/internal/work"
	"github.com/JHK/work-cli/internal/worktree"
)

const (
	highlight = "\x1b[1;92m"
	reset     = "\x1b[0m"

	openMark = "⎇"

	prompt = "work> "

	fzfNoMatch     = 1
	fzfInterrupted = 130
)

type listing struct {
	saidWhenEmpty string
	rows          func(work.Env) ([]work.Candidate, []error, error)
}

var (
	workable  = listing{"nothing to work on", work.Env.Candidates}
	enterable = listing{"no worktree to switch to", withoutRefusals(work.Env.Enterable)}
	addable   = listing{"nothing left to add", work.Env.Addable}
	removable = listing{"no worktree to remove", withoutRefusals(work.Env.Removable)}
	movable   = listing{"no worktree to move", withoutRefusals(work.Env.Removable)}
)

func withoutRefusals(list func(work.Env) ([]work.Candidate, error)) func(work.Env) ([]work.Candidate, []error, error) {
	return func(env work.Env) ([]work.Candidate, []error, error) {
		rows, err := list(env)
		return rows, nil, err
	}
}

func resolveOrPick(env work.Env, l listing, target string, resolve func(worktree.ID) (work.Candidate, error)) (work.Candidate, error) {
	if target != "" {
		return resolve(worktree.ID(target))
	}
	rows, _, err := l.rows(env)
	return pickOrRefuse(env, l.saidWhenEmpty, rows, err)
}

func pickOrRefuse(env work.Env, saidWhenEmpty string, candidates []work.Candidate, err error) (work.Candidate, error) {
	if err != nil {
		return work.Candidate{}, err
	}
	if len(candidates) == 0 {
		return work.Candidate{}, errors.New(saidWhenEmpty)
	}
	i, err := chooseIndex(labels(env.Repo, candidates))
	if err != nil {
		return work.Candidate{}, err
	}
	return candidates[i], nil
}

func chooseIndex(rows []string) (int, error) {
	keyedByIndex := make([]string, len(rows))
	for i, r := range rows {
		keyedByIndex[i] = fmt.Sprintf("%d\t%s", i, r)
	}

	out, err := runFzf(strings.Join(keyedByIndex, "\n")+"\n",
		"--ansi", "--delimiter", "\t", "--with-nth", "2..")
	if err != nil {
		return 0, err
	}
	field, _, _ := strings.Cut(strings.TrimSpace(out), "\t")
	i, err := strconv.Atoi(field)
	if err != nil || i < 0 || i >= len(rows) {
		return 0, errCancelled
	}
	return i, nil
}

func runFzf(stdin string, args ...string) (string, error) {
	fzf := run.Command("", "fzf", append([]string{"--height", "40%", "--reverse", "--prompt", prompt}, args...)...)
	fzf.Stdin = strings.NewReader(stdin)
	fzf.Stderr = os.Stderr
	out, err := fzf.Output()
	if err == nil {
		return string(out), nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && (exit.ExitCode() == fzfNoMatch || exit.ExitCode() == fzfInterrupted) {
		return string(out), errCancelled
	}
	return string(out), fmt.Errorf("fzf: %w", err)
}

func askWithAnswerTypedIn(preset string) (string, error) {
	// With no rows to match, fzf exits as if cancelled even where it prints an answer.
	out, err := runFzf("", "--print-query", "--query", preset)
	if err != nil && !errors.Is(err, errCancelled) {
		return "", err
	}
	answer, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	if answer == "" {
		return "", errCancelled
	}
	return answer, nil
}

func whereabouts(repo worktree.Repo, c work.Candidate) string {
	if c.Main {
		return "(main worktree)"
	}
	if c.Path() == "" {
		return ""
	}
	where := readablePath(repo, c.Path())
	if rest, endsWithName := strings.CutSuffix(where, string(filepath.Separator)+string(c.Name)); endsWithName {
		where = rest + string(filepath.Separator)
	}
	return "(" + where + ")"
}

func readablePath(repo worktree.Repo, path worktree.Path) string {
	if rel, ok := git.RelativeTo(path, worktree.Path(repo)); ok {
		return filepath.Join(filepath.Base(string(repo)), rel)
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if rel, ok := git.RelativeTo(path, worktree.Path(home)); ok {
			return filepath.Join("~", rel)
		}
	}
	return string(path)
}

type columnWidths struct{ name, where int }

func labels(repo worktree.Repo, candidates []work.Candidate) []string {
	var width columnWidths
	where := make([]string, len(candidates))
	for i, c := range candidates {
		where[i] = whereabouts(repo, c)
		somethingFollowsTheName := where[i] != "" || c.Label != ""
		if somethingFollowsTheName {
			width.name = max(width.name, utf8.RuneCountInString(string(c.Name)))
		}
		if c.Label != "" {
			width.where = max(width.where, utf8.RuneCountInString(where[i]))
		}
	}
	out := make([]string, len(candidates))
	for i, c := range candidates {
		out[i] = label(c, where[i], width)
	}
	return out
}

func label(c work.Candidate, where string, width columnWidths) string {
	mark := " "
	if c.HasWorktree {
		mark = openMark
	}

	row := mark + " " + c.Icon + " " + padded(string(c.Name), width.name) + "  " + padded(where, width.where)
	tail := ""
	if about := string(c.Label); about != "" {
		tail = "  ·  " + about
	} else {
		row = strings.TrimRight(row, " ")
	}
	if c.HasWorktree {
		row = highlight + row + reset
	}
	return row + tail
}

func padded(text string, width int) string {
	return text + strings.Repeat(" ", max(0, width-utf8.RuneCountInString(text)))
}
