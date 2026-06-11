package sw

import (
	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/paullepoulpe/tsqr"
)

// GlobalRef matches a reference to a global API by name, in both bare
// (`eval`) and qualified (`window.eval`, `globalThis.eval`, `self.eval`)
// forms. Used as the callee matcher in a call pattern so that, e.g.,
// `window.eval(x)` is caught while `obj.eval(x)` is not.
//
// Shadowing: in v1 the match is syntactic. For the globals these rules target
// (eval, Function, Worker, ...) local shadows are vanishingly rare, so this
// stays high confidence.
type GlobalRef struct {
	Name string
}

var globalBases = map[string]bool{"window": true, "globalThis": true, "self": true}

// Match implements tsqr.Matcher.
func (g *GlobalRef) Match(ctx *tsqr.MatchContext, node *ast.Node) bool {
	switch node.Kind {
	case ast.KindIdentifier:
		if node.Text() != g.Name {
			return false
		}
		// Exclude the property-name position of `x.<name>`.
		if p := node.Parent; p != nil && p.Kind == ast.KindPropertyAccessExpression {
			if p.AsPropertyAccessExpression().Name() == node {
				return false
			}
		}
		return true
	case ast.KindPropertyAccessExpression:
		pa := node.AsPropertyAccessExpression()
		if pa.Name().Text() != g.Name {
			return false
		}
		if pa.Expression.Kind != ast.KindIdentifier {
			return false
		}
		return globalBases[pa.Expression.Text()]
	}
	return false
}

// Kinds implements tsqr.Indexable (for top-level use).
func (g *GlobalRef) Kinds(ctx *tsqr.MatchContext) []ast.Kind {
	return []ast.Kind{ast.KindIdentifier, ast.KindPropertyAccessExpression}
}

// PendingQuery implements tsqr.Searchable.
func (g *GlobalRef) PendingQuery() tsqr.PendingQuery { return &nameQuery{names: []string{g.Name}} }

type nameQuery struct{ names []string }

func (q *nameQuery) Merge(other tsqr.PendingQuery) {
	if o, ok := other.(*nameQuery); ok {
		q.names = append(q.names, o.names...)
	}
}
func (q *nameQuery) Execute() ([]string, error) { return nil, nil }
