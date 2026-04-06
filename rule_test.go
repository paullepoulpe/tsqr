package tsqr

import (
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
)

func TestRulePlannerCollectsMatchers(t *testing.T) {
	rule := func(r Rule) {
		r.SetName("test-rule")
		cap := &Capture{}
		r.On(Pattern("foo(%e)", cap), func(ctx *RuleContext) {})
	}

	planner := &RulePlanner{}
	rule(planner)

	if planner.Name() != "test-rule" {
		t.Fatalf("expected name 'test-rule', got %q", planner.Name())
	}
	if len(planner.Matchers()) != 1 {
		t.Fatalf("expected 1 matcher, got %d", len(planner.Matchers()))
	}
}

func TestRuleExecutorFiresCallback(t *testing.T) {
	sf := testParseTS(`foo(bar);`)
	ctx := testMatchContext(sf)

	fired := false
	rule := func(r Rule) {
		r.SetName("test-rule")
		cap := &Capture{}
		r.On(Pattern("foo(%e)", cap), func(rctx *RuleContext) {
			fired = true
			if cap.Node().Text() != "bar" {
				t.Fatalf("expected 'bar', got %q", cap.Node().Text())
			}
		})
	}

	executor := NewRuleExecutor(ctx)
	rule(executor)

	// Walk the AST and fire handlers
	replCtx := &ReplacementContext{MatchCtx: ctx}
	walkAndFire(sf.AsNode(), executor.Handlers(), ctx, replCtx, "test-rule")

	if !fired {
		t.Fatal("callback should have fired")
	}
}

func TestRuleExecutorReportAndReplace(t *testing.T) {
	sf := testParseTS(`oldLog("hello");`)
	ctx := testMatchContext(sf)

	var collectedDiags []Diagnostic
	rule := func(r Rule) {
		r.SetName("migrate")
		cap := &Capture{}
		r.On(Pattern("oldLog(%e)", cap), func(rctx *RuleContext) {
			rctx.Report(rctx.Node(), "Use newLog instead")
			rctx.Replace(rctx.Node(), Template("newLog(%e)", cap))
		})
	}

	executor := NewRuleExecutor(ctx)
	rule(executor)

	replCtx := &ReplacementContext{MatchCtx: ctx}
	ruleCtxs := walkAndFire(sf.AsNode(), executor.Handlers(), ctx, replCtx, "migrate")

	for _, rc := range ruleCtxs {
		collectedDiags = append(collectedDiags, rc.Diagnostics()...)
	}

	if len(collectedDiags) != 1 {
		t.Fatalf("expected 1 diagnostic, got %d", len(collectedDiags))
	}
	if collectedDiags[0].Message != "Use newLog instead" {
		t.Fatalf("unexpected message: %q", collectedDiags[0].Message)
	}
}

func TestDiagnosticFormat(t *testing.T) {
	d := &Diagnostic{
		File:    "/test.ts",
		Pos:     0,
		End:     6,
		Message: "Use newLog instead",
		Rule:    "migrate",
	}

	source := `oldLog("hello");`
	formatted := d.Format(source)

	if formatted == "" {
		t.Fatal("formatted diagnostic should not be empty")
	}
	// Should contain the key parts
	if !containsStr(formatted, "error[migrate]") {
		t.Fatalf("expected 'error[migrate]' in %q", formatted)
	}
	if !containsStr(formatted, "Use newLog instead") {
		t.Fatalf("expected message in %q", formatted)
	}
}

// walkAndFire is a helper that walks the AST and fires matching handlers.
func walkAndFire(root *ast.Node, handlers map[ast.Kind][]Handler, ctx *MatchContext, replCtx *ReplacementContext, ruleName string) []*RuleContext {
	var results []*RuleContext

	var walk func(node *ast.Node)
	walk = func(node *ast.Node) {
		hs, ok := handlers[node.Kind]
		if ok {
			for _, h := range hs {
				if h.Matcher().Match(ctx, node) {
					rctx := NewRuleContext(node, ctx.SourceFile(), ctx, replCtx, h.RuleName())
					h.Callback()(rctx)
					results = append(results, rctx)
				}
			}
		}
		node.ForEachChild(func(child *ast.Node) bool {
			walk(child)
			return false
		})
	}
	walk(root)
	return results
}

func containsStr(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(s) > 0 && containsSubstring(s, sub))
}

func containsSubstring(s, sub string) bool {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
