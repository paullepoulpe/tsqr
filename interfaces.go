package tsqr

import (
	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/paullepoulpe/tsqr/internal"
)

// Matcher is the core abstraction for all matching logic in tsqr.
type Matcher interface {
	Match(ctx *MatchContext, node *ast.Node) bool
}

// Indexable declares which AST Kinds a matcher can trigger on.
type Indexable interface {
	Kinds(ctx *MatchContext) []ast.Kind
}

// Searchable provides a PendingQuery for file discovery.
type Searchable interface {
	PendingQuery() PendingQuery
}

// TopLevelMatcher combines Matcher, Indexable, and Searchable.
// Required by Rule.On().
type TopLevelMatcher interface {
	Matcher
	Indexable
	Searchable
}

// PendingQuery is a self-contained, batchable query for file discovery.
type PendingQuery interface {
	Merge(other PendingQuery)
	Execute() ([]string, error)
}

// VariadicMatcher can consume multiple sibling nodes.
type VariadicMatcher interface {
	MatchVariadic(ctx *MatchContext, nodes []*ast.Node) bool
}

// Replacement generates replacement code.
type Replacement interface {
	Text(ctx *ReplacementContext) string
}

// Re-export internal types for public API.
type ImportMap = internal.ImportMap
type ImportEntry = internal.ImportEntry

// MatchContext provides read-only per-file state during matching.
type MatchContext struct {
	importMap    *ImportMap
	sourceFile   *ast.SourceFile
	checker      *checker.Checker
	hasFullTypes bool
}

// NewMatchContext creates an untyped MatchContext (pattern-only).
func NewMatchContext(sf *ast.SourceFile, importMap *ImportMap) *MatchContext {
	return &MatchContext{
		sourceFile: sf,
		importMap:  importMap,
	}
}

// NewTypedMatchContext creates a MatchContext backed by a full-program checker.
func NewTypedMatchContext(sf *ast.SourceFile, importMap *ImportMap, chk *checker.Checker) *MatchContext {
	return &MatchContext{
		sourceFile:   sf,
		importMap:    importMap,
		checker:      chk,
		hasFullTypes: chk != nil,
	}
}

// Imports returns the import map for the current file.
func (ctx *MatchContext) Imports() *ImportMap {
	return ctx.importMap
}

// SourceFile returns the source file being processed.
func (ctx *MatchContext) SourceFile() *ast.SourceFile {
	return ctx.sourceFile
}

// TypeChecker returns the full-program checker, or nil in pattern-only mode.
func (ctx *MatchContext) TypeChecker() *checker.Checker {
	return ctx.checker
}

// HasFullTypes reports whether a full-program checker is available.
func (ctx *MatchContext) HasFullTypes() bool {
	return ctx.hasFullTypes
}

// ReplacementContext provides per-file state during code generation.
type ReplacementContext struct {
	MatchCtx     *MatchContext
	AddedImports []AddedImport
}

// EnsureImport ensures that the given module export is imported.
// Returns the local name to use. Idempotent.
func (ctx *ReplacementContext) EnsureImport(modulePath string, exportName string) string {
	// Check existing imports
	if ctx.MatchCtx.importMap != nil {
		for _, entry := range ctx.MatchCtx.importMap.Entries {
			if entry.ModulePath == modulePath && entry.ExportName == exportName {
				return entry.LocalName
			}
		}
	}

	// Check already-added imports
	for _, added := range ctx.AddedImports {
		if added.ModulePath == modulePath && added.ExportName == exportName {
			return added.LocalName
		}
	}

	// Add new import
	localName := exportName
	if localName == "default" {
		localName = lastPathSegment(modulePath)
	}
	ctx.AddedImports = append(ctx.AddedImports, AddedImport{
		ModulePath: modulePath,
		ExportName: exportName,
		LocalName:  localName,
	})
	return localName
}

// AddedImport represents an import that needs to be added to a file.
type AddedImport struct {
	ModulePath string
	ExportName string
	LocalName  string
}

func lastPathSegment(path string) string {
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' {
			return path[i+1:]
		}
	}
	return path
}
