package tsqr

import (
	"github.com/microsoft/typescript-go/shim/ast"
)

// Import implements both Matcher and Replacement for matching and replacing
// references to a specific module export, regardless of import style.
type Import struct {
	Module     *Module
	ExportName string
}

// Match checks if the node is a reference to this module export.
func (imp *Import) Match(ctx *MatchContext, node *ast.Node) bool {
	importMap := ctx.Imports()
	if importMap == nil {
		return false
	}

	switch node.Kind {
	case ast.KindIdentifier:
		// Direct or aliased import: import { log } from "m" → log
		entry := importMap.ByLocalName(node.Text())
		if entry == nil || entry.Namespace {
			return false
		}
		return entry.ModulePath == imp.Module.Path && entry.ExportName == imp.ExportName

	case ast.KindPropertyAccessExpression:
		// Namespace import: import * as ns from "m" → ns.log
		prop := node.AsPropertyAccessExpression()
		if prop.Expression.Kind != ast.KindIdentifier {
			return false
		}
		entry := importMap.ByLocalName(prop.Expression.Text())
		if entry == nil || !entry.Namespace {
			return false
		}
		return entry.ModulePath == imp.Module.Path && prop.Name().Text() == imp.ExportName

	default:
		return false
	}
}

// Text generates the correct local name for this import, adding an import if needed.
func (imp *Import) Text(ctx *ReplacementContext) string {
	return ctx.EnsureImport(imp.Module.Path, imp.ExportName)
}

// Kinds returns which AST node kinds this matcher triggers on,
// based on how the module is imported in the current file.
func (imp *Import) Kinds(ctx *MatchContext) []ast.Kind {
	if ctx == nil || ctx.Imports() == nil {
		return nil
	}

	var kinds []ast.Kind
	for _, entry := range ctx.Imports().Entries {
		if entry.ModulePath != imp.Module.Path {
			continue
		}
		if entry.Namespace {
			// Namespace import → match property access expressions
			if imp.ExportName != "*" {
				kinds = append(kinds, ast.KindPropertyAccessExpression)
			}
		} else if entry.ExportName == imp.ExportName {
			// Named/aliased/default import → match identifiers
			kinds = append(kinds, ast.KindIdentifier)
		}
	}
	return kinds
}

// PendingQuery returns a query that can find files importing this module.
func (imp *Import) PendingQuery() PendingQuery {
	return &importQuery{modulePath: imp.Module.Path}
}

// importQuery searches for files that import a specific module.
type importQuery struct {
	modulePath  string
	modulePaths []string // after merging
}

func (q *importQuery) Merge(other PendingQuery) {
	if oq, ok := other.(*importQuery); ok {
		if q.modulePaths == nil {
			q.modulePaths = []string{q.modulePath}
		}
		q.modulePaths = append(q.modulePaths, oq.modulePath)
		if oq.modulePaths != nil {
			q.modulePaths = append(q.modulePaths, oq.modulePaths...)
		}
	}
}

func (q *importQuery) Execute() ([]string, error) {
	// Stub — real implementation depends on Corpus API
	return nil, nil
}
