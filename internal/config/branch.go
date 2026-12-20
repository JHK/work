package config

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

type Beads struct {
	BranchPattern Pattern `toml:"branch"`
}

func (b Beads) Branch(id, slug string) string {
	return b.patternOrDefault().tmpl.renderOrEmpty(ticketValues(id, slug))
}

func (b Beads) Owns(id, branch string) bool {
	return b.patternOrDefault().owns(id, branch)
}

func (b Beads) patternOrDefault() Pattern { return b.BranchPattern.or(defaultBeads.BranchPattern) }

type Pattern struct {
	tmpl               tmpl
	regexpAroundIDMark string
}

func ticketValues(id, slug string) map[string]any { return map[string]any{"ID": id, "Slug": slug} }

// git allows neither in a branch name, and [regexp.QuoteMeta] leaves both alone.
const (
	idMark  = "\x00"
	anyMark = "\x01"
)

func (p *Pattern) UnmarshalText(text []byte) error {
	q, err := parsePattern(string(text))
	*p = q
	return err
}

func parsePattern(text string) (Pattern, error) {
	if strings.ContainsAny(text, idMark+anyMark) {
		return Pattern{}, errors.New("carries a control byte")
	}
	// No filters: one would change the marks on their way into the matcher.
	t, err := parseTmpl("branch", text, nil)
	if err != nil {
		return Pattern{}, err
	}
	return Pattern{tmpl: t}, nil
}

func (p *Pattern) compileMatcher() error {
	alts, err := p.regexpArms()
	if err != nil {
		return err
	}
	p.regexpAroundIDMark = `\A(?:` + strings.Join(alts, "|") + `)\z`
	return nil
}

func (p Pattern) regexpArms() ([]string, error) {
	var alts []string
	withAndWithoutSlug := []string{anyMark, ""}
	for _, slug := range withAndWithoutSlug {
		arm, err := p.tmpl.execute(ticketValues(idMark, slug))
		if err != nil {
			return nil, fmt.Errorf("%w; the values here are {{.ID}} and {{.Slug}}", err)
		}
		if !strings.Contains(arm, idMark) {
			return nil, errors.New("places no {{.ID}}, so no worktree could be found by it")
		}
		if strings.HasPrefix(arm, "-") {
			return nil, errors.New("names a branch opening with a dash, which git reads as a flag")
		}
		if alt := strings.ReplaceAll(regexp.QuoteMeta(arm), anyMark, ".+"); !slices.Contains(alts, alt) {
			alts = append(alts, alt)
		}
	}
	return alts, nil
}

func (p Pattern) or(def Pattern) Pattern {
	if p.tmpl.t == nil {
		return def
	}
	return p
}

func (p Pattern) owns(id, branch string) bool {
	// Spares most branches the regexp.
	if !strings.Contains(branch, id) {
		return false
	}
	re, err := regexp.Compile(strings.ReplaceAll(p.regexpAroundIDMark, idMark, regexp.QuoteMeta(id)))
	return err == nil && re.MatchString(branch)
}
