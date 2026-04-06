package tsqr

import (
	"github.com/microsoft/typescript-go/shim/ast"
)

// Capture is a Matcher that always matches and stores the matched node.
// It also implements Replacement, emitting the node's original source text.
type Capture struct {
	node       *ast.Node
	sourceFile *ast.SourceFile
}

// Match always returns true and stores the matched node.
func (c *Capture) Match(ctx *MatchContext, node *ast.Node) bool {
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
