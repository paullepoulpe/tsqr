package tsqr

import (
	"flag"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/parser"
	"github.com/paullepoulpe/tsqr/internal"
	"github.com/paullepoulpe/tsqr/internal/program"
)

var updateSnapshots = flag.Bool("update", false, "update snapshot files")

// TestRule runs a rule against all .ts files in a testdata directory
// and compares results to .expected and .diagnostics snapshot files.
func TestRule(t *testing.T, ruleFunc RuleFunc, testdataDir string) {
	t.Helper()

	entries, err := os.ReadDir(testdataDir)
	if err != nil {
		t.Fatalf("reading testdata dir: %v", err)
	}

	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".ts") {
			continue
		}
		// Skip .expected and .diagnostics files
		if strings.HasSuffix(name, ".expected") || strings.HasSuffix(name, ".diagnostics") {
			continue
		}
		// Skip .d.ts files
		if strings.HasSuffix(name, ".d.ts") {
			continue
		}

		t.Run(name, func(t *testing.T) {
			inputPath := filepath.Join(testdataDir, name)
			absPath, err := filepath.Abs(inputPath)
			if err != nil {
				t.Fatalf("getting absolute path: %v", err)
			}
			expectedPath := absPath + ".expected"
			diagPath := absPath + ".diagnostics"

			testRuleOnFile(t, ruleFunc, absPath, expectedPath, diagPath)
		})
	}
}

func testRuleOnFile(t *testing.T, ruleFunc RuleFunc, inputPath, expectedPath, diagPath string) {
	t.Helper()

	// Read input
	inputBytes, err := os.ReadFile(inputPath)
	if err != nil {
		t.Fatalf("reading input: %v", err)
	}
	source := string(inputBytes)

	// Build a typed program over the fixture so type-aware rules exercise the
	// real (high-confidence) path. Falls back to untyped parsing if unavailable.
	var sf *ast.SourceFile
	var chk *checker.Checker
	if prog := program.New(program.Options{RootDir: filepath.Dir(inputPath), Files: []string{inputPath}}); prog != nil {
		defer prog.Close()
		if psf := prog.SourceFile(inputPath); psf != nil {
			sf = psf
			chk = prog.Checker()
		}
	}
	if sf == nil {
		scriptKind := core.GetScriptKindFromFileName(inputPath)
		if scriptKind == core.ScriptKindUnknown {
			scriptKind = core.ScriptKindTS
		}
		parseOpts := ast.SourceFileParseOptions{
			FileName: inputPath,
		}
		sf = parser.ParseSourceFile(parseOpts, source, scriptKind)
		ast.SetParentInChildren(sf.AsNode())
	}

	// Build import map and context (typed when a checker is available).
	importMap := internal.BuildImportMap(sf)
	var matchCtx *MatchContext
	if chk != nil {
		matchCtx = NewTypedMatchContext(sf, importMap, chk)
	} else {
		matchCtx = NewMatchContext(sf, importMap)
	}

	// Set up rule
	executor := NewRuleExecutor(matchCtx)
	ruleFunc(executor)

	// Walk and fire
	replCtx := &ReplacementContext{MatchCtx: matchCtx}
	var allDiagnostics []Diagnostic
	var allEdits []internal.DiffEdit

	internal.WalkAST(sf.AsNode(), func(node *ast.Node) {
		handlers, ok := executor.Handlers()[node.Kind]
		if !ok {
			return
		}
		for _, h := range handlers {
			if h.Matcher().Match(matchCtx, node) {
				rctx := NewRuleContext(node, sf, matchCtx, replCtx, h.RuleName())
				h.Callback()(rctx)
				allDiagnostics = append(allDiagnostics, rctx.Diagnostics()...)
				allEdits = append(allEdits, rctx.Edits()...)
			}
		}
	})

	// Generate add-import edits
	addImportEdits := computeTestAddImportEdits(sf, replCtx)
	allEdits = append(allEdits, addImportEdits...)

	// Apply edits to get modified source
	modified := applyTestEdits(source, allEdits)

	// Format diagnostics (use base name for portability)
	var diagLines []string
	for _, d := range allDiagnostics {
		d.File = filepath.Base(d.File)
		diagLines = append(diagLines, d.Format(source))
	}
	diagOutput := ""
	if len(diagLines) > 0 {
		diagOutput = strings.Join(diagLines, "\n\n") + "\n"
	}

	if *updateSnapshots {
		// Write snapshots
		if modified != source {
			if err := os.WriteFile(expectedPath, []byte(modified), 0o644); err != nil {
				t.Fatalf("writing expected: %v", err)
			}
		} else {
			os.Remove(expectedPath)
		}
		if diagOutput != "" {
			if err := os.WriteFile(diagPath, []byte(diagOutput), 0o644); err != nil {
				t.Fatalf("writing diagnostics: %v", err)
			}
		} else {
			os.Remove(diagPath)
		}
		return
	}

	// Compare to snapshots
	if expectedBytes, err := os.ReadFile(expectedPath); err == nil {
		expected := string(expectedBytes)
		if modified != expected {
			t.Errorf("output mismatch for %s\n--- expected ---\n%s\n--- actual ---\n%s",
				inputPath, expected, modified)
		}
	} else if !os.IsNotExist(err) {
		t.Fatalf("reading expected: %v", err)
	} else if modified != source {
		t.Errorf("unexpected modifications for %s (no .expected file)\n--- modified ---\n%s", inputPath, modified)
	}

	if diagBytes, err := os.ReadFile(diagPath); err == nil {
		expectedDiag := string(diagBytes)
		if diagOutput != expectedDiag {
			t.Errorf("diagnostics mismatch for %s\n--- expected ---\n%s\n--- actual ---\n%s",
				inputPath, expectedDiag, diagOutput)
		}
	} else if !os.IsNotExist(err) {
		t.Fatalf("reading diagnostics: %v", err)
	} else if diagOutput != "" {
		t.Errorf("unexpected diagnostics for %s (no .diagnostics file)\n%s", inputPath, diagOutput)
	}
}

func computeTestAddImportEdits(sf *ast.SourceFile, replCtx *ReplacementContext) []internal.DiffEdit {
	added := replCtx.AddedImports
	if len(added) == 0 {
		return nil
	}

	byModule := make(map[string][]AddedImport)
	for _, a := range added {
		byModule[a.ModulePath] = append(byModule[a.ModulePath], a)
	}

	var importLines []string
	for modulePath, imports := range byModule {
		var specifiers []string
		for _, imp := range imports {
			if imp.ExportName == "default" {
				importLines = append(importLines, "import "+imp.LocalName+" from \""+modulePath+"\";\n")
				continue
			}
			if imp.LocalName == imp.ExportName {
				specifiers = append(specifiers, imp.LocalName)
			} else {
				specifiers = append(specifiers, imp.ExportName+" as "+imp.LocalName)
			}
		}
		if len(specifiers) > 0 {
			importLines = append(importLines, "import { "+strings.Join(specifiers, ", ")+" } from \""+modulePath+"\";\n")
		}
	}

	sort.Strings(importLines)
	importText := strings.Join(importLines, "")

	insertPos := 0
	if sf.Statements != nil {
		for _, stmt := range sf.Statements.Nodes {
			if stmt.Kind == ast.KindImportDeclaration {
				insertPos = stmt.End()
			}
		}
	}

	return []internal.DiffEdit{{
		Pos:     insertPos,
		End:     insertPos,
		NewText: importText,
	}}
}

func applyTestEdits(source string, edits []internal.DiffEdit) string {
	if len(edits) == 0 {
		return source
	}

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

// testCollector is a simple collector for testing.
type testCollector struct {
	mu      sync.Mutex
	results []*testFileResult
}

type testFileResult struct {
	File         string
	Diagnostics  []Diagnostic
	Edits        []internal.DiffEdit
	AddedImports []AddedImport
}
