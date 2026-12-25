// Package console is the file handling and output shared by the binaries.
package console

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/ast/host"
	q "github.com/paullepoulpe/tsqr"
)

type result struct {
	File  string `json:"file"`
	Error string `json:"error,omitempty"`
	q.Result
	bytes   int
	source  string
	written bool
}

type options struct {
	project     string
	typed       bool
	fix         bool
	suggestions bool
	jobs        int
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}

// Run parses flags, then scans with the engine. It exits with 1 when there
// are findings and 2 when any file could not be processed.
func Run(engine func(typed bool) (*q.Engine, error)) {
	var o options
	flag.StringVar(&o.project, "project", "", "type check with this tsconfig and scan its files")
	flag.BoolVar(&o.typed, "typed", false, "type check the given paths with browser defaults")
	flag.BoolVar(&o.fix, "fix", false, "write automatic fixes")
	flag.BoolVar(&o.suggestions, "accept-suggestions", false, "with -fix, also apply suggestions that need review")
	flag.IntVar(&o.jobs, "jobs", runtime.NumCPU(), "parallel files, or checkers in a typed run")
	asJSON := flag.Bool("json", false, "print one JSON object per file")
	stats := flag.Bool("stats", false, "print totals and phase times to stderr")
	flag.Parse()
	if o.jobs < 1 {
		check(errors.New("jobs must be positive"))
	}
	if o.project != "" && flag.NArg() > 0 {
		check(errors.New("use either -project or paths"))
	}
	runtime.GOMAXPROCS(o.jobs)
	e, err := engine(o.typed || o.project != "")
	check(err)

	start := time.Now()
	var files []string
	var program *host.Program
	if o.project == "" {
		files = walk(flag.Args())
	}
	if o.typed || o.project != "" {
		program, err = host.Open(o.project, files, o.jobs)
		check(err)
		if o.project != "" {
			files = host.SourceFiles(program)
			slices.Sort(files)
		}
	}
	if len(files) == 0 {
		check(errors.New("provide JS/TS files or directories"))
	}
	loaded := time.Now()
	results := scan(e, program, files, o)
	scanned := time.Now()

	out := bufio.NewWriter(os.Stdout)
	encoder := json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	var bytes, skipped, failed, written int
	var count tally
	for i := range results {
		r := &results[i]
		bytes += r.bytes
		count.add(r.Findings)
		skipped += r.Skipped
		if r.Error != "" {
			failed++
		}
		if r.written {
			written++
		}
		if *asJSON {
			check(encoder.Encode(r))
		} else {
			print(out, r)
		}
	}
	if !*asJSON {
		fmt.Fprintf(out, "Findings: %d (automatic: %d, suggested: %d, manual: %d)\n", count.findings, count.automatic, count.suggested, count.manual)
		if count.withheld > 0 {
			fmt.Fprintf(out, "Rewrites withheld: %d\n", count.withheld)
		}
		if skipped > 0 {
			fmt.Fprintf(out, "Skipped for lack of type information: %d\n", skipped)
		}
		if o.fix {
			fmt.Fprintf(out, "Files changed: %d\n", written)
		}
	}
	check(out.Flush())
	if *stats {
		fmt.Fprintf(os.Stderr, "files=%d bytes=%d findings=%d automatic=%d suggested=%d manual=%d withheld=%d skipped=%d failed=%d load_ms=%.1f scan_ms=%.1f\n", len(results), bytes,
			count.findings, count.automatic, count.suggested, count.manual, count.withheld, skipped, failed,
			float64(loaded.Sub(start).Microseconds())/1000, float64(scanned.Sub(loaded).Microseconds())/1000)
	}
	if failed > 0 {
		os.Exit(2)
	}
	if count.findings > 0 {
		os.Exit(1)
	}
}

// A tally sorts findings by what can be done about them. Withheld ones also
// count as manual.
type tally struct{ findings, automatic, suggested, manual, withheld int }

func (t *tally) add(findings []q.Finding) {
	t.findings += len(findings)
	for _, f := range findings {
		switch {
		case f.Fix != nil:
			t.automatic++
		case f.Suggestions != nil:
			t.suggested++
		default:
			t.manual++
		}
		if f.Withheld != "" {
			t.withheld++
		}
	}
}

func print(out *bufio.Writer, r *result) {
	if r.Error != "" {
		fmt.Fprintf(out, "%s: error: %s\n", r.File, r.Error)
	}
	for _, f := range r.Findings {
		line := strings.Count(r.source[:f.Start], "\n") + 1
		column := f.Start - strings.LastIndexByte(r.source[:f.Start], '\n')
		fmt.Fprintf(out, "%s:%d:%d %s (%s) %s\n", r.File, line, column, f.Rule, f.Confidence, f.Help)
		if f.Fix != nil {
			fmt.Fprintln(out, "  automatic fix")
		}
		for _, s := range f.Suggestions {
			label := "suggestion"
			if s.Preferred {
				label = "preferred suggestion"
			}
			fmt.Fprintf(out, "  %s: %s\n", label, s.Title)
		}
		if f.Withheld != "" {
			fmt.Fprintf(out, "  rewrite withheld: %s\n", f.Withheld)
		}
	}
}

func walk(roots []string) []string {
	var files []string
	for _, root := range roots {
		root, err := filepath.Abs(root)
		check(err)
		check(filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && (d.Name() == "node_modules" || d.Name() == ".git") {
				return filepath.SkipDir
			}
			if d.Type().IsRegular() && source(path) {
				files = append(files, filepath.ToSlash(path))
			}
			return nil
		}))
	}
	slices.Sort(files)
	return slices.Compact(files)
}

func source(path string) bool {
	switch filepath.Ext(path) {
	case ".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs":
		return !strings.HasSuffix(path, ".d.ts") && !strings.HasSuffix(path, ".d.mts") && !strings.HasSuffix(path, ".d.cts")
	}
	return false
}

func scan(e *q.Engine, program *host.Program, files []string, o options) []result {
	results := make([]result, len(files))
	for i, file := range files {
		results[i] = result{File: file, Error: "not in the program", Result: q.Result{Findings: []q.Finding{}}}
	}
	if program != nil {
		host.Each(program, files, func(i int, f *ast.SourceFile, c *host.Checker) {
			results[i] = finish(e, f, c, files[i], f.Text(), o)
		})
		return results
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	for range o.jobs {
		wg.Go(func() {
			for {
				i := int(next.Add(1)) - 1
				if i >= len(files) {
					return
				}
				data, err := os.ReadFile(files[i])
				if err != nil || !utf8.Valid(data) {
					results[i].Error = "unreadable or not UTF-8"
					continue
				}
				src := string(data)
				results[i] = finish(e, q.Parse(files[i], src), nil, files[i], src, o)
			}
		})
	}
	wg.Wait()
	return results
}

func finish(e *q.Engine, f *ast.SourceFile, c *host.Checker, file, src string, o options) result {
	r := result{File: file, bytes: len(src), source: src, Result: q.Result{Findings: []q.Finding{}}}
	if len(f.Diagnostics()) > 0 {
		r.Error = "syntax error"
		return r
	}
	r.Result = e.Scan(f, c)
	if o.fix {
		var err error
		if r.written, err = apply(file, src, r.Findings, o.suggestions); err != nil {
			r.Error = err.Error()
		}
	}
	return r
}

func apply(file, src string, findings []q.Finding, suggestions bool) (bool, error) {
	updated, err := q.Apply(file, src, q.Fixes(findings, suggestions))
	if err != nil || updated == src {
		return false, err
	}
	current, err := os.ReadFile(file)
	if err != nil || string(current) != src {
		return false, errors.New("the file changed during the scan")
	}
	err = os.WriteFile(file, []byte(updated), 0o644)
	return err == nil, err
}
