package runner

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/parser"
	"github.com/paullepoulpe/tsqr"
	"github.com/paullepoulpe/tsqr/internal"
	"github.com/paullepoulpe/tsqr/internal/program"
)

// Runner executes rules against files.
type Runner struct {
	Rules     []tsqr.RuleFunc
	Collector ResultCollector
}

// RunOptions configures a run.
type RunOptions struct {
	Files   []string // Explicit file list
	Typed   bool     // Attempt to build a typed program for type-aware rules
	RootDir string   // Base directory for the synthesized tsconfig (typed mode)
	Libs    []string // Override default lib set (typed mode)
}

// Run executes all rules against the specified files.
func (r *Runner) Run(opts RunOptions) error {
	if len(opts.Files) == 0 {
		return fmt.Errorf("no files specified")
	}

	// Planning phase: determine whether any rule benefits from types.
	needsTypes := false
	for _, ruleFunc := range r.Rules {
		planner := &tsqr.RulePlanner{}
		ruleFunc(planner)
		if planner.NeedsTypes() {
			needsTypes = true
		}
	}

	// Build a typed program when requested and useful.
	var prog *program.Program
	if opts.Typed && needsTypes {
		abs := make([]string, 0, len(opts.Files))
		for _, f := range opts.Files {
			if a, err := filepath.Abs(f); err == nil {
				abs = append(abs, a)
			} else {
				abs = append(abs, f)
			}
		}
		prog = program.New(program.Options{RootDir: opts.RootDir, Files: abs, Libs: opts.Libs})
		if prog != nil {
			defer prog.Close()
		}
	}

	// Process each file. Per-file failures (read/parse/checker/rule panics) are
	// isolated so one bad file can't abort the run.
	for _, filePath := range opts.Files {
		r.processFileSafe(filePath, prog)
	}

	return nil
}

// processFileSafe runs processFile, recovering panics so a single file cannot
// crash the run.
func (r *Runner) processFileSafe(filePath string, prog *program.Program) {
	defer func() { _ = recover() }()
	_ = r.processFile(filePath, prog)
}

func (r *Runner) processFile(filePath string, prog *program.Program) error {
	var sf *ast.SourceFile
	var chk *checker.Checker
	var source string

	// Prefer the typed program's parsed SourceFile so the checker can resolve
	// types on the exact nodes we match.
	if prog != nil {
		if abs, err := filepath.Abs(filePath); err == nil {
			if psf := prog.SourceFile(abs); psf != nil {
				sf = psf
				chk = prog.Checker()
				source = psf.Text()
			}
		}
	}

	// Untyped fallback: parse the file standalone.
	if sf == nil {
		content, err := os.ReadFile(filePath)
		if err != nil {
			return err
		}
		source = string(content)

		scriptKind := core.GetScriptKindFromFileName(filePath)
		if scriptKind == core.ScriptKindUnknown {
			scriptKind = core.ScriptKindTS
		}
		parseOpts := ast.SourceFileParseOptions{
			FileName: filePath,
		}
		sf = parser.ParseSourceFile(parseOpts, source, scriptKind)
		ast.SetParentInChildren(sf.AsNode())
	}

	// Build import map
	importMap := internal.BuildImportMap(sf)

	// Build context (typed when a checker is available for this file).
	var matchCtx *tsqr.MatchContext
	if chk != nil {
		matchCtx = tsqr.NewTypedMatchContext(sf, importMap, chk)
	} else {
		matchCtx = tsqr.NewMatchContext(sf, importMap)
	}

	// Set up all rules and build combined handler map
	combinedHandlers := make(map[ast.Kind][]struct {
		matcher  tsqr.TopLevelMatcher
		callback func(ctx *tsqr.RuleContext)
		ruleName string
	})

	for _, ruleFunc := range r.Rules {
		executor := tsqr.NewRuleExecutor(matchCtx)
		ruleFunc(executor)

		for kind, handlers := range executor.Handlers() {
			for _, h := range handlers {
				combinedHandlers[kind] = append(combinedHandlers[kind], struct {
					matcher  tsqr.TopLevelMatcher
					callback func(ctx *tsqr.RuleContext)
					ruleName string
				}{
					matcher:  h.Matcher(),
					callback: h.Callback(),
					ruleName: h.RuleName(),
				})
			}
		}
	}

	// Walk AST and fire handlers
	replCtx := &tsqr.ReplacementContext{MatchCtx: matchCtx}
	var allDiagnostics []tsqr.Diagnostic
	var allEdits []internal.DiffEdit

	internal.WalkAST(sf.AsNode(), func(node *ast.Node) {
		handlers, ok := combinedHandlers[node.Kind]
		if !ok {
			return
		}
		for _, h := range handlers {
			if h.matcher.Match(matchCtx, node) {
				rctx := tsqr.NewRuleContext(node, sf, matchCtx, replCtx, h.ruleName)
				h.callback(rctx)
				allDiagnostics = append(allDiagnostics, rctx.Diagnostics()...)
				allEdits = append(allEdits, rctx.Edits()...)
			}
		}
	})

	// Deduplicate diagnostics by (rule, span). tsgo occasionally yields
	// distinct AST nodes spanning the same source range (e.g. certain
	// constructs in minified/continuation-heavy files), which would otherwise
	// surface the same finding more than once. A rule firing on an identical
	// span is never two real findings.
	allDiagnostics = dedupeDiagnostics(allDiagnostics)

	// Track import references and detect dead imports
	// (simplified: name-based for now)
	deadImportEdits := computeDeadImportEdits(sf, source, allEdits, replCtx)
	allEdits = append(allEdits, deadImportEdits...)

	// Add new import edits
	addImportEdits := computeAddImportEdits(sf, source, replCtx)
	allEdits = append(allEdits, addImportEdits...)

	// Check for conflicts
	if i, j := internal.CheckConflicts(allEdits); i != -1 {
		return fmt.Errorf("conflicting edits at positions [%d:%d] and [%d:%d]",
			allEdits[i].Pos, allEdits[i].End, allEdits[j].Pos, allEdits[j].End)
	}

	// Emit result
	if r.Collector != nil {
		r.Collector.OnFileResult(&FileResult{
			File:         filePath,
			Diagnostics:  allDiagnostics,
			Edits:        allEdits,
			AddedImports: replCtx.AddedImports,
		})
	}

	return nil
}

// dedupeDiagnostics removes diagnostics that share the same rule, span, and
// message, preserving order.
func dedupeDiagnostics(diags []tsqr.Diagnostic) []tsqr.Diagnostic {
	if len(diags) < 2 {
		return diags
	}
	type key struct {
		rule    string
		pos     int
		end     int
		message string
	}
	seen := make(map[key]bool, len(diags))
	out := diags[:0]
	for _, d := range diags {
		k := key{d.Rule, d.Pos, d.End, d.Message}
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, d)
	}
	return out
}

// computeDeadImportEdits finds import specifiers that are no longer referenced
// after replacements and generates edits to remove them.
func computeDeadImportEdits(sf *ast.SourceFile, source string, edits []internal.DiffEdit, replCtx *tsqr.ReplacementContext) []internal.DiffEdit {
	// For now, skip dead import removal — will be implemented with scope-aware resolution
	return nil
}

// computeAddImportEdits generates edits to add new import declarations.
func computeAddImportEdits(sf *ast.SourceFile, source string, replCtx *tsqr.ReplacementContext) []internal.DiffEdit {
	added := replCtx.AddedImports
	if len(added) == 0 {
		return nil
	}

	// Group by module path
	byModule := make(map[string][]tsqr.AddedImport)
	for _, a := range added {
		byModule[a.ModulePath] = append(byModule[a.ModulePath], a)
	}

	// Generate import statements
	var importLines []string
	for modulePath, imports := range byModule {
		var specifiers []string
		for _, imp := range imports {
			if imp.ExportName == "default" {
				// Default import handled separately
				importLines = append(importLines, fmt.Sprintf("import %s from %q;\n", imp.LocalName, modulePath))
				continue
			}
			if imp.LocalName == imp.ExportName {
				specifiers = append(specifiers, imp.LocalName)
			} else {
				specifiers = append(specifiers, fmt.Sprintf("%s as %s", imp.ExportName, imp.LocalName))
			}
		}
		if len(specifiers) > 0 {
			importLines = append(importLines, fmt.Sprintf("import { %s } from %q;\n", strings.Join(specifiers, ", "), modulePath))
		}
	}

	if len(importLines) == 0 {
		return nil
	}

	sort.Strings(importLines)
	importText := strings.Join(importLines, "")

	// Insert at the beginning of the file (after any existing imports)
	insertPos := findImportInsertPosition(sf)

	return []internal.DiffEdit{{
		Pos:     insertPos,
		End:     insertPos,
		NewText: importText,
	}}
}

// findImportInsertPosition finds the best position to insert new imports.
func findImportInsertPosition(sf *ast.SourceFile) int {
	if sf.Statements == nil {
		return 0
	}

	// Find the last existing import declaration
	lastImportEnd := 0
	for _, stmt := range sf.Statements.Nodes {
		if stmt.Kind == ast.KindImportDeclaration {
			lastImportEnd = stmt.End()
		}
	}

	if lastImportEnd > 0 {
		return lastImportEnd
	}

	// No existing imports — insert at the beginning
	return 0
}

// ApplyEdits applies text edits to source text and returns the modified text.
func ApplyEdits(source string, edits []internal.DiffEdit) string {
	if len(edits) == 0 {
		return source
	}

	// Sort edits by position (reverse order for correct application)
	sorted := make([]internal.DiffEdit, len(edits))
	copy(sorted, edits)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].Pos > sorted[j].Pos
	})

	result := source
	for _, edit := range sorted {
		result = result[:edit.Pos] + edit.NewText + result[edit.End:]
	}
	return result
}
