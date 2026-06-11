package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"sync"

	"github.com/paullepoulpe/tsqr"
	"github.com/paullepoulpe/tsqr/runner"
)

// aggregator collects file results for end-of-run formatting.
type aggregator struct {
	mu      sync.Mutex
	results []*runner.FileResult
}

func (a *aggregator) OnFileResult(r *runner.FileResult) {
	a.mu.Lock()
	defer a.mu.Unlock()
	cp := *r
	a.results = append(a.results, &cp)
}

// collect flattens diagnostics, applies exemptions and the low-confidence
// filter, and returns them sorted by file/position.
func (a *aggregator) collect(ex *exemptions, ignoreLow bool) []tsqr.Diagnostic {
	var out []tsqr.Diagnostic
	for _, r := range a.results {
		for _, d := range r.Diagnostics {
			if ignoreLow && d.LowConfidence {
				continue
			}
			if ex != nil && ex.suppressed(d.Rule, d.File) {
				continue
			}
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].File != out[j].File {
			return out[i].File < out[j].File
		}
		return out[i].Pos < out[j].Pos
	})
	return out
}

// sourceCache reads and memoizes file contents for rendering.
type sourceCache struct {
	m map[string]string
}

func (c *sourceCache) get(file string) string {
	if c.m == nil {
		c.m = map[string]string{}
	}
	if s, ok := c.m[file]; ok {
		return s
	}
	b, _ := os.ReadFile(file)
	c.m[file] = string(b)
	return string(b)
}

func lineCol(src string, pos int) (int, int) {
	line, col := 1, 1
	for i := 0; i < pos && i < len(src); i++ {
		if src[i] == '\n' {
			line++
			col = 1
		} else {
			col++
		}
	}
	return line, col
}

func writeText(w io.Writer, diags []tsqr.Diagnostic) {
	cache := &sourceCache{}
	for _, d := range diags {
		src := cache.get(d.File)
		fmt.Fprintln(w, d.Format(src))
		fmt.Fprintln(w)
	}
}

type jsonDiag struct {
	File          string `json:"file"`
	Line          int    `json:"line"`
	Column        int    `json:"column"`
	Rule          string `json:"rule"`
	Severity      string `json:"severity"`
	Message       string `json:"message"`
	LowConfidence bool   `json:"lowConfidence"`
}

func toJSONDiags(diags []tsqr.Diagnostic) []jsonDiag {
	cache := &sourceCache{}
	out := make([]jsonDiag, 0, len(diags))
	for _, d := range diags {
		line, col := lineCol(cache.get(d.File), d.Pos)
		out = append(out, jsonDiag{
			File: d.File, Line: line, Column: col, Rule: d.Rule,
			Severity: d.Severity(), Message: d.Message, LowConfidence: d.LowConfidence,
		})
	}
	return out
}

func writeJSON(w io.Writer, diags []tsqr.Diagnostic) {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(map[string]any{
		"version":     version,
		"diagnostics": toJSONDiags(diags),
	})
}

// writeSARIF emits a minimal SARIF v2.1.0 log.
func writeSARIF(w io.Writer, diags []tsqr.Diagnostic) {
	cache := &sourceCache{}
	type region struct {
		StartLine   int `json:"startLine"`
		StartColumn int `json:"startColumn"`
	}
	type result struct {
		RuleID  string `json:"ruleId"`
		Level   string `json:"level"`
		Message struct {
			Text string `json:"text"`
		} `json:"message"`
		Locations []any `json:"locations"`
	}
	var results []result
	for _, d := range diags {
		line, col := lineCol(cache.get(d.File), d.Pos)
		var r result
		r.RuleID = d.Rule
		r.Level = sarifLevel(d)
		r.Message.Text = d.Message
		r.Locations = []any{map[string]any{
			"physicalLocation": map[string]any{
				"artifactLocation": map[string]any{"uri": d.File},
				"region":           region{StartLine: line, StartColumn: col},
			},
		}}
		results = append(results, r)
	}
	log := map[string]any{
		"version": "2.1.0",
		"$schema": "https://json.schemastore.org/sarif-2.1.0.json",
		"runs": []any{map[string]any{
			"tool": map[string]any{
				"driver": map[string]any{"name": "safety-web", "version": version},
			},
			"results": results,
		}},
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(log)
}

func sarifLevel(d tsqr.Diagnostic) string {
	if d.LowConfidence {
		return "warning"
	}
	return "error"
}

// applyFixes writes canonical fixes to disk and reports a summary.
func applyFixes(col *aggregator, opts checkOptions, diags []tsqr.Diagnostic) int {
	applied := 0
	for _, r := range col.results {
		if len(r.Edits) == 0 {
			continue
		}
		content, err := os.ReadFile(r.File)
		if err != nil {
			fmt.Fprintf(os.Stderr, "reading %s: %v\n", r.File, err)
			continue
		}
		modified := runner.ApplyEdits(string(content), r.Edits)
		if modified == string(content) {
			continue
		}
		if err := os.WriteFile(r.File, []byte(modified), 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "writing %s: %v\n", r.File, err)
			return 1
		}
		applied++
	}
	fmt.Fprintf(os.Stderr, "applied fixes to %d file(s); %d finding(s) remain (use `check` to list)\n", applied, len(diags))
	return 0
}
