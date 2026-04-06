package tsqr

import (
	"github.com/microsoft/typescript-go/shim/ast"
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

// TypeChecker returns the type checker, or nil if no rule requires types.
func (ctx *RuleContext) TypeChecker() interface{} {
	// Stub — will be replaced with actual checker type when typed rules are implemented
	return nil
}

// Report emits a diagnostic anchored to the given node.
func (ctx *RuleContext) Report(node *ast.Node, message string) {
	ctx.diagnostics = append(ctx.diagnostics, Diagnostic{
		File:    ctx.sourceFile.FileName(),
		Pos:     node.Pos(),
		End:     node.End(),
		Message: message,
		Rule:    ctx.ruleName,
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
