package config

import (
	"fmt"
	"iter"
	"strings"
	"unicode"

	"github.com/BurntSushi/toml"
)

// Dump prints what [Load] reads back.
func (c Config) Dump() string {
	var b strings.Builder
	table := ""
	for _, k := range c.keys() {
		name, leaf, inTable := strings.Cut(k.name, ".")
		if !inTable {
			name, leaf = "", name
		}
		if name != table {
			if b.Len() > 0 {
				b.WriteString("\n")
			}
			if name != "" {
				fmt.Fprintf(&b, "[%s]\n", name)
			}
			table = name
		}
		fmt.Fprintf(&b, "%s = %s\n", leaf, spelledInTOML(k.value))
	}
	return b.String()
}

type key struct {
	name  string
	value any
}

func (c Config) keys() []key {
	// TOML reads a key with no table only above the first table's header.
	return []key{
		{integrationsKey, c.Integrations},
		{dirKey, c.Worktree.directoryOrDefault().text},
		{beadsBranchKey, c.Beads.patternOrDefault().tmpl.text},
		{commandKey, multilineLiteral(c.Claude.Command().text)},
	}
}

type multilineLiteral string

func spelledInTOML(v any) string {
	if b, ok := v.(multilineLiteral); ok {
		if s := string(b); fitsLiteral(s) {
			// TOML drops the newline after the opening quotes, so the text reads back as written.
			return "'''\n" + s + "'''"
		}
		v = string(b)
	}
	out, err := toml.Marshal(v)
	if err != nil {
		panic(fmt.Sprintf("config: dumping %v: %v", v, err))
	}
	return string(out)
}

// TOML escapes nothing inside a literal string.
func fitsLiteral(s string) bool {
	return !strings.Contains(s, "'''") &&
		!strings.ContainsFunc(s, func(r rune) bool { return r != '\t' && r != '\n' && unicode.IsControl(r) })
}

func (c Config) Settings() iter.Seq2[string, any] {
	return func(yield func(string, any) bool) {
		for _, k := range c.keys() {
			if !yield(k.name, k.value) {
				return
			}
		}
	}
}
