package internal

import (
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/parser"
)

func parseTS(source string) *ast.SourceFile {
	opts := ast.SourceFileParseOptions{
		FileName: "/test.ts",
	}
	sf := parser.ParseSourceFile(opts, source, core.ScriptKindTS)
	ast.SetParentInChildren(sf.AsNode())
	return sf
}

func TestParseSimpleVariable(t *testing.T) {
	sf := parseTS(`const x = 1;`)

	if sf == nil {
		t.Fatal("ParseSourceFile returned nil")
	}

	stmts := sf.Statements.Nodes
	if len(stmts) != 1 {
		t.Fatalf("expected 1 statement, got %d", len(stmts))
	}

	stmt := stmts[0]
	if stmt.Kind != ast.KindVariableStatement {
		t.Fatalf("expected KindVariableStatement, got %d", stmt.Kind)
	}
}

func TestParseCallExpression(t *testing.T) {
	sf := parseTS(`console.log("hello");`)

	stmts := sf.Statements.Nodes
	if len(stmts) != 1 {
		t.Fatalf("expected 1 statement, got %d", len(stmts))
	}

	stmt := stmts[0]
	if stmt.Kind != ast.KindExpressionStatement {
		t.Fatalf("expected KindExpressionStatement, got %d", stmt.Kind)
	}

	expr := stmt.AsExpressionStatement().Expression
	if expr.Kind != ast.KindCallExpression {
		t.Fatalf("expected KindCallExpression, got %d", expr.Kind)
	}

	call := expr.AsCallExpression()
	if call.Expression.Kind != ast.KindPropertyAccessExpression {
		t.Fatalf("expected KindPropertyAccessExpression, got %d", call.Expression.Kind)
	}

	propAccess := call.Expression.AsPropertyAccessExpression()
	if propAccess.Expression.Kind != ast.KindIdentifier {
		t.Fatalf("expected KindIdentifier for object, got %d", propAccess.Expression.Kind)
	}
	if propAccess.Expression.Text() != "console" {
		t.Fatalf("expected 'console', got %q", propAccess.Expression.Text())
	}
	if propAccess.Name().Text() != "log" {
		t.Fatalf("expected 'log', got %q", propAccess.Name().Text())
	}
}

func TestParseImportDeclaration(t *testing.T) {
	sf := parseTS(`import { log } from "logger";`)

	stmts := sf.Statements.Nodes
	if len(stmts) != 1 {
		t.Fatalf("expected 1 statement, got %d", len(stmts))
	}

	stmt := stmts[0]
	if stmt.Kind != ast.KindImportDeclaration {
		t.Fatalf("expected KindImportDeclaration, got %d", stmt.Kind)
	}

	imp := stmt.AsImportDeclaration()
	if imp.ModuleSpecifier.Text() != "logger" {
		t.Fatalf("expected module 'logger', got %q", imp.ModuleSpecifier.Text())
	}
}

func TestForEachChild(t *testing.T) {
	sf := parseTS(`const x = 1; const y = 2;`)

	childCount := 0
	sf.AsNode().ForEachChild(func(node *ast.Node) bool {
		childCount++
		return false
	})

	// SourceFile should have children: the two statements + EndOfFileToken
	if childCount < 2 {
		t.Fatalf("expected at least 2 children, got %d", childCount)
	}
}

func TestSourceText(t *testing.T) {
	source := `const x = 1;`
	sf := parseTS(source)

	if sf.Text() != source {
		t.Fatalf("expected source text %q, got %q", source, sf.Text())
	}

	// Extract source text of a node using positions
	stmt := sf.Statements.Nodes[0]
	nodeText := source[stmt.Pos():stmt.End()]
	if nodeText != "const x = 1;" {
		t.Fatalf("expected node text 'const x = 1;', got %q", nodeText)
	}
}
