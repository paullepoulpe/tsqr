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
// Match semantics:
//   - Concrete receiver assignable to T (exact type or a subtype) → match,
//     and the match is *confident* (the receiver really is a T).
//   - Receiver is `any`/`unknown`, the target type isn't in scope, or there is
//     no checker → match, but *not* confident (degraded — pattern-only). The
//     rule reports this as low confidence.
//   - Concrete receiver that is not a T → no match (filtered out).
//
// This deliberately uses forward-only assignability (receiver IS-A T). The
// reverse direction (T assignable to receiver) was dropped because structural
// supertypes of DOM types — e.g. a Node stream/parser exposing a `write`
// method — would otherwise match Document and pollute high-confidence results.
type CouldBe struct {
	TypeName string

	confident bool // set on each Match: true only on a concrete is-a match

	// per-instance memo (one CouldBe lives for one file)
	cachedFor *checker.Checker
	cached    *checker.Type
	resolved  bool
}

// Match implements tsqr.Matcher.
func (c *CouldBe) Match(ctx *tsqr.MatchContext, node *ast.Node) bool {
	c.confident = false

	chk := ctx.TypeChecker()
	if chk == nil {
		return true // untyped — degrade to match (not confident)
	}
	target := c.resolveTarget(chk, node)
	if target == nil {
		return true // target type not in scope — degrade
	}
	typ := chk.GetTypeAtLocation(node)
	if typ == nil {
		return true
	}
	// `any`/`unknown` receivers carry no real type information (e.g. Node
	// globals without @types/node): match, but not confidently.
	if typ.Flags()&(checker.TypeFlagsAny|checker.TypeFlagsUnknown) != 0 {
		return true
	}
	// Concrete receiver: confident match iff it really is a T (or subtype).
	if checker.IsTypeAssignableTo(chk, typ, target) {
		c.confident = true
		return true
	}
	return false
}

// Confident reports whether the most recent successful Match confirmed the
// receiver's type (as opposed to degrading on missing type information).
func (c *CouldBe) Confident() bool { return c.confident }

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
