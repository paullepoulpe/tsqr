package tsqr

import (
	"github.com/microsoft/typescript-go/shim/ast"
)

// Capture is a Matcher that always matches and stores the matched node.
// It also implements Replacement, emitting the node's original source text.
type Capture struct {
	// Constraint, when set, must also match for the capture to succeed. This
	// expresses "capture this node, but only if it satisfies X" — e.g. a
	// receiver capture gated on a type check.
	Constraint Matcher

	node       *ast.Node
	sourceFile *ast.SourceFile
}

// Match stores and returns the matched node, subject to Constraint. The node
// is recorded only when the constraint passes, so a rejected match leaves no
// stale state.
func (c *Capture) Match(ctx *MatchContext, node *ast.Node) bool {
	if c.Constraint != nil && !c.Constraint.Match(ctx, node) {
		return false
	}
	c.node = node
	c.sourceFile = ctx.SourceFile()
	return true
}

// Node returns the captured node.
func (c *Capture) Node() *ast.Node {
	return c.node
}

// Text returns the original source text of the captured node.
func (c *Capture) Text(ctx *ReplacementContext) string {
	if c.node == nil || c.sourceFile == nil {
		return ""
	}
	source := c.sourceFile.Text()
	return source[c.node.Pos():c.node.End()]
}

// CaptureVariadic captures the current position and all remaining siblings.
// It implements both Matcher (single-node) and VariadicMatcher (multi-node).
type CaptureVariadic struct {
	nodes      []*ast.Node
	sourceFile *ast.SourceFile
}

// Match captures a single node.
func (c *CaptureVariadic) Match(ctx *MatchContext, node *ast.Node) bool {
	c.nodes = []*ast.Node{node}
	c.sourceFile = ctx.SourceFile()
	return true
}

// MatchVariadic captures all remaining sibling nodes.
func (c *CaptureVariadic) MatchVariadic(ctx *MatchContext, nodes []*ast.Node) bool {
	c.nodes = nodes
	c.sourceFile = ctx.SourceFile()
	return true
}

// Nodes returns all captured nodes.
func (c *CaptureVariadic) Nodes() []*ast.Node {
	return c.nodes
}

// MatcherFunc is a convenience adapter for turning a function into a Matcher.
// It can be used as a child matcher inside Pattern, but not directly with On()
// since it only implements Matcher, not TopLevelMatcher.
type MatcherFunc func(ctx *MatchContext, node *ast.Node) bool

// Match calls the underlying function.
func (f MatcherFunc) Match(ctx *MatchContext, node *ast.Node) bool {
	return f(ctx, node)
}
