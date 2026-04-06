package safety_web

import (
	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/paullepoulpe/tsqr"
)

// propertyWriteBan creates a rule that bans assignments to a specific property.
func propertyWriteBan(r tsqr.Rule, name, propName, message string) {
	r.SetName(name)
	r.SetDescription(message)

	val := &tsqr.Capture{}
	r.On(tsqr.Pattern("%e."+propName+" = %e", &tsqr.Capture{}, val), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), message)
	})
}

// BanElementInnerHTMLAssignments bans assignments to Element.innerHTML.
func BanElementInnerHTMLAssignments(r tsqr.Rule) {
	propertyWriteBan(r,
		"ban-element-innerhtml-assignments",
		"innerHTML",
		"Assigning directly to Element#innerHTML can result in XSS vulnerabilities.",
	)
}

// BanElementOuterHTMLAssignments bans assignments to Element.outerHTML.
func BanElementOuterHTMLAssignments(r tsqr.Rule) {
	propertyWriteBan(r,
		"ban-element-outerhtml-assignments",
		"outerHTML",
		"Assigning directly to Element#outerHTML can result in XSS vulnerabilities.",
	)
}

// BanBaseHrefAssignments bans assignments to HTMLBaseElement.href.
func BanBaseHrefAssignments(r tsqr.Rule) {
	r.SetName("ban-base-href-assignments")
	r.SetDescription("Do not modify HTMLBaseElement#href")

	// Best-effort: matches any .href assignment, not just on base elements.
	val := &tsqr.Capture{}
	r.On(tsqr.Pattern("%e.href = %e", &tsqr.Capture{}, val), func(ctx *tsqr.RuleContext) {
		// Check if the object looks like it could be a base element
		// Without type checking, we flag all .href assignments
		node := ctx.Node().AsBinaryExpression().Left
		if node.Kind == ast.KindPropertyAccessExpression {
			ctx.Report(ctx.Node(), "Do not modify HTMLBaseElement#href, as this can compromise all other efforts to sanitize unsafe URLs and lead to XSS.")
		}
	})
}

// BanIframeSrcdocAssignments bans assignments to HTMLIFrameElement.srcdoc.
func BanIframeSrcdocAssignments(r tsqr.Rule) {
	propertyWriteBan(r,
		"ban-iframe-srcdoc-assignments",
		"srcdoc",
		"Assigning directly to HTMLIFrameElement#srcdoc can result in XSS vulnerabilities.",
	)
}

// BanObjectDataAssignments bans assignments to HTMLObjectElement.data.
func BanObjectDataAssignments(r tsqr.Rule) {
	propertyWriteBan(r,
		"ban-object-data-assignments",
		"data",
		"Do not assign variables to HTMLObjectElement#data, as this can lead to XSS.",
	)
}

// BanScriptSrcAssignments bans assignments to HTMLScriptElement.src.
func BanScriptSrcAssignments(r tsqr.Rule) {
	propertyWriteBan(r,
		"ban-script-src-assignments",
		"src",
		"Do not assign variables to HTMLScriptElement#src, as this can lead to XSS.",
	)
}

// BanScriptContentAssignments bans assignments to script element text content.
func BanScriptContentAssignments(r tsqr.Rule) {
	r.SetName("ban-script-content-assignments")
	r.SetDescription("Do not assign values to script element text content")

	for _, prop := range []string{"innerText", "text", "textContent"} {
		propName := prop
		val := &tsqr.Capture{}
		r.On(tsqr.Pattern("%e."+propName+" = %e", &tsqr.Capture{}, val), func(ctx *tsqr.RuleContext) {
			ctx.Report(ctx.Node(), "Do not assign values to HTMLScriptElement#"+propName+", as this can lead to XSS.")
		})
	}
}
