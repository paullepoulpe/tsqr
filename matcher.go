package tsqr

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// Matcher tests one captured node. Leave reporting and edits to the handler.
type Matcher interface {
	Test(*Match, *ast.Node) bool
}

// Predicate adapts a function to Matcher.
type Predicate func(*Match, *ast.Node) bool

func (p Predicate) Test(m *Match, n *ast.Node) bool { return p(m, n) }

// Test matches n with a fresh set of captures, leaving the outer match intact.
func (p CompiledPattern) Test(m *Match, n *ast.Node) bool {
	site, ok := describe(strip(n), everyOp)
	if !ok {
		return false
	}
	inner := *m
	inner.Site = site
	return p.Match(&inner)
}

// StringLiteral matches strings and template literals without substitutions.
func StringLiteral() Predicate {
	return func(_ *Match, n *ast.Node) bool { return Literal(strip(n)) }
}

// AllOf stops at the first failure.
func AllOf(children ...Matcher) Predicate {
	children = slices.Clone(children)
	return func(m *Match, n *ast.Node) bool {
		for _, child := range children {
			if !child.Test(m, n) {
				return false
			}
		}
		return true
	}
}

// AnyOf stops at the first success. Only count a skipped candidate if no
// alternative succeeds, even if several alternatives need type information.
func AnyOf(children ...Matcher) Predicate {
	children = slices.Clone(children)
	return func(m *Match, n *ast.Node) bool {
		before := m.unit.result.Skipped
		for _, child := range children {
			if child.Test(m, n) {
				m.unit.result.Skipped = before
				return true
			}
		}
		if m.unit.result.Skipped > before {
			m.unit.result.Skipped = before + 1
		}
		return false
	}
}

// Not inverts a definite result. Missing type evidence stays unknown.
func Not(child Matcher) Predicate {
	return func(m *Match, n *ast.Node) bool {
		before := m.unit.result.Skipped
		return !child.Test(m, n) && m.unit.result.Skipped == before
	}
}
