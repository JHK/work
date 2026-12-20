package cli

import (
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func dispatch(root *cobra.Command, args []string) []string {
	if rootOwns(root, args) {
		return args
	}
	return append([]string{"go"}, args...)
}

func rootOwns(root *cobra.Command, args []string) bool {
	rest := pastRootFlags(root, args)
	if len(rest) == 0 {
		return false
	}
	word := rest[0]
	if strings.HasPrefix(word, "-") {
		return flagSpelledAs(root.LocalNonPersistentFlags(), word) != nil
	}
	// Cobra adds its completion command only as it runs, so Find would miss it.
	if word == cobra.ShellCompRequestCmd || word == cobra.ShellCompNoDescRequestCmd {
		return true
	}
	// Find reads a flag's value off the words after it, so it is given the one word.
	found, _, _ := root.Find(rest[:1])
	return found != root
}

func pastRootFlags(root *cobra.Command, args []string) []string {
	// R2 of docs/rules/command-grammar.md: no flag handed down has a shorthand.
	for len(args) > 0 {
		handed := flagSpelledAs(root.PersistentFlags(), args[0])
		if handed == nil {
			break
		}
		takesNextWord := !strings.Contains(args[0], "=") && handed.NoOptDefVal == ""
		args = args[1:]
		if takesNextWord && len(args) > 0 {
			args = args[1:]
		}
	}
	return args
}

func flagSpelledAs(set *pflag.FlagSet, word string) *pflag.Flag {
	name, _, _ := strings.Cut(strings.TrimLeft(word, "-"), "=")
	if strings.HasPrefix(word, "--") {
		return set.Lookup(name)
	}
	if len(name) != 1 {
		return nil
	}
	return set.ShorthandLookup(name)
}
