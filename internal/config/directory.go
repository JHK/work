package config

import (
	"errors"
	"fmt"

	"github.com/JHK/work-cli/internal/worktree"
)

type Worktree struct {
	Directory Directory
}

const defaultDirectory = "{{.Repo}}/.worktrees"

var defaultWorktree = Worktree{Directory: mustBeValidDefault("directory", defaultDirectory, parseDirectory, (*Directory).validate)}

func (w Worktree) Dir(repo worktree.Repo) string {
	return w.directoryOrDefault().renderOrEmpty(repoValues(string(repo)))
}

func (w Worktree) validate() error { return w.directoryOrDefault().validate() }

func (w Worktree) directoryOrDefault() Directory { return w.Directory.or(defaultWorktree.Directory) }

type Directory struct{ tmpl }

func repoValues(repo string) map[string]any { return map[string]any{"Repo": repo} }

func (d *Directory) UnmarshalTOML(v any) error {
	text, ok := v.(string)
	if !ok {
		return errors.New("is not text")
	}
	parsed, err := parseDirectory(text)
	*d = parsed
	return err
}

func parseDirectory(text string) (Directory, error) {
	t, err := parseTmpl("directory", text, nil)
	return Directory{tmpl: t}, err
}

func (d Directory) or(def Directory) Directory {
	if d.t == nil {
		return def
	}
	return d
}

func (d Directory) validate() error {
	if _, err := d.execute(repoValues("repo")); err != nil {
		return fmt.Errorf("%w; the value here is {{.Repo}}", err)
	}
	return nil
}
