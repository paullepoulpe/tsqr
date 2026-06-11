package safety_web

import (
	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/paullepoulpe/tsqr"
	"github.com/paullepoulpe/tsqr/rules/internal/sw"
)

// Assignment sinks. Receiver precision needs types, so these declare
// RequireTypes(WhenAvailable), gate the receiver on CouldBe, and report
// confidence accordingly. Each rule covers =, +=, ||=, &&=, ??= via
// sw.OnPropertyWrite.

// BanElementInnerHTMLAssignments bans Element#innerHTML assignment. When the
// assigned value is a plain-text literal and full types confirm the receiver,
// it auto-fixes to textContent.
func BanElementInnerHTMLAssignments(r tsqr.Rule) {
	r.SetName("ban-element-innerhtml-assignments")
	r.SetDescription("Assigning directly to Element#innerHTML can result in XSS vulnerabilities")
	r.RequireTypes(tsqr.WhenAvailable)

	obj := &tsqr.Capture{Constraint: &sw.CouldBe{TypeName: "Element"}}
	val := &tsqr.Capture{}
	sw.OnPropertyWrite(r, "innerHTML", obj, val, func(ctx *tsqr.RuleContext) {
		sw.ReportTyped(ctx, ctx.Node(), "Assigning directly to Element#innerHTML can result in XSS vulnerabilities.")
		// Secure-by-construction fix: only when we are sure (full types) and the
		// value is a plain-text literal, and only for the plain `=` form.
		if ctx.HasFullTypes() && isPlainAssign(ctx.Node()) && sw.IsPlainTextLiteral(val.Node()) {
			ctx.Replace(ctx.Node(), tsqr.Template("%e.textContent = %e", obj, val))
		}
	})
}

// BanElementOuterHTMLAssignments bans Element#outerHTML assignment.
func BanElementOuterHTMLAssignments(r tsqr.Rule) {
	r.SetName("ban-element-outerhtml-assignments")
	r.SetDescription("Assigning directly to Element#outerHTML can result in XSS vulnerabilities")
	r.RequireTypes(tsqr.WhenAvailable)

	obj := &tsqr.Capture{Constraint: &sw.CouldBe{TypeName: "Element"}}
	val := &tsqr.Capture{}
	sw.OnPropertyWrite(r, "outerHTML", obj, val, func(ctx *tsqr.RuleContext) {
		sw.ReportTyped(ctx, ctx.Node(), "Assigning directly to Element#outerHTML can result in XSS vulnerabilities.")
	})
}

// BanBaseHrefAssignments bans HTMLBaseElement#href assignment.
func BanBaseHrefAssignments(r tsqr.Rule) {
	r.SetName("ban-base-href-assignments")
	r.SetDescription("Do not modify HTMLBaseElement#href")
	r.RequireTypes(tsqr.WhenAvailable)

	obj := &tsqr.Capture{Constraint: &sw.CouldBe{TypeName: "HTMLBaseElement"}}
	val := &tsqr.Capture{}
	sw.OnPropertyWrite(r, "href", obj, val, func(ctx *tsqr.RuleContext) {
		sw.ReportTyped(ctx, ctx.Node(), "Do not modify HTMLBaseElement#href, as this can compromise all other efforts to sanitize unsafe URLs and lead to XSS.")
	})
}

// BanIframeSrcdocAssignments bans HTMLIFrameElement#srcdoc assignment.
func BanIframeSrcdocAssignments(r tsqr.Rule) {
	r.SetName("ban-iframe-srcdoc-assignments")
	r.SetDescription("Assigning directly to HTMLIFrameElement#srcdoc can result in XSS vulnerabilities")
	r.RequireTypes(tsqr.WhenAvailable)

	obj := &tsqr.Capture{Constraint: &sw.CouldBe{TypeName: "HTMLIFrameElement"}}
	val := &tsqr.Capture{}
	sw.OnPropertyWrite(r, "srcdoc", obj, val, func(ctx *tsqr.RuleContext) {
		sw.ReportTyped(ctx, ctx.Node(), "Assigning directly to HTMLIFrameElement#srcdoc can result in XSS vulnerabilities.")
	})
}

// BanObjectDataAssignments bans HTMLObjectElement#data assignment.
func BanObjectDataAssignments(r tsqr.Rule) {
	r.SetName("ban-object-data-assignments")
	r.SetDescription("Do not assign variables to HTMLObjectElement#data")
	r.RequireTypes(tsqr.WhenAvailable)

	obj := &tsqr.Capture{Constraint: &sw.CouldBe{TypeName: "HTMLObjectElement"}}
	val := &tsqr.Capture{}
	sw.OnPropertyWrite(r, "data", obj, val, func(ctx *tsqr.RuleContext) {
		sw.ReportTyped(ctx, ctx.Node(), "Do not assign variables to HTMLObjectElement#data, as this can lead to XSS.")
	})
}

// BanScriptSrcAssignments bans HTMLScriptElement#src assignment.
func BanScriptSrcAssignments(r tsqr.Rule) {
	r.SetName("ban-script-src-assignments")
	r.SetDescription("Do not assign variables to HTMLScriptElement#src")
	r.RequireTypes(tsqr.WhenAvailable)

	obj := &tsqr.Capture{Constraint: &sw.CouldBe{TypeName: "HTMLScriptElement"}}
	val := &tsqr.Capture{}
	sw.OnPropertyWrite(r, "src", obj, val, func(ctx *tsqr.RuleContext) {
		sw.ReportTyped(ctx, ctx.Node(), "Do not assign variables to HTMLScriptElement#src, as this can lead to XSS.")
	})
}

// BanScriptContentAssignments bans writing to a script element's text content.
func BanScriptContentAssignments(r tsqr.Rule) {
	r.SetName("ban-script-content-assignments")
	r.SetDescription("Do not assign values to script element text content")
	r.RequireTypes(tsqr.WhenAvailable)

	for _, prop := range []string{"innerText", "text", "textContent"} {
		obj := &tsqr.Capture{Constraint: &sw.CouldBe{TypeName: "HTMLScriptElement"}}
		val := &tsqr.Capture{}
		prop := prop
		sw.OnPropertyWrite(r, prop, obj, val, func(ctx *tsqr.RuleContext) {
			sw.ReportTyped(ctx, ctx.Node(), "Do not assign values to HTMLScriptElement#"+prop+", as this can lead to XSS.")
		})
	}
}

// isPlainAssign reports whether node is a simple `=` assignment (not +=, ||=, ...).
func isPlainAssign(node *ast.Node) bool {
	if node.Kind != ast.KindBinaryExpression {
		return false
	}
	return node.AsBinaryExpression().OperatorToken.Kind == ast.KindEqualsToken
}
