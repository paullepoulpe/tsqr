package sw

import (
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/paullepoulpe/tsqr"
)

// ReportTyped reports msg anchored at node, with confidence determined by
// whether full type information was available: high (error) on typed files,
// low (warning) when the rule fired by pattern alone. Use this for rules whose
// precision depends on a receiver type check (CouldBe).
func ReportTyped(ctx *tsqr.RuleContext, node *ast.Node, msg string) {
	if ctx.HasFullTypes() {
		ctx.Report(node, msg)
	} else {
		ctx.ReportLowConfidence(node, msg)
	}
}

// propertyWriteOps are the assignment operators that write a (string) value to
// a property and so reach the same sink: plain and logical-assignment forms.
var propertyWriteOps = []string{"=", "+=", "||=", "&&=", "??="}

// OnPropertyWrite registers fn for every assignment form `recv.<name> <op> value`.
// recv and value are typically *tsqr.Capture values the caller closes over.
// Each operator is a distinct, explicitly-written pattern — no implicit
// equivalence in the matcher.
func OnPropertyWrite(r tsqr.Rule, name string, recv, value tsqr.Matcher, fn func(*tsqr.RuleContext)) {
	for _, op := range propertyWriteOps {
		r.On(tsqr.Pattern("%e."+name+" "+op+" %e", recv, value), fn)
	}
}

// OnPropertyCall registers fn for `recv.<name>(args)`. The matcher already
// treats optional chaining leniently (`recv?.<name>(args)` and
// `recv.<name>?.(args)` match too), so a single pattern covers the forms.
func OnPropertyCall(r tsqr.Rule, name string, recv, args tsqr.Matcher, fn func(*tsqr.RuleContext)) {
	r.On(tsqr.Pattern("%e."+name+"(%e)", recv, args), fn)
}

// IsPlainTextLiteral reports whether node is a string literal or a
// no-interpolation template literal whose content has no HTML-special
// characters (< > & ' "). Such a value rewrites to a text sink with
// guaranteed-equivalent behavior.
func IsPlainTextLiteral(node *ast.Node) bool {
	if node == nil {
		return false
	}
	switch node.Kind {
	case ast.KindStringLiteral, ast.KindNoSubstitutionTemplateLiteral:
		return !strings.ContainsAny(node.Text(), "<>&'\"")
	}
	return false
}
