package tsqr

import (
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/parser"
)

func testParseTS(source string) *ast.SourceFile {
	opts := ast.SourceFileParseOptions{
		FileName: "/test.ts",
	}
	sf := parser.ParseSourceFile(opts, source, core.ScriptKindTS)
	ast.SetParentInChildren(sf.AsNode())
	return sf
}

func testMatchContext(sf *ast.SourceFile) *MatchContext {
	return &MatchContext{
		sourceFile: sf,
	}
}

func TestCaptureMatch(t *testing.T) {
	sf := testParseTS(`const x = 1;`)
	ctx := testMatchContext(sf)
	node := sf.Statements.Nodes[0]

	cap := &Capture{}
	if !cap.Match(ctx, node) {
		t.Fatal("Capture.Match should always return true")
	}
	if cap.Node() != node {
		t.Fatal("Capture.Node() should return the matched node")
	}
}

func TestCaptureText(t *testing.T) {
	sf := testParseTS(`const x = 1;`)
	ctx := testMatchContext(sf)
	rctx := &ReplacementContext{MatchCtx: ctx}
	node := sf.Statements.Nodes[0]

	cap := &Capture{}
	cap.Match(ctx, node)

	text := cap.Text(rctx)
	if text != "const x = 1;" {
		t.Fatalf("expected 'const x = 1;', got %q", text)
	}
}

func TestCaptureVariadicMatch(t *testing.T) {
	sf := testParseTS(`foo(a, b, c);`)
	ctx := testMatchContext(sf)

	call := sf.Statements.Nodes[0].AsExpressionStatement().Expression.AsCallExpression()
	args := call.Arguments.Nodes

	cv := &CaptureVariadic{}
	if !cv.MatchVariadic(ctx, args[1:]) {
		t.Fatal("CaptureVariadic.MatchVariadic should return true")
	}
	if len(cv.Nodes()) != 2 {
		t.Fatalf("expected 2 nodes, got %d", len(cv.Nodes()))
	}
}

func TestMatcherFunc(t *testing.T) {
	sf := testParseTS(`const x = 1;`)
	ctx := testMatchContext(sf)
	node := sf.Statements.Nodes[0]

	isVarStmt := MatcherFunc(func(ctx *MatchContext, node *ast.Node) bool {
		return node.Kind == ast.KindVariableStatement
	})

	if !isVarStmt.Match(ctx, node) {
		t.Fatal("MatcherFunc should match variable statement")
	}
}
