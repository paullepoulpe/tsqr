package tsqr

import (
	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/microsoft/typescript-go/shim/scanner"
	"github.com/paullepoulpe/tsqr/internal"
)

// RuleContext is passed to On() callbacks.
type RuleContext struct {
	node       *ast.Node
	sourceFile *ast.SourceFile
	matchCtx   *MatchContext
	replCtx    *ReplacementContext
	ruleName   string

	diagnostics []Diagnostic
	edits       []internal.DiffEdit
}

// NewRuleContext creates a RuleContext (used by the runner).
func NewRuleContext(node *ast.Node, sf *ast.SourceFile, matchCtx *MatchContext, replCtx *ReplacementContext, ruleName string) *RuleContext {
	return &RuleContext{
		node:       node,
		sourceFile: sf,
		matchCtx:   matchCtx,
		replCtx:    replCtx,
		ruleName:   ruleName,
	}
}

// Node returns the AST node that triggered the On() handler.
func (ctx *RuleContext) Node() *ast.Node {
	return ctx.node
}

// SourceFile returns the source file being processed.
func (ctx *RuleContext) SourceFile() *ast.SourceFile {
	return ctx.sourceFile
}

// TypeChecker returns the full-program checker for this file, or nil in
// pattern-only mode. Type-aware matchers query it during Match.
func (ctx *RuleContext) TypeChecker() *checker.Checker {
	if ctx.matchCtx == nil {
		return nil
	}
	return ctx.matchCtx.TypeChecker()
}

// HasFullTypes reports whether a full-program type checker is available for
// this file. In pattern-only mode (no tsconfig / no typed program) it is
// always false, and type-dependent rules degrade to pattern matching and
// report low confidence.
func (ctx *RuleContext) HasFullTypes() bool {
	return ctx.matchCtx != nil && ctx.matchCtx.HasFullTypes()
}

// Report emits a high-confidence diagnostic anchored to the given node.
func (ctx *RuleContext) Report(node *ast.Node, message string) {
	ctx.report(node, message, false)
}

// ReportLowConfidence emits a low-confidence diagnostic: the rule fired
// without enough information (typically type information) to be certain.
// Low-confidence diagnostics render as warnings and are never auto-fixed.
func (ctx *RuleContext) ReportLowConfidence(node *ast.Node, message string) {
	ctx.report(node, message, true)
}

func (ctx *RuleContext) report(node *ast.Node, message string, lowConfidence bool) {
	// Use the node's first real token position (skipping leading trivia) so
	// diagnostics point at the code, not the preceding whitespace/comments.
	pos := scanner.GetTokenPosOfNode(node, ctx.sourceFile, false)
	ctx.diagnostics = append(ctx.diagnostics, Diagnostic{
		File:          ctx.sourceFile.FileName(),
		Pos:           pos,
		End:           node.End(),
		Message:       message,
		Rule:          ctx.ruleName,
		LowConfidence: lowConfidence,
	})
}

// Replace replaces the given node's source text with the output of r.
func (ctx *RuleContext) Replace(node *ast.Node, r Replacement) {
	newText := r.Text(ctx.replCtx)
	source := ctx.sourceFile.Text()
	oldText := source[node.Pos():node.End()]

	edits := internal.ComputeMinimalEdits(oldText, newText, node.Pos())
	ctx.edits = append(ctx.edits, edits...)
}

// InsertBefore inserts the output of r before the given node.
func (ctx *RuleContext) InsertBefore(node *ast.Node, r Replacement) {
	newText := r.Text(ctx.replCtx)
	ctx.edits = append(ctx.edits, internal.DiffEdit{
		Pos:     node.Pos(),
		End:     node.Pos(),
		NewText: newText,
	})
}

// InsertAfter inserts the output of r after the given node.
func (ctx *RuleContext) InsertAfter(node *ast.Node, r Replacement) {
	newText := r.Text(ctx.replCtx)
	ctx.edits = append(ctx.edits, internal.DiffEdit{
		Pos:     node.End(),
		End:     node.End(),
		NewText: newText,
	})
}

// Diagnostics returns collected diagnostics.
func (ctx *RuleContext) Diagnostics() []Diagnostic {
	return ctx.diagnostics
}

// Edits returns collected text edits.
func (ctx *RuleContext) Edits() []internal.DiffEdit {
	return ctx.edits
}
