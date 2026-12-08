package config

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"text/template"

	"github.com/JHK/work-cli/internal/worktree"
)

// Claude is the agent's table: the command it runs, read whether or not the
// integrations list names the agent.
type Claude struct {
	CommandLine Command `toml:"command"`
}

const commandKey = "claude.command"

// Command is the command a fresh worktree opens on.
func (c Claude) Command() Command { return c.CommandLine.or(defaultClaude.CommandLine) }

func (c Claude) validate() error { return c.Command().validate() }

const defaultCommand = `{{if .Subject}}
claude
{{if eq .Source "beads"}}--permission-mode=auto{{end}}
--name={{.Subject}}
{{if eq .Source "beads"}}
{{if has "wayfinder:map" .Labels}}/wayfinder {{.ID}}
{{else if has "ready-for-agent" .Labels}}/implement {{.ID}}{{end}}
{{end}}
{{end}}
`

var defaultClaude = Claude{CommandLine: must("command", defaultCommand, parseCommand, (*Command).validate)}

// Command is a whole command line: one [text/template] rendered over
// [worktree.ValueNames], then read a line at a time.
type Command struct{ tmpl }

var valueNames = worktree.ValueNames()

// A name outside [worktree.ValueNames] fails the render rather than rendering
// empty. Every one of them is supplied, [worktree.Unset] where nothing behind
// the worktree has one.
func knownValues(vals worktree.Values) map[string]any {
	d := make(map[string]any, len(valueNames))
	for _, name := range valueNames {
		v, ok := vals[name]
		if !ok {
			v = worktree.Unset(name)
		}
		d[string(name)] = v
	}
	return d
}

var valueList = "{{." + joined(valueNames, "}}, {{.") + "}}"

func joined[T ~string](names []T, sep string) string {
	out := make([]string, len(names))
	for i, name := range names {
		out[i] = string(name)
	}
	return strings.Join(out, sep)
}

// mark is the shortest any real value is, so a command rendering with it renders
// with anything.
const mark = "x"

// Crossing the sources and the labels in is what reaches an arm naming one,
// which would otherwise render for the first time at the handoff.
func probes() []map[string]any {
	sources := KnownSources()
	labelSets := [][]string{{}, {mark}}
	out := make([]map[string]any, 0, 2*len(labelSets)*len(sources))
	for _, value := range []string{"", mark} {
		for _, labels := range labelSets {
			for _, source := range sources {
				d := everyValue(value)
				d[string(worktree.SourceValue)] = string(source)
				d[string(worktree.LabelsValue)] = labels
				out = append(out, d)
			}
		}
	}
	return out
}

func everyValue(value string) map[string]any {
	d := make(map[string]any, len(valueNames))
	for _, name := range valueNames {
		d[string(name)] = value
	}
	return d
}

// UnmarshalTOML reads the block a settings file writes the command as. validate
// judges the value later.
func (c *Command) UnmarshalTOML(v any) error {
	text, ok := v.(string)
	if !ok {
		return errors.New("is not text")
	}
	parsed, err := parseCommand(text)
	*c = parsed
	return err
}

// commandFuncs are the functions a command may call, named as sprig names them.
var commandFuncs = template.FuncMap{"squote": shellQuote, "has": has}

// has reports whether the list holds the needle.
func has(needle string, list []string) bool { return slices.Contains(list, needle) }

// shellQuote is the value as one word of a POSIX shell. Single quotes hold every
// other character, and a single quote closes them, escapes and reopens.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func parseCommand(text string) (Command, error) {
	t, err := parseTmpl("command", text, commandFuncs)
	return Command{tmpl: t}, err
}

// validate renders the block over every value both set and unset, so one that
// cannot render, or that names no command for any of them, is refused at load.
func (c Command) validate() error {
	namesCommand := false
	for _, d := range probes() {
		out, err := c.execute(d)
		if err != nil {
			return fmt.Errorf("%w; the values here are %s", err, valueList)
		}
		namesCommand = namesCommand || len(arguments(out)) > 0
	}
	if !namesCommand {
		return errors.New("names no command to run")
	}
	return nil
}

// or is the command itself, or def where no file named one.
func (c Command) or(def Command) Command {
	if c.t == nil {
		return def
	}
	return c
}

// Render is the block rendered over a worktree's values and cut into argv, empty
// where the block rendered nothing.
func (c Command) Render(vals worktree.Values) ([]string, error) {
	out, err := c.execute(knownValues(vals))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", commandKey, err)
	}
	return arguments(out), nil
}

// arguments are the non-blank lines of a rendered block, one each, trimmed.
func arguments(rendered string) []string {
	var argv []string
	for line := range strings.SplitSeq(rendered, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			argv = append(argv, line)
		}
	}
	return argv
}
