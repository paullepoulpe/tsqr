package tsqr

import (
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/paullepoulpe/tsqr/internal"
)

func testMatchContextWithImports(sf *ast.SourceFile) *MatchContext {
	importMap := internal.BuildImportMap(sf)
	return NewMatchContext(sf, importMap)
}

func TestImportMatchNamedImport(t *testing.T) {
	sf := testParseTS(`import { log } from "old-logger"; log("hello");`)
	ctx := testMatchContextWithImports(sf)

	oldLogger := &Module{Path: "old-logger"}
	logImport := oldLogger.Export("log")

	// The identifier "log" in log("hello") should match
	call := sf.Statements.Nodes[1].AsExpressionStatement().Expression.AsCallExpression()
	if !logImport.Match(ctx, call.Expression) {
		t.Fatal("Import should match named import 'log'")
	}
}

func TestImportMatchAliasedImport(t *testing.T) {
	sf := testParseTS(`import { log as oldLog } from "old-logger"; oldLog("hello");`)
	ctx := testMatchContextWithImports(sf)

	oldLogger := &Module{Path: "old-logger"}
	logImport := oldLogger.Export("log")

	call := sf.Statements.Nodes[1].AsExpressionStatement().Expression.AsCallExpression()
	if !logImport.Match(ctx, call.Expression) {
		t.Fatal("Import should match aliased import 'oldLog'")
	}
}

func TestImportMatchDefaultImport(t *testing.T) {
	sf := testParseTS(`import myLogger from "old-logger"; myLogger("hello");`)
	ctx := testMatchContextWithImports(sf)

	oldLogger := &Module{Path: "old-logger"}
	defaultImport := oldLogger.Default()

	call := sf.Statements.Nodes[1].AsExpressionStatement().Expression.AsCallExpression()
	if !defaultImport.Match(ctx, call.Expression) {
		t.Fatal("Import should match default import 'myLogger'")
	}
}

func TestImportMatchNamespaceImport(t *testing.T) {
	sf := testParseTS(`import * as logger from "old-logger"; logger.log("hello");`)
	ctx := testMatchContextWithImports(sf)

	oldLogger := &Module{Path: "old-logger"}
	logImport := oldLogger.Export("log")

	call := sf.Statements.Nodes[1].AsExpressionStatement().Expression.AsCallExpression()
	// logger.log is a PropertyAccessExpression
	if !logImport.Match(ctx, call.Expression) {
		t.Fatal("Import should match namespace import 'logger.log'")
	}
}

func TestImportNoMatchWrongModule(t *testing.T) {
	sf := testParseTS(`import { log } from "old-logger"; log("hello");`)
	ctx := testMatchContextWithImports(sf)

	wrongModule := &Module{Path: "other-module"}
	logImport := wrongModule.Export("log")

	call := sf.Statements.Nodes[1].AsExpressionStatement().Expression.AsCallExpression()
	if logImport.Match(ctx, call.Expression) {
		t.Fatal("Import should not match wrong module")
	}
}

func TestImportNoMatchLocalVariable(t *testing.T) {
	sf := testParseTS(`const log = 1; log;`)
	ctx := testMatchContextWithImports(sf)

	oldLogger := &Module{Path: "old-logger"}
	logImport := oldLogger.Export("log")

	ident := sf.Statements.Nodes[1].AsExpressionStatement().Expression
	if logImport.Match(ctx, ident) {
		t.Fatal("Import should not match local variable")
	}
}

func TestImportKindsNamed(t *testing.T) {
	sf := testParseTS(`import { log } from "old-logger";`)
	ctx := testMatchContextWithImports(sf)

	oldLogger := &Module{Path: "old-logger"}
	logImport := oldLogger.Export("log")

	kinds := logImport.Kinds(ctx)
	if len(kinds) != 1 || kinds[0] != ast.KindIdentifier {
		t.Fatalf("expected [KindIdentifier], got %v", kinds)
	}
}

func TestImportKindsNamespace(t *testing.T) {
	sf := testParseTS(`import * as logger from "old-logger";`)
	ctx := testMatchContextWithImports(sf)

	oldLogger := &Module{Path: "old-logger"}
	logImport := oldLogger.Export("log")

	kinds := logImport.Kinds(ctx)
	if len(kinds) != 1 || kinds[0] != ast.KindPropertyAccessExpression {
		t.Fatalf("expected [KindPropertyAccessExpression], got %v", kinds)
	}
}

func TestImportKindsNotImported(t *testing.T) {
	sf := testParseTS(`const x = 1;`)
	ctx := testMatchContextWithImports(sf)

	oldLogger := &Module{Path: "old-logger"}
	logImport := oldLogger.Export("log")

	kinds := logImport.Kinds(ctx)
	if len(kinds) != 0 {
		t.Fatalf("expected empty kinds, got %v", kinds)
	}
}

func TestImportInsidePattern(t *testing.T) {
	sf := testParseTS(`import { log } from "old-logger"; log("hello");`)
	ctx := testMatchContextWithImports(sf)

	oldLogger := &Module{Path: "old-logger"}
	logImport := oldLogger.Export("log")
	msg := &Capture{}

	pat := Pattern("%e(%e)", logImport, msg)
	call := sf.Statements.Nodes[1].AsExpressionStatement().Expression
	if !pat.Match(ctx, call) {
		t.Fatal("Pattern with Import should match")
	}
	if msg.Node().Text() != "hello" {
		t.Fatalf("expected 'hello', got %q", msg.Node().Text())
	}
}

func TestImportText(t *testing.T) {
	sf := testParseTS(`import { log } from "old-logger";`)
	ctx := testMatchContextWithImports(sf)
	rctx := &ReplacementContext{MatchCtx: ctx}

	newLogger := &Module{Path: "new-logger"}
	newLog := newLogger.Export("log")

	name := newLog.Text(rctx)
	if name != "log" {
		t.Fatalf("expected 'log', got %q", name)
	}

	// Should have added an import
	if len(rctx.AddedImports) != 1 {
		t.Fatalf("expected 1 added import, got %d", len(rctx.AddedImports))
	}
	if rctx.AddedImports[0].ModulePath != "new-logger" {
		t.Fatalf("expected module 'new-logger', got %q", rctx.AddedImports[0].ModulePath)
	}
}
