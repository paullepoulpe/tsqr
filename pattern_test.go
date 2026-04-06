package tsqr

import (
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
)

func TestPatternMatchCallExpression(t *testing.T) {
	sf := testParseTS(`foo(bar);`)
	ctx := testMatchContext(sf)
	cap := &Capture{}

	pat := Pattern("foo(%e)", cap)

	// Get the call expression node
	expr := sf.Statements.Nodes[0].AsExpressionStatement().Expression
	if !pat.Match(ctx, expr) {
		t.Fatal("Pattern should match foo(bar)")
	}
	if cap.Node().Text() != "bar" {
		t.Fatalf("expected captured 'bar', got %q", cap.Node().Text())
	}
}

func TestPatternNoMatchDifferentCallee(t *testing.T) {
	sf := testParseTS(`baz(bar);`)
	ctx := testMatchContext(sf)
	cap := &Capture{}

	pat := Pattern("foo(%e)", cap)
	expr := sf.Statements.Nodes[0].AsExpressionStatement().Expression
	if pat.Match(ctx, expr) {
		t.Fatal("Pattern should not match baz(bar)")
	}
}

func TestPatternNoMatchWrongArgCount(t *testing.T) {
	sf := testParseTS(`foo(bar, baz);`)
	ctx := testMatchContext(sf)
	cap := &Capture{}

	pat := Pattern("foo(%e)", cap)
	expr := sf.Statements.Nodes[0].AsExpressionStatement().Expression
	if pat.Match(ctx, expr) {
		t.Fatal("Pattern should not match foo(bar, baz) — wrong arg count")
	}
}

func TestPatternMatchPropertyAccess(t *testing.T) {
	sf := testParseTS(`console.log("hi");`)
	ctx := testMatchContext(sf)
	cap1 := &Capture{}
	cap2 := &Capture{}

	pat := Pattern("%e.log(%e)", cap1, cap2)
	expr := sf.Statements.Nodes[0].AsExpressionStatement().Expression
	if !pat.Match(ctx, expr) {
		t.Fatal("Pattern should match console.log('hi')")
	}
	if cap1.Node().Text() != "console" {
		t.Fatalf("expected 'console', got %q", cap1.Node().Text())
	}
	if cap2.Node().Text() != "hi" {
		t.Fatalf("expected 'hi', got %q", cap2.Node().Text())
	}
}

func TestPatternWildcard(t *testing.T) {
	sf := testParseTS(`foo(a, b, c);`)
	ctx := testMatchContext(sf)
	cap := &Capture{}

	pat := Pattern("foo(%_, %e, %_)", cap)
	expr := sf.Statements.Nodes[0].AsExpressionStatement().Expression
	if !pat.Match(ctx, expr) {
		t.Fatal("Pattern should match with wildcards")
	}
	if cap.Node().Text() != "b" {
		t.Fatalf("expected 'b', got %q", cap.Node().Text())
	}
}

func TestPatternVariadic(t *testing.T) {
	sf := testParseTS(`foo(a, b, c);`)
	ctx := testMatchContext(sf)
	first := &Capture{}
	rest := &CaptureVariadic{}

	pat := Pattern("foo(%e, %e)", first, rest)
	expr := sf.Statements.Nodes[0].AsExpressionStatement().Expression
	if !pat.Match(ctx, expr) {
		t.Fatal("Pattern should match with variadic")
	}
	if first.Node().Text() != "a" {
		t.Fatalf("expected 'a', got %q", first.Node().Text())
	}
	if len(rest.Nodes()) != 2 {
		t.Fatalf("expected 2 remaining nodes, got %d", len(rest.Nodes()))
	}
}

func TestPatternKinds(t *testing.T) {
	cap := &Capture{}
	pat := Pattern("foo(%e)", cap)

	kinds := pat.Kinds(nil)
	if len(kinds) != 1 {
		t.Fatalf("expected 1 kind, got %d", len(kinds))
	}
	if kinds[0] != ast.KindCallExpression {
		t.Fatalf("expected KindCallExpression, got %d", kinds[0])
	}
}

func TestPatternBinaryExpression(t *testing.T) {
	sf := testParseTS(`x + y;`)
	ctx := testMatchContext(sf)
	left := &Capture{}
	right := &Capture{}

	pat := Pattern("%e + %e", left, right)
	expr := sf.Statements.Nodes[0].AsExpressionStatement().Expression
	if !pat.Match(ctx, expr) {
		t.Fatal("Pattern should match x + y")
	}
	if left.Node().Text() != "x" {
		t.Fatalf("expected 'x', got %q", left.Node().Text())
	}
	if right.Node().Text() != "y" {
		t.Fatalf("expected 'y', got %q", right.Node().Text())
	}
}

func TestPatternNested(t *testing.T) {
	sf := testParseTS(`a.b.c(x);`)
	ctx := testMatchContext(sf)
	cap := &Capture{}

	pat := Pattern("a.b.c(%e)", cap)
	expr := sf.Statements.Nodes[0].AsExpressionStatement().Expression
	if !pat.Match(ctx, expr) {
		t.Fatal("Pattern should match a.b.c(x)")
	}
	if cap.Node().Text() != "x" {
		t.Fatalf("expected 'x', got %q", cap.Node().Text())
	}
}

func TestPatternCustomMatcher(t *testing.T) {
	sf := testParseTS(`foo("hello");`)
	ctx := testMatchContext(sf)

	isString := MatcherFunc(func(ctx *MatchContext, node *ast.Node) bool {
		return node.Kind == ast.KindStringLiteral
	})

	pat := Pattern("foo(%e)", isString)
	expr := sf.Statements.Nodes[0].AsExpressionStatement().Expression
	if !pat.Match(ctx, expr) {
		t.Fatal("Pattern should match foo('hello') with string matcher")
	}

	// Should not match when argument is not a string
	sf2 := testParseTS(`foo(123);`)
	ctx2 := testMatchContext(sf2)
	expr2 := sf2.Statements.Nodes[0].AsExpressionStatement().Expression
	if pat.Match(ctx2, expr2) {
		t.Fatal("Pattern should not match foo(123) with string matcher")
	}
}
