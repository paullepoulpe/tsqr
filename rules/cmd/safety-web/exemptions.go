package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// exemptions maps a rule name to gitignore-style path globs that suppress it.
// Globs resolve relative to the exemption file's directory.
type exemptions struct {
	baseDir string
	byRule  map[string][]*regexp.Regexp
	raw     map[string][]string
}

func loadExemptions(path string) (*exemptions, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var raw map[string][]string
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	ex := &exemptions{
		baseDir: filepath.Dir(abs),
		byRule:  map[string][]*regexp.Regexp{},
		raw:     raw,
	}
	for rule, globs := range raw {
		for _, g := range globs {
			ex.byRule[rule] = append(ex.byRule[rule], globToRegexp(g))
		}
	}
	return ex, nil
}

// suppressed reports whether a finding for rule at file is exempted.
func (e *exemptions) suppressed(rule, file string) bool {
	pats := e.byRule[rule]
	if len(pats) == 0 {
		return false
	}
	rel, err := filepath.Rel(e.baseDir, file)
	if err != nil {
		rel = file
	}
	rel = filepath.ToSlash(rel)
	for _, p := range pats {
		if p.MatchString(rel) {
			return true
		}
	}
	return false
}

// unknownRules returns exemption keys that aren't real rule names.
func (e *exemptions) unknownRules(valid map[string]bool) []string {
	var bad []string
	for rule := range e.raw {
		if !valid[rule] {
			bad = append(bad, rule)
		}
	}
	return bad
}

// globToRegexp converts a gitignore-style glob to an anchored regexp.
// Supports ** (any path segments), * (within a segment), ? (one non-slash).
func globToRegexp(glob string) *regexp.Regexp {
	glob = filepath.ToSlash(glob)
	var b strings.Builder
	b.WriteString("^")
	for i := 0; i < len(glob); i++ {
		c := glob[i]
		switch c {
		case '*':
			if i+1 < len(glob) && glob[i+1] == '*' {
				i++
				// "**/" matches zero or more leading segments.
				if i+1 < len(glob) && glob[i+1] == '/' {
					i++
					b.WriteString("(?:.*/)?")
				} else {
					b.WriteString(".*")
				}
			} else {
				b.WriteString("[^/]*")
			}
		case '?':
			b.WriteString("[^/]")
		case '.', '+', '(', ')', '|', '^', '$', '{', '}', '[', ']', '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteString("$")
	re, err := regexp.Compile(b.String())
	if err != nil {
		// Fall back to a never-matching pattern on bad input.
		return regexp.MustCompile(`\A\z\B`)
	}
	return re
}
