// Package sw holds shared matchers and helpers for safety-web rules.
package sw

import (
	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/paullepoulpe/tsqr"
)

// CouldBe matches a node whose static type could be the named type T. It is
// used as a receiver constraint so a sink rule fires only on, say, real DOM
// Elements rather than any object with a matching property name.
//
// Behavior:
//   - Typed file: bidirectional assignability between the node's type and T.
//     The "||" catches both subtype directions (HTMLElement vs Element) and
//     the `any` case (untyped receiver — both directions trivially hold).
//   - Untyped file (no checker), or T not in scope (e.g. no lib.dom): degrade
//     to match. Pattern-only matching is the safe default; the rule reports
//     low confidence in that case.
type CouldBe struct {
	TypeName string

	// per-instance memo (one CouldBe lives for one file)
	cachedFor *checker.Checker
	cached    *checker.Type
	resolved  bool
}

// Match implements tsqr.Matcher.
func (c *CouldBe) Match(ctx *tsqr.MatchContext, node *ast.Node) bool {
	chk := ctx.TypeChecker()
	if chk == nil {
		return true // untyped — degrade to match
	}
	target := c.resolveTarget(chk, node)
	if target == nil {
		return true // target type not in scope — degrade to match
	}
	typ := chk.GetTypeAtLocation(node)
	if typ == nil {
		return true
	}
	return checker.IsTypeAssignableTo(chk, typ, target) ||
		checker.IsTypeAssignableTo(chk, target, typ)
}

func (c *CouldBe) resolveTarget(chk *checker.Checker, location *ast.Node) *checker.Type {
	if c.resolved && c.cachedFor == chk {
		return c.cached
	}
	c.resolved = true
	c.cachedFor = chk
	c.cached = nil

	sym := chk.ResolveName(c.TypeName, location, ast.SymbolFlagsType, false)
	if sym == nil {
		return nil
	}
	c.cached = chk.GetDeclaredTypeOfSymbol(sym)
	return c.cached
}
