package config

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"text/template"

	"github.com/JHK/work-cli/internal/worktree"
)

type Claude struct {
	CommandLine Command `toml:"command"`
}

const commandKey = "claude.command"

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

var defaultClaude = Claude{CommandLine: mustBeValidDefault("command", defaultCommand, parseCommand, (*Command).validate)}

type Command struct{ tmpl }

var valueNames = worktree.ValueNames()

func everyValueOrUnset(vals worktree.Values) map[string]any {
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

const shortestNonEmptyValue = "x"

func sampleValuesOfEverySource() []map[string]any {
	sources := KnownSources()
	labelSets := [][]string{{}, {shortestNonEmptyValue}}
	out := make([]map[string]any, 0, 2*len(labelSets)*len(sources))
	for _, value := range []string{"", shortestNonEmptyValue} {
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

func (c *Command) UnmarshalTOML(v any) error {
	text, ok := v.(string)
	if !ok {
		return errors.New("is not text")
	}
	parsed, err := parseCommand(text)
	*c = parsed
	return err
}

// Named as sprig names them.
var commandFuncs = template.FuncMap{"squote": posixQuote, "has": has}

func has(needle string, list []string) bool { return slices.Contains(list, needle) }

// Nothing escapes inside a POSIX shell's single quotes, so a quote closes them,
// escapes itself and reopens them.
func posixQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func parseCommand(text string) (Command, error) {
	t, err := parseTmpl("command", text, commandFuncs)
	return Command{tmpl: t}, err
}

func (c Command) validate() error {
	namesCommand := false
	for _, d := range sampleValuesOfEverySource() {
		out, err := c.execute(d)
		if err != nil {
			return fmt.Errorf("%w; the values here are %s", err, valueList)
		}
		namesCommand = namesCommand || len(trimmedNonBlankLines(out)) > 0
	}
	if !namesCommand {
		return errors.New("names no command to run")
	}
	return nil
}

func (c Command) or(def Command) Command {
	if c.t == nil {
		return def
	}
	return c
}

// Render is empty where the block renders nothing.
func (c Command) Render(vals worktree.Values) ([]string, error) {
	out, err := c.execute(everyValueOrUnset(vals))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", commandKey, err)
	}
	return trimmedNonBlankLines(out), nil
}

func trimmedNonBlankLines(rendered string) []string {
	var argv []string
	for line := range strings.SplitSeq(rendered, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			argv = append(argv, line)
		}
	}
	return argv
}
