package tsqr

import (
	"testing"
)

func TestTemplateBasic(t *testing.T) {
	sf := testParseTS(`oldLogger.log("hello");`)
	ctx := testMatchContext(sf)
	rctx := &ReplacementContext{MatchCtx: ctx}

	msg := &Capture{}
	pat := Pattern("oldLogger.log(%e)", msg)

	expr := sf.Statements.Nodes[0].AsExpressionStatement().Expression
	if !pat.Match(ctx, expr) {
		t.Fatal("Pattern should match")
	}

	tmpl := Template("newLogger.info(%e)", msg)
	result := tmpl.Text(rctx)

	if result != `newLogger.info("hello")` {
		t.Fatalf("expected 'newLogger.info(\"hello\")', got %q", result)
	}
}

func TestTemplateWithImport(t *testing.T) {
	sf := testParseTS(`import { log } from "old-logger"; log("hello");`)
	ctx := testMatchContextWithImports(sf)
	rctx := &ReplacementContext{MatchCtx: ctx}

	oldLogger := &Module{Path: "old-logger"}
	newLogger := &Module{Path: "new-logger"}
	oldLog := oldLogger.Export("log")
	newLog := newLogger.Export("info")
	msg := &Capture{}

	pat := Pattern("%e(%e)", oldLog, msg)
	call := sf.Statements.Nodes[1].AsExpressionStatement().Expression
	if !pat.Match(ctx, call) {
		t.Fatal("Pattern should match")
	}

	tmpl := Template("%e(%e)", newLog, msg)
	result := tmpl.Text(rctx)

	if result != `info("hello")` {
		t.Fatalf("expected 'info(\"hello\")', got %q", result)
	}

	// Should have added an import for new-logger
	if len(rctx.AddedImports) != 1 {
		t.Fatalf("expected 1 added import, got %d", len(rctx.AddedImports))
	}
}

func TestTemplateMultiplePlaceholders(t *testing.T) {
	sf := testParseTS(`foo(a, b);`)
	ctx := testMatchContext(sf)
	rctx := &ReplacementContext{MatchCtx: ctx}

	left := &Capture{}
	right := &Capture{}

	pat := Pattern("foo(%e, %e)", left, right)
	expr := sf.Statements.Nodes[0].AsExpressionStatement().Expression
	if !pat.Match(ctx, expr) {
		t.Fatal("Pattern should match")
	}

	// Swap the arguments
	tmpl := Template("bar(%e, %e)", right, left)
	result := tmpl.Text(rctx)

	// Verify the template swapped arguments correctly
	// Exact whitespace depends on parser's position handling
	expected := "bar( b,a)"
	if result != expected {
		t.Fatalf("expected %q, got %q", expected, result)
	}
}
