// Command safety-web runs the safety-web rule set as a CLI or LSP server.
//
//	safety-web check [flags] <files-or-dirs...>   lint, exit non-zero on findings
//	safety-web fix   [flags] <files-or-dirs...>   apply canonical fixes in place
//	safety-web lsp   [flags]                       run as an LSP server over stdio
//	safety-web version                             print version info
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/paullepoulpe/tsqr"
	"github.com/paullepoulpe/tsqr/rules/safety_web"
	"github.com/paullepoulpe/tsqr/runner"
)

const version = "0.1.0"

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		usage()
		return 2
	}
	switch args[0] {
	case "check":
		return cmdCheck(args[1:], false)
	case "fix":
		return cmdCheck(args[1:], true)
	case "lsp":
		return cmdLSP(args[1:])
	case "version", "--version", "-v":
		fmt.Printf("safety-web %s\n", version)
		return 0
	case "help", "-h", "--help":
		usage()
		return 0
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand %q\n\n", args[0])
		usage()
		return 2
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `safety-web — detect unsafe web APIs in TypeScript / JavaScript

usage:
  safety-web check [flags] <files-or-dirs...>
  safety-web fix   [flags] <files-or-dirs...>
  safety-web lsp   [flags]
  safety-web version

flags (check / fix):
  --format text|json|sarif   output format (default text)
  --no-types                 disable type-aware checking (pattern-only, faster)
  --ignore-low-confidence    drop low-confidence (untyped) findings
  --exemptions PATH          JSON file mapping rule -> path globs to suppress
  --lib LIB                  repeatable; override DOM/ESNext lib set
`)
}

type checkOptions struct {
	format       string
	noTypes      bool
	ignoreLowCon bool
	exemptions   string
	libs         multiFlag
}

type multiFlag []string

func (m *multiFlag) String() string { return strings.Join(*m, ",") }
func (m *multiFlag) Set(s string) error {
	*m = append(*m, s)
	return nil
}

func cmdCheck(args []string, fix bool) int {
	var opts checkOptions
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.StringVar(&opts.format, "format", "text", "output format: text|json|sarif")
	fs.BoolVar(&opts.noTypes, "no-types", false, "disable type-aware checking")
	fs.BoolVar(&opts.ignoreLowCon, "ignore-low-confidence", false, "drop low-confidence findings")
	fs.StringVar(&opts.exemptions, "exemptions", "", "exemption JSON file")
	fs.Var(&opts.libs, "lib", "override lib set (repeatable)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	roots := fs.Args()
	if len(roots) == 0 {
		fmt.Fprintln(os.Stderr, "no files or directories given")
		return 2
	}

	files, err := discoverFiles(roots)
	if err != nil {
		fmt.Fprintf(os.Stderr, "discovering files: %v\n", err)
		return 2
	}
	if len(files) == 0 {
		fmt.Fprintln(os.Stderr, "no TypeScript/JavaScript files found")
		return 2
	}

	var exempt *exemptions
	if opts.exemptions != "" {
		exempt, err = loadExemptions(opts.exemptions)
		if err != nil {
			fmt.Fprintf(os.Stderr, "loading exemptions: %v\n", err)
			return 2
		}
		if bad := exempt.unknownRules(ruleNames()); len(bad) > 0 {
			fmt.Fprintf(os.Stderr, "exemptions reference unknown rules: %s\n", strings.Join(bad, ", "))
			return 2
		}
	}

	col := &aggregator{}
	r := runner.Runner{Rules: safety_web.AllRules(), Collector: col}
	rootDir := commonDir(files)
	if err := r.Run(runner.RunOptions{
		Files:   files,
		Typed:   !opts.noTypes,
		RootDir: rootDir,
		Libs:    opts.libs,
	}); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 2
	}

	diags := col.collect(exempt, opts.ignoreLowCon)

	if fix {
		return applyFixes(col, opts, diags)
	}

	switch opts.format {
	case "json":
		writeJSON(os.Stdout, diags)
	case "sarif":
		writeSARIF(os.Stdout, diags)
	default:
		writeText(os.Stdout, diags)
	}

	// Summary + low-confidence note to stderr.
	high, low := countConfidence(diags)
	fmt.Fprintf(os.Stderr, "\n%d finding(s): %d high confidence, %d low confidence", len(diags), high, low)
	if low > 0 && !opts.ignoreLowCon {
		fmt.Fprint(os.Stderr, " (re-run with --ignore-low-confidence to hide low; pass type info for precision)")
	}
	fmt.Fprintln(os.Stderr)

	if len(diags) > 0 {
		return 1
	}
	return 0
}

// discoverFiles expands roots (files or directories) into a sorted list of
// source files, skipping node_modules, .git, and declaration files.
func discoverFiles(roots []string) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	add := func(p string) {
		abs, err := filepath.Abs(p)
		if err != nil {
			abs = p
		}
		if !seen[abs] {
			seen[abs] = true
			out = append(out, abs)
		}
	}
	for _, root := range roots {
		info, err := os.Stat(root)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			add(root)
			continue
		}
		err = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil // skip unreadable entries
			}
			if d.IsDir() {
				switch d.Name() {
				case "node_modules", ".git", "bower_components":
					return filepath.SkipDir
				}
				return nil
			}
			if isSourceFile(path) {
				add(path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Strings(out)
	return out, nil
}

// isSourceFile reports whether path is a lintable TS/JS source (not a
// declaration file).
func isSourceFile(path string) bool {
	if strings.HasSuffix(path, ".d.ts") || strings.HasSuffix(path, ".d.mts") || strings.HasSuffix(path, ".d.cts") {
		return false
	}
	switch filepath.Ext(path) {
	case ".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs":
		return true
	}
	return false
}

func commonDir(files []string) string {
	if len(files) == 0 {
		return "."
	}
	dir := filepath.Dir(files[0])
	for _, f := range files[1:] {
		for !strings.HasPrefix(f, dir+string(filepath.Separator)) && filepath.Dir(f) != dir {
			parent := filepath.Dir(dir)
			if parent == dir {
				return dir
			}
			dir = parent
		}
	}
	return dir
}

func ruleNames() map[string]bool {
	names := map[string]bool{}
	for _, rf := range safety_web.AllRules() {
		p := &tsqr.RulePlanner{}
		rf(p)
		names[p.Name()] = true
	}
	return names
}

func countConfidence(diags []tsqr.Diagnostic) (high, low int) {
	for _, d := range diags {
		if d.LowConfidence {
			low++
		} else {
			high++
		}
	}
	return
}
